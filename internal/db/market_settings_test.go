package db

import (
	"context"
	"testing"
	"time"
)

// TestMarketSettingsStoreRoundTrip 验证市场设置可写入并按用户读回全部字段。
// 关键断言：CreatedAt 由仓储写入、布尔列以整数存储后仍能读回 true。
func TestMarketSettingsStoreRoundTrip(t *testing.T) {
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
			// settings 是待写入的完整设置。
			settings := MarketSettings{
				UserID:             userID,
				SourceCookieID:     "acc-market",
				SourceSellerID:     "seller-1",
				Enabled:            true,
				DailyRequestDate:   "2026-12-11",
				DailyRequestCount:  3,
				DailyRequestBudget: 120,
				BlockedUntil:       1234,
				BlockedReason:      "risk",
				DigestTime:         "09:30",
				FeeRateBP:          160,
				RefundRateBP:       500,
				BargainRateBP:      800,
				TargetDiscountBP:   9500,
			}
			// err 是写入设置失败的原因。
			if err := store.Upsert(ctx, settings); err != nil {
				t.Fatalf("写入设置失败: %v", err)
			}
			// got、ok、err 是读回的设置、存在标志与失败原因。
			got, ok, err := store.Get(ctx, userID)
			if err != nil || !ok {
				t.Fatalf("读取设置失败: ok=%v err=%v", ok, err)
			}
			if got.UserID != userID || got.SourceCookieID != "acc-market" || got.SourceSellerID != "seller-1" {
				t.Fatalf("归属或采集账号不一致: %+v", got)
			}
			if !got.Enabled || got.DailyRequestCount != 3 || got.DailyRequestBudget != 120 {
				t.Fatalf("布尔或计数不一致: %+v", got)
			}
			if got.BlockedUntil != 1234 || got.BlockedReason != "risk" || got.DigestTime != "09:30" {
				t.Fatalf("熔断或摘要时间不一致: %+v", got)
			}
			if got.FeeRateBP != 160 || got.RefundRateBP != 500 || got.BargainRateBP != 800 || got.TargetDiscountBP != 9500 {
				t.Fatalf("费率不一致: %+v", got)
			}
			if got.CreatedAt == 0 || got.UpdatedAt == 0 {
				t.Fatalf("时间戳未写入: %+v", got)
			}
		})
	}
}

// TestMarketSettingsStoreUpsertKeepsCreatedAt 验证二次写入只更新可变字段与 UpdatedAt。
func TestMarketSettingsStoreUpsertKeepsCreatedAt(t *testing.T) {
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
			// err 是首次写入失败的原因。
			if err := store.Upsert(ctx, MarketSettings{UserID: userID, FeeRateBP: 160}); err != nil {
				t.Fatalf("首次写入失败: %v", err)
			}
			// first 是首次写入后的设置。
			first, ok, err := store.Get(ctx, userID)
			if err != nil || !ok {
				t.Fatalf("首次读取失败: ok=%v err=%v", ok, err)
			}
			// 等待一毫秒以上，保证 UpdatedAt 可观测地变大。
			time.Sleep(2 * time.Millisecond)
			// err 是二次写入失败的原因。
			if err := store.Upsert(ctx, MarketSettings{UserID: userID, FeeRateBP: 300}); err != nil {
				t.Fatalf("二次写入失败: %v", err)
			}
			// second 是二次写入后的设置。
			second, ok, err := store.Get(ctx, userID)
			if err != nil || !ok {
				t.Fatalf("二次读取失败: ok=%v err=%v", ok, err)
			}
			if second.CreatedAt != first.CreatedAt {
				t.Fatalf("CreatedAt 不应变化: first=%d second=%d", first.CreatedAt, second.CreatedAt)
			}
			if second.UpdatedAt <= first.UpdatedAt {
				t.Fatalf("UpdatedAt 应变大: first=%d second=%d", first.UpdatedAt, second.UpdatedAt)
			}
			if second.FeeRateBP != 300 {
				t.Fatalf("费率未更新: %d", second.FeeRateBP)
			}
		})
	}
}

// TestMarketSettingsStoreIncrementDailyRequestsResetsOnNewDate 验证跨天计数重置。
func TestMarketSettingsStoreIncrementDailyRequestsResetsOnNewDate(t *testing.T) {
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
			// err 是预置设置失败的原因。
			if err := store.Upsert(ctx, MarketSettings{
				UserID: userID, DailyRequestDate: "2026-12-11", DailyRequestCount: 199, DailyRequestBudget: 200,
			}); err != nil {
				t.Fatalf("预置设置失败: %v", err)
			}
			// used、ok、err 是新一天首次计数结果。
			used, ok, err := store.IncrementDailyRequests(ctx, userID, "2026-12-12", 1, 200)
			if err != nil || !ok || used != 1 {
				t.Fatalf("跨天计数应重置为 1: used=%d ok=%v err=%v", used, ok, err)
			}
		})
	}
}

// TestMarketSettingsStoreIncrementDailyRequestsRejectsOverBudget 验证超出日预算时不自增。
func TestMarketSettingsStoreIncrementDailyRequestsRejectsOverBudget(t *testing.T) {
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
			// err 是预置已用满当日额度的设置失败的原因。
			if err := store.Upsert(ctx, MarketSettings{
				UserID: userID, DailyRequestDate: "2026-12-12", DailyRequestCount: 200, DailyRequestBudget: 200,
			}); err != nil {
				t.Fatalf("预置设置失败: %v", err)
			}
			// used、ok、err 是超预算时的计数结果。
			used, ok, err := store.IncrementDailyRequests(ctx, userID, "2026-12-12", 1, 200)
			if err != nil {
				t.Fatalf("超预算不应返回底层错误: %v", err)
			}
			if ok || used != 200 {
				t.Fatalf("超预算应拒绝且保留原计数: used=%d ok=%v", used, ok)
			}
		})
	}
}
