package server

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"

	"github.com/go-chi/chi/v5"

	marketapp "xianyu-go/internal/application/market"
	"xianyu-go/internal/auth"
)

// marketImportLimit 是单次人工导入允许的链接条数上限。
const marketImportLimit = 20

// marketRefreshLimit 是单次过期刷新处理的商品条数上限，与导入上限语义无关。
const marketRefreshLimit = 20

// marketScanListLimit 是扫描运行记录列表返回的最大条数。
const marketScanListLimit = 50

// marketPageLimit 是候选分页允许的最大页码，避免偏移量溢出。
const marketPageLimit = 10000

// validMarketStatuses 是候选状态筛选的合法取值。
var validMarketStatuses = map[string]struct{}{
	"": {}, "new": {}, "starred": {}, "ignored": {}, "purchased": {},
}

// listMarketCandidates 分页查询当前用户的选品候选。
func (s *Server) listMarketCandidates(w http.ResponseWriter, r *http.Request) {
	// sess 是当前登录会话。
	sess := auth.SessionFromContext(r.Context())
	// filter、ok 是解析后的查询条件；非法数值直接返回 400。
	filter, ok := parseMarketCandidateFilter(w, r)
	if !ok {
		return
	}
	// page、err 是归一化后的候选分页与失败原因。
	page, err := s.marketCandidatesApplication().List(r.Context(), sess.UserID, filter)
	if err != nil {
		writeMarketError(w, err, "查询选品候选失败")
		return
	}
	writeJSON(w, http.StatusOK, MarketCandidateListResponse{
		Total: page.Total, Page: page.Page, PageSize: page.PageSize,
		Candidates: toMarketCandidateDTOs(page.Items),
	})
}

// getMarketCandidate 读取候选详情与同簇对比。
func (s *Server) getMarketCandidate(w http.ResponseWriter, r *http.Request) {
	// sess 是当前登录会话。
	sess := auth.SessionFromContext(r.Context())
	// candidateID、ok 是路径参数与解析结果。
	candidateID, ok := parseMarketCandidateID(w, r)
	if !ok {
		return
	}
	// detail、err 是候选详情与失败原因。
	detail, err := s.marketCandidatesApplication().Get(r.Context(), sess.UserID, candidateID)
	if err != nil {
		writeMarketError(w, err, "查询选品候选详情失败")
		return
	}
	writeJSON(w, http.StatusOK, MarketCandidateDetailResponse{
		Candidate: toMarketCandidateDTO(detail.Candidate),
		Peers:     toMarketCandidateDTOs(detail.Peers),
	})
}

// updateMarketCandidate 更新候选人工状态与备注。
func (s *Server) updateMarketCandidate(w http.ResponseWriter, r *http.Request) {
	// sess 是当前登录会话。
	sess := auth.SessionFromContext(r.Context())
	// candidateID、ok 是路径参数与解析结果。
	candidateID, ok := parseMarketCandidateID(w, r)
	if !ok {
		return
	}
	// req 是状态更新请求体。
	var req MarketCandidateUpdateRequest
	if !decodeMarketRequest(w, r, &req) {
		return
	}
	if req.Note == nil {
		writeErrCode(w, http.StatusBadRequest, "market_request_invalid", "请求体缺少 note 字段", "")
		return
	}
	// err 是状态更新失败原因。
	if err := s.marketCandidatesApplication().UpdateStatus(r.Context(), sess.UserID, candidateID, req.Status, *req.Note); err != nil {
		writeMarketError(w, err, "更新选品候选失败")
		return
	}
	writeJSON(w, http.StatusOK, MarketCandidateMutationResponse{Success: true})
}

// getMarketSettings 读取当前用户的市场设置；无记录时返回默认值。
func (s *Server) getMarketSettings(w http.ResponseWriter, r *http.Request) {
	// sess 是当前登录会话。
	sess := auth.SessionFromContext(r.Context())
	// settings、err 是市场设置与失败原因。
	settings, err := s.marketSettingsApplication().Get(r.Context(), sess.UserID)
	if err != nil {
		writeMarketError(w, err, "读取市场设置失败")
		return
	}
	writeJSON(w, http.StatusOK, toMarketSettingsDTO(settings))
}

// updateMarketSettings 保存当前用户的市场设置。
func (s *Server) updateMarketSettings(w http.ResponseWriter, r *http.Request) {
	// sess 是当前登录会话。
	sess := auth.SessionFromContext(r.Context())
	// req 是设置保存请求体。
	var req MarketSettingsUpdateRequest
	if !decodeMarketRequest(w, r, &req) {
		return
	}
	if req.Enabled == nil {
		writeErrCode(w, http.StatusBadRequest, "market_request_invalid", "请求体缺少 enabled 字段", "")
		return
	}
	// settings、err 是保存后的设置与失败原因。
	settings, err := s.marketSettingsApplication().Update(r.Context(), sess.UserID, toMarketSettingsInput(req))
	if err != nil {
		writeMarketError(w, err, "保存市场设置失败")
		return
	}
	writeJSON(w, http.StatusOK, toMarketSettingsDTO(settings))
}

// importMarketLinks 人工导入一批商品链接并返回逐条结果。
func (s *Server) importMarketLinks(w http.ResponseWriter, r *http.Request) {
	// sess 是当前登录会话。
	sess := auth.SessionFromContext(r.Context())
	// req 是导入请求体。
	var req MarketImportRequest
	if !decodeMarketRequest(w, r, &req) {
		return
	}
	if len(req.Links) < 1 || len(req.Links) > marketImportLimit {
		writeErrCode(w, http.StatusBadRequest, "market_import_limit",
			"单次导入链接数量必须在 1 到 20 条之间", "")
		return
	}
	// result、err 是逐条导入结果与失败原因。
	result, err := s.marketImportApplication().ImportLinks(r.Context(), sess.UserID, req.Links)
	if err != nil {
		writeMarketError(w, err, "导入商品链接失败")
		return
	}
	writeJSON(w, http.StatusOK, MarketImportResponse{Results: toMarketImportItemDTOs(result.Results)})
}

// scanMarket 刷新已导入商品的过期详情；M1 不触发关键词扫描。
func (s *Server) scanMarket(w http.ResponseWriter, r *http.Request) {
	// sess 是当前登录会话。
	sess := auth.SessionFromContext(r.Context())
	// result、err 是刷新结果与失败原因。
	result, err := s.marketRefreshApplication().RefreshStale(r.Context(), sess.UserID, marketRefreshLimit)
	if err != nil {
		writeMarketError(w, err, "刷新市场商品失败")
		return
	}
	writeJSON(w, http.StatusOK, MarketScanResponse{Refreshed: result.Refreshed, Failed: result.Failed})
}

// listMarketScanRuns 读取当前用户最近的采集运行记录。
func (s *Server) listMarketScanRuns(w http.ResponseWriter, r *http.Request) {
	// sess 是当前登录会话。
	sess := auth.SessionFromContext(r.Context())
	// runs、err 是运行记录与失败原因。
	runs, err := s.marketImportApplication().ListScanRuns(r.Context(), sess.UserID, marketScanListLimit)
	if err != nil {
		writeMarketError(w, err, "查询采集运行记录失败")
		return
	}
	// items 是转换后的 HTTP 视图。
	items := toMarketScanRunDTOs(runs)
	writeJSON(w, http.StatusOK, MarketScanRunListResponse{Total: len(items), Runs: items})
}

// parseMarketCandidateFilter 解析候选列表的分页与过滤参数；非法数值返回 400。
func parseMarketCandidateFilter(w http.ResponseWriter, r *http.Request) (marketapp.CandidateFilter, bool) {
	// query 是候选列表的查询参数集合。
	query := r.URL.Query()
	// filter 是默认分页的过滤条件。
	filter := marketapp.CandidateFilter{Status: query.Get("status"), Page: 1, PageSize: 20}
	// valid 表示状态筛选值是否在白名单内。
	if _, valid := validMarketStatuses[filter.Status]; !valid {
		writeErrCode(w, http.StatusBadRequest, "market_query_invalid", "候选状态筛选值无效", "")
		return marketapp.CandidateFilter{}, false
	}
	// page、ok 是页码与解析结果。
	page, ok := parseIntQuery(w, query, "page", filter.Page)
	if !ok {
		return marketapp.CandidateFilter{}, false
	}
	// pageSize、sizeOK 是每页条数与解析结果。
	pageSize, sizeOK := parseIntQuery(w, query, "page_size", filter.PageSize)
	if !sizeOK {
		return marketapp.CandidateFilter{}, false
	}
	// minScore、scoreOK 是最低分与解析结果。
	minScore, scoreOK := parseIntQuery(w, query, "min_score", 0)
	if !scoreOK {
		return marketapp.CandidateFilter{}, false
	}
	filter.Page, filter.PageSize, filter.MinScore = page, pageSize, minScore
	// 归一化分页与分数边界，避免超大页码造成偏移溢出或越界过滤。
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.Page > marketPageLimit {
		filter.Page = marketPageLimit
	}
	if filter.PageSize < 1 {
		filter.PageSize = 20
	}
	if filter.PageSize > 200 {
		filter.PageSize = 200
	}
	if filter.MinScore < 0 {
		filter.MinScore = 0
	}
	if filter.MinScore > 100 {
		filter.MinScore = 100
	}
	return filter, true
}

// parseIntQuery 解析可选的整数查询参数；空值返回默认值，非法值写入 400。
func parseIntQuery(w http.ResponseWriter, query url.Values, name string, fallback int) (int, bool) {
	// raw 是当前查询参数原文。
	raw := query.Get(name)
	if raw == "" {
		return fallback, true
	}
	// value、err 是解析结果与失败原因。
	value, err := strconv.Atoi(raw)
	if err != nil {
		writeErrCode(w, http.StatusBadRequest, "market_query_invalid", "分页参数无效", "")
		return 0, false
	}
	return value, true
}

// parseMarketCandidateID 解析路径里的候选主键；非法时写入 400。
func parseMarketCandidateID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	// raw 是路径参数原文。
	raw := chi.URLParam(r, "candidate_id")
	// id、err 是解析结果与失败原因。
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		writeErrCode(w, http.StatusBadRequest, "market_candidate_id_invalid", "候选标识无效", "")
		return 0, false
	}
	return id, true
}

// decodeMarketRequest 解码市场请求体；失败时写入 400。
func decodeMarketRequest(w http.ResponseWriter, r *http.Request, target any) bool {
	// decoder 是请求体解码器，拒绝未知字段以避免契约漂移。
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	// err 是解码失败原因。
	if err := decoder.Decode(target); err != nil {
		writeErrCode(w, http.StatusBadRequest, "market_request_invalid", "请求体格式无效", "")
		return false
	}
	return true
}

// writeMarketError 把市场应用层错误映射为稳定错误码与状态码。
func writeMarketError(w http.ResponseWriter, err error, fallback string) {
	switch {
	case errors.Is(err, marketapp.ErrSourceAccountRequired):
		writeErrCode(w, http.StatusBadRequest, "market_source_account_required",
			"请先在市场设置中绑定采集账号", "")
	case errors.Is(err, marketapp.ErrSourceAccountNotOwned):
		writeErrCode(w, http.StatusBadRequest, "market_source_account_not_owned",
			"采集账号不属于当前用户", "")
	case errors.Is(err, marketapp.ErrCredentialUnavailable):
		writeErrCode(w, http.StatusBadRequest, "market_credential_unavailable",
			"采集账号凭证不可用，请重新登录该账号", "")
	case errors.Is(err, marketapp.ErrDailyBudgetExceeded):
		writeErrCode(w, http.StatusTooManyRequests, "market_daily_budget_exceeded",
			"今日采集请求预算已用尽", "")
	case errors.Is(err, marketapp.ErrMarketDisabled):
		writeErrCode(w, http.StatusBadRequest, "market_disabled", "市场采集总开关已关闭", "")
	case errors.Is(err, marketapp.ErrMarketBlocked):
		writeErrCode(w, http.StatusTooManyRequests, "market_blocked", "市场采集处于熔断冷却期", "")
	case errors.Is(err, marketapp.ErrInvalidSettings):
		writeErrCode(w, http.StatusBadRequest, "market_settings_invalid", "市场设置参数无效", "")
	case errors.Is(err, marketapp.ErrCandidateNotFound):
		writeErrCode(w, http.StatusNotFound, "market_candidate_not_found", "选品候选不存在", "")
	case errors.Is(err, marketapp.ErrInvalidCandidateStatus):
		writeErrCode(w, http.StatusBadRequest, "market_candidate_status_invalid", "候选状态无效", "")
	default:
		slog.Error("市场接口内部失败", "message", fallback, "err", err)
		writeErr(w, http.StatusInternalServerError, fallback)
	}
}
