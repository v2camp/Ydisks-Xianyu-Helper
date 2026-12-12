package market

import (
	"context"
	"errors"
	"strings"
	"time"
)

// refreshStaleAfter 是商品被视为陈旧并需要刷新的时长。
const refreshStaleAfter = 24 * time.Hour

// maxRefreshPerRun 是单次手动刷新处理的商品上限。
const maxRefreshPerRun = 20

// RefreshResult 是一次刷新运行的结果。
type RefreshResult struct {
	// Refreshed 是成功刷新的商品数。
	Refreshed int
	// Failed 是刷新失败的商品数。
	Failed int
}

// RefreshService 编排已导入商品的过期详情回补与候选重算。
type RefreshService struct {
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

// NewRefreshService 构造刷新服务并校验必需端口。
func NewRefreshService(settings SettingsRepository, listings ListingRepository, candidates CandidateRepository, runs RunRepository,
	details DetailSource, credentials OwnedCredentialSource) (*RefreshService, error) {
	if settings == nil || listings == nil || candidates == nil || runs == nil || details == nil || credentials == nil {
		return nil, errors.New("刷新服务缺少必需端口")
	}
	return &RefreshService{
		settings: settings, listings: listings, candidates: candidates,
		runs: runs, details: details, credentials: credentials,
	}, nil
}

// RefreshStale 刷新超过 24 小时未观测的商品详情，并重算候选。
// 未绑定或非归属采集账号、凭证为空、预算不足都在触达平台前拒绝。
func (s *RefreshService) RefreshStale(ctx context.Context, userID int64, limit int) (RefreshResult, error) {
	// settings 是当前用户的市场设置。
	settings, found, err := s.settings.Get(ctx, userID)
	if err != nil {
		return RefreshResult{}, err
	}
	if !found || strings.TrimSpace(settings.SourceCookieID) == "" {
		return RefreshResult{}, ErrSourceAccountRequired
	}
	if !settings.Enabled {
		return RefreshResult{}, ErrMarketDisabled
	}
	if settings.BlockedUntil > time.Now().UnixMilli() {
		return RefreshResult{}, ErrMarketBlocked
	}
	// cookieValue 是采集账号凭证；owned 表示归属是否成立。
	cookieValue, owned, err := s.credentials.LoadOwnedValue(ctx, userID, settings.SourceCookieID)
	if err != nil {
		return RefreshResult{}, err
	}
	if !owned {
		return RefreshResult{}, ErrSourceAccountNotOwned
	}
	if strings.TrimSpace(cookieValue) == "" {
		return RefreshResult{}, ErrCredentialUnavailable
	}
	if limit <= 0 || limit > maxRefreshPerRun {
		limit = maxRefreshPerRun
	}
	// now 是本轮统一使用的观测时间。
	now := time.Now()
	// rows 是当前在售商品。
	rows, err := s.listings.ListActive(ctx, userID, 500)
	if err != nil {
		return RefreshResult{}, err
	}
	// stale 是需要刷新的商品，按输入顺序最多 limit 条。
	stale := make([]Listing, 0, limit)
	// row 是当前遍历到的在售商品，超出新鲜期才纳入刷新。
	for _, row := range rows {
		if now.UnixMilli()-row.LastSeenAt < refreshStaleAfter.Milliseconds() && row.LastSeenAt > 0 {
			continue
		}
		stale = append(stale, row)
		if len(stale) >= limit {
			break
		}
	}
	// result 是刷新计数。
	result := RefreshResult{}
	if len(stale) == 0 {
		return result, nil
	}
	// 预算按待刷新条数预扣。
	if // budgetErr 是预算校验错误。
	budgetErr := consumeRefreshBudget(ctx, s.settings, userID, settings, len(stale), now); budgetErr != nil {
		return RefreshResult{}, budgetErr
	}
	// runID 是本轮运行主键。
	runID, err := s.runs.Start(ctx, ScanRun{
		UserID: userID, SourceCookieID: settings.SourceCookieID, Kind: "manual",
		Target: "refresh", Status: "running", StartedAt: now.UnixMilli(),
	})
	if err != nil {
		return RefreshResult{}, err
	}
	// row 是当前待刷新详情的商品。
	for _, row := range stale {
		// ctxErr 是上游取消信号；取消后不再发起新的平台请求。
		if ctxErr := ctx.Err(); ctxErr != nil {
			break
		}
		if // refreshed 是单条刷新结果。
		refreshed := refreshOne(ctx, s.details, s.listings, cookieValue, row, now); refreshed {
			result.Refreshed++
			continue
		}
		result.Failed++
	}
	// candidateCount 是本轮重算的候选数；全部失败时跳过重算，避免无意义写入。
	candidateCount := 0
	if result.Refreshed > 0 {
		candidateCount, err = recomputeCandidates(ctx, s.listings, s.candidates, userID, settings, now)
		if err != nil {
			_ = s.runs.Finish(context.WithoutCancel(ctx), runID, "failed", "recompute_failed", "internal", len(stale), 0, 0)
			return result, err
		}
	}
	// err 是收口扫描运行记录失败的原因；取消后仍写审计。
	if err := s.runs.Finish(context.WithoutCancel(ctx), runID, "succeeded", "", "", len(stale), 0, candidateCount); err != nil {
		return result, err
	}
	return result, nil
}

// refreshOne 刷新单条商品并追加快照；详情失败返回 false。
func refreshOne(ctx context.Context, details DetailSource, listings ListingRepository,
	cookieValue string, row Listing, now time.Time) bool {
	// facts、err 是平台详情与失败原因。
	facts, err := details.FetchDetail(ctx, cookieValue, row.ItemID)
	if err != nil {
		return false
	}
	// updated 是保留首次发现时间的更新后商品。
	updated := row
	updated.Title = facts.Title
	updated.PriceCents = facts.PriceCents
	updated.CategoryID = facts.CategoryID
	updated.SellerID = facts.SellerID
	updated.Fingerprint = TitleFingerprint(NormalizeTitle(facts.Title))
	updated.RiskFlagsJSON = encodeRiskFlags(DetectRiskFlags(facts.Title, facts.Description, facts.PriceCents))
	updated.LastSeenAt = now.UnixMilli()
	updated.Status = "active"
	// listingID、_、upsertErr 是商品写入结果。
	listingID, _, upsertErr := listings.Upsert(ctx, updated)
	if upsertErr != nil {
		return false
	}
	// snapshotErr 是价格快照写入失败的原因。
	if snapshotErr := listings.InsertSnapshot(ctx, listingID, now.UnixMilli(), facts.PriceCents, 0, "active"); snapshotErr != nil {
		return false
	}
	return true
}

// consumeRefreshBudget 预扣刷新请求额度。
func consumeRefreshBudget(ctx context.Context, settingsRepo SettingsRepository, userID int64,
	settings Settings, delta int, now time.Time) error {
	// budget 是当日上限；未配置时使用默认 200。
	budget := settings.DailyRequestBudget
	if budget <= 0 {
		budget = 200
	}
	// _, ok、err 是额度消耗结果。
	_, ok, err := settingsRepo.IncrementDailyRequests(ctx, userID, now.Format("2006-01-02"), delta, budget)
	if err != nil {
		return err
	}
	if !ok {
		return ErrDailyBudgetExceeded
	}
	return nil
}
