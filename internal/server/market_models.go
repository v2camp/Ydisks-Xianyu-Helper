package server

import marketapp "xianyu-go/internal/application/market"

// MarketImportRequest 是人工喂入商品链接的请求体。
// links 每项可以是商品链接或纯数字商品标识，单次上限由处理器校验。
type MarketImportRequest struct {
	// Links 是待导入的链接或商品标识列表。
	Links []string `json:"links"`
}

// MarketImportItemDTO 是单条链接的导入结果视图。
type MarketImportItemDTO struct {
	// Link 是原始输入链接。
	Link string `json:"link"`
	// ItemID 是解析出的平台商品标识；解析失败时为空串。
	ItemID string `json:"item_id"`
	// Status 是处理结果：imported、updated 或 failed。
	Status string `json:"status"`
	// ErrorCode 是失败分类，成功时为空串。
	ErrorCode string `json:"error_code"`
	// Message 是面向用户的中文说明。
	Message string `json:"message"`
}

// MarketImportResponse 是一批链接的导入结果。
type MarketImportResponse struct {
	// Results 与请求链接一一对应且保持输入顺序。
	Results []MarketImportItemDTO `json:"results"`
}

// MarketScoreBreakdownDTO 是机会分拆解视图，各字段为对应维度得分。
type MarketScoreBreakdownDTO struct {
	// PriceGap 是价差得分。
	PriceGap int `json:"price_gap"`
	// Velocity 是热度增速得分。
	Velocity int `json:"velocity"`
	// Freshness 是新鲜度得分。
	Freshness int `json:"freshness"`
	// SellerQuality 是卖家质量得分。
	SellerQuality int `json:"seller_quality"`
	// ContentQuality 是内容完整度得分。
	ContentQuality int `json:"content_quality"`
	// CrowdingPenalty 是供给拥挤惩罚。
	CrowdingPenalty int `json:"crowding_penalty"`
	// RiskPenalty 是风险惩罚。
	RiskPenalty int `json:"risk_penalty"`
	// Total 是最终机会分，0 到 100。
	Total int `json:"total"`
}

// MarketCandidateDTO 是选品候选的 HTTP 视图。
// 金额单位为分，时间为 Unix 毫秒；risk_flags 只含标记编码。
type MarketCandidateDTO struct {
	// ID 是候选主键。
	ID int64 `json:"id"`
	// ListingID 是关联商品主键。
	ListingID int64 `json:"listing_id"`
	// ItemID 是平台商品标识。
	ItemID string `json:"item_id"`
	// Title 是商品标题。
	Title string `json:"title"`
	// PriceCents 是商品标价，单位分。
	PriceCents int64 `json:"price_cents"`
	// MarketMedianCents 是同款市场中位价，单位分；样本不足时为 0。
	MarketMedianCents int64 `json:"market_median_cents"`
	// ClusterSize 是同款簇内商品数，小于 3 表示样本不足。
	ClusterSize int `json:"cluster_size"`
	// Score 是机会分。
	Score int `json:"score"`
	// ScoreBreakdown 是机会分拆解。
	ScoreBreakdown MarketScoreBreakdownDTO `json:"score_breakdown"`
	// EstRevenueCents 是预估收入，单位分。
	EstRevenueCents int64 `json:"est_revenue_cents"`
	// EstCostCents 是预估成本，单位分。
	EstCostCents int64 `json:"est_cost_cents"`
	// EstMarginCents 是预估毛利，单位分。
	EstMarginCents int64 `json:"est_margin_cents"`
	// EstROIBP 是预估 ROI，单位基点。
	EstROIBP int64 `json:"est_roi_bp"`
	// RiskFlags 是风险标记编码列表。
	RiskFlags []string `json:"risk_flags"`
	// Status 是人工状态。
	Status string `json:"status"`
	// Note 是备注，样本不足时含系统提示。
	Note string `json:"note"`
	// UpdatedAt 是最近更新时间，Unix 毫秒。
	UpdatedAt int64 `json:"updated_at"`
}

// MarketCandidateListResponse 是候选分页响应。
type MarketCandidateListResponse struct {
	// Total 是满足过滤条件的总条数。
	Total int `json:"total"`
	// Page 是当前页码，从 1 开始。
	Page int `json:"page"`
	// PageSize 是归一化后的每页条数。
	PageSize int `json:"page_size"`
	// Candidates 是当前页候选。
	Candidates []MarketCandidateDTO `json:"candidates"`
}

// MarketCandidateDetailResponse 是候选详情与同簇对比响应。
type MarketCandidateDetailResponse struct {
	// Candidate 是当前候选。
	Candidate MarketCandidateDTO `json:"candidate"`
	// Peers 是同簇其它候选。
	Peers []MarketCandidateDTO `json:"peers"`
}

// MarketCandidateUpdateRequest 是候选人工状态更新请求体。
// status 与 note 均必填：省略 note 会把历史备注清空，必须由客户端显式提交。
type MarketCandidateUpdateRequest struct {
	// Status 是目标人工状态：new、starred、ignored 或 purchased。
	Status string `json:"status"`
	// Note 是人工备注；缺省时由处理器拒绝。
	Note *string `json:"note"`
}

// MarketCandidateMutationResponse 是候选状态更新确认响应。
type MarketCandidateMutationResponse struct {
	// Success 是固定成功标记。
	Success bool `json:"success"`
}

// MarketSettingsDTO 是市场设置的 HTTP 视图。
// 它只暴露采集账号标识，不包含任何凭证或 Cookie 明文。
type MarketSettingsDTO struct {
	// SourceCookieID 是显式绑定的采集账号标识；空串表示未绑定。
	SourceCookieID string `json:"source_cookie_id"`
	// SourceSellerID 是采集账号对应的平台卖家标识。
	SourceSellerID string `json:"source_seller_id"`
	// Enabled 表示市场采集总开关。
	Enabled bool `json:"enabled"`
	// DailyRequestDate 是日计数所属本地日期，格式 YYYY-MM-DD。
	DailyRequestDate string `json:"daily_request_date"`
	// DailyRequestCount 是当日已消耗请求数。
	DailyRequestCount int `json:"daily_request_count"`
	// DailyRequestBudget 是当日请求上限。
	DailyRequestBudget int `json:"daily_request_budget"`
	// BlockedUntil 是熔断冷却截止时间，Unix 毫秒。
	BlockedUntil int64 `json:"blocked_until"`
	// BlockedReason 是熔断原因。
	BlockedReason string `json:"blocked_reason"`
	// DigestTime 是每日摘要时间，格式 HH:mm。
	DigestTime string `json:"digest_time"`
	// FeeRateBP 是平台服务费率，单位基点。
	FeeRateBP int64 `json:"fee_rate_bp"`
	// RefundRateBP 是退款风险缓冲率，单位基点。
	RefundRateBP int64 `json:"refund_rate_bp"`
	// BargainRateBP 是议价让利缓冲率，单位基点。
	BargainRateBP int64 `json:"bargain_rate_bp"`
	// TargetDiscountBP 是预估转售价折扣率，单位基点。
	TargetDiscountBP int64 `json:"target_discount_bp"`
	// CreatedAt 是首次写入时间，Unix 毫秒。
	CreatedAt int64 `json:"created_at"`
	// UpdatedAt 是最近写入时间，Unix 毫秒。
	UpdatedAt int64 `json:"updated_at"`
}

// MarketSettingsUpdateRequest 是市场设置保存请求体。
// 费率为 0 表示沿用原值；enabled 与 daily_request_budget 必填，避免缺省被误判为关闭。
type MarketSettingsUpdateRequest struct {
	// SourceCookieID 是采集账号标识；空串表示沿用原账号。
	SourceCookieID string `json:"source_cookie_id"`
	// Enabled 是采集总开关；缺省时由处理器拒绝，避免静默关闭。
	Enabled *bool `json:"enabled"`
	// DailyRequestBudget 是当日请求上限，必填。
	DailyRequestBudget int `json:"daily_request_budget"`
	// DigestTime 是每日摘要时间；空串表示沿用原值。
	DigestTime string `json:"digest_time"`
	// FeeRateBP 是平台服务费率，单位基点。
	FeeRateBP int64 `json:"fee_rate_bp"`
	// RefundRateBP 是退款风险缓冲率，单位基点。
	RefundRateBP int64 `json:"refund_rate_bp"`
	// BargainRateBP 是议价让利缓冲率，单位基点。
	BargainRateBP int64 `json:"bargain_rate_bp"`
	// TargetDiscountBP 是预估转售价折扣率，单位基点。
	TargetDiscountBP int64 `json:"target_discount_bp"`
}

// MarketScanResponse 是一次过期商品刷新的结果响应。
type MarketScanResponse struct {
	// Refreshed 是成功刷新的商品数。
	Refreshed int `json:"refreshed"`
	// Failed 是刷新失败的商品数。
	Failed int `json:"failed"`
}

// MarketScanRunDTO 是一次采集运行的 HTTP 视图。
type MarketScanRunDTO struct {
	// ID 是运行主键。
	ID int64 `json:"id"`
	// SourceCookieID 是采集账号标识。
	SourceCookieID string `json:"source_cookie_id"`
	// Kind 是运行类型：keyword、shop 或 manual。
	Kind string `json:"kind"`
	// Target 是目标描述。
	Target string `json:"target"`
	// Status 是运行状态：running、succeeded、failed 或 blocked。
	Status string `json:"status"`
	// ScannedCount 是处理条数。
	ScannedCount int `json:"scanned_count"`
	// NewCount 是新增商品条数。
	NewCount int `json:"new_count"`
	// CandidateCount 是重算写入的候选条数。
	CandidateCount int `json:"candidate_count"`
	// StopReason 是停止原因。
	StopReason string `json:"stop_reason"`
	// ErrorKind 是错误分类。
	ErrorKind string `json:"error_kind"`
	// StartedAt 是开始时间，Unix 毫秒。
	StartedAt int64 `json:"started_at"`
	// FinishedAt 是结束时间，Unix 毫秒。
	FinishedAt int64 `json:"finished_at"`
}

// MarketScanRunListResponse 是最近扫描运行列表响应。
type MarketScanRunListResponse struct {
	// Total 是返回的运行条数。
	Total int `json:"total"`
	// Runs 是最近运行记录，按开始时间倒序。
	Runs []MarketScanRunDTO `json:"runs"`
}

// toMarketImportItemDTOs 把应用层导入结果转换为 HTTP 视图，保持输入顺序。
func toMarketImportItemDTOs(results []marketapp.ImportItemResult) []MarketImportItemDTO {
	// items 是转换后的视图列表，空输入也返回非 nil 切片。
	items := make([]MarketImportItemDTO, 0, len(results))
	// result 是当前待转换的单条导入结果。
	for _, result := range results {
		items = append(items, MarketImportItemDTO{
			Link: result.Link, ItemID: result.ItemID, Status: result.Status,
			ErrorCode: result.ErrorCode, Message: result.Message,
		})
	}
	return items
}

// toMarketCandidateDTO 把候选视图转换为 HTTP 视图。
func toMarketCandidateDTO(view marketapp.CandidateView) MarketCandidateDTO {
	// flags 是风险标记编码列表，保证空风险输出空数组而不是 null。
	flags := make([]string, 0, len(view.RiskFlags))
	// flag 是当前风险标记编码。
	for _, flag := range view.RiskFlags {
		flags = append(flags, string(flag))
	}
	return MarketCandidateDTO{
		ID: view.ID, ListingID: view.ListingID, ItemID: view.ItemID, Title: view.Title,
		PriceCents: view.PriceCents, MarketMedianCents: view.MarketMedianCents,
		ClusterSize: view.ClusterSize, Score: view.Score, ScoreBreakdown: toMarketScoreBreakdownDTO(view.ScoreBreakdown),
		EstRevenueCents: view.EstRevenueCents, EstCostCents: view.EstCostCents,
		EstMarginCents: view.EstMarginCents, EstROIBP: view.EstROIBP,
		RiskFlags: flags, Status: view.Status, Note: view.Note, UpdatedAt: view.UpdatedAt,
	}
}

// toMarketCandidateDTOs 批量转换候选视图，空输入返回非 nil 切片。
func toMarketCandidateDTOs(views []marketapp.CandidateView) []MarketCandidateDTO {
	// items 是转换后的候选列表。
	items := make([]MarketCandidateDTO, 0, len(views))
	// view 是当前待转换的候选视图。
	for _, view := range views {
		items = append(items, toMarketCandidateDTO(view))
	}
	return items
}

// toMarketScoreBreakdownDTO 把评分拆解转换为 HTTP 视图。
func toMarketScoreBreakdownDTO(breakdown marketapp.ScoreBreakdown) MarketScoreBreakdownDTO {
	return MarketScoreBreakdownDTO{
		PriceGap: breakdown.PriceGap, Velocity: breakdown.Velocity, Freshness: breakdown.Freshness,
		SellerQuality: breakdown.SellerQuality, ContentQuality: breakdown.ContentQuality,
		CrowdingPenalty: breakdown.CrowdingPenalty, RiskPenalty: breakdown.RiskPenalty,
		Total: breakdown.Total,
	}
}

// toMarketSettingsDTO 把市场设置转换为 HTTP 视图。
func toMarketSettingsDTO(settings marketapp.Settings) MarketSettingsDTO {
	return MarketSettingsDTO{
		SourceCookieID: settings.SourceCookieID, SourceSellerID: settings.SourceSellerID,
		Enabled: settings.Enabled, DailyRequestDate: settings.DailyRequestDate,
		DailyRequestCount: settings.DailyRequestCount, DailyRequestBudget: settings.DailyRequestBudget,
		BlockedUntil: settings.BlockedUntil, BlockedReason: settings.BlockedReason,
		DigestTime: settings.DigestTime, FeeRateBP: settings.FeeRateBP,
		RefundRateBP: settings.RefundRateBP, BargainRateBP: settings.BargainRateBP,
		TargetDiscountBP: settings.TargetDiscountBP, CreatedAt: settings.CreatedAt,
		UpdatedAt: settings.UpdatedAt,
	}
}

// toMarketSettingsInput 把保存请求转换为应用层设置输入。
func toMarketSettingsInput(request MarketSettingsUpdateRequest) marketapp.Settings {
	// enabled 是已通过必填校验的采集总开关。
	enabled := request.Enabled != nil && *request.Enabled
	return marketapp.Settings{
		SourceCookieID: request.SourceCookieID, Enabled: enabled,
		DailyRequestBudget: request.DailyRequestBudget, DigestTime: request.DigestTime,
		FeeRateBP: request.FeeRateBP, RefundRateBP: request.RefundRateBP,
		BargainRateBP: request.BargainRateBP, TargetDiscountBP: request.TargetDiscountBP,
	}
}

// toMarketScanRunDTOs 把扫描运行记录转换为 HTTP 视图，空输入返回非 nil 切片。
func toMarketScanRunDTOs(runs []marketapp.ScanRun) []MarketScanRunDTO {
	// items 是转换后的运行记录列表。
	items := make([]MarketScanRunDTO, 0, len(runs))
	// run 是当前待转换的运行记录。
	for _, run := range runs {
		items = append(items, MarketScanRunDTO{
			ID: run.ID, SourceCookieID: run.SourceCookieID, Kind: run.Kind, Target: run.Target,
			Status: run.Status, ScannedCount: run.ScannedCount, NewCount: run.NewCount,
			CandidateCount: run.CandidateCount, StopReason: run.StopReason, ErrorKind: run.ErrorKind,
			StartedAt: run.StartedAt, FinishedAt: run.FinishedAt,
		})
	}
	return items
}
