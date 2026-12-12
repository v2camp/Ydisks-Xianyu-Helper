package market

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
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
	key := listingKey(listing)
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
	listing, ok := f.items[sourceCookieID+"|"+itemID]
	return listing, ok, nil
}

// GetByID 按主键读取商品。
func (f *fakeListings) GetByID(_ context.Context, _ int64, id int64) (Listing, bool, error) {
	for _, listing := range f.items {
		if listing.ID == id {
			return listing, true, nil
		}
	}
	return Listing{}, false, nil
}

// ListActive 返回全部在售商品。
func (f *fakeListings) ListActive(context.Context, int64, int) ([]Listing, error) {
	listings := make([]Listing, 0, len(f.items))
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
	items := make([]Candidate, 0, len(f.items))
	for _, candidate := range f.items {
		items = append(items, candidate)
	}
	return CandidatePage{Total: len(items), Items: items}, nil
}

// Get 按主键读取候选。
func (f *fakeCandidates) Get(_ context.Context, _ int64, id int64) (Candidate, error) {
	for _, candidate := range f.items {
		if candidate.ID == id {
			return candidate, nil
		}
	}
	return Candidate{}, errors.New("候选不存在")
}

// UpdateStatus 更新候选状态并统计写入次数。
func (f *fakeCandidates) UpdateStatus(_ context.Context, _ int64, id int64, status, note string) error {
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
	items := make([]Candidate, 0, len(f.items))
	for _, candidate := range f.items {
		if candidate.ClusterKey == clusterKey {
			items = append(items, candidate)
		}
	}
	return items, nil
}

// fakeRuns 是扫描运行端口的内存替身。
type fakeRuns struct {
	started  int
	finished int
	lastID   int64
}

// Start 记录运行开始。
func (f *fakeRuns) Start(_ context.Context, _ ScanRun) (int64, error) {
	f.started++
	f.lastID++
	return f.lastID, nil
}

// Finish 记录运行收口。
func (f *fakeRuns) Finish(context.Context, int64, string, string, string, int, int, int) error {
	f.finished++
	return nil
}

// List 返回空运行列表。
func (f *fakeRuns) List(context.Context, int64, int) ([]ScanRun, error) {
	return nil, nil
}

// fakeDetails 是详情端口的内存替身，可指定失败商品并统计调用次数。
type fakeDetails struct {
	items     map[string]DetailFacts
	failItems map[string]bool
	calls     int
}

// FetchDetail 返回预置详情或失败。
func (f *fakeDetails) FetchDetail(_ context.Context, _, itemID string) (DetailFacts, error) {
	f.calls++
	if f.failItems[itemID] {
		return DetailFacts{}, errors.New("平台详情失败")
	}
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
	// settings 预置已绑定采集账号。
	settings := &fakeSettings{
		value: Settings{SourceCookieID: "acc1", DailyRequestBudget: 200},
		found: true, incOK: true,
	}
	listings := newFakeListings()
	candidates := newFakeCandidates()
	runs := &fakeRuns{}
	details := &fakeDetails{
		items: map[string]DetailFacts{
			"123456": {ItemID: "123456", Title: "某课程资料", PriceCents: 1000, CategoryID: "cat-1", Description: "完整课程资料，含更新与售后说明"},
		},
		failItems: make(map[string]bool),
	}
	credentials := &fakeCredentials{value: "cookie-value", owned: true}
	service, err := NewImportService(settings, listings, candidates, runs, details, credentials)
	if err != nil {
		panic(err)
	}
	return service, settings, listings, candidates, runs, details, credentials
}

// TestImportLinksRequiresSourceAccount 验证未绑定采集账号时拒绝且不触达平台。
func TestImportLinksRequiresSourceAccount(t *testing.T) {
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
	wantStatus := []string{"imported", "failed", "imported"}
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
	service, _, listings, _, _, _, _ := newImportFixture()
	// result、err 是导入结果与错误。
	result, err := service.ImportLinks(context.Background(), 1, []string{"https://www.goofish.com/item?id=123456&spm=a1"})
	if err != nil {
		t.Fatalf("导入失败: %v", err)
	}
	if result.Results[0].ItemID != "123456" || result.Results[0].Status != "imported" {
		t.Fatalf("链接解析不符: %+v", result.Results[0])
	}
	if _, ok := listings.items["acc1|123456"]; !ok {
		t.Fatalf("应按解析出的商品标识落库，实际 %+v", listings.items)
	}
}

// TestImportLinksRejectsInvalidLink 验证非法链接逐条报错且不触达平台。
func TestImportLinksRejectsInvalidLink(t *testing.T) {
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
	for _, item := range candidates.items {
		candidate = item
	}
	// breakdown 是解析后的评分拆解。
	var breakdown ScoreBreakdown
	if err := json.Unmarshal([]byte(candidate.ScoreBreakdownJSON), &breakdown); err != nil {
		t.Fatalf("评分拆解不是合法 JSON: %v", err)
	}
	if breakdown.PriceGap != 0 {
		t.Fatalf("单条样本的价差应为 0，实际 %d", breakdown.PriceGap)
	}
	if !strings.Contains(candidate.Note, "样本不足") {
		t.Fatalf("备注应提示样本不足，实际 %q", candidate.Note)
	}
}
