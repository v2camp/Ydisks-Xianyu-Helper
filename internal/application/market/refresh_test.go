package market

import (
	"context"
	"errors"
	"testing"
	"time"
)

// newRefreshFixture 组装刷新测试所需的全部替身，并预置两条不同观测时间的商品。
func newRefreshFixture(t *testing.T) (*RefreshService, *fakeListings, *fakeDetails, *fakeCredentials) {
	t.Helper()
	// settings 是已绑定采集账号、采集开关开启且预算充足的设置替身。
	settings := &fakeSettings{
		value: Settings{SourceCookieID: "acc1", Enabled: true, DailyRequestBudget: 200},
		found: true, incOK: true,
	}
	// listings 是待预置商品的商品仓储替身。
	listings := newFakeListings()
	// candidates 是承接重算候选的候选仓储替身。
	candidates := newFakeCandidates()
	// runs 是记录扫描运行生命周期的替身。
	runs := &fakeRuns{}
	// details 是返回固定详情事实的详情端口替身。
	details := &fakeDetails{
		items: map[string]DetailFacts{
			"fresh-item": {ItemID: "fresh-item", Title: "较新的商品", PriceCents: 1000, CategoryID: "cat-1"},
			"stale-item": {ItemID: "stale-item", Title: "陈旧商品", PriceCents: 900, CategoryID: "cat-1"},
		},
		failItems: make(map[string]bool),
	}
	// credentials 是归属校验通过的凭证端口替身。
	credentials := &fakeCredentials{value: "cookie-value", owned: true}
	// now 是测试基准时间。
	now := time.Now().UnixMilli()
	listings.items["acc1|fresh-item"] = Listing{
		ID: 1, UserID: 1, SourceCookieID: "acc1", ItemID: "fresh-item",
		Title: "较新的商品", PriceCents: 1000, CategoryID: "cat-1",
		Status: "active", FirstSeenAt: now, LastSeenAt: now - int64(time.Hour/time.Millisecond),
	}
	listings.items["acc1|stale-item"] = Listing{
		ID: 2, UserID: 1, SourceCookieID: "acc1", ItemID: "stale-item",
		Title: "陈旧商品", PriceCents: 900, CategoryID: "cat-1",
		Status: "active", FirstSeenAt: now, LastSeenAt: now - int64(48*time.Hour/time.Millisecond),
	}
	listings.nextID = 2
	// service、err 是被测刷新服务与构造失败原因。
	service, err := NewRefreshService(settings, listings, candidates, runs, details, credentials)
	if err != nil {
		t.Fatalf("构造刷新服务失败: %v", err)
	}
	return service, listings, details, credentials
}

// TestRefreshStaleOnlyRefreshesOldListings 验证只刷新超过 24 小时未观测的商品。
func TestRefreshStaleOnlyRefreshesOldListings(t *testing.T) {
	// service、details 是被测刷新服务与用于统计详情调用次数的端口替身。
	service, _, details, _ := newRefreshFixture(t)
	// result、err 是刷新结果与错误。
	result, err := service.RefreshStale(context.Background(), 1, 20)
	if err != nil {
		t.Fatalf("刷新失败: %v", err)
	}
	if details.calls != 1 || result.Refreshed != 1 {
		t.Fatalf("应只刷新陈旧商品: calls=%d refreshed=%d", details.calls, result.Refreshed)
	}
}

// TestRefreshStaleStopsOnCredentialUnavailable 验证凭证缺失时整批停止而不是逐条失败。
func TestRefreshStaleStopsOnCredentialUnavailable(t *testing.T) {
	// service、details、credentials 是被测刷新服务、详情端口替身与可清空凭证的替身。
	service, _, details, credentials := newRefreshFixture(t)
	credentials.value = ""
	// _, err 是刷新结果与错误。
	_, err := service.RefreshStale(context.Background(), 1, 20)
	if !errors.Is(err, ErrCredentialUnavailable) {
		t.Fatalf("空凭证应返回 ErrCredentialUnavailable，实际 %v", err)
	}
	if details.calls != 0 {
		t.Fatalf("凭证缺失不应触达详情端口，实际 %d 次", details.calls)
	}
}

// TestRefreshStaleSkipsWhenNoSourceAccount 验证未绑定采集账号时拒绝刷新。
func TestRefreshStaleSkipsWhenNoSourceAccount(t *testing.T) {
	// settings 是没有设置行的替身。
	settings := &fakeSettings{found: false, incOK: true}
	// details 是初始无详情事实、用于统计调用次数的端口替身。
	details := &fakeDetails{items: map[string]DetailFacts{}}
	// service 是用未绑定设置构造的刷新服务。
	service, buildErr := NewRefreshService(settings, newFakeListings(), newFakeCandidates(), &fakeRuns{}, details, &fakeCredentials{})
	if buildErr != nil {
		t.Fatalf("构造刷新服务失败: %v", buildErr)
	}
	// _, err 是刷新结果与错误。
	if _, err := service.RefreshStale(context.Background(), 1, 20); !errors.Is(err, ErrSourceAccountRequired) {
		t.Fatalf("未绑定账号应返回 ErrSourceAccountRequired，实际 %v", err)
	}
	if details.calls != 0 {
		t.Fatalf("未绑定账号不应触达详情端口，实际 %d 次", details.calls)
	}
}
