package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"xianyu-go/internal/db"
)

// TestOpenAPIMarketResponses 验证市场情报全部成功响应的真实 Router 场景。
func TestOpenAPIMarketResponses(t *testing.T) {
	// srv、store、cleanup 分别是测试服务、用于预置候选的存储和资源释放函数。
	srv, store, cleanup := newTestServer(t)
	defer cleanup()
	// handler 是承载市场路由的真实 chi Router。
	handler := srv.Router()
	// sessionCookie 是管理员会话 Cookie。
	sessionCookie := loginHelper(t, handler)

	// settingsRequest 是读取默认市场设置的请求。
	settingsRequest := newMarketJSONRequest(http.MethodGet, "/api/v1/market/settings", "", sessionCookie)
	// settingsRecorder 捕获默认设置响应。
	settingsRecorder := httptest.NewRecorder()
	handler.ServeHTTP(settingsRecorder, settingsRequest)
	assertOpenAPISuccessResponse(t, settingsRequest, settingsRecorder)

	// updateRequest 是绑定采集账号并调整费率的设置保存请求。
	updateRequest := newMarketJSONRequest(http.MethodPut, "/api/v1/market/settings",
		`{"source_cookie_id":"acc1","enabled":true,"daily_request_budget":200,"target_discount_bp":9500}`, sessionCookie)
	// updateRecorder 捕获保存后的设置响应。
	updateRecorder := httptest.NewRecorder()
	handler.ServeHTTP(updateRecorder, updateRequest)
	assertOpenAPISuccessResponse(t, updateRequest, updateRecorder)
	// updatedSettings 是保存后的设置视图。
	var updatedSettings MarketSettingsDTO
	// err 是解析失败原因。
	if err := json.Unmarshal(updateRecorder.Body.Bytes(), &updatedSettings); err != nil {
		t.Fatalf("解析市场设置失败: %v body=%s", err, updateRecorder.Body.String())
	}
	if updatedSettings.SourceCookieID != "acc1" {
		t.Fatalf("采集账号未保存: %s", updateRecorder.Body.String())
	}

	// importRequest 是单条合法商品标识的导入请求；详情失败仍返回逐条结果。
	importRequest := newMarketJSONRequest(http.MethodPost, "/api/v1/market/import", `{"links":["123456"]}`, sessionCookie)
	// importRecorder 捕获导入结果。
	importRecorder := httptest.NewRecorder()
	handler.ServeHTTP(importRecorder, importRequest)
	assertOpenAPISuccessResponse(t, importRequest, importRecorder)
	// importResponse 是逐条导入结果视图。
	var importResponse MarketImportResponse
	// err 是解析失败原因。
	if err := json.Unmarshal(importRecorder.Body.Bytes(), &importResponse); err != nil {
		t.Fatalf("解析导入结果失败: %v body=%s", err, importRecorder.Body.String())
	}
	if len(importResponse.Results) != 1 {
		t.Fatalf("导入结果数量错误: %s", importRecorder.Body.String())
	}

	// scanRequest 是刷新过期商品的请求；无在售商品时返回零计数。
	scanRequest := newMarketJSONRequest(http.MethodPost, "/api/v1/market/scan", "", sessionCookie)
	// scanRecorder 捕获刷新结果。
	scanRecorder := httptest.NewRecorder()
	handler.ServeHTTP(scanRecorder, scanRequest)
	assertOpenAPISuccessResponse(t, scanRequest, scanRecorder)

	// runsRequest 是读取最近采集运行记录的请求。
	runsRequest := newMarketJSONRequest(http.MethodGet, "/api/v1/market/scan-runs", "", sessionCookie)
	// runsRecorder 捕获运行记录列表。
	runsRecorder := httptest.NewRecorder()
	handler.ServeHTTP(runsRecorder, runsRequest)
	assertOpenAPISuccessResponse(t, runsRequest, runsRecorder)

	// listRequest 是读取候选列表的请求。
	listRequest := newMarketJSONRequest(http.MethodGet, "/api/v1/market/candidates", "", sessionCookie)
	// listRecorder 捕获候选分页响应。
	listRecorder := httptest.NewRecorder()
	handler.ServeHTTP(listRecorder, listRequest)
	assertOpenAPISuccessResponse(t, listRequest, listRecorder)

	// candidateID 是预置候选主键，用于详情与状态更新成功场景。
	candidateID := seedMarketCandidate(t, store)
	// detailRequest 是读取候选详情的请求。
	detailRequest := newMarketJSONRequest(http.MethodGet, "/api/v1/market/candidates/"+strconv.FormatInt(candidateID, 10), "", sessionCookie)
	// detailRecorder 捕获候选详情响应。
	detailRecorder := httptest.NewRecorder()
	handler.ServeHTTP(detailRecorder, detailRequest)
	assertOpenAPISuccessResponse(t, detailRequest, detailRecorder)
	// detailBody 是候选详情响应文本，用于断言业务字段没有被零值吞掉。
	detailBody := detailRecorder.Body.String()
	// expected 是详情响应必须包含的业务字段片段。
	for _, expected := range []string{`"total":42`, `"cluster_size":4`, `"risk_flags":["copyright_suspected"]`} {
		if !strings.Contains(detailBody, expected) {
			t.Fatalf("候选详情缺少业务字段 %s: %s", expected, detailBody)
		}
	}

	// updateCandidateRequest 是把候选标记为关注的请求。
	updateCandidateRequest := newMarketJSONRequest(http.MethodPatch, "/api/v1/market/candidates/"+strconv.FormatInt(candidateID, 10),
		`{"status":"starred","note":"契约测试"}`, sessionCookie)
	// updateCandidateRecorder 捕获状态更新响应。
	updateCandidateRecorder := httptest.NewRecorder()
	handler.ServeHTTP(updateCandidateRecorder, updateCandidateRequest)
	assertOpenAPISuccessResponse(t, updateCandidateRequest, updateCandidateRecorder)
}

// seedMarketCandidate 预置一条商品与候选，返回候选主键。
// 真实导入依赖平台详情，契约测试直接用持久化事实构造确定场景。
func seedMarketCandidate(t *testing.T, store *db.Store) int64 {
	t.Helper()
	// ctx 是预置数据使用的无取消数据库上下文。
	ctx := context.Background()
	// _, listingErr 是商品写入结果与失败原因。
	_, listingErr := store.DB.ExecContext(ctx, `INSERT INTO market_listings
(user_id, source_cookie_id, item_id, title, price_cents, category_id, seller_id, status, fingerprint, risk_flags_json, detail_json)
VALUES (1, 'acc1', '999001', '契约测试课程资料', 9900, 'cat-1', 'seller-1', 'active', 'fp-1', '["copyright_suspected"]', '{}')`)
	if listingErr != nil {
		t.Fatalf("预置市场商品失败: %v", listingErr)
	}
	// listingID 是刚写入的商品主键。
	var listingID int64
	// scanErr 是读取商品主键的失败原因。
	if scanErr := store.DB.QueryRowContext(ctx,
		`SELECT id FROM market_listings WHERE user_id = 1 AND source_cookie_id = 'acc1' AND item_id = '999001'`).Scan(&listingID); scanErr != nil {
		t.Fatalf("读取市场商品主键失败: %v", scanErr)
	}
	// _, candidateErr 是候选写入结果与失败原因。
	_, candidateErr := store.DB.ExecContext(ctx, `INSERT INTO market_candidates
(user_id, listing_id, cluster_key, cluster_median_cents, cluster_size, score, score_breakdown_json,
est_revenue_cents, est_cost_cents, est_margin_cents, est_roi_bp, status, note, created_at, updated_at)
VALUES (1, ?, 'cluster-1', 12000, 4, 42,
'{"PriceGap":8,"Velocity":0,"Freshness":0,"SellerQuality":4,"ContentQuality":3,"CrowdingPenalty":1,"RiskPenalty":0,"Total":42}',
11400, 9900, 1500, 1515, 'new', '', 1, 1)`, listingID)
	if candidateErr != nil {
		t.Fatalf("预置市场候选失败: %v", candidateErr)
	}
	// candidateID 是刚写入的候选主键。
	var candidateID int64
	// scanErr 是读取候选主键的失败原因。
	if scanErr := store.DB.QueryRowContext(ctx,
		`SELECT id FROM market_candidates WHERE user_id = 1 AND listing_id = ?`, listingID).Scan(&candidateID); scanErr != nil {
		t.Fatalf("读取市场候选主键失败: %v", scanErr)
	}
	return candidateID
}
