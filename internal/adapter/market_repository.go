package adapter

import (
	"context"
	"errors"

	marketapp "xianyu-go/internal/application/market"
	"xianyu-go/internal/db"
)

// MarketSettingsRepository 把市场设置持久化模型适配为应用层端口。
type MarketSettingsRepository struct {
	// store 是设置仓储。
	store *db.MarketSettingsStore
}

// NewMarketSettingsRepository 创建市场设置适配器。
func NewMarketSettingsRepository(store *db.MarketSettingsStore) *MarketSettingsRepository {
	return &MarketSettingsRepository{store: store}
}

// Get 读取用户设置。
func (r *MarketSettingsRepository) Get(ctx context.Context, userID int64) (marketapp.Settings, bool, error) {
	// settings、found、err 是持久化读取结果。
	settings, found, err := r.store.Get(ctx, userID)
	if err != nil || !found {
		return marketapp.Settings{}, found, err
	}
	return settingsFromDB(settings), true, nil
}

// Upsert 写入用户设置。
func (r *MarketSettingsRepository) Upsert(ctx context.Context, settings marketapp.Settings) error {
	return r.store.Upsert(ctx, settingsToDB(settings))
}

// IncrementDailyRequests 消耗当日请求额度。
func (r *MarketSettingsRepository) IncrementDailyRequests(ctx context.Context, userID int64, today string, delta, budget int) (int, bool, error) {
	return r.store.IncrementDailyRequests(ctx, userID, today, delta, budget)
}

// MarketListingRepository 把市场商品持久化模型适配为应用层端口。
type MarketListingRepository struct {
	// store 是商品仓储。
	store *db.MarketListingStore
}

// NewMarketListingRepository 创建市场商品适配器。
func NewMarketListingRepository(store *db.MarketListingStore) *MarketListingRepository {
	return &MarketListingRepository{store: store}
}

// Upsert 写入或更新商品。
func (r *MarketListingRepository) Upsert(ctx context.Context, listing marketapp.Listing) (int64, bool, error) {
	return r.store.Upsert(ctx, listingToDB(listing))
}

// GetByItem 按业务键读取商品。
func (r *MarketListingRepository) GetByItem(ctx context.Context, userID int64, sourceCookieID, itemID string) (marketapp.Listing, bool, error) {
	// listing、found、err 是持久化读取结果。
	listing, found, err := r.store.GetByItem(ctx, userID, sourceCookieID, itemID)
	if err != nil || !found {
		return marketapp.Listing{}, found, err
	}
	return listingFromDB(listing), true, nil
}

// GetByID 按主键读取商品。
func (r *MarketListingRepository) GetByID(ctx context.Context, userID, id int64) (marketapp.Listing, bool, error) {
	// listing、found、err 是持久化读取结果。
	listing, found, err := r.store.GetByID(ctx, userID, id)
	if err != nil || !found {
		return marketapp.Listing{}, found, err
	}
	return listingFromDB(listing), true, nil
}

// ListActive 读取在售商品。
func (r *MarketListingRepository) ListActive(ctx context.Context, userID int64, limit int) ([]marketapp.Listing, error) {
	// rows、err 是持久化在售商品。
	rows, err := r.store.ListActive(ctx, userID, limit)
	if err != nil {
		return nil, err
	}
	// listings 是转换后的应用模型。
	listings := make([]marketapp.Listing, 0, len(rows))
	// row 是当前遍历到的持久化商品行。
	for _, row := range rows {
		listings = append(listings, listingFromDB(row))
	}
	return listings, nil
}

// InsertSnapshot 追加快照。
func (r *MarketListingRepository) InsertSnapshot(ctx context.Context, listingID, observedAt, priceCents int64, wantCount int, status string) error {
	return r.store.InsertSnapshot(ctx, listingID, observedAt, priceCents, wantCount, status)
}

// MarketCandidateRepository 把候选持久化模型适配为应用层端口。
type MarketCandidateRepository struct {
	// store 是候选仓储。
	store *db.MarketCandidateStore
}

// NewMarketCandidateRepository 创建候选适配器。
func NewMarketCandidateRepository(store *db.MarketCandidateStore) *MarketCandidateRepository {
	return &MarketCandidateRepository{store: store}
}

// Upsert 写入或重算候选。
func (r *MarketCandidateRepository) Upsert(ctx context.Context, candidate marketapp.Candidate) (int64, error) {
	return r.store.Upsert(ctx, candidateToDB(candidate))
}

// List 分页查询候选。
func (r *MarketCandidateRepository) List(ctx context.Context, userID int64, filter marketapp.CandidateFilter) (marketapp.CandidatePage, error) {
	// page、err 是持久化分页结果。
	page, err := r.store.List(ctx, userID, db.MarketCandidateFilter{
		Status: filter.Status, MinScore: filter.MinScore, Page: filter.Page, PageSize: filter.PageSize,
	})
	if err != nil {
		return marketapp.CandidatePage{}, err
	}
	// items 是转换后的候选。
	items := make([]marketapp.Candidate, 0, len(page.Items))
	// item 是当前遍历到的持久化候选行。
	for _, item := range page.Items {
		items = append(items, candidateFromDB(item))
	}
	return marketapp.CandidatePage{Total: page.Total, Page: page.Page, PageSize: page.PageSize, Items: items}, nil
}

// Get 读取单条候选；未找到映射为应用层具名错误。
func (r *MarketCandidateRepository) Get(ctx context.Context, userID, id int64) (marketapp.Candidate, error) {
	// candidate、err 是持久化读取结果。
	candidate, err := r.store.Get(ctx, userID, id)
	if errors.Is(err, db.ErrMarketCandidateNotFound) {
		return marketapp.Candidate{}, marketapp.ErrCandidateNotFound
	}
	if err != nil {
		return marketapp.Candidate{}, err
	}
	return candidateFromDB(candidate), nil
}

// UpdateStatus 更新人工状态与备注。
func (r *MarketCandidateRepository) UpdateStatus(ctx context.Context, userID, id int64, status, note string) error {
	// err 是更新候选人工状态的失败原因。
	err := r.store.UpdateStatus(ctx, userID, id, status, note)
	if errors.Is(err, db.ErrMarketCandidateNotFound) {
		return marketapp.ErrCandidateNotFound
	}
	return err
}

// ListByCluster 读取同簇候选。
func (r *MarketCandidateRepository) ListByCluster(ctx context.Context, userID int64, clusterKey string) ([]marketapp.Candidate, error) {
	// rows、err 是持久化同簇候选。
	rows, err := r.store.ListByCluster(ctx, userID, clusterKey)
	if err != nil {
		return nil, err
	}
	// items 是转换后的候选。
	items := make([]marketapp.Candidate, 0, len(rows))
	// row 是当前遍历到的同簇持久化候选行。
	for _, row := range rows {
		items = append(items, candidateFromDB(row))
	}
	return items, nil
}

// MarketRunRepository 把扫描运行持久化模型适配为应用层端口。
type MarketRunRepository struct {
	// store 是运行仓储。
	store *db.MarketScanRunStore
}

// NewMarketRunRepository 创建运行适配器。
func NewMarketRunRepository(store *db.MarketScanRunStore) *MarketRunRepository {
	return &MarketRunRepository{store: store}
}

// Start 创建运行记录。
func (r *MarketRunRepository) Start(ctx context.Context, run marketapp.ScanRun) (int64, error) {
	return r.store.Start(ctx, runToDB(run))
}

// Finish 收口运行记录。
func (r *MarketRunRepository) Finish(ctx context.Context, id int64, status, stopReason, errorKind string, scannedCount, newCount, candidateCount int) error {
	return r.store.Finish(ctx, id, status, stopReason, errorKind, scannedCount, newCount, candidateCount)
}

// List 读取最近运行记录。
func (r *MarketRunRepository) List(ctx context.Context, userID int64, limit int) ([]marketapp.ScanRun, error) {
	// rows、err 是持久化运行记录。
	rows, err := r.store.List(ctx, userID, limit)
	if err != nil {
		return nil, err
	}
	// runs 是转换后的运行记录。
	runs := make([]marketapp.ScanRun, 0, len(rows))
	// row 是当前遍历到的持久化运行记录行。
	for _, row := range rows {
		runs = append(runs, runFromDB(row))
	}
	return runs, nil
}

// settingsFromDB 把持久化设置转换为应用模型。
func settingsFromDB(settings db.MarketSettings) marketapp.Settings {
	return marketapp.Settings{
		UserID: settings.UserID, SourceCookieID: settings.SourceCookieID, SourceSellerID: settings.SourceSellerID,
		Enabled: settings.Enabled, DailyRequestDate: settings.DailyRequestDate,
		DailyRequestCount: settings.DailyRequestCount, DailyRequestBudget: settings.DailyRequestBudget,
		BlockedUntil: settings.BlockedUntil, BlockedReason: settings.BlockedReason, DigestTime: settings.DigestTime,
		FeeRateBP: settings.FeeRateBP, RefundRateBP: settings.RefundRateBP,
		BargainRateBP: settings.BargainRateBP, TargetDiscountBP: settings.TargetDiscountBP,
		CreatedAt: settings.CreatedAt, UpdatedAt: settings.UpdatedAt,
	}
}

// settingsToDB 把应用设置转换为持久化模型。
func settingsToDB(settings marketapp.Settings) db.MarketSettings {
	return db.MarketSettings{
		UserID: settings.UserID, SourceCookieID: settings.SourceCookieID, SourceSellerID: settings.SourceSellerID,
		Enabled: settings.Enabled, DailyRequestDate: settings.DailyRequestDate,
		DailyRequestCount: settings.DailyRequestCount, DailyRequestBudget: settings.DailyRequestBudget,
		BlockedUntil: settings.BlockedUntil, BlockedReason: settings.BlockedReason, DigestTime: settings.DigestTime,
		FeeRateBP: settings.FeeRateBP, RefundRateBP: settings.RefundRateBP,
		BargainRateBP: settings.BargainRateBP, TargetDiscountBP: settings.TargetDiscountBP,
		CreatedAt: settings.CreatedAt, UpdatedAt: settings.UpdatedAt,
	}
}

// listingFromDB 把持久化商品转换为应用模型。
func listingFromDB(listing db.MarketListing) marketapp.Listing {
	return marketapp.Listing{
		ID: listing.ID, UserID: listing.UserID, SourceCookieID: listing.SourceCookieID, ItemID: listing.ItemID,
		Title: listing.Title, PriceCents: listing.PriceCents, CategoryID: listing.CategoryID, Region: listing.Region,
		SellerID: listing.SellerID, SellerNick: listing.SellerNick, SellerKind: listing.SellerKind,
		WantCount: listing.WantCount, PublishedAt: listing.PublishedAt, FirstSeenAt: listing.FirstSeenAt,
		LastSeenAt: listing.LastSeenAt, Status: listing.Status, Fingerprint: listing.Fingerprint,
		RiskFlagsJSON: listing.RiskFlagsJSON, DetailJSON: listing.DetailJSON,
	}
}

// listingToDB 把应用商品转换为持久化模型。
func listingToDB(listing marketapp.Listing) db.MarketListing {
	return db.MarketListing{
		ID: listing.ID, UserID: listing.UserID, SourceCookieID: listing.SourceCookieID, ItemID: listing.ItemID,
		Title: listing.Title, PriceCents: listing.PriceCents, CategoryID: listing.CategoryID, Region: listing.Region,
		SellerID: listing.SellerID, SellerNick: listing.SellerNick, SellerKind: listing.SellerKind,
		WantCount: listing.WantCount, PublishedAt: listing.PublishedAt, FirstSeenAt: listing.FirstSeenAt,
		LastSeenAt: listing.LastSeenAt, Status: listing.Status, Fingerprint: listing.Fingerprint,
		RiskFlagsJSON: listing.RiskFlagsJSON, DetailJSON: listing.DetailJSON,
	}
}

// candidateFromDB 把持久化候选转换为应用模型。
func candidateFromDB(candidate db.MarketCandidate) marketapp.Candidate {
	return marketapp.Candidate{
		ID: candidate.ID, UserID: candidate.UserID, ListingID: candidate.ListingID,
		ClusterKey: candidate.ClusterKey, ClusterMedianCents: candidate.ClusterMedianCents,
		ClusterSize: candidate.ClusterSize, Score: candidate.Score,
		ScoreBreakdownJSON: candidate.ScoreBreakdownJSON, EstRevenueCents: candidate.EstRevenueCents,
		EstCostCents: candidate.EstCostCents, EstMarginCents: candidate.EstMarginCents,
		EstROIBP: candidate.EstROIBP, Status: candidate.Status, Note: candidate.Note,
		CreatedAt: candidate.CreatedAt, UpdatedAt: candidate.UpdatedAt,
	}
}

// candidateToDB 把应用候选转换为持久化模型。
func candidateToDB(candidate marketapp.Candidate) db.MarketCandidate {
	return db.MarketCandidate{
		ID: candidate.ID, UserID: candidate.UserID, ListingID: candidate.ListingID,
		ClusterKey: candidate.ClusterKey, ClusterMedianCents: candidate.ClusterMedianCents,
		ClusterSize: candidate.ClusterSize, Score: candidate.Score,
		ScoreBreakdownJSON: candidate.ScoreBreakdownJSON, EstRevenueCents: candidate.EstRevenueCents,
		EstCostCents: candidate.EstCostCents, EstMarginCents: candidate.EstMarginCents,
		EstROIBP: candidate.EstROIBP, Status: candidate.Status, Note: candidate.Note,
		CreatedAt: candidate.CreatedAt, UpdatedAt: candidate.UpdatedAt,
	}
}

// runFromDB 把持久化运行记录转换为应用模型。
func runFromDB(run db.MarketScanRun) marketapp.ScanRun {
	return marketapp.ScanRun{
		ID: run.ID, UserID: run.UserID, SourceCookieID: run.SourceCookieID, Kind: run.Kind,
		Target: run.Target, Status: run.Status, ScannedCount: run.ScannedCount, NewCount: run.NewCount,
		CandidateCount: run.CandidateCount, StopReason: run.StopReason, ErrorKind: run.ErrorKind,
		StartedAt: run.StartedAt, FinishedAt: run.FinishedAt,
	}
}

// runToDB 把应用运行记录转换为持久化模型。
func runToDB(run marketapp.ScanRun) db.MarketScanRun {
	return db.MarketScanRun{
		ID: run.ID, UserID: run.UserID, SourceCookieID: run.SourceCookieID, Kind: run.Kind,
		Target: run.Target, Status: run.Status, ScannedCount: run.ScannedCount, NewCount: run.NewCount,
		CandidateCount: run.CandidateCount, StopReason: run.StopReason, ErrorKind: run.ErrorKind,
		StartedAt: run.StartedAt, FinishedAt: run.FinishedAt,
	}
}

// 编译期确认四个窄适配器满足应用层端口。
var (
	_ marketapp.SettingsRepository  = (*MarketSettingsRepository)(nil)
	_ marketapp.ListingRepository   = (*MarketListingRepository)(nil)
	_ marketapp.CandidateRepository = (*MarketCandidateRepository)(nil)
	_ marketapp.RunRepository       = (*MarketRunRepository)(nil)
)
