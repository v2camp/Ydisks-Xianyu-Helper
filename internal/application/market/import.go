package market

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"time"
)

// ImportItemResult 是单条链接的导入结果。
type ImportItemResult struct {
	// Link 是原始输入链接。
	Link string
	// ItemID 是解析出的平台商品标识；失败时为空。
	ItemID string
	// Status 是处理结果：imported、updated 或 failed。
	Status string
	// ErrorCode 是失败分类；成功时为空。
	ErrorCode string
	// Message 是面向用户的中文说明。
	Message string
}

// ImportResult 是一批链接的导入结果。
type ImportResult struct {
	// Results 与输入链接一一对应且保持顺序。
	Results []ImportItemResult
}

// ImportService 编排人工喂入链接、详情回补、聚类与候选重算。
type ImportService struct {
	// settings 是市场设置端口。
	settings SettingsRepository
	// listings 是商品端口。
	listings ListingRepository
	// candidates 是候选端口。
	candidates CandidateRepository
	// runs 是扫描运行端口。
	runs RunRepository
	// details 是详情端口。
	details DetailSource
	// credentials 是归属与凭证端口。
	credentials OwnedCredentialSource
}

// NewImportService 构造导入服务并校验必需端口。
func NewImportService(settings SettingsRepository, listings ListingRepository, candidates CandidateRepository, runs RunRepository,
	details DetailSource, credentials OwnedCredentialSource) (*ImportService, error) {
	if settings == nil || listings == nil || candidates == nil || runs == nil || details == nil || credentials == nil {
		return nil, errors.New("导入服务缺少必需端口")
	}
	return &ImportService{
		settings: settings, listings: listings, candidates: candidates,
		runs: runs, details: details, credentials: credentials,
	}, nil
}

// ImportLinks 导入一批商品链接并返回逐条结果。
// 未绑定或非归属采集账号、凭证为空、日预算不足都在触达平台前拒绝。
func (s *ImportService) ImportLinks(ctx context.Context, userID int64, links []string) (ImportResult, error) {
	// settings 是当前用户的市场设置。
	settings, found, err := s.settings.Get(ctx, userID)
	if err != nil {
		return ImportResult{}, err
	}
	if !found || strings.TrimSpace(settings.SourceCookieID) == "" {
		return ImportResult{}, ErrSourceAccountRequired
	}
	// cookieValue 是采集账号凭证；owned 表示归属是否成立。
	cookieValue, owned, err := s.credentials.LoadOwnedValue(ctx, userID, settings.SourceCookieID)
	if err != nil {
		return ImportResult{}, err
	}
	if !owned {
		return ImportResult{}, ErrSourceAccountNotOwned
	}
	if strings.TrimSpace(cookieValue) == "" {
		return ImportResult{}, ErrCredentialUnavailable
	}
	// now 是本轮统一使用的观测时间。
	now := time.Now()
	// parsed 是与输入等长的解析结果。
	parsed := make([]parsedLink, len(links))
	// validCount 是可用于平台请求的链接数。
	validCount := 0
	// i、link 是当前链接在输入中的下标与原始文本。
	for i, link := range links {
		parsed[i] = parseMarketLink(link)
		if parsed[i].valid {
			validCount++
		}
	}
	// result 是按输入顺序填充的结果。
	result := ImportResult{Results: make([]ImportItemResult, 0, len(links))}
	if validCount == 0 {
		// item 是当前遍历到的无效链接解析结果。
		for _, item := range parsed {
			result.Results = append(result.Results, item.failureResult())
		}
		return result, nil
	}
	// 预算按有效链接数预扣；超限时整批拒绝，避免半途而废。
	if // budgetErr 是预算校验错误。
	budgetErr := s.consumeBudget(ctx, userID, settings, validCount, now); budgetErr != nil {
		return ImportResult{}, budgetErr
	}
	// runID 是本轮扫描运行主键。
	runID, err := s.runs.Start(ctx, ScanRun{
		UserID: userID, SourceCookieID: settings.SourceCookieID, Kind: "manual",
		Target: "import", Status: "running", StartedAt: now.UnixMilli(),
	})
	if err != nil {
		return ImportResult{}, err
	}
	// newCount 是新增商品数；successCount 是成功处理数。
	newCount, successCount := 0, 0
	// item 是当前待拉取详情并落库的链接解析结果。
	for _, item := range parsed {
		if !item.valid {
			result.Results = append(result.Results, item.failureResult())
			continue
		}
		result.Results = append(result.Results, s.importOne(ctx, userID, settings.SourceCookieID, cookieValue, item, now, &newCount, &successCount))
	}
	// candidateCount 是本轮重算写入的候选数。
	candidateCount := 0
	if successCount > 0 {
		candidateCount, err = recomputeCandidates(ctx, s.listings, s.candidates, userID, settings, now)
		if err != nil {
			_ = s.runs.Finish(ctx, runID, "failed", "recompute_failed", "internal", validCount, newCount, 0)
			return result, err
		}
	}
	// err 是收口扫描运行记录失败的原因。
	if err := s.runs.Finish(ctx, runID, "succeeded", "", "", validCount, newCount, candidateCount); err != nil {
		return result, err
	}
	return result, nil
}

// ListScanRuns 返回当前用户最近的扫描运行记录。
func (s *ImportService) ListScanRuns(ctx context.Context, userID int64, limit int) ([]ScanRun, error) {
	return s.runs.List(ctx, userID, limit)
}

// parsedLink 是单条链接的解析结果。
type parsedLink struct {
	// link 是原始输入。
	link string
	// itemID 是解析出的商品标识。
	itemID string
	// valid 表示链接是否可用于平台请求。
	valid bool
}

// failureResult 把非法链接转换为失败结果。
func (p parsedLink) failureResult() ImportItemResult {
	return ImportItemResult{
		Link: p.link, Status: "failed", ErrorCode: "invalid_link",
		Message: "链接格式无效，请粘贴商品链接或纯数字商品 ID",
	}
}

// importOne 拉取单条链接的详情并落库，返回逐条结果。
func (s *ImportService) importOne(ctx context.Context, userID int64, cookieID, cookieValue string,
	item parsedLink, now time.Time, newCount, successCount *int) ImportItemResult {
	// facts、err 是平台详情与失败原因。
	facts, err := s.details.FetchDetail(ctx, cookieValue, item.itemID)
	if err != nil {
		return ImportItemResult{
			Link: item.link, ItemID: item.itemID, Status: "failed",
			ErrorCode: "detail_failed", Message: "商品详情读取失败，请稍后重试",
		}
	}
	// listing 是待写入的商品事实；M1 的想要数与上架时间留 0。
	listing := Listing{
		UserID: userID, SourceCookieID: cookieID, ItemID: item.itemID,
		Title: facts.Title, PriceCents: facts.PriceCents, CategoryID: facts.CategoryID,
		SellerID: facts.SellerID, SellerKind: "unknown",
		FirstSeenAt: now.UnixMilli(), LastSeenAt: now.UnixMilli(), Status: "active",
		Fingerprint:   TitleFingerprint(NormalizeTitle(facts.Title)),
		RiskFlagsJSON: encodeRiskFlags(DetectRiskFlags(facts.Title, facts.Description, facts.PriceCents)),
		DetailJSON:    "{}",
	}
	// listingID、created、upsertErr 是商品写入结果。
	listingID, created, upsertErr := s.listings.Upsert(ctx, listing)
	if upsertErr != nil {
		return ImportItemResult{
			Link: item.link, ItemID: item.itemID, Status: "failed",
			ErrorCode: "internal", Message: "商品保存失败",
		}
	}
	// snapshotErr 是价格快照写入失败的原因。
	if snapshotErr := s.listings.InsertSnapshot(ctx, listingID, now.UnixMilli(), facts.PriceCents, 0, "active"); snapshotErr != nil {
		return ImportItemResult{
			Link: item.link, ItemID: item.itemID, Status: "failed",
			ErrorCode: "internal", Message: "商品快照保存失败",
		}
	}
	*successCount = *successCount + 1
	// status 是导入结果状态。
	status := "updated"
	if created {
		status = "imported"
		*newCount = *newCount + 1
	}
	return ImportItemResult{Link: item.link, ItemID: item.itemID, Status: status, Message: "已导入"}
}

// parseMarketLink 从原始输入解析平台商品标识，接受纯数字 ID 或带 id 查询参数的链接。
func parseMarketLink(link string) parsedLink {
	// trimmed 是去掉首尾空白的输入。
	trimmed := strings.TrimSpace(link)
	if isNumericItemID(trimmed) {
		return parsedLink{link: link, itemID: trimmed, valid: true}
	}
	// parsedURL、err 是链接解析结果。
	parsedURL, err := url.Parse(trimmed)
	if err != nil {
		return parsedLink{link: link}
	}
	// itemID 是 id 查询参数。
	itemID := parsedURL.Query().Get("id")
	if !isNumericItemID(itemID) {
		return parsedLink{link: link}
	}
	return parsedLink{link: link, itemID: itemID, valid: true}
}

// isNumericItemID 判断输入是否为至少 6 位的纯数字商品标识。
func isNumericItemID(value string) bool {
	if len(value) < 6 {
		return false
	}
	// r 是当前遍历到的商品标识字符，必须落在 0 到 9 之间。
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// consumeBudget 预扣当日采集请求额度；预算不足返回 ErrDailyBudgetExceeded。
func (s *ImportService) consumeBudget(ctx context.Context, userID int64, settings Settings, delta int, now time.Time) error {
	// budget 是当日上限；未配置时使用默认 200。
	budget := settings.DailyRequestBudget
	if budget <= 0 {
		budget = 200
	}
	// _, ok、err 是额度消耗结果。
	_, ok, err := s.settings.IncrementDailyRequests(ctx, userID, now.Format("2006-01-02"), delta, budget)
	if err != nil {
		return err
	}
	if !ok {
		return ErrDailyBudgetExceeded
	}
	return nil
}

// recomputeCandidates 对用户全部在售商品重新聚类并重算候选。
func recomputeCandidates(ctx context.Context, listings ListingRepository, candidates CandidateRepository,
	userID int64, settings Settings, now time.Time) (int, error) {
	// rows、err 是在售商品。
	rows, err := listings.ListActive(ctx, userID, 500)
	if err != nil {
		return 0, err
	}
	// items 是聚类输入。
	items := make([]ClusterItem, 0, len(rows))
	// row 是当前遍历到的在售商品行。
	for _, row := range rows {
		items = append(items, ClusterItem{
			ItemID: row.ItemID, CategoryID: row.CategoryID, Title: row.Title, PriceCents: row.PriceCents,
		})
	}
	// clusters 是同款簇。
	clusters := ClusterListings(items)
	// clusterByItem 保存商品到簇的映射。
	clusterByItem := make(map[string]Cluster, len(rows))
	// cluster 是当前遍历到的同款簇。
	for _, cluster := range clusters {
		// itemID 是该簇内的一个商品标识。
		for _, itemID := range cluster.ItemIDs {
			clusterByItem[itemID] = cluster
		}
	}
	// params 是利润测算参数。
	params := profitParamsFromSettings(settings)
	// count 是写入的候选数。
	count := 0
	// row 是当前待重算候选的在售商品行。
	for _, row := range rows {
		// cluster 是当前商品所属簇；缺失时跳过。
		cluster, ok := clusterByItem[row.ItemID]
		if !ok {
			continue
		}
		// facts 是评分输入；M1 的热度与上架时间为 0。
		facts := ListingFacts{
			ItemID: row.ItemID, Title: row.Title, CategoryID: row.CategoryID,
			SellerKind: row.SellerKind, PriceCents: row.PriceCents,
			RiskFlags: decodeRiskFlags(row.RiskFlagsJSON),
		}
		// breakdown 是机会分拆解。
		breakdown := ScoreOpportunity(facts, ClusterFacts{
			Key: cluster.Key, MedianCents: cluster.MedianCents, Size: len(cluster.ItemIDs),
		}, now)
		// estimate 是利润测算。
		estimate := EstimateProfit(row.PriceCents, cluster.MedianCents, params)
		// breakdownJSON 是拆解 JSON。
		breakdownJSON, marshalErr := json.Marshal(breakdown)
		if marshalErr != nil {
			return count, marshalErr
		}
		// note 是候选的系统提示。
		note := ""
		if len(cluster.ItemIDs) < 3 {
			note = "样本不足，市场价参考不可用"
		}
		if // _, upsertErr 是候选写入结果。
		_, upsertErr := candidates.Upsert(ctx, Candidate{
			UserID: userID, ListingID: row.ID, ClusterKey: cluster.Key,
			ClusterMedianCents: cluster.MedianCents, ClusterSize: len(cluster.ItemIDs),
			Score: breakdown.Total, ScoreBreakdownJSON: string(breakdownJSON),
			EstRevenueCents: estimate.RevenueCents, EstCostCents: estimate.CostCents,
			EstMarginCents: estimate.MarginCents, EstROIBP: estimate.ROIBP,
			Status: "new", Note: note,
		}); upsertErr != nil {
			return count, upsertErr
		}
		count++
	}
	return count, nil
}

// profitParamsFromSettings 把设置转换为利润参数，未配置项使用默认值。
func profitParamsFromSettings(settings Settings) ProfitParams {
	// params 是带默认值兜底的利润参数。
	params := ProfitParams{
		FeeRateBP: settings.FeeRateBP, RefundRateBP: settings.RefundRateBP,
		BargainRateBP: settings.BargainRateBP, TargetDiscountBP: settings.TargetDiscountBP,
	}
	if params.FeeRateBP <= 0 {
		params.FeeRateBP = 160
	}
	if params.RefundRateBP <= 0 {
		params.RefundRateBP = 500
	}
	if params.BargainRateBP <= 0 {
		params.BargainRateBP = 800
	}
	if params.TargetDiscountBP <= 0 {
		params.TargetDiscountBP = 9500
	}
	return params
}

// encodeRiskFlags 把风险标记编码为 JSON 文本。
func encodeRiskFlags(flags []RiskFlag) string {
	// raw、err 是编码结果。
	raw, err := json.Marshal(flags)
	if err != nil {
		return "[]"
	}
	return string(raw)
}

// decodeRiskFlags 解析风险标记 JSON；非法内容按无风险处理。
func decodeRiskFlags(raw string) []RiskFlag {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	// flags 是解析结果。
	var flags []RiskFlag
	// err 是风险标记 JSON 的解析失败原因，非法内容按无风险处理。
	if err := json.Unmarshal([]byte(raw), &flags); err != nil {
		return nil
	}
	return flags
}
