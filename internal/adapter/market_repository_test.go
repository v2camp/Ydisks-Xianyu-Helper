package adapter

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	marketapp "xianyu-go/internal/application/market"
	"xianyu-go/internal/db"
)

// newMarketRepositoryFixture 打开临时 SQLite 并组装市场仓储适配器。
func newMarketRepositoryFixture(t *testing.T) (*MarketSettingsRepository, *MarketCandidateRepository, int64) {
	t.Helper()
	// ctx 用于打开数据库与种子写入。
	ctx := context.Background()
	// database、dialect、openErr 是临时数据库实例、数据库方言与打开失败原因。
	database, dialect, openErr := db.Open(ctx, filepath.Join(t.TempDir(), "market.db"))
	if openErr != nil {
		t.Fatalf("打开数据库失败: %v", openErr)
	}
	t.Cleanup(func() { database.Close() })
	// store 是测试数据库上的仓储聚合，用于写入种子用户。
	store := db.NewStore(database, dialect)
	if // ok、err 是用户创建结果。
	ok, err := store.Users.Create(ctx, "market-owner", "market@example.com", "pw"); err != nil || !ok {
		t.Fatalf("创建用户失败: ok=%v err=%v", ok, err)
	}
	// user、err 是种子用户的读取结果与读取失败原因。
	user, err := store.Users.GetByUsername(ctx, "market-owner")
	if err != nil || user == nil {
		t.Fatalf("读取用户失败: %v", err)
	}
	// settingsRepository 是被测的市场设置适配器。
	settingsRepository := NewMarketSettingsRepository(db.NewMarketSettingsStore(database, dialect))
	// candidateRepository 是被测的市场候选适配器。
	candidateRepository := NewMarketCandidateRepository(db.NewMarketCandidateStore(database, dialect))
	return settingsRepository, candidateRepository, user.ID
}

// TestMarketRepositoryConvertsSettingsRoundTrip 验证应用模型与持久化模型互转不丢字段。
func TestMarketRepositoryConvertsSettingsRoundTrip(t *testing.T) {
	// repository、userID 是设置适配器与该用户主键；商品侧返回值本用例不用。
	repository, _, userID := newMarketRepositoryFixture(t)
	// ctx 只用于当前测试的仓储调用。
	ctx := context.Background()
	// settings 是待写入的应用层设置。
	settings := marketapp.Settings{
		UserID: userID, SourceCookieID: "acc-market", SourceSellerID: "seller-1",
		Enabled: true, DailyRequestDate: "2026-12-12", DailyRequestCount: 3,
		DailyRequestBudget: 120, BlockedUntil: 4321, BlockedReason: "risk",
		DigestTime: "09:30", FeeRateBP: 160, RefundRateBP: 500,
		BargainRateBP: 800, TargetDiscountBP: 9500,
	}
	// err 是写入设置失败的原因。
	if err := repository.Upsert(ctx, settings); err != nil {
		t.Fatalf("写入设置失败: %v", err)
	}
	// got、found、err 是读回的应用层设置。
	got, found, err := repository.Get(ctx, userID)
	if err != nil || !found {
		t.Fatalf("读取设置失败: found=%v err=%v", found, err)
	}
	if got.SourceCookieID != "acc-market" || got.SourceSellerID != "seller-1" || !got.Enabled {
		t.Fatalf("归属或布尔字段漂移: %+v", got)
	}
	if got.DailyRequestCount != 3 || got.DailyRequestBudget != 120 || got.BlockedUntil != 4321 {
		t.Fatalf("计数或熔断字段漂移: %+v", got)
	}
	if got.DigestTime != "09:30" || got.FeeRateBP != 160 || got.TargetDiscountBP != 9500 {
		t.Fatalf("费率或摘要时间漂移: %+v", got)
	}
	// used、ok、incErr 是日额度消耗结果。
	used, ok, incErr := repository.IncrementDailyRequests(ctx, userID, "2026-12-12", 1, 120)
	if incErr != nil || !ok || used != 4 {
		t.Fatalf("日额度消耗不符: used=%d ok=%v err=%v", used, ok, incErr)
	}
}

// TestMarketRepositoryMapsNotFound 验证持久化未找到被映射为应用层具名错误。
func TestMarketRepositoryMapsNotFound(t *testing.T) {
	// repository、userID 是候选适配器与该用户主键；设置侧返回值本用例不用。
	_, repository, userID := newMarketRepositoryFixture(t)
	// _, err 是读取不存在候选的错误。
	_, err := repository.Get(context.Background(), userID, 999)
	if !errors.Is(err, marketapp.ErrCandidateNotFound) {
		t.Fatalf("未找到候选应返回 ErrCandidateNotFound，实际 %v", err)
	}
}

// TestMarketRepositoryMapsUpdateNotFound 验证更新不存在的候选同样映射为具名错误。
func TestMarketRepositoryMapsUpdateNotFound(t *testing.T) {
	// _, repository、userID 是候选适配器与该用户主键；设置侧返回值本用例不用。
	_, repository, userID := newMarketRepositoryFixture(t)
	// err 是更新不存在候选的错误。
	err := repository.UpdateStatus(context.Background(), userID, 999, "ignored", "")
	if !errors.Is(err, marketapp.ErrCandidateNotFound) {
		t.Fatalf("更新不存在候选应返回 ErrCandidateNotFound，实际 %v", err)
	}
}
