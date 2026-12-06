// ops_action_handlers_test.go 验证运营待确认动作接口的错误映射与管理员鉴权。
package server

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	opschatapp "xianyu-go/internal/application/opschat"
)

// TestOpsPendingActionErrorMapping 验证动作接口错误映射到统一状态码与错误信封。
func TestOpsPendingActionErrorMapping(t *testing.T) {
	// cases 是待验证的动作错误与期望状态码。
	cases := []struct {
		// name 是用例名称。
		name string
		// err 是预设失败原因。
		err error
		// status 是期望状态码。
		status int
	}{
		{name: "not-found", err: opschatapp.ErrPendingActionNotFound, status: http.StatusNotFound},
		{name: "expired", err: opschatapp.ErrPendingActionExpired, status: http.StatusConflict},
		{name: "resolved", err: opschatapp.ErrPendingActionResolved, status: http.StatusConflict},
		{name: "invalid-arguments", err: opschatapp.ErrInvalidActionArguments, status: http.StatusBadRequest},
		{name: "unavailable", err: opschatapp.ErrActionUnavailable, status: http.StatusServiceUnavailable},
		{name: "internal", err: errors.New("boom"), status: http.StatusInternalServerError},
	}
	// item 是当前待验证的错误映射用例。
	for _, item := range cases {
		// router 是注入预设确认失败的测试路由。
		router := newOpsThreadStubRouter(opsThreadPortStub{confirmErr: item.err})
		// request 是对待确认动作发起确认的请求。
		request := httptest.NewRequest(http.MethodPost, "/api/v1/agent/ops/pending-actions/1/confirm", nil)
		// recorder 捕获响应。
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)
		if recorder.Code != item.status {
			t.Fatalf("%s 应返回 %d，实际 %d body=%s", item.name, item.status, recorder.Code, recorder.Body.String())
		}
		// body 是错误响应正文；必须使用统一错误信封。
		body := recorder.Body.String()
		if !strings.Contains(body, `"message"`) {
			t.Fatalf("%s 响应缺少统一错误信封: %s", item.name, body)
		}
	}
}

// TestOpsPendingActionSuccessContracts 验证确认、取消与列表接口的真实成功响应满足 OpenAPI 契约。
func TestOpsPendingActionSuccessContracts(t *testing.T) {
	// action 是确认与取消返回的预设动作。
	action := opschatapp.PendingAction{
		ID: 1, UserID: 1, ThreadID: 2, ToolName: "item_update", ArgumentsJSON: "{}",
		Summary: "更新商品", Risk: "write", Status: opschatapp.PendingActionSucceeded,
		ResultSummary: "已完成", CreatedAt: 1700000000000, ExpiresAt: 1700000600000, ResolvedAt: 1700000001000,
	}
	// list 是列表接口返回的预设动作列表。
	list := []opschatapp.PendingAction{action}
	// router 是注入预设动作的测试路由。
	router := newOpsThreadStubRouter(opsThreadPortStub{pendingAction: action, pendingActions: list})
	// cases 是三个新接口的成功请求与期望响应字段。
	cases := []struct {
		// name 是用例名称。
		name string
		// method、target 是请求方法与路径。
		method string
		target string
		// wantField 是响应必须包含的字段名。
		wantField string
	}{
		{name: "confirm", method: http.MethodPost, target: "/api/v1/agent/ops/pending-actions/1/confirm", wantField: `"action"`},
		{name: "cancel", method: http.MethodPost, target: "/api/v1/agent/ops/pending-actions/1/cancel", wantField: `"action"`},
		{name: "list", method: http.MethodGet, target: "/api/v1/agent/ops/threads/2/pending-actions", wantField: `"actions"`},
	}
	// item 是当前待验证的成功契约请求。
	for _, item := range cases {
		// request 是本次接口请求。
		request := httptest.NewRequest(item.method, item.target, nil)
		// recorder 捕获接口响应。
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)
		assertOpenAPIRecordedSuccessResponse(t, request, recorder)
		if !strings.Contains(recorder.Body.String(), item.wantField) {
			t.Fatalf("%s 响应缺少 %s: %s", item.name, item.wantField, recorder.Body.String())
		}
	}
}

// TestOpsPendingActionRoutesRequireAdmin 验证三个动作接口对普通用户返回 403。
func TestOpsPendingActionRoutesRequireAdmin(t *testing.T) {
	// srv、store、cleanup 分别是测试 Server、测试数据库与资源释放函数。
	srv, store, cleanup := newTestServer(t)
	defer cleanup()
	// handler 是包含动作路由的真实 Router。
	handler := srv.Router()
	// 创建普通用户并登录，验证动作接口只对管理员开放。
	if _, err := store.Users.Create(context.Background(), "opsactionuser", "opsactionuser@example.com", "pw"); err != nil {
		t.Fatalf("创建普通用户失败: %v", err)
	}
	// nonAdminCookie 是普通用户会话 Cookie。
	nonAdminCookie := loginAsHelper(t, handler, "opsactionuser", "pw")
	// cases 是普通用户访问三个动作接口的请求。
	cases := []struct {
		// name 是用例名称。
		name string
		// method、target 是请求方法与路径。
		method string
		target string
	}{
		{name: "confirm", method: http.MethodPost, target: "/api/v1/agent/ops/pending-actions/1/confirm"},
		{name: "cancel", method: http.MethodPost, target: "/api/v1/agent/ops/pending-actions/1/cancel"},
		{name: "list", method: http.MethodGet, target: "/api/v1/agent/ops/threads/1/pending-actions"},
	}
	// item 是当前待验证的动作接口请求。
	for _, item := range cases {
		// request 是普通用户访问动作接口的请求。
		request := httptest.NewRequest(item.method, item.target, nil)
		request.AddCookie(nonAdminCookie)
		// recorder 捕获普通用户响应。
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusForbidden {
			t.Fatalf("%s 普通用户访问应 403，got %d body=%s", item.name, recorder.Code, recorder.Body.String())
		}
	}
}
