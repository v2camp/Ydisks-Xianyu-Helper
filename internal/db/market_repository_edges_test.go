package db

import (
	"context"
	"errors"
	"testing"
)

// TestMarketListingUpsertAppliesDefaults 验证商品写入的列默认值与时间兜底。
func TestMarketListingUpsertAppliesDefaults(t *testing.T) {
	// target 是当前遍历到的数据库方言测试目标。
	for _, target := range allTestTargets(t) {
		t.Run(target.name, func(t *testing.T) {
			defer target.cleanup()
			// ctx 只用于当前测试的仓储调用。
			ctx := context.Background()
			// userID 是商品归属用户。
			userID, _ := seedAccount(t, target.store)
			// store 是当前方言下的商品仓储。
			store := NewMarketListingStore(target.store.DB, target.dialect)
			// id 是写入商品的主键。
			id, created, err := store.Upsert(ctx, MarketListing{
				UserID: userID, SourceCookieID: "acc1", ItemID: "item-defaults",
			})
			if err != nil || !created || id <= 0 {
				t.Fatalf("写入商品失败: id=%d created=%v err=%v", id, created, err)
			}
			// got、found、getErr 是读回的商品。
			got, found, getErr := store.GetByItem(ctx, userID, "acc1", "item-defaults")
			if getErr != nil || !found {
				t.Fatalf("读取商品失败: found=%v err=%v", found, getErr)
			}
			if got.Status != "active" || got.SellerKind != "unknown" || got.RiskFlagsJSON != "[]" {
				t.Fatalf("列默认值未生效: %+v", got)
			}
			if got.FirstSeenAt <= 0 || got.LastSeenAt != got.FirstSeenAt {
				t.Fatalf("观测时间兜底错误: first=%d last=%d", got.FirstSeenAt, got.LastSeenAt)
			}
		})
	}
}

// TestMarketListingLookupsReturnNotFound 验证不存在商品的读取返回 found=false。
func TestMarketListingLookupsReturnNotFound(t *testing.T) {
	// target 是当前遍历到的数据库方言测试目标。
	for _, target := range allTestTargets(t) {
		t.Run(target.name, func(t *testing.T) {
			defer target.cleanup()
			// ctx 只用于当前测试的仓储调用。
			ctx := context.Background()
			// userID 是查询使用的用户。
			userID, _ := seedAccount(t, target.store)
			// store 是当前方言下的商品仓储。
			store := NewMarketListingStore(target.store.DB, target.dialect)
			// _, byItemFound、byItemErr 是按业务键读取缺失商品的结果。
			_, byItemFound, byItemErr := store.GetByItem(ctx, userID, "acc1", "missing-item")
			if byItemErr != nil || byItemFound {
				t.Fatalf("缺失商品不应命中或报错: found=%v err=%v", byItemFound, byItemErr)
			}
			// _, byIDFound、byIDErr 是按主键读取缺失商品的结果。
			_, byIDFound, byIDErr := store.GetByID(ctx, userID, 999999)
			if byIDErr != nil || byIDFound {
				t.Fatalf("缺失主键不应命中或报错: found=%v err=%v", byIDFound, byIDErr)
			}
		})
	}
}

// TestMarketListingListActiveFiltersAndClampsLimit 验证在售过滤与上限归一。
func TestMarketListingListActiveFiltersAndClampsLimit(t *testing.T) {
	// target 是当前遍历到的数据库方言测试目标。
	for _, target := range allTestTargets(t) {
		t.Run(target.name, func(t *testing.T) {
			defer target.cleanup()
			// ctx 只用于当前测试的仓储调用。
			ctx := context.Background()
			// userID 是商品归属用户。
			userID, _ := seedAccount(t, target.store)
			// store 是当前方言下的商品仓储。
			store := NewMarketListingStore(target.store.DB, target.dialect)
			// seed 是当前待写入的商品键、状态与观测时间。
			seed := []struct {
				itemID   string
				status   string
				lastSeen int64
			}{
				{itemID: "active-new", status: "active", lastSeen: 300},
				{itemID: "active-old", status: "active", lastSeen: 100},
				{itemID: "gone-item", status: "gone", lastSeen: 200},
			}
			// row 是当前待写入的商品种子。
			for _, row := range seed {
				if // _, _, err 是写入结果与失败原因。
				_, _, err := store.Upsert(ctx, MarketListing{
					UserID: userID, SourceCookieID: "acc1", ItemID: row.itemID,
					Status: row.status, LastSeenAt: row.lastSeen,
				}); err != nil {
					t.Fatalf("写入商品 %s 失败: %v", row.itemID, err)
				}
			}
			// all、err 是默认上限下的在售商品。
			all, err := store.ListActive(ctx, userID, 0)
			if err != nil || len(all) != 2 {
				t.Fatalf("默认上限应返回 2 条在售商品: len=%d err=%v", len(all), err)
			}
			if all[0].ItemID != "active-new" || all[1].ItemID != "active-old" {
				t.Fatalf("在售商品应按最近观测倒序: %+v", all)
			}
			// clamped、clampErr 是超过上限的 limit 归一结果。
			clamped, clampErr := store.ListActive(ctx, userID, 501)
			if clampErr != nil || len(clamped) != 2 {
				t.Fatalf("超上限 limit 应归一到 500: len=%d err=%v", len(clamped), clampErr)
			}
			// limited、limitErr 是小 limit 的截断结果。
			limited, limitErr := store.ListActive(ctx, userID, 1)
			if limitErr != nil || len(limited) != 1 {
				t.Fatalf("limit=1 应只返回 1 条: len=%d err=%v", len(limited), limitErr)
			}
		})
	}
}

// TestMarketListingInsertSnapshotDefaultStatus 验证快照状态缺省为 active。
func TestMarketListingInsertSnapshotDefaultStatus(t *testing.T) {
	// target 是当前遍历到的数据库方言测试目标。
	for _, target := range allTestTargets(t) {
		t.Run(target.name, func(t *testing.T) {
			defer target.cleanup()
			// ctx 只用于当前测试的仓储调用。
			ctx := context.Background()
			// userID 是商品归属用户。
			userID, _ := seedAccount(t, target.store)
			// store 是当前方言下的商品仓储。
			store := NewMarketListingStore(target.store.DB, target.dialect)
			// listingID 是快照关联的商品主键。
			listingID, _, err := store.Upsert(ctx, MarketListing{
				UserID: userID, SourceCookieID: "acc1", ItemID: "item-snapshot-default",
			})
			if err != nil {
				t.Fatalf("写入商品失败: %v", err)
			}
			if // snapshotErr 是快照写入失败原因。
			snapshotErr := store.InsertSnapshot(ctx, listingID, 1000, 500, 0, ""); snapshotErr != nil {
				t.Fatalf("写入快照失败: %v", snapshotErr)
			}
			// status 是落库的快照状态。
			var status string
			if // scanErr 是读取快照状态失败原因。
			scanErr := target.store.DB.QueryRowContext(ctx,
				`SELECT status FROM market_listing_snapshots WHERE listing_id = ?`, listingID).Scan(&status); scanErr != nil {
				t.Fatalf("读取快照状态失败: %v", scanErr)
			}
			if status != "active" {
				t.Fatalf("快照状态默认值错误: %s", status)
			}
		})
	}
}

// TestMarketCandidateListDefaultsAndCluster 验证候选分页默认值、同簇读取与人工状态更新。
func TestMarketCandidateListDefaultsAndCluster(t *testing.T) {
	// target 是当前遍历到的数据库方言测试目标。
	for _, target := range allTestTargets(t) {
		t.Run(target.name, func(t *testing.T) {
			defer target.cleanup()
			// ctx 只用于当前测试的仓储调用。
			ctx := context.Background()
			// userID 是候选归属用户。
			userID, _ := seedAccount(t, target.store)
			// listingStore 是当前方言下的商品仓储。
			listingStore := NewMarketListingStore(target.store.DB, target.dialect)
			// candidateStore 是当前方言下的候选仓储。
			candidateStore := NewMarketCandidateStore(target.store.DB, target.dialect)
			// listingID 是候选关联商品主键。
			listingID, _, err := listingStore.Upsert(ctx, MarketListing{
				UserID: userID, SourceCookieID: "acc1", ItemID: "item-cluster",
			})
			if err != nil {
				t.Fatalf("写入商品失败: %v", err)
			}
			// candidateID 是写入的候选主键。
			candidateID, err := candidateStore.Upsert(ctx, MarketCandidate{
				UserID: userID, ListingID: listingID, ClusterKey: "cat-1:fp-1", Score: 30, Status: "new",
			})
			if err != nil {
				t.Fatalf("写入候选失败: %v", err)
			}
			// defaults、defaultErr 是未传分页参数时的归一结果。
			defaults, defaultErr := candidateStore.List(ctx, userID, MarketCandidateFilter{})
			if defaultErr != nil || defaults.Page != 1 || defaults.PageSize != 20 || defaults.Total != 1 {
				t.Fatalf("分页默认值错误: page=%d size=%d total=%d err=%v", defaults.Page, defaults.PageSize, defaults.Total, defaultErr)
			}
			// capped、capErr 是超过上限的 pageSize 归一结果。
			capped, capErr := candidateStore.List(ctx, userID, MarketCandidateFilter{Page: 1, PageSize: 500})
			if capErr != nil || capped.PageSize != 200 {
				t.Fatalf("pageSize 应归一到 200: %d err=%v", capped.PageSize, capErr)
			}
			// peers、peerErr 是同簇候选。
			peers, peerErr := candidateStore.ListByCluster(ctx, userID, "cat-1:fp-1")
			if peerErr != nil || len(peers) != 1 || peers[0].ID != candidateID {
				t.Fatalf("同簇读取错误: len=%d err=%v", len(peers), peerErr)
			}
			if // updateErr 是人工状态更新失败原因。
			updateErr := candidateStore.UpdateStatus(ctx, userID, candidateID, "ignored", "不感兴趣"); updateErr != nil {
				t.Fatalf("更新候选状态失败: %v", updateErr)
			}
			// updated、getErr 是更新后的候选。
			updated, getErr := candidateStore.Get(ctx, userID, candidateID)
			if getErr != nil || updated.Status != "ignored" || updated.Note != "不感兴趣" {
				t.Fatalf("候选状态未更新: %+v err=%v", updated, getErr)
			}
			if // _, missingErr 是读取缺失候选的错误。
			_, missingErr := candidateStore.Get(ctx, userID, 999999); !errors.Is(missingErr, ErrMarketCandidateNotFound) {
				t.Fatalf("缺失候选应返回具名错误: %v", missingErr)
			}
		})
	}
}

// TestMarketScanRunDefaultsAndListClampsLimit 验证运行记录的默认状态与列表上限归一。
func TestMarketScanRunDefaultsAndListClampsLimit(t *testing.T) {
	// target 是当前遍历到的数据库方言测试目标。
	for _, target := range allTestTargets(t) {
		t.Run(target.name, func(t *testing.T) {
			defer target.cleanup()
			// ctx 只用于当前测试的仓储调用。
			ctx := context.Background()
			// userID 是运行记录归属用户。
			userID, _ := seedAccount(t, target.store)
			// store 是当前方言下的运行仓储。
			store := NewMarketScanRunStore(target.store.DB, target.dialect)
			// id 是新建运行主键。
			id, err := store.Start(ctx, MarketScanRun{
				UserID: userID, SourceCookieID: "acc1", Kind: "manual", Target: "import",
			})
			if err != nil || id <= 0 {
				t.Fatalf("创建运行失败: id=%d err=%v", id, err)
			}
			// runs、listErr 是默认上限下的运行记录。
			runs, listErr := store.List(ctx, userID, 0)
			if listErr != nil || len(runs) != 1 {
				t.Fatalf("默认上限读取失败: len=%d err=%v", len(runs), listErr)
			}
			if runs[0].Status != "running" || runs[0].StartedAt <= 0 {
				t.Fatalf("运行默认状态或开始时间错误: %+v", runs[0])
			}
			// capped、capErr 是超过上限的 limit 归一结果。
			capped, capErr := store.List(ctx, userID, 201)
			if capErr != nil || len(capped) != 1 {
				t.Fatalf("超上限 limit 应归一为 50: len=%d err=%v", len(capped), capErr)
			}
		})
	}
}

// TestMarketSettingsStoreReturnsMissing 验证未配置设置时返回 found=false。
func TestMarketSettingsStoreReturnsMissing(t *testing.T) {
	// target 是当前遍历到的数据库方言测试目标。
	for _, target := range allTestTargets(t) {
		t.Run(target.name, func(t *testing.T) {
			defer target.cleanup()
			// ctx 只用于当前测试的仓储调用。
			ctx := context.Background()
			// store 是当前方言下的市场设置仓储。
			store := NewMarketSettingsStore(target.store.DB, target.dialect)
			// _, found、err 是缺失设置的读取结果。
			_, found, err := store.Get(ctx, 999999)
			if err != nil || found {
				t.Fatalf("缺失设置不应命中或报错: found=%v err=%v", found, err)
			}
		})
	}
}

// TestMarketStoresFailOnClosedDatabase 验证数据库关闭后全部仓储方法返回错误而不是 panic。
func TestMarketStoresFailOnClosedDatabase(t *testing.T) {
	// ctx 只用于关闭连接后的错误返回调用。
	ctx := context.Background()
	// target 是单独创建的 SQLite 目标，避免影响其它用例的连接。
	target := sqliteTarget(t)
	defer target.cleanup()
	// userID 是种子用户主键。
	userID, _ := seedAccount(t, target.store)
	// listingStore 是待验证的商品仓储。
	listingStore := NewMarketListingStore(target.store.DB, target.dialect)
	// candidateStore 是待验证的候选仓储。
	candidateStore := NewMarketCandidateStore(target.store.DB, target.dialect)
	// runStore 是待验证的运行记录仓储。
	runStore := NewMarketScanRunStore(target.store.DB, target.dialect)
	// settingsStore 是待验证的设置仓储。
	settingsStore := NewMarketSettingsStore(target.store.DB, target.dialect)
	// closeErr 是主动关闭测试连接的失败原因。
	if closeErr := target.store.DB.Close(); closeErr != nil {
		t.Fatalf("关闭测试数据库失败: %v", closeErr)
	}
	// listingUpsertErr 是连接关闭后商品写入的错误。
	_, _, listingUpsertErr := listingStore.Upsert(ctx, MarketListing{UserID: userID, SourceCookieID: "acc1", ItemID: "closed"})
	// listingByItemErr 是连接关闭后按业务键读取商品的错误。
	_, _, listingByItemErr := listingStore.GetByItem(ctx, userID, "acc1", "closed")
	// listingListErr 是连接关闭后读取在售商品的错误。
	_, listingListErr := listingStore.ListActive(ctx, userID, 10)
	// listingSnapshotErr 是连接关闭后写入快照的错误。
	listingSnapshotErr := listingStore.InsertSnapshot(ctx, 1, 1, 1, 0, "active")
	// candidateUpsertErr 是连接关闭后候选写入的错误。
	_, candidateUpsertErr := candidateStore.Upsert(ctx, MarketCandidate{UserID: userID, ListingID: 1})
	// candidateListErr 是连接关闭后候选分页的错误。
	_, candidateListErr := candidateStore.List(ctx, userID, MarketCandidateFilter{Page: 1, PageSize: 20})
	// candidateGetErr 是连接关闭后候选读取的错误。
	_, candidateGetErr := candidateStore.Get(ctx, userID, 1)
	// candidateStatusErr 是连接关闭后候选状态更新的错误。
	candidateStatusErr := candidateStore.UpdateStatus(ctx, userID, 1, "ignored", "")
	// candidateClusterErr 是连接关闭后同簇读取的错误。
	_, candidateClusterErr := candidateStore.ListByCluster(ctx, userID, "cluster")
	// runStartErr 是连接关闭后运行创建的错误。
	_, runStartErr := runStore.Start(ctx, MarketScanRun{UserID: userID, Kind: "manual"})
	// runFinishErr 是连接关闭后运行收口的错误。
	runFinishErr := runStore.Finish(ctx, 1, "succeeded", "", "", 0, 0, 0)
	// runListErr 是连接关闭后运行列表的错误。
	_, runListErr := runStore.List(ctx, userID, 10)
	// settingsGetErr 是连接关闭后设置读取的错误。
	_, _, settingsGetErr := settingsStore.Get(ctx, userID)
	// settingsUpsertErr 是连接关闭后设置写入的错误。
	settingsUpsertErr := settingsStore.Upsert(ctx, MarketSettings{UserID: userID})
	// settingsIncrementErr 是连接关闭后额度消耗的错误。
	_, _, settingsIncrementErr := settingsStore.IncrementDailyRequests(ctx, userID, "2026-12-12", 1, 200)
	// checks 是每个仓储方法在连接关闭后的错误返回断言。
	checks := []struct {
		// name 是当前断言的稳定名称。
		name string
		// err 是仓储方法返回的错误。
		err error
	}{
		{name: "listing-upsert", err: listingUpsertErr},
		{name: "listing-get-by-item", err: listingByItemErr},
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
	// check 是当前待断言的仓储错误返回。
	for _, check := range checks {
		if check.err == nil {
			t.Fatalf("%s 在连接关闭后应返回错误", check.name)
		}
	}
}

// TestMarketListingUpsertUpdateFailure 验证同键商品的更新分支执行失败会返回错误。
func TestMarketListingUpsertUpdateFailure(t *testing.T) {
	// target 是当前遍历到的数据库方言测试目标。
	for _, target := range allTestTargets(t) {
		t.Run(target.name, func(t *testing.T) {
			defer target.cleanup()
			// ctx 只用于当前测试的仓储调用。
			ctx := context.Background()
			// userID 是商品归属用户。
			userID, _ := seedAccount(t, target.store)
			// store 是当前方言下的商品仓储。
			store := NewMarketListingStore(target.store.DB, target.dialect)
			// listing 是首次写入的商品。
			listing := MarketListing{UserID: userID, SourceCookieID: "acc1", ItemID: "item-update-failure"}
			if // _, _, err 是首次写入结果与失败原因。
			_, _, err := store.Upsert(ctx, listing); err != nil {
				t.Fatalf("首次写入失败: %v", err)
			}
			// triggerErr 是安装更新失败触发器的原因；PostgreSQL 语法不同，跳过该分支。
			if triggerErr := installUpdateFailureTrigger(ctx, target); triggerErr != nil {
				t.Skipf("当前方言无法安装更新失败触发器: %v", triggerErr)
			}
			listing.Title = "更新失败"
			// _, _, updateErr 是同键二次写入的失败结果。
			_, _, updateErr := store.Upsert(ctx, listing)
			if updateErr == nil {
				t.Fatalf("更新分支应返回触发器错误")
			}
		})
	}
}

// installUpdateFailureTrigger 在 SQLite 目标上禁止 market_listings 更新，用于覆盖更新失败分支。
func installUpdateFailureTrigger(ctx context.Context, target testTarget) error {
	if target.dialect != DialectSQLite {
		return errors.New("仅 SQLite 支持测试触发器")
	}
	// _, err 是触发器创建结果与失败原因。
	_, err := target.store.DB.ExecContext(ctx, `CREATE TRIGGER market_listings_block_update
BEFORE UPDATE ON market_listings BEGIN SELECT RAISE(ABORT, 'blocked'); END`)
	return err
}
