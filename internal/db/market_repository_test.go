package db

import (
	"context"
	"errors"
	"testing"
)

// seedMarketUser 创建指定用户名的普通用户并返回主键，供跨用户隔离测试使用。
func seedMarketUser(t *testing.T, store *Store, username string) int64 {
	t.Helper()
	// ctx 只用于当前测试的种子写入。
	ctx := context.Background()
	if // ok、err 是用户创建结果与失败原因。
	ok, err := store.Users.Create(ctx, username, username+"@example.com", "pw"); err != nil || !ok {
		t.Fatalf("创建用户 %s 失败: ok=%v err=%v", username, ok, err)
	}
	// user、err 是读回的用户与失败原因。
	user, err := store.Users.GetByUsername(ctx, username)
	if err != nil || user == nil {
		t.Fatalf("读取用户 %s 失败: %v", username, err)
	}
	return user.ID
}

// TestMarketListingUpsertCreatesThenUpdates 验证商品首次写入与后续更新语义。
func TestMarketListingUpsertCreatesThenUpdates(t *testing.T) {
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
			// first 是首次写入的商品事实。
			first := MarketListing{
				UserID: userID, SourceCookieID: "acc1", ItemID: "item-1",
				Title: "某课程", PriceCents: 1000, CategoryID: "cat-1",
				Fingerprint: "fp-1", FirstSeenAt: 111, LastSeenAt: 111, Status: "active",
			}
			// id、created、err 是首次写入结果。
			id, created, err := store.Upsert(ctx, first)
			if err != nil || !created || id <= 0 {
				t.Fatalf("首次写入失败: id=%d created=%v err=%v", id, created, err)
			}
			// second 是价格变化后的同键商品；FirstSeenAt 被故意改脏以验证不被覆盖。
			second := first
			second.PriceCents = 800
			second.LastSeenAt = 222
			second.FirstSeenAt = 999
			// secondID、createdAgain、updateErr 是二次写入结果。
			secondID, createdAgain, updateErr := store.Upsert(ctx, second)
			if updateErr != nil || createdAgain || secondID != id {
				t.Fatalf("二次写入应更新同一行: id=%d created=%v err=%v", secondID, createdAgain, updateErr)
			}
			// got、found、getErr 是读回结果。
			got, found, getErr := store.GetByItem(ctx, userID, "acc1", "item-1")
			if getErr != nil || !found {
				t.Fatalf("读取商品失败: found=%v err=%v", found, getErr)
			}
			if got.PriceCents != 800 || got.LastSeenAt != 222 {
				t.Fatalf("可变字段未更新: %+v", got)
			}
			if got.FirstSeenAt != 111 {
				t.Fatalf("FirstSeenAt 不应被覆盖: %d", got.FirstSeenAt)
			}
		})
	}
}

// TestMarketListingGetByItemIsUserScoped 验证跨用户查询同一商品不可见。
func TestMarketListingGetByItemIsUserScoped(t *testing.T) {
	// target 是当前遍历到的数据库方言测试目标。
	for _, target := range allTestTargets(t) {
		t.Run(target.name, func(t *testing.T) {
			defer target.cleanup()
			// ctx 只用于当前测试的仓储调用。
			ctx := context.Background()
			// ownerID 是商品归属用户；otherID 是另一个用户。
			ownerID, _ := seedAccount(t, target.store)
			// otherID 是与该商品无关的另一个用户主键。
			otherID := seedMarketUser(t, target.store, "market-other")
			// store 是当前方言下的商品仓储。
			store := NewMarketListingStore(target.store.DB, target.dialect)
			if // _, _, err 是写入结果与失败原因。
			_, _, err := store.Upsert(ctx, MarketListing{
				UserID: ownerID, SourceCookieID: "acc1", ItemID: "item-scoped", Status: "active",
			}); err != nil {
				t.Fatalf("写入商品失败: %v", err)
			}
			// got、found、err 是他人视角的查询结果。
			got, found, err := store.GetByItem(ctx, otherID, "acc1", "item-scoped")
			if err != nil {
				t.Fatalf("跨用户查询不应报错: %v", err)
			}
			if found || got.ID != 0 {
				t.Fatalf("跨用户不应读到商品: %+v", got)
			}
		})
	}
}

// TestMarketListingGetByIDIsUserScoped 验证按主键读取商品同样受用户隔离。
func TestMarketListingGetByIDIsUserScoped(t *testing.T) {
	// target 是当前遍历到的数据库方言测试目标。
	for _, target := range allTestTargets(t) {
		t.Run(target.name, func(t *testing.T) {
			defer target.cleanup()
			// ctx 只用于当前测试的仓储调用。
			ctx := context.Background()
			// ownerID 是商品归属用户；otherID 是另一个用户。
			ownerID, _ := seedAccount(t, target.store)
			// otherID 是与该商品无关的另一个用户主键。
			otherID := seedMarketUser(t, target.store, "market-other")
			// store 是当前方言下的商品仓储。
			store := NewMarketListingStore(target.store.DB, target.dialect)
			// id 是商品主键。
			id, _, err := store.Upsert(ctx, MarketListing{
				UserID: ownerID, SourceCookieID: "acc1", ItemID: "item-by-id", Status: "active",
			})
			if err != nil {
				t.Fatalf("写入商品失败: %v", err)
			}
			// got、found、err 是归属用户视角的读取结果。
			got, found, err := store.GetByID(ctx, ownerID, id)
			if err != nil || !found || got.ItemID != "item-by-id" {
				t.Fatalf("归属用户应读到商品: found=%v item=%q err=%v", found, got.ItemID, err)
			}
			// foreign、foreignFound、foreignErr 是他人视角的读取结果。
			foreign, foreignFound, foreignErr := store.GetByID(ctx, otherID, id)
			if foreignErr != nil {
				t.Fatalf("跨用户查询不应报错: %v", foreignErr)
			}
			if foreignFound || foreign.ID != 0 {
				t.Fatalf("跨用户不应读到商品: %+v", foreign)
			}
		})
	}
}

// TestMarketListingInsertSnapshotAppendsRows 验证快照按观测追加而非覆盖。
func TestMarketListingInsertSnapshotAppendsRows(t *testing.T) {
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
			// id 是商品主键。
			id, _, err := store.Upsert(ctx, MarketListing{
				UserID: userID, SourceCookieID: "acc1", ItemID: "item-snap", Status: "active",
			})
			if err != nil {
				t.Fatalf("写入商品失败: %v", err)
			}
			// err 是写入首条快照失败的原因。
			if err := store.InsertSnapshot(ctx, id, 1001, 1000, 1, "active"); err != nil {
				t.Fatalf("写入首条快照失败: %v", err)
			}
			// err 是写入第二条快照失败的原因。
			if err := store.InsertSnapshot(ctx, id, 1002, 900, 2, "active"); err != nil {
				t.Fatalf("写入第二条快照失败: %v", err)
			}
			// count 是快照行数。
			var count int
			// err 是统计快照行数失败的原因。
			if err := target.store.DB.QueryRowContext(ctx,
				`SELECT COUNT(*) FROM market_listing_snapshots WHERE listing_id = ?`, id).Scan(&count); err != nil {
				t.Fatalf("统计快照失败: %v", err)
			}
			if count != 2 {
				t.Fatalf("快照应追加为 2 行，实际 %d", count)
			}
		})
	}
}

// TestMarketCandidateUpsertIsUniquePerListing 验证同一商品只保留一条候选，且人工状态不被重算覆盖。
func TestMarketCandidateUpsertIsUniquePerListing(t *testing.T) {
	// target 是当前遍历到的数据库方言测试目标。
	for _, target := range allTestTargets(t) {
		t.Run(target.name, func(t *testing.T) {
			defer target.cleanup()
			// ctx 只用于当前测试的仓储调用。
			ctx := context.Background()
			// userID 是候选归属用户。
			userID, _ := seedAccount(t, target.store)
			// listingStore 与 candidateStore 是当前方言下的两个仓储。
			listingStore := NewMarketListingStore(target.store.DB, target.dialect)
			// candidateStore 是当前方言下的候选仓储。
			candidateStore := NewMarketCandidateStore(target.store.DB, target.dialect)
			// listingID 是候选关联的商品主键。
			listingID, _, err := listingStore.Upsert(ctx, MarketListing{
				UserID: userID, SourceCookieID: "acc1", ItemID: "item-cand", Status: "active",
			})
			if err != nil {
				t.Fatalf("写入商品失败: %v", err)
			}
			// candidate 是首次写入的候选，状态被人工标为关注。
			candidate := MarketCandidate{
				UserID: userID, ListingID: listingID, ClusterKey: "cat-1:fp-1",
				ClusterMedianCents: 1000, ClusterSize: 3, Score: 50,
				ScoreBreakdownJSON: `{"Total":50}`, Status: "starred", Note: "人工关注",
			}
			// firstID、err 是首次写入结果。
			firstID, err := candidateStore.Upsert(ctx, candidate)
			if err != nil || firstID <= 0 {
				t.Fatalf("首次写入候选失败: id=%d err=%v", firstID, err)
			}
			// 重算写入：分数变化但人工状态为 new，库内应保留 starred。
			candidate.Score = 70
			candidate.Status = "new"
			candidate.Note = ""
			// secondID、err 是重算写入结果。
			secondID, err := candidateStore.Upsert(ctx, candidate)
			if err != nil || secondID != firstID {
				t.Fatalf("重算应更新同一候选: id=%d err=%v", secondID, err)
			}
			// got、err 是读回结果。
			got, err := candidateStore.Get(ctx, userID, firstID)
			if err != nil {
				t.Fatalf("读取候选失败: %v", err)
			}
			if got.Score != 70 {
				t.Fatalf("分数未重算: %d", got.Score)
			}
			if got.Status != "starred" || got.Note != "人工关注" {
				t.Fatalf("人工状态与备注不应被重算覆盖: %+v", got)
			}
			// count 是候选行数。
			var count int
			// err 是统计候选行数失败的原因。
			if err := target.store.DB.QueryRowContext(ctx,
				`SELECT COUNT(*) FROM market_candidates WHERE listing_id = ?`, listingID).Scan(&count); err != nil {
				t.Fatalf("统计候选失败: %v", err)
			}
			if count != 1 {
				t.Fatalf("同一商品应只有 1 条候选，实际 %d", count)
			}
		})
	}
}

// TestMarketCandidateListFiltersAndPaginates 验证候选按状态与最低分过滤并正确分页。
func TestMarketCandidateListFiltersAndPaginates(t *testing.T) {
	// target 是当前遍历到的数据库方言测试目标。
	for _, target := range allTestTargets(t) {
		t.Run(target.name, func(t *testing.T) {
			defer target.cleanup()
			// ctx 只用于当前测试的仓储调用。
			ctx := context.Background()
			// userID 是候选归属用户。
			userID, _ := seedAccount(t, target.store)
			// listingStore 与 candidateStore 是当前方言下的两个仓储。
			listingStore := NewMarketListingStore(target.store.DB, target.dialect)
			// candidateStore 是当前方言下的候选仓储。
			candidateStore := NewMarketCandidateStore(target.store.DB, target.dialect)
			// cases 依次是三条候选的商品键、分数与状态。
			cases := []struct {
				itemID string
				score  int
				status string
			}{
				{itemID: "item-a", score: 10, status: "new"},
				{itemID: "item-b", score: 50, status: "starred"},
				{itemID: "item-c", score: 90, status: "new"},
			}
			// item 是当前待写入的三条候选之一。
			for _, item := range cases {
				// listingID 是当前候选关联商品主键。
				listingID, _, err := listingStore.Upsert(ctx, MarketListing{
					UserID: userID, SourceCookieID: "acc1", ItemID: item.itemID, Status: "active",
				})
				if err != nil {
					t.Fatalf("写入商品 %s 失败: %v", item.itemID, err)
				}
				if // _, err 是候选写入结果与失败原因。
				_, err := candidateStore.Upsert(ctx, MarketCandidate{
					UserID: userID, ListingID: listingID, Score: item.score, Status: item.status,
				}); err != nil {
					t.Fatalf("写入候选 %s 失败: %v", item.itemID, err)
				}
			}
			// page 是只看 new 状态、最低分 0、每页 1 条的第一页。
			page, err := candidateStore.List(ctx, userID, MarketCandidateFilter{
				Status: "new", MinScore: 0, Page: 1, PageSize: 1,
			})
			if err != nil {
				t.Fatalf("分页查询失败: %v", err)
			}
			if page.Total != 2 || len(page.Items) != 1 {
				t.Fatalf("new 状态应有 2 条、当前页 1 条: total=%d items=%d", page.Total, len(page.Items))
			}
			if page.Items[0].Score != 90 {
				t.Fatalf("应按分数倒序返回最高分: %+v", page.Items[0])
			}
			// high 是最低分 40 的过滤结果。
			high, err := candidateStore.List(ctx, userID, MarketCandidateFilter{MinScore: 40, Page: 1, PageSize: 20})
			if err != nil {
				t.Fatalf("最低分过滤失败: %v", err)
			}
			if high.Total != 2 {
				t.Fatalf("最低分 40 应命中 2 条，实际 %d", high.Total)
			}
		})
	}
}

// TestMarketCandidateUpdateStatusRejectsOtherUser 验证跨用户更新候选返回具名错误。
func TestMarketCandidateUpdateStatusRejectsOtherUser(t *testing.T) {
	// target 是当前遍历到的数据库方言测试目标。
	for _, target := range allTestTargets(t) {
		t.Run(target.name, func(t *testing.T) {
			defer target.cleanup()
			// ctx 只用于当前测试的仓储调用。
			ctx := context.Background()
			// ownerID 是候选归属用户；otherID 是另一个用户。
			ownerID, _ := seedAccount(t, target.store)
			// otherID 是与该候选无关的另一个用户主键。
			otherID := seedMarketUser(t, target.store, "market-other")
			// listingStore 与 candidateStore 是当前方言下的两个仓储。
			listingStore := NewMarketListingStore(target.store.DB, target.dialect)
			// candidateStore 是当前方言下的候选仓储。
			candidateStore := NewMarketCandidateStore(target.store.DB, target.dialect)
			// listingID 是候选关联商品主键。
			listingID, _, err := listingStore.Upsert(ctx, MarketListing{
				UserID: ownerID, SourceCookieID: "acc1", ItemID: "item-update", Status: "active",
			})
			if err != nil {
				t.Fatalf("写入商品失败: %v", err)
			}
			// candidateID 是候选主键。
			candidateID, err := candidateStore.Upsert(ctx, MarketCandidate{
				UserID: ownerID, ListingID: listingID, Status: "new",
			})
			if err != nil {
				t.Fatalf("写入候选失败: %v", err)
			}
			// updateErr 是他人更新时的错误。
			updateErr := candidateStore.UpdateStatus(ctx, otherID, candidateID, "ignored", "越权")
			if !errors.Is(updateErr, ErrMarketCandidateNotFound) {
				t.Fatalf("跨用户更新应返回未找到，实际 %v", updateErr)
			}
			// got 是归属用户视角的候选，状态应保持 new。
			got, err := candidateStore.Get(ctx, ownerID, candidateID)
			if err != nil {
				t.Fatalf("读取候选失败: %v", err)
			}
			if got.Status != "new" {
				t.Fatalf("跨用户更新不应生效: %s", got.Status)
			}
		})
	}
}

// TestMarketScanRunStartFinishAndList 验证扫描运行从开始到收口可按用户读回。
func TestMarketScanRunStartFinishAndList(t *testing.T) {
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
				Status: "running", StartedAt: 5000,
			})
			if err != nil || id <= 0 {
				t.Fatalf("创建运行失败: id=%d err=%v", id, err)
			}
			// err 是收口运行记录失败的原因。
			if err := store.Finish(ctx, id, "succeeded", "", "", 3, 2, 1); err != nil {
				t.Fatalf("收口运行失败: %v", err)
			}
			// runs、err 是按用户读取的运行列表。
			runs, err := store.List(ctx, userID, 10)
			if err != nil || len(runs) != 1 {
				t.Fatalf("读取运行列表失败: len=%d err=%v", len(runs), err)
			}
			if runs[0].Status != "succeeded" || runs[0].ScannedCount != 3 || runs[0].NewCount != 2 || runs[0].CandidateCount != 1 {
				t.Fatalf("运行收口字段不一致: %+v", runs[0])
			}
			if runs[0].FinishedAt == 0 {
				t.Fatalf("FinishedAt 未写入: %+v", runs[0])
			}
		})
	}
}
