package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestValidOrdersMatchesAnalyticsScope 封装Test有效订单列表MatchesAnalyticsScope业务协调。
func TestValidOrdersMatchesAnalyticsScope(t *testing.T) {
	// srv、store、cleanup 用于本次流程后续判断的srv、store、cleanup
	srv, store, cleanup := newTestServer(t)
	defer cleanup()
	// ctx 用于本次流程后续判断的ctx
	ctx := context.Background()

	_, _ = store.DB.ExecContext(ctx, `
		INSERT INTO orders (order_id, item_id, buyer_id, quantity, amount, order_status, cookie_id, created_at) VALUES
		('ord-valid', 'item1', 'buyer1', '2', '¥12.50', 'pending_ship', 'acc1', '2026-06-28 10:00:00'),
		('ord-no-amount', 'item1', 'buyer2', '1', '', 'pending_ship', 'acc1', '2026-06-28 10:00:00'),
		('ord-bad-status', 'item1', 'buyer3', '1', '9.90', 'cancelled', 'acc1', '2026-06-28 10:00:00')
	`)
	_, _ = store.DB.ExecContext(ctx, `INSERT INTO item_info (cookie_id, item_id, item_title, item_detail) VALUES ('acc1','item1','测试商品','{"pic_info":{"picUrl":"https://img.example/item.png"}}')`)

	// h 用于本次流程后续判断的h
	h := srv.Router()
	// cookie 用于本次流程后续判断的登录凭证
	cookie := loginHelper(t, h)

	// req 用于本次流程后续判断的req
	req := httptest.NewRequest(http.MethodGet, "/analytics/orders?start_date=2026-06-28&end_date=2026-06-28", nil)
	req.AddCookie(cookie)
	// rec 用于本次流程后续判断的rec
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("analytics status=%d body=%s", rec.Code, rec.Body.String())
	}
	// analytics 用于本次流程后续判断的analytics
	var analytics struct {
		RevenueStats struct {
			TotalOrders int     `json:"total_orders"`
			TotalAmount float64 `json:"total_amount"`
		} `json:"revenue_stats"`
	}
	if // err 用于本次流程后续判断的err
	err := json.Unmarshal(rec.Body.Bytes(), &analytics); err != nil {
		t.Fatal(err)
	}
	if analytics.RevenueStats.TotalOrders != 1 || analytics.RevenueStats.TotalAmount != 12.5 {
		t.Fatalf("统计口径异常: %+v", analytics.RevenueStats)
	}

	// req2 用于本次流程后续判断的req2
	req2 := httptest.NewRequest(http.MethodGet, "/analytics/orders/valid?start_date=2026-06-28&end_date=2026-06-28", nil)
	req2.AddCookie(cookie)
	// rec2 用于本次流程后续判断的rec2
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("valid orders status=%d body=%s", rec2.Code, rec2.Body.String())
	}
	// valid 用于本次流程后续判断的有效
	var valid struct {
		Orders []map[string]any `json:"orders"`
	}
	if // err 用于本次流程后续判断的err
	err := json.Unmarshal(rec2.Body.Bytes(), &valid); err != nil {
		t.Fatal(err)
	}
	if len(valid.Orders) != 1 {
		t.Fatalf("有效订单明细数量应与统计订单数一致，got %d body=%s", len(valid.Orders), rec2.Body.String())
	}
	// order 用于本次流程后续判断的订单
	order := valid.Orders[0]
	if order["order_id"] != "ord-valid" || order["item_title"] != "测试商品" || !strings.Contains(order["item_image"].(string), "img.example") {
		t.Fatalf("有效订单明细字段异常: %+v", order)
	}
	if order["status"] != "pending_ship" || order["order_status"] != "pending_ship" {
		t.Fatalf("状态字段异常: %+v", order)
	}
}

// TestValidOrdersIncludesPaidAndReportsPagination 封装Test有效订单列表IncludesPaidAndReportsPagination业务协调。
func TestValidOrdersIncludesPaidAndReportsPagination(t *testing.T) {
	// srv、store、cleanup 用于本次流程后续判断的srv、store、cleanup
	srv, store, cleanup := newTestServer(t)
	defer cleanup()
	// ctx 用于本次流程后续判断的ctx
	ctx := context.Background()
	_, _ = store.DB.ExecContext(ctx, `INSERT INTO orders (order_id,amount,order_status,cookie_id,created_at) VALUES
		('paid-1','10','paid','acc1','2026-06-28 10:00:00'),
		('paid-2','20','pending_ship','acc1','2026-06-28 11:00:00')`)
	// h 用于本次流程后续判断的h
	h := srv.Router()
	// cookie 用于本次流程后续判断的登录凭证
	cookie := loginHelper(t, h)
	// req 用于本次流程后续判断的req
	req := httptest.NewRequest(http.MethodGet, "/analytics/orders/valid?start_date=2026-06-28&end_date=2026-06-28&page_size=1", nil)
	req.AddCookie(cookie)
	// rec 用于本次流程后续判断的rec
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	// result 用于本次流程后续判断的结果
	var result struct {
		Orders    []map[string]any `json:"orders"`
		Total     int              `json:"total"`
		Truncated bool             `json:"truncated"`
	}
	if // err 用于本次流程后续判断的err
	err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Orders) != 1 || result.Total != 2 || !result.Truncated {
		t.Fatalf("result=%+v", result)
	}
	// createdAt 是有效订单接口对数据库 UTC 时间的明确时区输出。
	if result.Orders[0]["created_at"] != "2026-06-28T11:00:00Z" {
		t.Fatalf("订单时间未规范为 UTC: %+v", result.Orders[0])
	}
}

// TestDashboardStatsAreAvailableAndScopedToCurrentUser 封装TestDashboardStatsAreAvailableAndScopedToCurrent用户业务协调。
func TestDashboardStatsAreAvailableAndScopedToCurrentUser(t *testing.T) {
	// srv、store、cleanup 用于本次流程后续判断的srv、store、cleanup
	srv, store, cleanup := newTestServer(t)
	defer cleanup()
	// ctx 用于本次流程后续判断的ctx
	ctx := context.Background()

	if // ok、err 用于本次流程后续判断的ok、err
	ok, err := store.Users.Create(ctx, "member", "member@example.com", "pw"); err != nil || !ok {
		t.Fatalf("create member: ok=%v err=%v", ok, err)
	}
	// member、err 用于本次流程后续判断的member、err
	member, err := store.Users.GetByUsername(ctx, "member")
	if err != nil {
		t.Fatal(err)
	}
	if // err 用于本次流程后续判断的err
	err := store.Cookies.Save(ctx, "member-acc", "unb=456", member.ID); err != nil {
		t.Fatal(err)
	}
	_, _ = store.DB.ExecContext(ctx, `INSERT INTO cards (name,type,data_content,enabled,user_id) VALUES ('member-card','data',?,1,?)`, "CARD-1\n\nCARD-2\n", member.ID)
	_, _ = store.DB.ExecContext(ctx, `INSERT INTO delivery_templates (user_id,name,enabled) VALUES (?,?,1)`, member.ID, "member-template")
	_, _ = store.DB.ExecContext(ctx, `INSERT INTO automation_rules (user_id,cookie_id,name,trigger_type,enabled) VALUES (?,?,?,?,1)`, member.ID, "member-acc", "member-rule", "paid")
	_, _ = store.DB.ExecContext(ctx, `INSERT INTO keywords (cookie_id,keyword,reply) VALUES ('member-acc','hi','hello')`)
	_, _ = store.DB.ExecContext(ctx, `INSERT INTO orders (order_id,cookie_id,order_status) VALUES ('member-order','member-acc','completed')`)

	// 管理员资源不能进入 member 的统计。
	_, _ = store.DB.ExecContext(ctx, `INSERT INTO cards (name,type,user_id) VALUES ('admin-card','text',1)`)
	_, _ = store.DB.ExecContext(ctx, `INSERT INTO delivery_templates (user_id,name,enabled) VALUES (1,'admin-template',1)`)
	_, _ = store.DB.ExecContext(ctx, `INSERT INTO automation_rules (user_id,cookie_id,name,trigger_type,enabled) VALUES (1,'acc1','admin-rule','paid',1)`)
	_, _ = store.DB.ExecContext(ctx, `INSERT INTO orders (order_id,cookie_id,order_status) VALUES ('admin-order','acc1','completed')`)

	// h 用于本次流程后续判断的h
	h := srv.Router()
	// loginReq 用于本次流程后续判断的登录Req
	loginReq := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(`{"username":"member","password":"pw"}`))
	// loginRec 用于本次流程后续判断的登录Rec
	loginRec := httptest.NewRecorder()
	h.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusOK || len(loginRec.Result().Cookies()) == 0 {
		t.Fatalf("login status=%d body=%s", loginRec.Code, loginRec.Body.String())
	}

	// req 用于本次流程后续判断的req
	req := httptest.NewRequest(http.MethodGet, "/dashboard/stats", nil)
	req.AddCookie(loginRec.Result().Cookies()[0])
	// rec 用于本次流程后续判断的rec
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	// stats 用于本次流程后续判断的stats
	var stats map[string]int64
	if // err 用于本次流程后续判断的err
	err := json.Unmarshal(rec.Body.Bytes(), &stats); err != nil {
		t.Fatal(err)
	}
	// key 表示当前遍历过程中的key
	for _, key := range []string{"total_cookies", "active_cookies", "total_card_groups", "total_delivery_templates", "total_automation_rules", "total_keywords", "total_orders"} {
		if stats[key] != 1 {
			t.Fatalf("%s=%d want 1; stats=%+v", key, stats[key], stats)
		}
	}
	if stats["available_stock_lines"] != 2 {
		t.Fatalf("available_stock_lines=%d want 2; stats=%+v", stats["available_stock_lines"], stats)
	}

	// adminReq 用于本次流程后续判断的adminReq
	adminReq := httptest.NewRequest(http.MethodGet, "/admin/stats", nil)
	adminReq.AddCookie(loginRec.Result().Cookies()[0])
	// adminRec 用于本次流程后续判断的adminRec
	adminRec := httptest.NewRecorder()
	h.ServeHTTP(adminRec, adminReq)
	if adminRec.Code != http.StatusForbidden {
		t.Fatalf("member admin stats status=%d want 403", adminRec.Code)
	}
}

// TestAnalyticsIncludesLegacyNumericValidStatuses 封装TestAnalyticsIncludesLegacyNumeric有效Statuses业务协调。
func TestAnalyticsIncludesLegacyNumericValidStatuses(t *testing.T) {
	// srv、store、cleanup 用于本次流程后续判断的srv、store、cleanup
	srv, store, cleanup := newTestServer(t)
	defer cleanup()
	// ctx 用于本次流程后续判断的ctx
	ctx := context.Background()
	_, _ = store.DB.ExecContext(ctx, `INSERT INTO orders (order_id,amount,order_status,cookie_id,created_at)
		VALUES ('legacy-shipped','8.50','3','acc1','2026-06-28 12:00:00')`)
	// h 用于本次流程后续判断的h
	h := srv.Router()
	// cookie 用于本次流程后续判断的登录凭证
	cookie := loginHelper(t, h)
	// req 用于本次流程后续判断的req
	req := httptest.NewRequest(http.MethodGet, "/analytics/orders?start_date=2026-06-28&end_date=2026-06-28", nil)
	req.AddCookie(cookie)
	// rec 用于本次流程后续判断的rec
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	// response 用于本次流程后续判断的响应
	var response struct {
		RevenueStats struct {
			TotalOrders int `json:"total_orders"`
		} `json:"revenue_stats"`
	}
	if // err 用于本次流程后续判断的err
	err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.RevenueStats.TotalOrders != 1 {
		t.Fatalf("legacy numeric valid status was excluded: %+v", response)
	}
	// validReq 用于本次流程后续判断的有效Req
	validReq := httptest.NewRequest(http.MethodGet, "/analytics/orders/valid?start_date=2026-06-28&end_date=2026-06-28", nil)
	validReq.AddCookie(cookie)
	// validRec 用于本次流程后续判断的有效Rec
	validRec := httptest.NewRecorder()
	h.ServeHTTP(validRec, validReq)
	if !strings.Contains(validRec.Body.String(), `"order_status":"shipped"`) {
		t.Fatalf("legacy detail status was not normalized: %s", validRec.Body.String())
	}
}

// TestAnalyticsCustomRangeDoesNotSilentlyDropDays 封装TestAnalyticsCustomRangeDoesNotSilentlyDropDays业务协调。
func TestAnalyticsCustomRangeDoesNotSilentlyDropDays(t *testing.T) {
	// srv、store、cleanup 用于本次流程后续判断的srv、store、cleanup
	srv, store, cleanup := newTestServer(t)
	defer cleanup()
	// ctx 用于本次流程后续判断的ctx
	ctx := context.Background()
	for // day 用于本次流程后续判断的day
	day := 1; day <= 31; day++ {
		// date 用于本次流程后续判断的日期
		date := time.Date(2026, 1, day, 12, 0, 0, 0, time.UTC).Format("2006-01-02 15:04:05")
		_, _ = store.DB.ExecContext(ctx, `INSERT INTO orders (order_id,amount,order_status,cookie_id,created_at) VALUES (?,?,?,?,?)`, fmt.Sprintf("day-%02d", day), "1", "completed", "acc1", date)
	}
	// h 用于本次流程后续判断的h
	h := srv.Router()
	// cookie 用于本次流程后续判断的登录凭证
	cookie := loginHelper(t, h)
	// req 用于本次流程后续判断的req
	req := httptest.NewRequest(http.MethodGet, "/analytics/orders?start_date=2026-01-01&end_date=2026-01-31", nil)
	req.AddCookie(cookie)
	// rec 用于本次流程后续判断的rec
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	// response 用于本次流程后续判断的响应
	var response struct {
		Daily []map[string]any `json:"daily_stats"`
	}
	if // err 用于本次流程后续判断的err
	err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil || len(response.Daily) != 31 {
		t.Fatalf("daily range len=%d err=%v body=%s", len(response.Daily), err, rec.Body.String())
	}
}

// TestOrderAnalyticsFiltersByCookieID 验证订单分析和有效订单接口按 cookie_id 过滤，且不能读到其他用户的账号订单。
func TestOrderAnalyticsFiltersByCookieID(t *testing.T) {
	// srv、store、cleanup 构造带 SQLite 测试库的服务及其清理函数。
	srv, store, cleanup := newTestServer(t)
	defer cleanup()
	// ctx 是账号与订单测试数据写入使用的上下文。
	ctx := context.Background()
	// saveErr 是第二个账号写入失败时的错误；acc2 必须与 acc1 同属当前登录用户。
	if saveErr := store.Cookies.Save(ctx, "acc2", "unb=acc2", 1); saveErr != nil {
		t.Fatalf("save acc2: %v", saveErr)
	}
	_, _ = store.DB.ExecContext(ctx, `INSERT INTO orders (order_id,amount,order_status,cookie_id,created_at) VALUES
		('acc1-order','10.00','completed','acc1','2026-06-28 10:00:00'),
		('acc2-order','25.00','completed','acc2','2026-06-28 11:00:00')`)
	// created、createErr 是不属于当前登录用户的账号所属用户的创建结果及错误。
	created, createErr := store.Users.Create(ctx, "cookie-filter-outsider", "outsider@example.com", "pw")
	if !created || createErr != nil {
		t.Fatalf("create outsider user: ok=%v err=%v", created, createErr)
	}
	// otherUser、lookupErr 是越权账号所属用户及其查询结果。
	otherUser, lookupErr := store.Users.GetByUsername(ctx, "cookie-filter-outsider")
	if lookupErr != nil {
		t.Fatalf("lookup outsider user: %v", lookupErr)
	}
	// outsiderSaveErr 是越权账号写入失败时的错误。
	if outsiderSaveErr := store.Cookies.Save(ctx, "outsider-acc", "unb=outsider", otherUser.ID); outsiderSaveErr != nil {
		t.Fatalf("save outsider account: %v", outsiderSaveErr)
	}
	_, _ = store.DB.ExecContext(ctx, `INSERT INTO orders (order_id,amount,order_status,cookie_id,created_at) VALUES ('outsider-order','99.00','completed','outsider-acc','2026-06-28 12:00:00')`)

	// handler 是当前测试使用的完整路由树。
	handler := srv.Router()
	// sessionCookie 是当前登录用户的认证会话。
	sessionCookie := loginHelper(t, handler)
	// scopedStatus 是限定 acc2 后版本化统计入口的状态码，同时校验 OpenAPI 已登记 cookie_id 参数。
	scopedStatus := requestAdminAnalyticsRoute(t, handler, sessionCookie, http.MethodGet, "/api/v1/analytics/orders?start_date=2026-06-28&end_date=2026-06-28&cookie_id=acc2", "")
	if scopedStatus != http.StatusOK {
		t.Fatalf("scoped analytics status=%d", scopedStatus)
	}

	// scopedRecorder 是限定 acc2 后重新发起的请求记录器，用于校验统计结果。
	scopedRecorder := requestAnalyticsRecorder(t, handler, sessionCookie, "/analytics/orders?start_date=2026-06-28&end_date=2026-06-28&cookie_id=acc2")
	// scoped 是限定 acc2 后的收益汇总。
	scoped := decodeRevenueStats(t, scopedRecorder)
	if scoped.TotalOrders != 1 || scoped.TotalAmount != 25 {
		t.Fatalf("scoped revenue=%+v want 1/25", scoped)
	}

	// allRecorder 是不限定账号时的请求记录器，用于确认过滤确实生效而非数据缺失。
	allRecorder := requestAnalyticsRecorder(t, handler, sessionCookie, "/analytics/orders?start_date=2026-06-28&end_date=2026-06-28")
	// all 是不限定账号时的收益汇总，应包含 acc1 与 acc2 两单。
	all := decodeRevenueStats(t, allRecorder)
	if all.TotalOrders != 2 || all.TotalAmount != 35 {
		t.Fatalf("unscoped revenue=%+v want 2/35", all)
	}

	// outsiderRecorder 是尝试读取其他用户账号订单的请求记录器。
	outsiderRecorder := requestAnalyticsRecorder(t, handler, sessionCookie, "/analytics/orders?start_date=2026-06-28&end_date=2026-06-28&cookie_id=outsider-acc")
	// outsider 是越权账号的收益汇总，必须为空。
	outsider := decodeRevenueStats(t, outsiderRecorder)
	if outsider.TotalOrders != 0 || outsider.TotalAmount != 0 {
		t.Fatalf("outsider revenue=%+v want 0/0", outsider)
	}

	// validRecorder 是限定 acc2 后的有效订单明细请求记录器。
	validRecorder := requestAnalyticsRecorder(t, handler, sessionCookie, "/analytics/orders/valid?start_date=2026-06-28&end_date=2026-06-28&cookie_id=acc2")
	// validOrders 是限定账号后的有效订单明细。
	var validOrders struct {
		Orders []map[string]any `json:"orders"`
		Total  int              `json:"total"`
	}
	if // err 是有效订单响应解析错误。
	err := json.Unmarshal(validRecorder.Body.Bytes(), &validOrders); err != nil {
		t.Fatal(err)
	}
	if validOrders.Total != 1 || len(validOrders.Orders) != 1 || validOrders.Orders[0]["cookie_id"] != "acc2" {
		t.Fatalf("valid orders=%+v want only acc2", validOrders)
	}
}

// revenueStatsPayload 是订单分析响应中用于断言的收益汇总片段。
type revenueStatsPayload struct {
	// TotalOrders 是统计范围内的订单数。
	TotalOrders int `json:"total_orders"`
	// TotalAmount 是统计范围内的订单金额合计。
	TotalAmount float64 `json:"total_amount"`
}

// requestAnalyticsRecorder 以当前会话请求订单分析入口并返回响应记录器。
func requestAnalyticsRecorder(t *testing.T, handler http.Handler, sessionCookie *http.Cookie, path string) *httptest.ResponseRecorder {
	t.Helper()
	// request 是带认证会话的分析入口请求。
	request := httptest.NewRequest(http.MethodGet, path, nil)
	request.AddCookie(sessionCookie)
	// recorder 是捕获分析响应的记录器。
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("analytics path=%s status=%d body=%s", path, recorder.Code, recorder.Body.String())
	}
	return recorder
}

// decodeRevenueStats 从订单分析响应中解析收益汇总。
func decodeRevenueStats(t *testing.T, recorder *httptest.ResponseRecorder) revenueStatsPayload {
	t.Helper()
	// response 是订单分析响应的收益汇总片段。
	var response struct {
		RevenueStats revenueStatsPayload `json:"revenue_stats"`
	}
	if // err 是订单分析响应解析错误。
	err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	return response.RevenueStats
}

// TestAnalyticsDateBoundaryConvertsLocalDayToUTC 封装TestAnalytics日期BoundaryConvertsLocalDayToUTC业务协调。
func TestAnalyticsDateBoundaryConvertsLocalDayToUTC(t *testing.T) {
	// previous 用于本次流程后续判断的previous
	previous := time.Local
	time.Local = time.FixedZone("UTC+8", 8*60*60)
	defer func() { time.Local = previous }()
	if // got 用于本次流程后续判断的got
	got := analyticsDateBoundary("2026-06-28", false, time.Local); got != "2026-06-27 16:00:00" {
		t.Fatalf("start boundary=%q", got)
	}
	if // got 用于本次流程后续判断的got
	got := analyticsDateBoundary("2026-06-28", true, time.Local); got != "2026-06-28 16:00:00" {
		t.Fatalf("end boundary=%q", got)
	}
}

// TestAnalyticsUsesBrowserTimezoneAndSkipsInvalidAmounts 封装TestAnalyticsUses浏览器TimezoneAndSkipsInvalidAmounts业务协调。
func TestAnalyticsUsesBrowserTimezoneAndSkipsInvalidAmounts(t *testing.T) {
	// srv、store、cleanup 用于本次流程后续判断的srv、store、cleanup
	srv, store, cleanup := newTestServer(t)
	defer cleanup()
	// ctx 用于本次流程后续判断的ctx
	ctx := context.Background()
	_, _ = store.DB.ExecContext(ctx, `INSERT INTO orders (order_id,amount,order_status,cookie_id,created_at) VALUES
		('tz-valid','10.50','completed','acc1','2026-06-27 16:30:00'),
		('tz-invalid','abc','completed','acc1','2026-06-27 17:00:00')`)
	// h 用于本次流程后续判断的h
	h := srv.Router()
	// cookie 用于本次流程后续判断的登录凭证
	cookie := loginHelper(t, h)
	// req 用于本次流程后续判断的req
	req := httptest.NewRequest(http.MethodGet, "/analytics/orders?start_date=2026-06-28&end_date=2026-06-28&timezone_offset_minutes=480", nil)
	req.AddCookie(cookie)
	// rec 用于本次流程后续判断的rec
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	// response 用于本次流程后续判断的响应
	var response struct {
		Revenue struct {
			TotalOrders int     `json:"total_orders"`
			TotalAmount float64 `json:"total_amount"`
		} `json:"revenue_stats"`
		Daily []map[string]any `json:"daily_stats"`
	}
	if // err 用于本次流程后续判断的err
	err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Revenue.TotalOrders != 1 || response.Revenue.TotalAmount != 10.5 || len(response.Daily) != 1 || response.Daily[0]["date"] != "2026-06-28" {
		t.Fatalf("response=%+v body=%s", response, rec.Body.String())
	}
}
