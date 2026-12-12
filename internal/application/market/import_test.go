package market

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"
)

// fakeSettings 是设置端口的内存替身，记录预算消耗结果。
type fakeSettings struct {
	value   Settings
	found   bool
	getErr  error
	incOK   bool
	incUsed int
}

// Get 返回预置设置。
func (f *fakeSettings) Get(context.Context, int64) (Settings, bool, error) {
	return f.value, f.found, f.getErr
}

// Upsert 记录写入的设置。
func (f *fakeSettings) Upsert(_ context.Context, settings Settings) error {
	f.value = settings
	f.found = true
	return nil
}

// IncrementDailyRequests 返回预置的额度结果。
func (f *fakeSettings) IncrementDailyRequests(context.Context, int64, string, int, int) (int, bool, error) {
	if f.incUsed == 0 {
		f.incUsed = 1
	}
	return f.incUsed, f.incOK, nil
}

// fakeListings 是商品端口的内存替身，按用户、采集账号与商品键保存商品。
type fakeListings struct {
	items     map[string]Listing
	nextID    int64
	snapshots int
}

// newFakeListings 创建空商品替身。
func newFakeListings() *fakeListings {
	return &fakeListings{items: make(map[string]Listing)}
}

// listingKey 生成商品去重键。
func listingKey(listing Listing) string {
	return listing.SourceCookieID + "|" + listing.ItemID
}

// Upsert 按业务键写入或更新商品。
func (f *fakeListings) Upsert(_ context.Context, listing Listing) (int64, bool, error) {
	// key 是该商品的去重业务键。
	key := listingKey(listing)
	// existing、ok 是已存在的同键商品与是否命中。
	if existing, ok := f.items[key]; ok {
		listing.ID = existing.ID
		listing.FirstSeenAt = existing.FirstSeenAt
		f.items[key] = listing
		return existing.ID, false, nil
	}
	f.nextID++
	listing.ID = f.nextID
	f.items[key] = listing
	return listing.ID, true, nil
}

// GetByItem 按业务键读取商品。
func (f *fakeListings) GetByItem(_ context.Context, _ int64, sourceCookieID, itemID string) (Listing, bool, error) {
	// listing、ok 是命中的商品与是否存在的标志。
	listing, ok := f.items[sourceCookieID+"|"+itemID]
	return listing, ok, nil
}

// GetByID 按主键读取商品。
func (f *fakeListings) GetByID(_ context.Context, _ int64, id int64) (Listing, bool, error) {
	// listing 是当前遍历到的商品条目。
	for _, listing := range f.items {
		if listing.ID == id {
			return listing, true, nil
		}
	}
	return Listing{}, false, nil
}

// ListActive 返回全部在售商品。
func (f *fakeListings) ListActive(context.Context, int64, int) ([]Listing, error) {
	// listings 是待返回的在售商品快照。
	listings := make([]Listing, 0, len(f.items))
	// listing 是当前遍历到的商品条目。
	for _, listing := range f.items {
		listings = append(listings, listing)
	}
	return listings, nil
}

// InsertSnapshot 累加快照计数。
func (f *fakeListings) InsertSnapshot(context.Context, int64, int64, int64, int, string) error {
	f.snapshots++
	return nil
}

// fakeCandidates 是候选端口的内存替身，按商品主键保存候选。
type fakeCandidates struct {
	items   map[int64]Candidate
	nextID  int64
	updates int
}

// newFakeCandidates 创建空候选替身。
func newFakeCandidates() *fakeCandidates {
	return &fakeCandidates{items: make(map[int64]Candidate)}
}

// Upsert 按商品主键写入或重算候选，保留人工状态与备注。
func (f *fakeCandidates) Upsert(_ context.Context, candidate Candidate) (int64, error) {
	// existing、ok 是同一商品已存在的候选与是否命中。
	if existing, ok := f.items[candidate.ListingID]; ok {
		candidate.ID = existing.ID
		candidate.Status = existing.Status
		candidate.Note = existing.Note
		f.items[candidate.ListingID] = candidate
		return existing.ID, nil
	}
	f.nextID++
	candidate.ID = f.nextID
	if candidate.Status == "" {
		candidate.Status = "new"
	}
	f.items[candidate.ListingID] = candidate
	return candidate.ID, nil
}

// List 返回全部候选。
func (f *fakeCandidates) List(context.Context, int64, CandidateFilter) (CandidatePage, error) {
	// items 是待返回的候选快照。
	items := make([]Candidate, 0, len(f.items))
	// candidate 是当前遍历到的候选条目。
	for _, candidate := range f.items {
		items = append(items, candidate)
	}
	return CandidatePage{Total: len(items), Items: items}, nil
}

// Get 按主键读取候选。
func (f *fakeCandidates) Get(_ context.Context, _ int64, id int64) (Candidate, error) {
	// candidate 是当前遍历到的候选条目。
	for _, candidate := range f.items {
		if candidate.ID == id {
			return candidate, nil
		}
	}
	return Candidate{}, errors.New("候选不存在")
}

// UpdateStatus 更新候选状态并统计写入次数。
func (f *fakeCandidates) UpdateStatus(_ context.Context, _ int64, id int64, status, note string) error {
	// key、candidate 是当前候选的存储键与候选条目。
	for key, candidate := range f.items {
		if candidate.ID == id {
			candidate.Status = status
			candidate.Note = note
			f.items[key] = candidate
			f.updates++
			return nil
		}
	}
	return errors.New("候选不存在")
}

// ListByCluster 按簇键读取候选。
func (f *fakeCandidates) ListByCluster(_ context.Context, _ int64, clusterKey string) ([]Candidate, error) {
	// items 是与给定簇键匹配的候选。
	items := make([]Candidate, 0, len(f.items))
	// candidate 是当前遍历到的候选条目。
	for _, candidate := range f.items {
		if candidate.ClusterKey == clusterKey {
			items = append(items, candidate)
		}
	}
	return items, nil
}

// fakeRuns 是扫描运行端口的内存替身。
type fakeRuns struct {
	started    int
	finished   int
	lastID     int64
	lastStatus string
	lastStop   string
	lastKind   string
}

// Start 记录运行开始。
func (f *fakeRuns) Start(_ context.Context, _ ScanRun) (int64, error) {
	f.started++
	f.lastID++
	return f.lastID, nil
}

// Finish 记录运行收口状态与停止原因。
func (f *fakeRuns) Finish(_ context.Context, _ int64, status, stopReason, errorKind string, _, _, _ int) error {
	f.finished++
	f.lastStatus, f.lastStop, f.lastKind = status, stopReason, errorKind
	return nil
}

// List 返回空运行列表。
func (f *fakeRuns) List(context.Context, int64, int) ([]ScanRun, error) {
	return nil, nil
}

// fakeDetails 是详情端口的内存替身，可指定失败商品、失败原因并统计调用次数。
type fakeDetails struct {
	items     map[string]DetailFacts
	failItems map[string]bool
	failErr   error
	calls     int
}

// FetchDetail 返回预置详情或失败。
func (f *fakeDetails) FetchDetail(_ context.Context, _, itemID string) (DetailFacts, error) {
	f.calls++
	if f.failItems[itemID] {
		if f.failErr != nil {
			return DetailFacts{}, f.failErr
		}
		return DetailFacts{}, errors.New("平台详情失败")
	}
	// facts、ok 是命中的详情事实与是否存在标志。
	facts, ok := f.items[itemID]
	if !ok {
		return DetailFacts{}, errors.New("详情不存在")
	}
	return facts, nil
}

// fakeCredentials 是归属与凭证端口的内存替身。
type fakeCredentials struct {
	value string
	owned bool
	err   error
	calls int
}

// LoadOwnedValue 返回预置的归属与凭证结果。
func (f *fakeCredentials) LoadOwnedValue(context.Context, int64, string) (string, bool, error) {
	f.calls++
	return f.value, f.owned, f.err
}

// newImportFixture 组装导入测试所需的全部替身。
func newImportFixture() (*ImportService, *fakeSettings, *fakeListings, *fakeCandidates, *fakeRuns, *fakeDetails, *fakeCredentials) {
	// settings 预置已绑定采集账号且采集开关开启。
	settings := &fakeSettings{
		value: Settings{SourceCookieID: "acc1", Enabled: true, DailyRequestBudget: 200},
		found: true, incOK: true,
	}
	// listings 是待写入商品的商品仓储替身。
	listings := newFakeListings()
	// candidates 是承接重算候选的候选仓储替身。
	candidates := newFakeCandidates()
	// runs 是记录扫描运行生命周期的替身。
	runs := &fakeRuns{}
	// details 是预置一条商品详情事实的详情端口替身。
	details := &fakeDetails{
		items: map[string]DetailFacts{
			"123456": {ItemID: "123456", Title: "某课程资料", PriceCents: 1000, CategoryID: "cat-1", Description: "完整课程资料，含更新与售后说明"},
		},
		failItems: make(map[string]bool),
	}
	// credentials 是归属校验通过的凭证端口替身。
	credentials := &fakeCredentials{value: "cookie-value", owned: true}
	// service、err 是被测导入服务与构造失败原因。
	service, err := NewImportService(settings, listings, candidates, runs, details, credentials)
	if err != nil {
		panic(err)
	}
	return service, settings, listings, candidates, runs, details, credentials
}

// TestImportLinksRequiresSourceAccount 验证未绑定采集账号时拒绝且不触达平台。
func TestImportLinksRequiresSourceAccount(t *testing.T) {
	// service、settings、details 是被测导入服务、可置为未绑定的设置替身与统计调用的详情替身。
	service, settings, _, _, _, details, _ := newImportFixture()
	settings.found = false
	// _, err 是导入结果与错误。
	_, err := service.ImportLinks(context.Background(), 1, []string{"123456"})
	if !errors.Is(err, ErrSourceAccountRequired) {
		t.Fatalf("未绑定账号应返回 ErrSourceAccountRequired，实际 %v", err)
	}
	if details.calls != 0 {
		t.Fatalf("未绑定账号不应触达详情端口，实际 %d 次", details.calls)
	}
}

// TestImportLinksRejectsUnownedAccount 验证采集账号不属于当前用户时拒绝。
func TestImportLinksRejectsUnownedAccount(t *testing.T) {
	// service、details、credentials 是被测导入服务、详情端口替身与可置为非归属的凭证替身。
	service, _, _, _, _, details, credentials := newImportFixture()
	credentials.owned = false
	// _, err 是导入结果与错误。
	_, err := service.ImportLinks(context.Background(), 1, []string{"123456"})
	if !errors.Is(err, ErrSourceAccountNotOwned) {
		t.Fatalf("非归属账号应返回 ErrSourceAccountNotOwned，实际 %v", err)
	}
	if details.calls != 0 {
		t.Fatalf("非归属账号不应触达详情端口，实际 %d 次", details.calls)
	}
}

// TestImportLinksContinuesAfterSingleFailure 验证单条详情失败不影响其余链接。
func TestImportLinksContinuesAfterSingleFailure(t *testing.T) {
	// service、details 是被测导入服务与用于注入单条详情失败的替身。
	service, _, _, _, _, details, _ := newImportFixture()
	details.items["111111"] = DetailFacts{ItemID: "111111", Title: "第一课程", PriceCents: 950, CategoryID: "cat-1"}
	details.items["222222"] = DetailFacts{ItemID: "222222", Title: "另一课程", PriceCents: 900, CategoryID: "cat-1"}
	details.items["333333"] = DetailFacts{ItemID: "333333", Title: "第三课程", PriceCents: 800, CategoryID: "cat-1"}
	details.failItems["222222"] = true
	// result、err 是导入结果与错误。
	result, err := service.ImportLinks(context.Background(), 1, []string{"111111", "222222", "333333"})
	if err != nil {
		t.Fatalf("单条失败不应中断整批: %v", err)
	}
	if len(result.Results) != 3 {
		t.Fatalf("应返回 3 条结果，实际 %d", len(result.Results))
	}
	// wantStatus 是按输入顺序期望的逐条结果状态。
	wantStatus := []string{"imported", "failed", "imported"}
	// i、want 是当前结果的下标与期望状态。
	for i, want := range wantStatus {
		if result.Results[i].Status != want {
			t.Fatalf("第 %d 条状态=%q，期望 %q（全部：%+v）", i, result.Results[i].Status, want, result.Results)
		}
	}
	if result.Results[1].ErrorCode != "detail_failed" {
		t.Fatalf("详情失败错误码不符: %+v", result.Results[1])
	}
}

// TestImportLinksExtractsIDFromURLWithQuery 验证带追踪参数的链接仍能提取正确商品标识。
func TestImportLinksExtractsIDFromURLWithQuery(t *testing.T) {
	// service、listings 是被测导入服务与用于校验落库结果的商品替身。
	service, _, listings, _, _, _, _ := newImportFixture()
	// result、err 是导入结果与错误。
	result, err := service.ImportLinks(context.Background(), 1, []string{"https://www.goofish.com/item?id=123456&spm=a1"})
	if err != nil {
		t.Fatalf("导入失败: %v", err)
	}
	if result.Results[0].ItemID != "123456" || result.Results[0].Status != "imported" {
		t.Fatalf("链接解析不符: %+v", result.Results[0])
	}
	// ok 指示解析出的商品标识是否已按业务键落库。
	if _, ok := listings.items["acc1|123456"]; !ok {
		t.Fatalf("应按解析出的商品标识落库，实际 %+v", listings.items)
	}
}

// TestImportLinksRejectsInvalidLink 验证非法链接逐条报错且不触达平台。
func TestImportLinksRejectsInvalidLink(t *testing.T) {
	// service、listings、details 是被测导入服务、商品替身与用于断言不触达的详情替身。
	service, _, listings, _, _, details, _ := newImportFixture()
	// result、err 是导入结果与错误。
	result, err := service.ImportLinks(context.Background(), 1, []string{"not-a-link"})
	if err != nil {
		t.Fatalf("非法链接不应整批失败: %v", err)
	}
	if result.Results[0].Status != "failed" || result.Results[0].ErrorCode != "invalid_link" {
		t.Fatalf("非法链接结果不符: %+v", result.Results[0])
	}
	if details.calls != 0 || len(listings.items) != 0 {
		t.Fatalf("非法链接不应触达平台或落库: calls=%d items=%d", details.calls, len(listings.items))
	}
}

// TestImportLinksMarksExistingAsUpdated 验证重复导入更新同一商品并追加快照。
func TestImportLinksMarksExistingAsUpdated(t *testing.T) {
	// service、listings、candidates 是被测导入服务、商品替身与候选取数替身。
	service, _, listings, candidates, _, _, _ := newImportFixture()
	if // _, err 是首次导入结果与错误。
	_, err := service.ImportLinks(context.Background(), 1, []string{"123456"}); err != nil {
		t.Fatalf("首次导入失败: %v", err)
	}
	// second、err 是二次导入结果。
	second, err := service.ImportLinks(context.Background(), 1, []string{"123456"})
	if err != nil {
		t.Fatalf("二次导入失败: %v", err)
	}
	if second.Results[0].Status != "updated" {
		t.Fatalf("重复导入应标记 updated: %+v", second.Results[0])
	}
	if listings.snapshots != 2 {
		t.Fatalf("两次导入应追加 2 条快照，实际 %d", listings.snapshots)
	}
	if len(candidates.items) != 1 {
		t.Fatalf("同一商品不应产生重复候选，实际 %d", len(candidates.items))
	}
}

// TestImportLinksRecomputesInsufficientCluster 验证单条样本时价差记 0 且备注样本不足。
func TestImportLinksRecomputesInsufficientCluster(t *testing.T) {
	// service、candidates 是被测导入服务与用于读取重算结果的候选替身。
	service, _, _, candidates, _, _, _ := newImportFixture()
	if // _, err 是导入结果与错误。
	_, err := service.ImportLinks(context.Background(), 1, []string{"123456"}); err != nil {
		t.Fatalf("导入失败: %v", err)
	}
	if len(candidates.items) != 1 {
		t.Fatalf("应写入 1 条候选，实际 %d", len(candidates.items))
	}
	// candidate 是唯一候选。
	var candidate Candidate
	// item 是当前遍历到的候选条目，本用例只有一条。
	for _, item := range candidates.items {
		candidate = item
	}
	// breakdown 是解析后的评分拆解。
	var breakdown ScoreBreakdown
	// err 是候选评分拆解 JSON 的解析失败原因。
	if err := json.Unmarshal([]byte(candidate.ScoreBreakdownJSON), &breakdown); err != nil {
		t.Fatalf("评分拆解不是合法 JSON: %v", err)
	}
	if breakdown.PriceGap != 0 {
		t.Fatalf("单条样本的价差应为 0，实际 %d", breakdown.PriceGap)
	}
	if candidate.ClusterSize != 1 {
		t.Fatalf("单条样本的簇规模应为 1，实际 %d", candidate.ClusterSize)
	}
	if candidate.ClusterMedianCents != 0 {
		t.Fatalf("样本不足时不得把自身价格当作市场价，实际 %d", candidate.ClusterMedianCents)
	}
	if candidate.EstRevenueCents != 0 || candidate.EstMarginCents != 0 || candidate.EstROIBP != 0 {
		t.Fatalf("样本不足时不应输出利润测算: %+v", candidate)
	}
	if candidate.Note != "" {
		t.Fatalf("系统提示不得写入人工备注: %q", candidate.Note)
	}
}

// TestImportLinksRejectsDisabledOrBlockedSettings 验证总开关关闭与熔断冷却期均拒绝导入。
func TestImportLinksRejectsDisabledOrBlockedSettings(t *testing.T) {
	// disabledService、disabledSettings、disabledDetails 是关闭采集时的服务、设置与详情替身。
	disabledService, disabledSettings, _, _, _, disabledDetails, _ := newImportFixture()
	disabledSettings.value.Enabled = false
	// _, disabledErr 是关闭采集时的导入错误。
	if _, disabledErr := disabledService.ImportLinks(context.Background(), 1, []string{"123456"}); !errors.Is(disabledErr, ErrMarketDisabled) {
		t.Fatalf("关闭采集应返回 ErrMarketDisabled，实际 %v", disabledErr)
	}
	if disabledDetails.calls != 0 {
		t.Fatalf("关闭采集不应触达平台，实际 %d 次", disabledDetails.calls)
	}
	// blockedService、blockedSettings、blockedDetails 是熔断冷却期内的服务、设置与详情替身。
	blockedService, blockedSettings, _, _, _, blockedDetails, _ := newImportFixture()
	blockedSettings.value.BlockedUntil = 4102444800000
	// _, blockedErr 是熔断冷却期内的导入错误。
	if _, blockedErr := blockedService.ImportLinks(context.Background(), 1, []string{"123456"}); !errors.Is(blockedErr, ErrMarketBlocked) {
		t.Fatalf("熔断冷却期应返回 ErrMarketBlocked，实际 %v", blockedErr)
	}
	if blockedDetails.calls != 0 {
		t.Fatalf("熔断冷却期不应触达平台，实际 %d 次", blockedDetails.calls)
	}
}

// TestImportLinksRejectsBudgetExceeded 验证额度不足时整批拒绝且不触达平台。
func TestImportLinksRejectsBudgetExceeded(t *testing.T) {
	// service、settings、details 是被测服务、额度不足的设置替身与详情替身。
	service, settings, _, _, _, details, _ := newImportFixture()
	settings.incOK = false
	// _, err 是额度不足时的导入错误。
	if _, err := service.ImportLinks(context.Background(), 1, []string{"123456"}); !errors.Is(err, ErrDailyBudgetExceeded) {
		t.Fatalf("额度不足应返回 ErrDailyBudgetExceeded，实际 %v", err)
	}
	if details.calls != 0 {
		t.Fatalf("额度不足不应触达平台，实际 %d 次", details.calls)
	}
}

// TestImportLinksMarksRiskVerificationAsBlocked 验证风控验证会终止本轮并以 blocked 收口。
func TestImportLinksMarksRiskVerificationAsBlocked(t *testing.T) {
	// service、details、runs 是被测服务、注入风控错误的详情替身与运行记录替身。
	service, _, _, _, runs, details, _ := newImportFixture()
	details.failItems["123456"] = true
	details.failErr = fmt.Errorf("%w: captcha", ErrRiskVerification)
	// result、err 是导入结果与错误。
	result, err := service.ImportLinks(context.Background(), 1, []string{"123456"})
	if err != nil {
		t.Fatalf("风控验证应返回逐条结果而不是整批错误: %v", err)
	}
	if result.Results[0].ErrorCode != "risk_verification" {
		t.Fatalf("风控验证错误码不符: %+v", result.Results[0])
	}
	if runs.lastStatus != "blocked" || runs.lastKind != "risk_verification" {
		t.Fatalf("运行记录应以 blocked 收口: status=%q kind=%q", runs.lastStatus, runs.lastKind)
	}
}

// TestImportLinksMarksSessionExpiredAsBlocked 验证会话失效同样按 blocked 收口并给出重登提示。
func TestImportLinksMarksSessionExpiredAsBlocked(t *testing.T) {
	// service、details、runs 是被测服务、注入会话失效的详情替身与运行记录替身。
	service, _, _, _, runs, details, _ := newImportFixture()
	details.failItems["123456"] = true
	details.failErr = fmt.Errorf("%w: 登录凭证已失效", ErrPlatformSessionExpired)
	// result、err 是导入结果与错误。
	result, err := service.ImportLinks(context.Background(), 1, []string{"123456"})
	if err != nil {
		t.Fatalf("会话失效应返回逐条结果而不是整批错误: %v", err)
	}
	if result.Results[0].ErrorCode != "session_expired" {
		t.Fatalf("会话失效错误码不符: %+v", result.Results[0])
	}
	if runs.lastStatus != "blocked" || runs.lastKind != "session_expired" {
		t.Fatalf("运行记录应以 blocked 收口: status=%q kind=%q", runs.lastStatus, runs.lastKind)
	}
}

// TestRecomputeCandidatesDeduplicatesItemAcrossAccounts 验证同一平台商品换绑账号后只计一次簇样本。
func TestRecomputeCandidatesDeduplicatesItemAcrossAccounts(t *testing.T) {
	// ctx 只用于当前测试的重算调用。
	ctx := context.Background()
	// listings 是包含同 ItemID 两行不同采集账号的商品替身。
	listings := newFakeListings()
	listings.items["acc1|777777"] = Listing{
		ID: 1, UserID: 1, SourceCookieID: "acc1", ItemID: "777777",
		Title: "同一课程资料", PriceCents: 1000, CategoryID: "cat-1", Status: "active",
	}
	listings.items["acc2|777777"] = Listing{
		ID: 2, UserID: 1, SourceCookieID: "acc2", ItemID: "777777",
		Title: "同一课程资料", PriceCents: 1000, CategoryID: "cat-1", Status: "active",
	}
	// candidates 是承接重算结果的候选替身。
	candidates := newFakeCandidates()
	// count、err 是重算写入的候选数与失败原因。
	count, err := recomputeCandidates(ctx, listings, candidates, 1, Settings{Enabled: true}, time.Now())
	if err != nil {
		t.Fatalf("重算候选失败: %v", err)
	}
	if count != 2 {
		t.Fatalf("两个商品行都应写入候选，实际 %d", count)
	}
	// candidate 是当前遍历到的候选，用于校验簇规模按 ItemID 去重。
	for _, candidate := range candidates.items {
		if candidate.ClusterSize != 1 {
			t.Fatalf("同 ItemID 的两行应只计一次簇样本，实际 %d", candidate.ClusterSize)
		}
	}
}
