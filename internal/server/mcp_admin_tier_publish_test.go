// mcp_admin_tier_publish_test.go 覆盖发布档经 HTTP 管理接口的持久化往返：
// 显式 true/false 生效，请求省略 publish 时沿用已保存值（旧客户端不会静默关闭发布档）。

package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	mcpadminapp "xianyu-go/internal/application/mcpadmin"
)

// putMCPTierSettings 以管理员会话提交一次档位设置请求，返回响应状态码与响应体。
func putMCPTierSettings(t *testing.T, handler http.Handler, cookie *http.Cookie, body string) (int, string) {
	t.Helper()
	// request 是携带原始 JSON 体的设置更新请求。
	request := httptest.NewRequest(http.MethodPut, "/api/v1/mcp/settings", strings.NewReader(body))
	request.AddCookie(cookie)
	// recorder 捕获设置更新响应。
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder.Code, recorder.Body.String()
}

// getMCPTierSettings 以管理员会话读取 MCP 状态接口回显的档位视图。
func getMCPTierSettings(t *testing.T, handler http.Handler, cookie *http.Cookie) mcpTierSettingsDTO {
	t.Helper()
	// request 是状态查询请求。
	request := httptest.NewRequest(http.MethodGet, "/api/v1/mcp/status", nil)
	request.AddCookie(cookie)
	// recorder 捕获状态查询响应。
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("查询 MCP 状态应 200，got %d body=%s", recorder.Code, recorder.Body.String())
	}
	// status 是解析后的状态响应。
	var status mcpStatusResponse
	// err 是状态响应 JSON 解析错误。
	if err := json.Unmarshal(recorder.Body.Bytes(), &status); err != nil {
		t.Fatalf("解析 MCP 状态响应失败: %v", err)
	}
	return status.Tiers
}

// TestMCPTierPublishTriStateRoundTrip 验证发布档三态写入经数据库落库后由状态接口正确回显。
func TestMCPTierPublishTriStateRoundTrip(t *testing.T) {
	// srv、_、cleanup 是测试 Server、测试数据库与资源释放函数。
	srv, _, cleanup := newTestServer(t)
	defer cleanup()
	// handler 是包含 MCP 管理路由的真实 chi Router。
	handler := srv.Router()
	// sessionCookie 是管理员会话 Cookie。
	sessionCookie := loginHelper(t, handler)

	// 新库默认发布档开放：设置接口与状态接口之间必须端到端一致。
	// tiers 是新库默认回显的档位视图。
	if tiers := getMCPTierSettings(t, handler, sessionCookie); !tiers.Publish {
		t.Fatalf("默认发布档应开放，实际 %+v", tiers)
	}

	// 显式 true 必须保持开放。
	if code, body := putMCPTierSettings(t, handler, sessionCookie,
		`{"enabled":true,"allow_non_loopback":false,"tiers":{"core":true,"publish":true,"optional":false,"restricted":false}}`); code != http.StatusOK {
		t.Fatalf("写入发布档 true 失败: %d body=%s", code, body)
	}
	// tiers 是显式开放发布档后的回显值。
	if tiers := getMCPTierSettings(t, handler, sessionCookie); !tiers.Publish || !tiers.Core {
		t.Fatalf("显式开放发布档后回显异常: %+v", tiers)
	}

	// 旧客户端省略 publish 时不得关闭发布档：按需档被显式打开的同时发布档保持原值。
	if code, body := putMCPTierSettings(t, handler, sessionCookie,
		`{"enabled":true,"allow_non_loopback":false,"tiers":{"core":true,"optional":true,"restricted":false}}`); code != http.StatusOK {
		t.Fatalf("写入省略发布档的设置失败: %d body=%s", code, body)
	}
	// tiers 是省略 publish 请求后的回显值；发布档必须沿用原值。
	if tiers := getMCPTierSettings(t, handler, sessionCookie); !tiers.Publish || !tiers.Optional {
		t.Fatalf("省略 publish 时发布档应保持开放，实际 %+v", tiers)
	}

	// 显式 false 必须关闭发布档。
	if code, body := putMCPTierSettings(t, handler, sessionCookie,
		`{"enabled":true,"allow_non_loopback":false,"tiers":{"core":true,"publish":false,"optional":false,"restricted":false}}`); code != http.StatusOK {
		t.Fatalf("写入发布档 false 失败: %d body=%s", code, body)
	}
	// tiers 是显式关闭发布档后的回显值。
	if tiers := getMCPTierSettings(t, handler, sessionCookie); tiers.Publish {
		t.Fatalf("显式关闭发布档后仍回显开放: %+v", tiers)
	}

	// 关闭后省略 publish 必须保持关闭，证明沿用的是已保存值而非默认值。
	if code, body := putMCPTierSettings(t, handler, sessionCookie,
		`{"enabled":true,"allow_non_loopback":false,"tiers":{"core":true,"optional":false,"restricted":false}}`); code != http.StatusOK {
		t.Fatalf("写入省略发布档的设置失败: %d body=%s", code, body)
	}
	// tiers 是关闭后再次省略 publish 的回显值；必须保持关闭。
	if tiers := getMCPTierSettings(t, handler, sessionCookie); tiers.Publish {
		t.Fatalf("省略 publish 时不得把已关闭的发布档重新打开: %+v", tiers)
	}

	// 显式 true 必须能把发布档重新打开。
	if code, body := putMCPTierSettings(t, handler, sessionCookie,
		`{"enabled":true,"allow_non_loopback":false,"tiers":{"core":true,"publish":true,"optional":false,"restricted":false}}`); code != http.StatusOK {
		t.Fatalf("重新开放发布档失败: %d body=%s", code, body)
	}
	// tiers 是重新开放发布档后的回显值。
	if tiers := getMCPTierSettings(t, handler, sessionCookie); !tiers.Publish {
		t.Fatalf("发布档重新开放后回显异常: %+v", tiers)
	}
}

// failingStatusMCPAdmin 是状态读取恒定失败、且记录保存次数的 MCP 管理端口替身。
// 它用于覆盖「状态读失败时拒绝保存」分支：任何保存动作都必须被调用方拦在读取之后。
type failingStatusMCPAdmin struct {
	// updates 是 UpdateSettings 被调用的次数。
	updates int
	// statusErr 是 Status 恒定返回的错误；nil 时返回零值状态。
	statusErr error
}

// 编译期断言：替身覆盖 HTTP 层消费的 MCP 管理端口。
var _ MCPAdminPort = (*failingStatusMCPAdmin)(nil)

// Status 返回预设错误或零值状态。
func (f *failingStatusMCPAdmin) Status(context.Context) (mcpadminapp.Status, error) {
	return mcpadminapp.Status{}, f.statusErr
}

// UpdateSettings 记录保存次数，不实际落库。
func (f *failingStatusMCPAdmin) UpdateSettings(context.Context, mcpadminapp.SettingsUpdate) error {
	f.updates++
	return nil
}

// RotateToken 返回固定明文，本替身不在测试路径上被调用。
func (f *failingStatusMCPAdmin) RotateToken(context.Context) (string, error) { return "token", nil }

// RevokeToken 直接成功，本替身不在测试路径上被调用。
func (f *failingStatusMCPAdmin) RevokeToken(context.Context) error { return nil }

// ListAudit 返回空分页，本替身不在测试路径上被调用。
func (f *failingStatusMCPAdmin) ListAudit(context.Context, mcpadminapp.AuditFilter) (mcpadminapp.AuditPage, error) {
	return mcpadminapp.AuditPage{}, nil
}

// TestMCPTierSaveRejectedWhenStatusReadFails 验证省略发布档且状态读取失败时必须拒绝保存。
//
// 旧实现在读取失败时回落 publish=true，这会把已关闭的发布档重新打开；
// 修复后必须直接 500 且不调用 UpdateSettings，显式携带发布档的请求则无需读取状态。
func TestMCPTierSaveRejectedWhenStatusReadFails(t *testing.T) {
	// srv、_、cleanup 是测试 Server、测试数据库与资源释放函数。
	srv, _, cleanup := newTestServer(t)
	defer cleanup()
	// handler 是包含 MCP 管理路由的真实 chi Router。
	handler := srv.Router()
	// sessionCookie 是管理员会话 Cookie。
	sessionCookie := loginHelper(t, handler)
	// admin 是状态读取失败的 MCP 管理端口替身。
	admin := &failingStatusMCPAdmin{statusErr: errors.New("状态读取失败")}
	// original 是原始端口，用例结束后恢复，避免影响同一 Server 的后续请求。
	original := srv.applications.mcpAdmin
	srv.applications.mcpAdmin = admin
	defer func() { srv.applications.mcpAdmin = original }()

	// code、body 是省略发布档时的响应；必须 500 且不落库。
	code, body := putMCPTierSettings(t, handler, sessionCookie,
		`{"enabled":true,"allow_non_loopback":false,"tiers":{"core":true,"optional":true,"restricted":false}}`)
	if code != http.StatusInternalServerError {
		t.Fatalf("状态读取失败时应拒绝保存: code=%d body=%s", code, body)
	}
	if admin.updates != 0 {
		t.Fatalf("状态读取失败时不得调用 UpdateSettings: %d", admin.updates)
	}

	// code、body 是显式携带发布档时的响应；无需读取状态，保存必须成功。
	code, body = putMCPTierSettings(t, handler, sessionCookie,
		`{"enabled":true,"allow_non_loopback":false,"tiers":{"core":true,"publish":false,"optional":false,"restricted":false}}`)
	if code != http.StatusOK {
		t.Fatalf("显式携带发布档时不应读取状态: code=%d body=%s", code, body)
	}
	if admin.updates != 1 {
		t.Fatalf("显式携带发布档时应保存一次: %d", admin.updates)
	}
}
