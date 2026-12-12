package db

import (
	"context"
	"testing"
)

// TestMarketStoresRejectMalformedRows 验证扫描失败时仓储返回错误而不是部分结果。
// SQLite 允许把文本写入整数列，因此可以构造真实驱动层面的扫描错误。
func TestMarketStoresRejectMalformedRows(t *testing.T) {
	// target 是当前遍历到的数据库方言测试目标。
	for _, target := range allTestTargets(t) {
		t.Run(target.name, func(t *testing.T) {
			if target.dialect != DialectSQLite {
				t.Skip("只有 SQLite 动态类型允许写入错类型文本")
			}
			defer target.cleanup()
			// ctx 只用于当前测试的仓储调用。
			ctx := context.Background()
			// userID 是数据归属用户。
			userID, _ := seedAccount(t, target.store)
			// listingStore 是当前方言下的商品仓储。
			listingStore := NewMarketListingStore(target.store.DB, target.dialect)
			// candidateStore 是当前方言下的候选仓储。
			candidateStore := NewMarketCandidateStore(target.store.DB, target.dialect)
			// runStore 是当前方言下的运行仓储。
			runStore := NewMarketScanRunStore(target.store.DB, target.dialect)
			// badListingID 是故意写入非法价格的商品主键。
			badListingID, listingErr := insertMalformedMarketListing(ctx, target, userID)
			if listingErr != nil {
				t.Fatalf("写入非法商品失败: %v", listingErr)
			}
			if // _, _, byIDErr 是按主键读取非法商品的错误。
			_, _, byIDErr := listingStore.GetByID(ctx, userID, badListingID); byIDErr == nil {
				t.Fatalf("非法商品应按主键读取失败")
			}
			if // _, listErr 是在售列表读取非法商品的错误。
			_, listErr := listingStore.ListActive(ctx, userID, 10); listErr == nil {
				t.Fatalf("非法商品应让在售列表扫描失败")
			}
			if // malformedCandidateErr 是写入非法候选的失败原因。
			malformedCandidateErr := insertMalformedMarketCandidate(ctx, target, userID, badListingID); malformedCandidateErr != nil {
				t.Fatalf("写入非法候选失败: %v", malformedCandidateErr)
			}
			if // _, candidateListErr 是候选分页扫描失败错误。
			_, candidateListErr := candidateStore.List(ctx, userID, MarketCandidateFilter{Page: 1, PageSize: 20}); candidateListErr == nil {
				t.Fatalf("非法候选应让分页扫描失败")
			}
			if // _, clusterErr 是同簇读取扫描失败错误。
			_, clusterErr := candidateStore.ListByCluster(ctx, userID, "bad-cluster"); clusterErr == nil {
				t.Fatalf("非法候选应让同簇读取失败")
			}
			if // malformedRunErr 是写入非法运行记录的失败原因。
			malformedRunErr := insertMalformedMarketRun(ctx, target, userID); malformedRunErr != nil {
				t.Fatalf("写入非法运行记录失败: %v", malformedRunErr)
			}
			if // _, runListErr 是运行列表扫描失败错误。
			_, runListErr := runStore.List(ctx, userID, 10); runListErr == nil {
				t.Fatalf("非法运行记录应让列表扫描失败")
			}
		})
	}
}

// insertMalformedMarketListing 写入价格列含文本的商品行并返回主键。
func insertMalformedMarketListing(ctx context.Context, target testTarget, userID int64) (int64, error) {
	// _, err 是插入结果与失败原因。
	_, err := target.store.DB.ExecContext(ctx, `INSERT INTO market_listings
(user_id, source_cookie_id, item_id, title, price_cents, status) VALUES (?, 'acc1', 'bad-item', '坏行', 'abc', 'active')`, userID)
	if err != nil {
		return 0, err
	}
	// id 是刚写入商品的主键。
	var id int64
	if // scanErr 是读取主键的失败原因。
	scanErr := target.store.DB.QueryRowContext(ctx,
		`SELECT id FROM market_listings WHERE user_id = ? AND item_id = 'bad-item'`, userID).Scan(&id); scanErr != nil {
		return 0, scanErr
	}
	return id, nil
}

// insertMalformedMarketCandidate 写入分数字段含文本的候选行。
func insertMalformedMarketCandidate(ctx context.Context, target testTarget, userID, listingID int64) error {
	// _, err 是插入结果与失败原因。
	_, err := target.store.DB.ExecContext(ctx, `INSERT INTO market_candidates
(user_id, listing_id, cluster_key, score, status) VALUES (?, ?, 'bad-cluster', 'abc', 'new')`, userID, listingID)
	return err
}

// insertMalformedMarketRun 写入计数列含文本的运行记录。
func insertMalformedMarketRun(ctx context.Context, target testTarget, userID int64) error {
	// _, err 是插入结果与失败原因。
	_, err := target.store.DB.ExecContext(ctx, `INSERT INTO market_scan_runs
(user_id, kind, status, scanned_count) VALUES (?, 'manual', 'succeeded', 'abc')`, userID)
	return err
}

// TestMarketSettingsIncrementWithoutSettingsRow 验证用户没有设置行时额度消耗返回 ok=false。
func TestMarketSettingsIncrementWithoutSettingsRow(t *testing.T) {
	// target 是当前遍历到的数据库方言测试目标。
	for _, target := range allTestTargets(t) {
		t.Run(target.name, func(t *testing.T) {
			defer target.cleanup()
			// ctx 只用于当前测试的仓储调用。
			ctx := context.Background()
			// userID 是未配置设置的用户。
			userID, _ := seedAccount(t, target.store)
			// store 是当前方言下的市场设置仓储。
			store := NewMarketSettingsStore(target.store.DB, target.dialect)
			// used、ok、err 是无设置行时的额度消耗结果。
			used, ok, err := store.IncrementDailyRequests(ctx, userID, "2026-12-12", 1, 200)
			if err != nil || ok || used != 0 {
				t.Fatalf("无设置行应返回 ok=false 且无错误: used=%d ok=%v err=%v", used, ok, err)
			}
		})
	}
}

// TestMarketSettingsIncrementClampsNegativeDelta 验证负数增量被收敛为 0。
func TestMarketSettingsIncrementClampsNegativeDelta(t *testing.T) {
	// target 是当前遍历到的数据库方言测试目标。
	for _, target := range allTestTargets(t) {
		t.Run(target.name, func(t *testing.T) {
			defer target.cleanup()
			// ctx 只用于当前测试的仓储调用。
			ctx := context.Background()
			// userID 是设置归属用户。
			userID, _ := seedAccount(t, target.store)
			// store 是当前方言下的市场设置仓储。
			store := NewMarketSettingsStore(target.store.DB, target.dialect)
			if // upsertErr 是预置设置失败原因。
			upsertErr := store.Upsert(ctx, MarketSettings{
				UserID: userID, DailyRequestDate: "2026-12-12", DailyRequestCount: 3, DailyRequestBudget: 200,
			}); upsertErr != nil {
				t.Fatalf("预置设置失败: %v", upsertErr)
			}
			// used、ok、err 是负增量被收敛后的计数。
			used, ok, err := store.IncrementDailyRequests(ctx, userID, "2026-12-12", -5, 200)
			if err != nil || !ok || used != 3 {
				t.Fatalf("负增量应保持不变: used=%d ok=%v err=%v", used, ok, err)
			}
		})
	}
}
