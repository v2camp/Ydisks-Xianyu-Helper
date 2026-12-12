package market

import (
	"context"
	"testing"
)

// newCandidateFixture 组装候选服务与两条同簇候选。
func newCandidateFixture(t *testing.T) (*CandidateService, *fakeCandidates, *fakeListings) {
	t.Helper()
	// listings 是预置两条同簇商品的商品仓储替身。
	listings := newFakeListings()
	listings.items["acc1|item-1"] = Listing{
		ID: 1, UserID: 1, SourceCookieID: "acc1", ItemID: "item-1", Title: "某课程资料",
		PriceCents: 1000, CategoryID: "cat-1", RiskFlagsJSON: `["copyright_suspected"]`, Status: "active",
	}
	listings.items["acc1|item-2"] = Listing{
		ID: 2, UserID: 1, SourceCookieID: "acc1", ItemID: "item-2", Title: "同款课程资料",
		PriceCents: 1200, CategoryID: "cat-1", Status: "active",
	}
	// candidates 是待写入两条候选的候选仓储替身。
	candidates := newFakeCandidates()
	if // _, err 是首条候选写入结果。
	_, err := candidates.Upsert(context.Background(), Candidate{
		UserID: 1, ListingID: 1, ClusterKey: "cat-1:fp", Score: 39,
		ScoreBreakdownJSON: `{"PriceGap":30,"Total":39}`, Status: "new",
	}); err != nil {
		t.Fatalf("写入首条候选失败: %v", err)
	}
	if // _, err 是第二条候选写入结果。
	_, err := candidates.Upsert(context.Background(), Candidate{
		UserID: 1, ListingID: 2, ClusterKey: "cat-1:fp", Score: 20,
		ScoreBreakdownJSON: `{"PriceGap":10,"Total":20}`, Status: "new",
	}); err != nil {
		t.Fatalf("写入第二条候选失败: %v", err)
	}
	// service、err 是被测候选服务与构造失败原因。
	service, err := NewCandidateService(candidates, listings)
	if err != nil {
		t.Fatalf("构造候选服务失败: %v", err)
	}
	return service, candidates, listings
}

// TestCandidateListMapsScoreBreakdown 验证候选列表把拆解 JSON 与商品事实映射为视图。
func TestCandidateListMapsScoreBreakdown(t *testing.T) {
	// service 是被测候选服务；仓储替身本用例不直接断言。
	service, _, _ := newCandidateFixture(t)
	// page、err 是候选分页结果。
	page, err := service.List(context.Background(), 1, CandidateFilter{Page: 1, PageSize: 20})
	if err != nil {
		t.Fatalf("查询候选失败: %v", err)
	}
	if page.Total != 2 || len(page.Items) != 2 {
		t.Fatalf("候选数量不符: %+v", page)
	}
	// view 是按 ListingID 定位的第一条候选。
	var view CandidateView
	// item 是当前遍历到的候选视图。
	for _, item := range page.Items {
		if item.ListingID == 1 {
			view = item
		}
	}
	if view.ItemID != "item-1" || view.Title != "某课程资料" || view.PriceCents != 1000 {
		t.Fatalf("商品事实未映射: %+v", view)
	}
	if view.ScoreBreakdown.PriceGap != 30 || view.ScoreBreakdown.Total != 39 || view.Score != 39 {
		t.Fatalf("评分拆解未映射: %+v", view)
	}
	if len(view.RiskFlags) != 1 || view.RiskFlags[0] != RiskCopyrightSuspected {
		t.Fatalf("风险标记未映射: %+v", view.RiskFlags)
	}
}

// TestCandidateListRejectsInvalidPage 验证非法分页被归一化为默认值与上限。
func TestCandidateListRejectsInvalidPage(t *testing.T) {
	// service 是被测候选服务，用于验证分页参数被归一化。
	service, _, _ := newCandidateFixture(t)
	// page、err 是非法分页输入的归一化结果。
	page, err := service.List(context.Background(), 1, CandidateFilter{Page: 0, PageSize: 999})
	if err != nil {
		t.Fatalf("查询候选失败: %v", err)
	}
	if page.Page != 1 || page.PageSize != 200 {
		t.Fatalf("分页应归一化为 1/200，实际 %d/%d", page.Page, page.PageSize)
	}
}

// TestCandidateGetReturnsClusterPeers 验证候选详情返回同簇其他候选且不含自己。
func TestCandidateGetReturnsClusterPeers(t *testing.T) {
	// service、candidates 是被测候选服务与预置候选仓储替身。
	service, candidates, _ := newCandidateFixture(t)
	// first 是 ListingID 为 1 的候选。
	var first Candidate
	// candidate 是当前遍历到的候选记录。
	for _, candidate := range candidates.items {
		if candidate.ListingID == 1 {
			first = candidate
		}
	}
	// detail、err 是候选详情。
	detail, err := service.Get(context.Background(), 1, first.ID)
	if err != nil {
		t.Fatalf("读取候选详情失败: %v", err)
	}
	if len(detail.Peers) != 1 || detail.Peers[0].ListingID != 2 {
		t.Fatalf("同簇对比应只含另一条，实际 %+v", detail.Peers)
	}
}

// TestCandidateUpdateStatusRejectsUnknownStatus 验证未知状态被拒绝且不写仓储。
func TestCandidateUpdateStatusRejectsUnknownStatus(t *testing.T) {
	// service、candidates 是被测候选服务与用于统计写入次数的仓储替身。
	service, candidates, _ := newCandidateFixture(t)
	// err 是未知状态的更新错误。
	err := service.UpdateStatus(context.Background(), 1, 1, "weird", "")
	if err == nil {
		t.Fatal("未知状态应返回错误")
	}
	if candidates.updates != 0 {
		t.Fatalf("未知状态不应写仓储，实际写入 %d 次", candidates.updates)
	}
}

// TestCandidateUpdateStatusAcceptsFourStates 验证四个合法人工状态均可写入。
func TestCandidateUpdateStatusAcceptsFourStates(t *testing.T) {
	// service、candidates 是被测候选服务与统计合法写入次数的仓储替身。
	service, candidates, _ := newCandidateFixture(t)
	// status 是当前待验证的人工状态。
	for _, status := range []string{"new", "starred", "ignored", "purchased"} {
		if // err 是当前状态的更新错误。
		err := service.UpdateStatus(context.Background(), 1, 1, status, "备注"); err != nil {
			t.Fatalf("状态 %s 应合法: %v", status, err)
		}
	}
	if candidates.updates != 4 {
		t.Fatalf("四次合法更新应写仓储 4 次，实际 %d", candidates.updates)
	}
}
