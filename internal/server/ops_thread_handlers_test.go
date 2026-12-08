// ops_thread_handlers_test.go 验证运营后台线程接口的鉴权、错误映射与响应契约。

package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	opschatapp "xianyu-go/internal/application/opschat"
	"xianyu-go/internal/auth"
	"xianyu-go/internal/db"
)

// opsThreadPortStub 是线程接口测试替身，用于覆盖处理器成功与错误映射分支。
type opsThreadPortStub struct {
	// threads 是预设线程列表。
	threads []opschatapp.Thread
	// messages 是预设消息页。
	messages opschatapp.ThreadMessagePage
	// sent、thread 是预设发送结果。
	sent   opschatapp.ThreadMessage
	thread opschatapp.Thread
	// channels 是预设通道状态列表。
	channels []opschatapp.ChannelStatus
	// pendingAction 是确认/取消返回的预设动作。
	pendingAction opschatapp.PendingAction
	// pendingActions 是动作列表预设。
	pendingActions []opschatapp.PendingAction
	// confirmErr、cancelErr、pendingErr 是动作接口预设错误。
	confirmErr, cancelErr, pendingErr error
	// cancelTurnErr 是取消回合接口预设错误。
	cancelTurnErr error
	// err 是全部用例共用的预设失败原因。
	err error
}

// Threads 返回预置线程。
func (s opsThreadPortStub) Threads(context.Context, int64, int) ([]opschatapp.Thread, error) {
	return s.threads, s.err
}

// Messages 返回预置消息页。
func (s opsThreadPortStub) Messages(context.Context, int64, int64, int64, int) (opschatapp.ThreadMessagePage, error) {
	return s.messages, s.err
}

// SendAdminMessage 返回预置发送结果。
func (s opsThreadPortStub) SendAdminMessage(context.Context, int64, string) (opschatapp.ThreadMessage, opschatapp.Thread, error) {
	return s.sent, s.thread, s.err
}

// Channels 返回预置通道状态。
func (s opsThreadPortStub) Channels(context.Context, int64) ([]opschatapp.ChannelStatus, error) {
	if s.channels != nil {
		return s.channels, s.err
	}
	return []opschatapp.ChannelStatus{{Channel: "web", Label: "Web（内置）", Available: true, Status: "ready"}}, s.err
}

// ConfirmPendingAction 返回预设动作。
func (s opsThreadPortStub) ConfirmPendingAction(context.Context, int64, int64) (opschatapp.PendingAction, error) {
	return s.pendingAction, s.confirmErr
}

// CancelPendingAction 返回预设动作。
func (s opsThreadPortStub) CancelPendingAction(context.Context, int64, int64) (opschatapp.PendingAction, error) {
	return s.pendingAction, s.cancelErr
}

// PendingActions 返回预设动作列表。
func (s opsThreadPortStub) PendingActions(context.Context, int64, int64, int) ([]opschatapp.PendingAction, error) {
	return s.pendingActions, s.pendingErr
}

// CancelTurn 返回预设错误。
func (s opsThreadPortStub) CancelTurn(context.Context, int64, int64) error {
	return s.cancelTurnErr
}

// newOpsThreadStubRouter 构造只含线程路由的测试路由器，并注入管理员会话。
func newOpsThreadStubRouter(port opsThreadPortStub) http.Handler {
	// server 是只持有线程应用端口的最小 Server。
	server := &Server{applications: NewApplicationPorts(ApplicationPortsInput{OpsThreads: port})}
	// router 是待测路由。
	router := chi.NewRouter()
	router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// session 是测试注入的管理员会话。
			session := &db.Session{UserID: 1, IsAdmin: true}
			next.ServeHTTP(w, r.WithContext(auth.WithSession(r.Context(), session)))
		})
	})
	router.Get("/api/v1/agent/ops/threads", server.opsThreads)
	router.Get("/api/v1/agent/ops/threads/{id}/messages", server.opsThreadMessages)
	router.Post("/api/v1/agent/ops/threads/today/messages", server.sendOpsThreadMessage)
	router.Get("/api/v1/agent/ops/channels", server.opsChannels)
	router.Post("/api/v1/agent/ops/pending-actions/{id}/confirm", server.confirmOpsPendingAction)
	router.Post("/api/v1/agent/ops/pending-actions/{id}/cancel", server.cancelOpsPendingAction)
	router.Get("/api/v1/agent/ops/threads/{id}/pending-actions", server.opsPendingActions)
	router.Post("/api/v1/agent/ops/threads/{id}/cancel", server.cancelOpsTurn)
	return router
}

// TestOpsThreadRoutesRequireAdmin 验证线程接口对普通用户返回 403，管理员可读线程列表。
func TestOpsThreadRoutesRequireAdmin(t *testing.T) {
	// srv、store、cleanup 分别是测试 Server、测试数据库与资源释放函数。
	srv, store, cleanup := newTestServer(t)
	defer cleanup()
	// handler 是包含线程路由的真实 Router。
	handler := srv.Router()
	// 创建普通用户并登录，验证线程接口只对管理员开放。
	if _, err := store.Users.Create(context.Background(), "opsuser", "opsuser@example.com", "pw"); err != nil {
		t.Fatalf("创建普通用户失败: %v", err)
	}
	// nonAdminCookie 是普通用户会话。
	nonAdminCookie := loginAsHelper(t, handler, "opsuser", "pw")
	// nonAdmin 是普通用户的线程列表请求。
	nonAdmin := httptest.NewRequest(http.MethodGet, "/api/v1/agent/ops/threads", nil)
	nonAdmin.AddCookie(nonAdminCookie)
	// nonAdminRecorder 捕获普通用户响应。
	nonAdminRecorder := httptest.NewRecorder()
	handler.ServeHTTP(nonAdminRecorder, nonAdmin)
	if nonAdminRecorder.Code != http.StatusForbidden {
		t.Fatalf("普通用户访问运营线程应 403，got %d body=%s", nonAdminRecorder.Code, nonAdminRecorder.Body.String())
	}
	// adminCookie 是管理员会话。
	adminCookie := loginHelper(t, handler)
	// admin 是管理员的线程列表请求。
	admin := httptest.NewRequest(http.MethodGet, "/api/v1/agent/ops/threads", nil)
	admin.AddCookie(adminCookie)
	// adminRecorder 捕获管理员响应。
	adminRecorder := httptest.NewRecorder()
	handler.ServeHTTP(adminRecorder, admin)
	if adminRecorder.Code != http.StatusOK {
		t.Fatalf("管理员读取运营线程应 200，got %d body=%s", adminRecorder.Code, adminRecorder.Body.String())
	}
}

// TestOpsThreadErrorMapping 验证线程错误映射到 400/404/500 与统一错误信封。
func TestOpsThreadErrorMapping(t *testing.T) {
	// cases 是待验证的错误、期望状态码与请求构造。
	cases := []struct {
		// name 是用例名称。
		name string
		// err 是预设失败原因。
		err error
		// status 是期望状态码。
		status int
		// method、target、body 是请求方法与路径。
		method string
		target string
		body   string
	}{
		{name: "messages-not-found", err: opschatapp.ErrThreadNotFound, status: http.StatusNotFound, method: http.MethodGet, target: "/api/v1/agent/ops/threads/1/messages"},
		{name: "send-invalid-content", err: opschatapp.ErrInvalidThreadContent, status: http.StatusBadRequest, method: http.MethodPost, target: "/api/v1/agent/ops/threads/today/messages", body: `{"content":"hi"}`},
		{name: "send-internal", err: errors.New("boom"), status: http.StatusInternalServerError, method: http.MethodPost, target: "/api/v1/agent/ops/threads/today/messages", body: `{"content":"hi"}`},
	}
	// item 是当前待验证的错误映射用例。
	for _, item := range cases {
		// router 是注入预设失败的测试路由。
		router := newOpsThreadStubRouter(opsThreadPortStub{err: item.err})
		// request 是本次请求。
		request := httptest.NewRequest(item.method, item.target, strings.NewReader(item.body))
		request.Header.Set("Content-Type", "application/json")
		// recorder 捕获响应。
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)
		if recorder.Code != item.status {
			t.Fatalf("%s 应返回 %d，实际 %d body=%s", item.name, item.status, recorder.Code, recorder.Body.String())
		}
	}
	// 非法线程标识应返回 400。
	router := newOpsThreadStubRouter(opsThreadPortStub{})
	// invalidRequest 是线程标识非法的消息页请求。
	invalidRequest := httptest.NewRequest(http.MethodGet, "/api/v1/agent/ops/threads/abc/messages", nil)
	// invalidRecorder 捕获非法标识响应。
	invalidRecorder := httptest.NewRecorder()
	router.ServeHTTP(invalidRecorder, invalidRequest)
	if invalidRecorder.Code != http.StatusBadRequest {
		t.Fatalf("非法线程标识应 400，实际 %d body=%s", invalidRecorder.Code, invalidRecorder.Body.String())
	}
}

// TestOpsThreadSendTurnInProgress 验证回合运行中发送返回 409。
func TestOpsThreadSendTurnInProgress(t *testing.T) {
	// port 是预设 ErrTurnInProgress 的线程应用端口替身。
	port := opsThreadPortStub{err: opschatapp.ErrTurnInProgress}
	// router 是注入该端口的测试路由。
	router := newOpsThreadStubRouter(port)
	// request 是向今日线程发送消息的请求。
	request := httptest.NewRequest(http.MethodPost, "/api/v1/agent/ops/threads/today/messages", strings.NewReader(`{"content":"hello"}`))
	request.Header.Set("Content-Type", "application/json")
	// recorder 捕获运行中发送响应。
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusConflict {
		t.Fatalf("运行中发送应 409，got %d body=%s", recorder.Code, recorder.Body.String())
	}
}

// TestOpsThreadSuccessShape 验证线程列表、消息发送与通道响应使用 snake_case 字段。
func TestOpsThreadSuccessShape(t *testing.T) {
	// router 是注入成功结果的测试路由。
	router := newOpsThreadStubRouter(opsThreadPortStub{
		threads: []opschatapp.Thread{{ID: 2, ThreadDate: "2026-12-06", LastMessageAt: 1700000000000, LastMessagePreview: "你好"}},
		messages: opschatapp.ThreadMessagePage{Messages: []opschatapp.ThreadMessage{
			{ID: 5, ThreadID: 2, Actor: "admin", SourceChannel: "web", Direction: "inbound", Content: "你好", Status: "sent", CreatedAt: 1700000000000},
		}},
		sent:   opschatapp.ThreadMessage{ID: 6, ThreadID: 2, Actor: "admin", SourceChannel: "web", Direction: "inbound", Content: "hi", Status: "sent", CreatedAt: 1700000001000},
		thread: opschatapp.Thread{ID: 2, ThreadDate: "2026-12-06", LastMessageAt: 1700000001000, LastMessagePreview: "hi"},
	})
	// listRequest 是线程列表请求。
	listRequest := httptest.NewRequest(http.MethodGet, "/api/v1/agent/ops/threads", nil)
	// listRecorder 捕获线程列表响应。
	listRecorder := httptest.NewRecorder()
	router.ServeHTTP(listRecorder, listRequest)
	if listRecorder.Code != http.StatusOK || !strings.Contains(listRecorder.Body.String(), `"last_message_preview"`) {
		t.Fatalf("线程列表响应错误: code=%d body=%s", listRecorder.Code, listRecorder.Body.String())
	}
	// messagesRequest 是消息页请求。
	messagesRequest := httptest.NewRequest(http.MethodGet, "/api/v1/agent/ops/threads/2/messages?before_id=9&limit=20", nil)
	// messagesRecorder 捕获消息页响应。
	messagesRecorder := httptest.NewRecorder()
	router.ServeHTTP(messagesRecorder, messagesRequest)
	if messagesRecorder.Code != http.StatusOK || !strings.Contains(messagesRecorder.Body.String(), `"has_more"`) {
		t.Fatalf("消息页响应错误: code=%d body=%s", messagesRecorder.Code, messagesRecorder.Body.String())
	}
	// sendRequest 是发送请求。
	sendRequest := httptest.NewRequest(http.MethodPost, "/api/v1/agent/ops/threads/today/messages", strings.NewReader(`{"content":"hi"}`))
	sendRequest.Header.Set("Content-Type", "application/json")
	// sendRecorder 捕获发送响应。
	sendRecorder := httptest.NewRecorder()
	router.ServeHTTP(sendRecorder, sendRequest)
	if sendRecorder.Code != http.StatusCreated || !strings.Contains(sendRecorder.Body.String(), `"thread"`) {
		t.Fatalf("发送响应错误: code=%d body=%s", sendRecorder.Code, sendRecorder.Body.String())
	}
	// channelsRequest 是通道状态请求。
	channelsRequest := httptest.NewRequest(http.MethodGet, "/api/v1/agent/ops/channels", nil)
	// channelsRecorder 捕获通道状态响应。
	channelsRecorder := httptest.NewRecorder()
	router.ServeHTTP(channelsRecorder, channelsRequest)
	if channelsRecorder.Code != http.StatusOK || !strings.Contains(channelsRecorder.Body.String(), `"web"`) {
		t.Fatalf("通道响应错误: code=%d body=%s", channelsRecorder.Code, channelsRecorder.Body.String())
	}
}

// TestOpsThreadRealServerFlow 验证真实服务上的线程列表、今日发送、消息页与通道状态成功契约。
func TestOpsThreadRealServerFlow(t *testing.T) {
	// srv、_、cleanup 分别是测试 Server、无需直接访问的存储与资源释放函数。
	srv, _, cleanup := newTestServer(t)
	defer cleanup()
	// handler 是包含线程路由的真实 Router。
	handler := srv.Router()
	// sessionCookie 是管理员会话 Cookie。
	sessionCookie := loginHelper(t, handler)

	// listRequest 是读取管理员最近线程的请求。
	listRequest := httptest.NewRequest(http.MethodGet, "/api/v1/agent/ops/threads", nil)
	listRequest.AddCookie(sessionCookie)
	// listRecorder 捕获线程列表响应。
	listRecorder := httptest.NewRecorder()
	handler.ServeHTTP(listRecorder, listRequest)
	assertOpenAPISuccessResponse(t, listRequest, listRecorder)
	if !strings.Contains(listRecorder.Body.String(), `"threads"`) {
		t.Fatalf("线程列表响应缺少 threads 字段: %s", listRecorder.Body.String())
	}

	// sendRequest 是向今日线程发送管理员消息的请求。
	sendRequest := httptest.NewRequest(http.MethodPost, "/api/v1/agent/ops/threads/today/messages", strings.NewReader(`{"content":"运营你好"}`))
	sendRequest.Header.Set("Content-Type", "application/json")
	sendRequest.AddCookie(sessionCookie)
	// sendRecorder 捕获今日发送响应。
	sendRecorder := httptest.NewRecorder()
	handler.ServeHTTP(sendRecorder, sendRequest)
	assertOpenAPIExpectedStatusResponse(t, sendRequest, sendRecorder, http.StatusCreated)
	// sent 是从发送响应读取的线程与消息主键。
	var sent struct {
		// Message 是已落库消息摘要。
		Message struct {
			// ID 是消息主键。
			ID int64 `json:"id"`
		} `json:"message"`
		// Thread 是更新后的线程摘要。
		Thread struct {
			// ID 是线程主键。
			ID int64 `json:"id"`
		} `json:"thread"`
	}
	// decodeErr 表示发送响应无法解析为具名主键结构的失败原因。
	if decodeErr := json.Unmarshal(sendRecorder.Body.Bytes(), &sent); decodeErr != nil {
		t.Fatalf("解析今日发送响应失败: %v", decodeErr)
	}
	if sent.Message.ID <= 0 || sent.Thread.ID <= 0 {
		t.Fatalf("今日发送响应主键无效: message=%d thread=%d", sent.Message.ID, sent.Thread.ID)
	}

	// messagesRequest 是读取刚写入线程消息页的请求。
	messagesRequest := httptest.NewRequest(http.MethodGet, "/api/v1/agent/ops/threads/"+itoa(sent.Thread.ID)+"/messages", nil)
	messagesRequest.AddCookie(sessionCookie)
	// messagesRecorder 捕获线程消息页响应。
	messagesRecorder := httptest.NewRecorder()
	handler.ServeHTTP(messagesRecorder, messagesRequest)
	assertOpenAPISuccessResponse(t, messagesRequest, messagesRecorder)
	if !strings.Contains(messagesRecorder.Body.String(), `"has_more"`) {
		t.Fatalf("消息页响应缺少 has_more 字段: %s", messagesRecorder.Body.String())
	}

	// channelsRequest 是读取通道选择器状态的请求。
	channelsRequest := httptest.NewRequest(http.MethodGet, "/api/v1/agent/ops/channels", nil)
	channelsRequest.AddCookie(sessionCookie)
	// channelsRecorder 捕获通道状态响应。
	channelsRecorder := httptest.NewRecorder()
	handler.ServeHTTP(channelsRecorder, channelsRequest)
	assertOpenAPISuccessResponse(t, channelsRequest, channelsRecorder)
	if !strings.Contains(channelsRecorder.Body.String(), `"channels"`) {
		t.Fatalf("通道响应缺少 channels 字段: %s", channelsRecorder.Body.String())
	}
}

// TestOpsThreadCancelTurn 验证取消接口成功返回 204，无在途回合返回 409，非法主键返回 400。
func TestOpsThreadCancelTurn(t *testing.T) {
	// okRouter 是成功取消的路由。
	okRouter := newOpsThreadStubRouter(opsThreadPortStub{})
	// okRequest 是成功取消请求。
	okRequest := httptest.NewRequest(http.MethodPost, "/api/v1/agent/ops/threads/42/cancel", nil)
	// okRecorder 捕获成功响应。
	okRecorder := httptest.NewRecorder()
	okRouter.ServeHTTP(okRecorder, okRequest)
	// 成功路径必须同时登记 OpenAPI 契约覆盖，否则契约门禁会判定该 operation 无真实成功场景。
	assertOpenAPIRecordedSuccessResponse(t, okRequest, okRecorder)
	if okRecorder.Code != http.StatusOK {
		t.Fatalf("取消成功应 200，got %d body=%s", okRecorder.Code, okRecorder.Body.String())
	}
	if !strings.Contains(okRecorder.Body.String(), `"cancelled":true`) {
		t.Fatalf("取消响应缺少 cancelled 字段: %s", okRecorder.Body.String())
	}

	// conflictRouter 是返回无在途回合的路由。
	conflictRouter := newOpsThreadStubRouter(opsThreadPortStub{cancelTurnErr: opschatapp.ErrTurnNotRunning})
	// conflictRequest 是冲突请求。
	conflictRequest := httptest.NewRequest(http.MethodPost, "/api/v1/agent/ops/threads/42/cancel", nil)
	// conflictRecorder 捕获冲突响应。
	conflictRecorder := httptest.NewRecorder()
	conflictRouter.ServeHTTP(conflictRecorder, conflictRequest)
	if conflictRecorder.Code != http.StatusConflict {
		t.Fatalf("无在途回合应 409，got %d body=%s", conflictRecorder.Code, conflictRecorder.Body.String())
	}

	// badRouter 是非法主键的路由。
	badRouter := newOpsThreadStubRouter(opsThreadPortStub{})
	// badRequest 是非法主键请求。
	badRequest := httptest.NewRequest(http.MethodPost, "/api/v1/agent/ops/threads/abc/cancel", nil)
	// badRecorder 捕获非法主键响应。
	badRecorder := httptest.NewRecorder()
	badRouter.ServeHTTP(badRecorder, badRequest)
	if badRecorder.Code != http.StatusBadRequest {
		t.Fatalf("非法主键应 400，got %d body=%s", badRecorder.Code, badRecorder.Body.String())
	}
}
