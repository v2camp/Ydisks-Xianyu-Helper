// ops_thread_handlers_test.go 验证运营后台线程接口的鉴权、错误映射与响应契约。

package server

import (
	"context"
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
