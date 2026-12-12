package adapter

import (
	"context"
	"path/filepath"
	"testing"

	marketapp "xianyu-go/internal/application/market"
	"xianyu-go/internal/db"
)

// marketAdapterFixture 汇总市场四个窄适配器与测试数据库句柄。
type marketAdapterFixture struct {
	// listings 是商品适配器。
	listings *MarketListingRepository
	// candidates 是候选适配器。
	candidates *MarketCandidateRepository
	// runs 是运行记录适配器。
	runs *MarketRunRepository
	// settings 是设置适配器。
	settings *MarketSettingsRepository
	// store 是测试数据库仓储聚合。
	store *db.Store
	// userID 是种子用户主键。
	userID int64
}

// newMarketAdapterFixture 打开临时 SQLite 并组装市场四个窄适配器。
func newMarketAdapterFixture(t *testing.T) marketAdapterFixture {
	t.Helper()
	// ctx 用于打开数据库与种子写入。
	ctx := context.Background()
	// database、dialect、openErr 是临时数据库实例、方言与打开失败原因。
	database, dialect, openErr := db.Open(ctx, filepath.Join(t.TempDir(), "market-adapters.db"))
	if openErr != nil {
		t.Fatalf("打开数据库失败: %v", openErr)
	}
	t.Cleanup(func() { database.Close() })
	// store 是测试数据库上的仓储聚合。
	store := db.NewStore(database, dialect)
	if // ok、err 是用户创建结果。
	ok, err := store.Users.Create(ctx, "market-adapter", "adapter@example.com", "pw"); err != nil || !ok {
		t.Fatalf("创建用户失败: ok=%v err=%v", ok, err)
	}
	// user、err 是种子用户读取结果。
	user, err := store.Users.GetByUsername(ctx, "market-adapter")
	if err != nil || user == nil {
		t.Fatalf("读取用户失败: %v", err)
	}
	return marketAdapterFixture{
		listings:   NewMarketListingRepository(db.NewMarketListingStore(database, dialect)),
		candidates: NewMarketCandidateRepository(db.NewMarketCandidateStore(database, dialect)),
		runs:       NewMarketRunRepository(db.NewMarketScanRunStore(database, dialect)),
		settings:   NewMarketSettingsRepository(db.NewMarketSettingsStore(database, dialect)),
		store:      store,
		userID:     user.ID,
	}
}

// TestMarketRepositoriesRoundTrip 验证四个窄适配器在真实数据库上的读写与字段映射。
func TestMarketRepositoriesRoundTrip(t *testing.T) {
	// fixture 是市场适配器测试夹具。
	fixture := newMarketAdapterFixture(t)
	// ctx 只用于当前测试的适配器调用。
	ctx := context.Background()
	// listing 是待写入的应用层商品。
	listing := marketapp.Listing{
		UserID: fixture.userID, SourceCookieID: "acc1", ItemID: "item-1",
		Title: "课程资料", PriceCents: 9900, CategoryID: "cat-1", Status: "active",
		FirstSeenAt: 1000, LastSeenAt: 1000, Fingerprint: "fp-1", RiskFlagsJSON: "[]",
	}
	// listingID、created、upsertErr 是商品首次写入结果。
	listingID, created, upsertErr := fixture.listings.Upsert(ctx, listing)
	if upsertErr != nil || !created || listingID <= 0 {
		t.Fatalf("首次写入商品失败: id=%d created=%v err=%v", listingID, created, upsertErr)
	}
	listing.PriceCents = 8800
	// updatedID、createdAgain、updateErr 是同键二次写入结果。
	updatedID, createdAgain, updateErr := fixture.listings.Upsert(ctx, listing)
	if updateErr != nil || createdAgain || updatedID != listingID {
		t.Fatalf("二次写入商品应更新同一行: id=%d created=%v err=%v", updatedID, createdAgain, updateErr)
	}
	// byItem、found、byItemErr 是按业务键读取的商品。
	byItem, found, byItemErr := fixture.listings.GetByItem(ctx, fixture.userID, "acc1", "item-1")
	if byItemErr != nil || !found || byItem.PriceCents != 8800 {
		t.Fatalf("按业务键读取商品失败: found=%v price=%d err=%v", found, byItem.PriceCents, byItemErr)
	}
	// byID、byIDFound、byIDErr 是按主键读取的商品。
	byID, byIDFound, byIDErr := fixture.listings.GetByID(ctx, fixture.userID, listingID)
	if byIDErr != nil || !byIDFound || byID.ItemID != "item-1" {
		t.Fatalf("按主键读取商品失败: found=%v item=%q err=%v", byIDFound, byID.ItemID, byIDErr)
	}
	// active、activeErr 是在售商品列表。
	active, activeErr := fixture.listings.ListActive(ctx, fixture.userID, 10)
	if activeErr != nil || len(active) != 1 {
		t.Fatalf("读取在售商品失败: len=%d err=%v", len(active), activeErr)
	}
	if // snapshotErr 是快照写入失败原因。
	snapshotErr := fixture.listings.InsertSnapshot(ctx, listingID, 2000, 8800, 3, "active"); snapshotErr != nil {
		t.Fatalf("写入商品快照失败: %v", snapshotErr)
	}
	// candidateID 是候选写入主键。
	candidateID, candidateErr := fixture.candidates.Upsert(ctx, marketapp.Candidate{
		UserID: fixture.userID, ListingID: listingID, ClusterKey: "cat-1:fp-1",
		ClusterMedianCents: 12000, ClusterSize: 3, Score: 42, ScoreBreakdownJSON: `{}`,
		EstRevenueCents: 11400, EstCostCents: 9900, EstMarginCents: 1500, EstROIBP: 1515,
		Status: "new",
	})
	if candidateErr != nil || candidateID <= 0 {
		t.Fatalf("写入候选失败: id=%d err=%v", candidateID, candidateErr)
	}
	// page、pageErr 是候选分页结果。
	page, pageErr := fixture.candidates.List(ctx, fixture.userID, marketapp.CandidateFilter{Status: "new", Page: 1, PageSize: 20})
	if pageErr != nil || page.Total != 1 || len(page.Items) != 1 || page.Items[0].Score != 42 {
		t.Fatalf("候选分页结果错误: total=%d len=%d err=%v", page.Total, len(page.Items), pageErr)
	}
	// got、gotErr 是单条候选读取结果。
	got, gotErr := fixture.candidates.Get(ctx, fixture.userID, candidateID)
	if gotErr != nil || got.ListingID != listingID || got.ClusterSize != 3 {
		t.Fatalf("读取候选失败: %+v err=%v", got, gotErr)
	}
	if // statusErr 是人工状态更新失败原因。
	statusErr := fixture.candidates.UpdateStatus(ctx, fixture.userID, candidateID, "starred", "关注"); statusErr != nil {
		t.Fatalf("更新候选状态失败: %v", statusErr)
	}
	// peers、peerErr 是同簇候选。
	peers, peerErr := fixture.candidates.ListByCluster(ctx, fixture.userID, "cat-1:fp-1")
	if peerErr != nil || len(peers) != 1 || peers[0].Status != "starred" {
		t.Fatalf("同簇候选读取错误: len=%d err=%v", len(peers), peerErr)
	}
	// runID 是运行记录主键。
	runID, runErr := fixture.runs.Start(ctx, marketapp.ScanRun{
		UserID: fixture.userID, SourceCookieID: "acc1", Kind: "manual", Target: "import", Status: "running", StartedAt: 1000,
	})
	if runErr != nil || runID <= 0 {
		t.Fatalf("创建运行记录失败: id=%d err=%v", runID, runErr)
	}
	if // finishErr 是运行收口失败原因。
	finishErr := fixture.runs.Finish(ctx, runID, "succeeded", "", "", 2, 1, 1); finishErr != nil {
		t.Fatalf("收口运行记录失败: %v", finishErr)
	}
	// runs、runsErr 是最近的运行记录。
	runs, runsErr := fixture.runs.List(ctx, fixture.userID, 10)
	if runsErr != nil || len(runs) != 1 || runs[0].Status != "succeeded" {
		t.Fatalf("读取运行记录失败: len=%d err=%v", len(runs), runsErr)
	}
}

// TestMarketSettingsRepositoryMissingReturnsFalse 验证未配置设置被映射为 found=false。
func TestMarketSettingsRepositoryMissingReturnsFalse(t *testing.T) {
	// fixture 是市场适配器测试夹具。
	fixture := newMarketAdapterFixture(t)
	// _, found、err 是缺失设置的读取结果。
	_, found, err := fixture.settings.Get(context.Background(), fixture.userID)
	if err != nil || found {
		t.Fatalf("缺失设置不应命中或报错: found=%v err=%v", found, err)
	}
}

// TestMarketRepositoriesPropagateClosedDatabaseErrors 验证数据库关闭后适配器返回错误。
func TestMarketRepositoriesPropagateClosedDatabaseErrors(t *testing.T) {
	// fixture 是市场适配器测试夹具。
	fixture := newMarketAdapterFixture(t)
	// ctx 只用于关闭连接后的错误返回调用。
	ctx := context.Background()
	if // closeErr 是主动关闭测试连接的失败原因。
	closeErr := fixture.store.DB.Close(); closeErr != nil {
		t.Fatalf("关闭测试数据库失败: %v", closeErr)
	}
	// listingUpsertErr 是连接关闭后商品写入的错误。
	_, _, listingUpsertErr := fixture.listings.Upsert(ctx, marketapp.Listing{UserID: fixture.userID, ItemID: "closed"})
	// listingByItemErr 是连接关闭后按业务键读取商品的错误。
	_, _, listingByItemErr := fixture.listings.GetByItem(ctx, fixture.userID, "acc1", "closed")
	// listingByIDErr 是连接关闭后按主键读取商品的错误。
	_, _, listingByIDErr := fixture.listings.GetByID(ctx, fixture.userID, 1)
	// listingListErr 是连接关闭后读取在售商品的错误。
	_, listingListErr := fixture.listings.ListActive(ctx, fixture.userID, 10)
	// listingSnapshotErr 是连接关闭后写入快照的错误。
	listingSnapshotErr := fixture.listings.InsertSnapshot(ctx, 1, 1, 1, 0, "active")
	// candidateUpsertErr 是连接关闭后候选写入的错误。
	_, candidateUpsertErr := fixture.candidates.Upsert(ctx, marketapp.Candidate{UserID: fixture.userID, ListingID: 1})
	// candidateListErr 是连接关闭后候选分页的错误。
	_, candidateListErr := fixture.candidates.List(ctx, fixture.userID, marketapp.CandidateFilter{Page: 1, PageSize: 20})
	// candidateGetErr 是连接关闭后候选读取的错误。
	_, candidateGetErr := fixture.candidates.Get(ctx, fixture.userID, 1)
	// candidateStatusErr 是连接关闭后候选状态更新的错误。
	candidateStatusErr := fixture.candidates.UpdateStatus(ctx, fixture.userID, 1, "ignored", "")
	// candidateClusterErr 是连接关闭后同簇读取的错误。
	_, candidateClusterErr := fixture.candidates.ListByCluster(ctx, fixture.userID, "cluster")
	// runStartErr 是连接关闭后运行创建的错误。
	_, runStartErr := fixture.runs.Start(ctx, marketapp.ScanRun{UserID: fixture.userID, Kind: "manual"})
	// runFinishErr 是连接关闭后运行收口的错误。
	runFinishErr := fixture.runs.Finish(ctx, 1, "succeeded", "", "", 0, 0, 0)
	// runListErr 是连接关闭后运行列表的错误。
	_, runListErr := fixture.runs.List(ctx, fixture.userID, 10)
	// settingsGetErr 是连接关闭后设置读取的错误。
	_, _, settingsGetErr := fixture.settings.Get(ctx, fixture.userID)
	// settingsUpsertErr 是连接关闭后设置写入的错误。
	settingsUpsertErr := fixture.settings.Upsert(ctx, marketapp.Settings{UserID: fixture.userID})
	// settingsIncrementErr 是连接关闭后额度消耗的错误。
	_, _, settingsIncrementErr := fixture.settings.IncrementDailyRequests(ctx, fixture.userID, "2026-12-12", 1, 200)
	// checks 是每个适配器方法在连接关闭后的错误返回断言。
	checks := []struct {
		// name 是当前断言的稳定名称。
		name string
		// err 是适配器方法返回的错误。
		err error
	}{
		{name: "listing-upsert", err: listingUpsertErr},
		{name: "listing-get-by-item", err: listingByItemErr},
		{name: "listing-get-by-id", err: listingByIDErr},
		{name: "listing-list-active", err: listingListErr},
		{name: "listing-insert-snapshot", err: listingSnapshotErr},
		{name: "candidate-upsert", err: candidateUpsertErr},
		{name: "candidate-list", err: candidateListErr},
		{name: "candidate-get", err: candidateGetErr},
		{name: "candidate-update-status", err: candidateStatusErr},
		{name: "candidate-list-by-cluster", err: candidateClusterErr},
		{name: "run-start", err: runStartErr},
		{name: "run-finish", err: runFinishErr},
		{name: "run-list", err: runListErr},
		{name: "settings-get", err: settingsGetErr},
		{name: "settings-upsert", err: settingsUpsertErr},
		{name: "settings-increment", err: settingsIncrementErr},
	}
	// check 是当前待断言的适配器错误返回。
	for _, check := range checks {
		if check.err == nil {
			t.Fatalf("%s 在连接关闭后应返回错误", check.name)
		}
	}
}
