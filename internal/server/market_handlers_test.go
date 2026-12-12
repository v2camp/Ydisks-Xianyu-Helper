package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	marketapp "xianyu-go/internal/application/market"
)

// TestMarketImportRejectsOverLimit 验证超过 20 条链接在触达服务前被拒绝。
func TestMarketImportRejectsOverLimit(t *testing.T) {
	// srv、_、cleanup 分别是测试服务、无需读取的存储和资源释放函数。
	srv, _, cleanup := newTestServer(t)
	defer cleanup()
	// handler 是承载市场路由的真实 chi Router。
	handler := srv.Router()
	// sessionCookie 是管理员会话 Cookie。
	sessionCookie := loginHelper(t, handler)
	bindMarketSourceAccount(t, handler, sessionCookie)
	// links 是 21 条合法商品标识。
	links := make([]string, 0, 21)
	// index 是当前生成链接的下标。
	for index := 0; index < 21; index++ {
		links = append(links, "123456")
	}
	// body 是序列化后的导入请求体。
	body, err := json.Marshal(MarketImportRequest{Links: links})
	if err != nil {
		t.Fatalf("序列化导入请求失败: %v", err)
	}
	// request 是超限导入请求。
	request := newMarketJSONRequest(http.MethodPost, "/api/v1/market/import", string(body), sessionCookie)
	// recorder 捕获拒绝响应。
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("超限导入状态错误: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	// code 是超限错误的稳定错误码。
	if code := marketErrorCode(t, recorder); code != "market_import_limit" {
		t.Fatalf("错误码错误: got=%q body=%s", code, recorder.Body.String())
	}
}

// TestMarketSettingsUpdateRejectsMissingEnabled 验证缺少 enabled 时不会静默关闭采集开关。
func TestMarketSettingsUpdateRejectsMissingEnabled(t *testing.T) {
	// srv、_、cleanup 分别是测试服务、无需读取的存储和资源释放函数。
	srv, _, cleanup := newTestServer(t)
	defer cleanup()
	// handler 是承载市场路由的真实 chi Router。
	handler := srv.Router()
	// sessionCookie 是管理员会话 Cookie。
	sessionCookie := loginHelper(t, handler)
	// request 是缺少 enabled 字段的设置保存请求。
	request := newMarketJSONRequest(http.MethodPut, "/api/v1/market/settings", `{"daily_request_budget":200}`, sessionCookie)
	// recorder 捕获拒绝响应。
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("缺少 enabled 状态错误: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	// code 是缺少 enabled 的稳定错误码。
	if code := marketErrorCode(t, recorder); code != "market_request_invalid" {
		t.Fatalf("错误码错误: got=%q body=%s", code, recorder.Body.String())
	}
}

// TestMarketCandidateUpdateRejectsMissingNote 验证省略 note 的更新被拒绝，避免清空历史备注。
func TestMarketCandidateUpdateRejectsMissingNote(t *testing.T) {
	// srv、_、cleanup 分别是测试服务、无需读取的存储和资源释放函数。
	srv, _, cleanup := newTestServer(t)
	defer cleanup()
	// handler 是承载市场路由的真实 chi Router。
	handler := srv.Router()
	// sessionCookie 是管理员会话 Cookie。
	sessionCookie := loginHelper(t, handler)
	// request 是缺少 note 字段的状态更新请求。
	request := newMarketJSONRequest(http.MethodPatch, "/api/v1/market/candidates/999999", `{"status":"new"}`, sessionCookie)
	// recorder 捕获拒绝响应。
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("缺少 note 状态错误: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	// code 是缺少 note 的稳定错误码。
	if code := marketErrorCode(t, recorder); code != "market_request_invalid" {
		t.Fatalf("错误码错误: got=%q body=%s", code, recorder.Body.String())
	}
}

// TestWriteMarketErrorMapsStableCodes 验证市场应用错误到状态码与错误码的稳定映射。
func TestWriteMarketErrorMapsStableCodes(t *testing.T) {
	// scenarios 是应用错误与期望的 HTTP 状态码、错误码。
	scenarios := []struct {
		// name 是当前断言的稳定名称。
		name string
		// err 是应用层错误。
		err error
		// status 是期望的 HTTP 状态码。
		status int
		// code 是期望的机器可读错误码。
		code string
	}{
		{name: "source-required", err: marketapp.ErrSourceAccountRequired, status: http.StatusBadRequest, code: "market_source_account_required"},
		{name: "source-not-owned", err: marketapp.ErrSourceAccountNotOwned, status: http.StatusBadRequest, code: "market_source_account_not_owned"},
		{name: "credential-unavailable", err: marketapp.ErrCredentialUnavailable, status: http.StatusBadRequest, code: "market_credential_unavailable"},
		{name: "budget-exceeded", err: marketapp.ErrDailyBudgetExceeded, status: http.StatusTooManyRequests, code: "market_daily_budget_exceeded"},
		{name: "market-disabled", err: marketapp.ErrMarketDisabled, status: http.StatusBadRequest, code: "market_disabled"},
		{name: "market-blocked", err: marketapp.ErrMarketBlocked, status: http.StatusTooManyRequests, code: "market_blocked"},
		{name: "settings-invalid", err: marketapp.ErrInvalidSettings, status: http.StatusBadRequest, code: "market_settings_invalid"},
		{name: "candidate-not-found", err: marketapp.ErrCandidateNotFound, status: http.StatusNotFound, code: "market_candidate_not_found"},
		{name: "candidate-status-invalid", err: marketapp.ErrInvalidCandidateStatus, status: http.StatusBadRequest, code: "market_candidate_status_invalid"},
	}
	// scenario 是当前待验证的错误映射。
	for _, scenario := range scenarios {
		// recorder 捕获错误响应。
		recorder := httptest.NewRecorder()
		writeMarketError(recorder, scenario.err, "兜底失败")
		if recorder.Code != scenario.status {
			t.Fatalf("%s 状态错误: got=%d want=%d body=%s", scenario.name, recorder.Code, scenario.status, recorder.Body.String())
		}
		// code 是当前场景的实际错误码。
		if code := marketErrorCode(t, recorder); code != scenario.code {
			t.Fatalf("%s 错误码错误: got=%q want=%q", scenario.name, code, scenario.code)
		}
	}
}

// TestMarketImportRequiresAuth 验证未登录访问市场接口返回 401。
func TestMarketImportRequiresAuth(t *testing.T) {
	// srv、_、cleanup 分别是测试服务、无需读取的存储和资源释放函数。
	srv, _, cleanup := newTestServer(t)
	defer cleanup()
	// request 是不带会话 Cookie 的导入请求。
	request := httptest.NewRequest(http.MethodPost, "/api/v1/market/import", strings.NewReader(`{"links":["123456"]}`))
	request.Header.Set("Content-Type", "application/json")
	// recorder 捕获未认证响应。
	recorder := httptest.NewRecorder()
	srv.Router().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("未登录导入状态错误: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

// TestMarketImportReturnsPerLinkResults 验证一批链接按输入顺序返回逐条结果。
func TestMarketImportReturnsPerLinkResults(t *testing.T) {
	// srv、_、cleanup 分别是测试服务、无需读取的存储和资源释放函数。
	srv, _, cleanup := newTestServer(t)
	defer cleanup()
	// handler 是承载市场路由的真实 chi Router。
	handler := srv.Router()
	// sessionCookie 是管理员会话 Cookie。
	sessionCookie := loginHelper(t, handler)
	bindMarketSourceAccount(t, handler, sessionCookie)
	// request 是两条非法链接的导入请求，平台不会被触达。
	request := newMarketJSONRequest(http.MethodPost, "/api/v1/market/import", `{"links":["bad-link","also-bad"]}`, sessionCookie)
	// recorder 捕获逐条导入结果。
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("导入状态错误: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	// response 是解析后的导入结果。
	var response MarketImportResponse
	// err 是解析失败原因。
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("解析导入响应失败: %v body=%s", err, recorder.Body.String())
	}
	if len(response.Results) != 2 {
		t.Fatalf("逐条结果数量错误: got=%d body=%s", len(response.Results), recorder.Body.String())
	}
	// item 是当前逐条导入结果。
	for _, item := range response.Results {
		if item.Status != "failed" || item.ErrorCode != "invalid_link" {
			t.Fatalf("非法链接应返回 failed/invalid_link: %+v", item)
		}
	}
}

// TestMarketImportMapsSourceAccountRequired 验证未绑定采集账号时导入返回稳定错误码。
func TestMarketImportMapsSourceAccountRequired(t *testing.T) {
	// srv、_、cleanup 分别是测试服务、无需读取的存储和资源释放函数。
	srv, _, cleanup := newTestServer(t)
	defer cleanup()
	// handler 是承载市场路由的真实 chi Router。
	handler := srv.Router()
	// sessionCookie 是管理员会话 Cookie；此处故意不绑定采集账号。
	sessionCookie := loginHelper(t, handler)
	// request 是合法商品标识的导入请求，必须在触达平台前被拒绝。
	request := newMarketJSONRequest(http.MethodPost, "/api/v1/market/import", `{"links":["123456"]}`, sessionCookie)
	// recorder 捕获拒绝响应。
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("未绑定采集账号状态错误: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	// code 是统一错误响应里的稳定错误码。
	if code := marketErrorCode(t, recorder); code != "market_source_account_required" {
		t.Fatalf("错误码错误: got=%q body=%s", code, recorder.Body.String())
	}
}

// TestMarketCandidateListClampsPageSize 验证过大的 page_size 被归一化为 200。
func TestMarketCandidateListClampsPageSize(t *testing.T) {
	// srv、_、cleanup 分别是测试服务、无需读取的存储和资源释放函数。
	srv, _, cleanup := newTestServer(t)
	defer cleanup()
	// handler 是承载市场路由的真实 chi Router。
	handler := srv.Router()
	// sessionCookie 是管理员会话 Cookie。
	sessionCookie := loginHelper(t, handler)
	// request 是请求超大分页的候选列表查询。
	request := httptest.NewRequest(http.MethodGet, "/api/v1/market/candidates?page_size=999", nil)
	request.AddCookie(sessionCookie)
	// recorder 捕获候选分页响应。
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("候选列表状态错误: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	// response 是解析后的分页响应。
	var response MarketCandidateListResponse
	// err 是解析失败原因。
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("解析候选分页响应失败: %v body=%s", err, recorder.Body.String())
	}
	if response.PageSize != 200 {
		t.Fatalf("page_size 未归一化: got=%d body=%s", response.PageSize, recorder.Body.String())
	}
	if response.Candidates == nil {
		t.Fatalf("空候选必须返回空数组而不是 null: %s", recorder.Body.String())
	}
}

// TestMarketSettingsUpdateRejectsInvalidRange 验证越界费率被拒绝且不落库。
func TestMarketSettingsUpdateRejectsInvalidRange(t *testing.T) {
	// srv、_、cleanup 分别是测试服务、无需读取的存储和资源释放函数。
	srv, _, cleanup := newTestServer(t)
	defer cleanup()
	// handler 是承载市场路由的真实 chi Router。
	handler := srv.Router()
	// sessionCookie 是管理员会话 Cookie。
	sessionCookie := loginHelper(t, handler)
	// request 是转售折扣低于下限的设置保存请求。
	request := newMarketJSONRequest(http.MethodPut, "/api/v1/market/settings",
		`{"enabled":true,"daily_request_budget":200,"target_discount_bp":100}`, sessionCookie)
	// recorder 捕获拒绝响应。
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("非法费率状态错误: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	// code 是统一错误响应里的稳定错误码。
	if code := marketErrorCode(t, recorder); code != "market_settings_invalid" {
		t.Fatalf("错误码错误: got=%q body=%s", code, recorder.Body.String())
	}
}

// TestMarketRoutesAreRegistered 验证八条市场路由都已挂载并返回结构化响应。
func TestMarketRoutesAreRegistered(t *testing.T) {
	// srv、_、cleanup 分别是测试服务、无需读取的存储和资源释放函数。
	srv, _, cleanup := newTestServer(t)
	defer cleanup()
	// handler 是承载市场路由的真实 chi Router。
	handler := srv.Router()
	// sessionCookie 是管理员会话 Cookie。
	sessionCookie := loginHelper(t, handler)
	// scenarios 是逐条路由的最小请求及其预期状态。
	scenarios := []struct {
		// method 是 HTTP 方法。
		method string
		// path 是版本化路径。
		path string
		// body 是 JSON 请求体；GET 请求为空。
		body string
		// wantStatus 是预期状态码。
		wantStatus int
	}{
		{method: http.MethodGet, path: "/api/v1/market/settings", wantStatus: http.StatusOK},
		{method: http.MethodPut, path: "/api/v1/market/settings",
			body: `{"source_cookie_id":"acc1","enabled":true,"daily_request_budget":200}`, wantStatus: http.StatusOK},
		{method: http.MethodGet, path: "/api/v1/market/candidates", wantStatus: http.StatusOK},
		{method: http.MethodGet, path: "/api/v1/market/candidates/999999", wantStatus: http.StatusNotFound},
		{method: http.MethodPatch, path: "/api/v1/market/candidates/999999",
			body: `{"status":"starred","note":""}`, wantStatus: http.StatusNotFound},
		{method: http.MethodPost, path: "/api/v1/market/import", body: `{"links":["bad-link"]}`, wantStatus: http.StatusOK},
		{method: http.MethodPost, path: "/api/v1/market/scan", wantStatus: http.StatusOK},
		{method: http.MethodGet, path: "/api/v1/market/scan-runs", wantStatus: http.StatusOK},
	}
	// scenario 是当前待验证的市场路由场景。
	for _, scenario := range scenarios {
		// request 是当前路由的最小请求。
		request := newMarketJSONRequest(scenario.method, scenario.path, scenario.body, sessionCookie)
		// recorder 捕获当前路由响应。
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code != scenario.wantStatus {
			t.Fatalf("路由 %s %s 状态错误: got=%d want=%d body=%s",
				scenario.method, scenario.path, recorder.Code, scenario.wantStatus, recorder.Body.String())
		}
		if !strings.HasPrefix(recorder.Header().Get("Content-Type"), "application/json") {
			t.Fatalf("路由 %s %s 未返回 JSON: %s", scenario.method, scenario.path, recorder.Header().Get("Content-Type"))
		}
	}
}

// bindMarketSourceAccount 把测试账号 acc1 绑定为当前用户的市场采集账号。
func bindMarketSourceAccount(t *testing.T, handler http.Handler, sessionCookie *http.Cookie) {
	t.Helper()
	// request 是绑定采集账号的市场设置保存请求。
	request := newMarketJSONRequest(http.MethodPut, "/api/v1/market/settings",
		`{"source_cookie_id":"acc1","enabled":true,"daily_request_budget":200}`, sessionCookie)
	// recorder 捕获设置保存响应。
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("绑定采集账号失败: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

// newMarketJSONRequest 构造带会话 Cookie 的市场 JSON 请求；空 body 表示无请求体。
func newMarketJSONRequest(method, path, body string, sessionCookie *http.Cookie) *http.Request {
	// request 是待执行的版本化请求。
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	if sessionCookie != nil {
		request.AddCookie(sessionCookie)
	}
	return request
}

// marketErrorCode 解析统一错误响应里的机器可读错误码。
func marketErrorCode(t *testing.T, recorder *httptest.ResponseRecorder) string {
	t.Helper()
	// payload 是错误响应体。
	var payload struct {
		// Code 是机器可读错误码。
		Code string `json:"code"`
	}
	// err 是解析失败原因。
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("解析错误响应失败: %v body=%s", err, recorder.Body.String())
	}
	return payload.Code
}
