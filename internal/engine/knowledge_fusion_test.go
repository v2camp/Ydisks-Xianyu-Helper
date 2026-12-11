package engine

import (
	"context"
	"strings"
	"testing"

	"xianyu-go/internal/db"
	"xianyu-go/internal/knowledge"
)

// fakeEmbedder 是可控的 embedding 替身。
type fakeEmbedder struct {
	// fail 表示是否强制失败。
	fail bool
}

// Embed 返回固定维度向量；失败时返回错误。
func (f *fakeEmbedder) Embed(_ context.Context, texts []string) ([][]float32, error) {
	if f.fail {
		return nil, knowledge.ErrEmbedderDisabled
	}
	// vectors 是每个输入的固定向量。
	vectors := make([][]float32, 0, len(texts))
	for range texts {
		vectors = append(vectors, []float32{1, 0})
	}
	return vectors, nil
}

// Dim 返回固定维度。
func (f *fakeEmbedder) Dim() int { return 2 }

// TestFuseRRF 断言两路结果融合后顺序、去重与截断。
func TestFuseRRF(t *testing.T) {
	// keywordIDs 是关键词命中序列。
	keywordIDs := []int64{1, 2}
	// vectorIDs 是向量召回序列，3 与 1 重叠。
	vectorIDs := []knowledge.ScoredID{{ID: 3, Score: 0.9}, {ID: 1, Score: 0.8}}
	// fused 是融合结果。
	fused := fuseRRF(keywordIDs, vectorIDs, 3)
	if len(fused) != 3 {
		t.Fatalf("融合结果数量不符: %v", fused)
	}
	// 1 同时被两路命中，应排第一。
	if fused[0] != 1 {
		t.Fatalf("双路命中应排第一: %v", fused)
	}
	// 去重后不应重复。
	seen := map[int64]bool{}
	// id 是当前融合主键。
	for _, id := range fused {
		if seen[id] {
			t.Fatalf("融合结果重复: %v", fused)
		}
		seen[id] = true
	}
	// k<=0 返回空。
	if got := fuseRRF(keywordIDs, vectorIDs, 0); len(got) != 0 {
		t.Fatalf("k=0 应返回空: %v", got)
	}
}

// TestLoadKnowledgeHitsKeywordOnly 未注入向量能力时只用关键词命中。
func TestLoadKnowledgeHitsKeywordOnly(t *testing.T) {
	// s、cleanup 是带账号的测试 store。
	s, cleanup := newAIStore(t)
	defer cleanup()
	// ctx 是本地库上下文。
	ctx := context.Background()
	// ownerID 是账号所有者。
	ownerID, err := s.Cookies.GetOwnerID(ctx, "cid")
	if err != nil {
		t.Fatalf("GetOwnerID: %v", err)
	}
	// 命中条目与不相关条目。
	// createErr 是创建命中条目失败原因。
	if createErr := s.KnowledgeEntries.Create(ctx, &db.KnowledgeEntry{
		UserID: ownerID, Scope: "global", Kind: "policy", Title: "发货时效", Content: "48 小时内发出", Enabled: true, Source: "human",
	}); createErr != nil {
		t.Fatalf("创建条目: %v", createErr)
	}
	// createErr 是创建无关条目失败原因。
	if createErr := s.KnowledgeEntries.Create(ctx, &db.KnowledgeEntry{
		UserID: ownerID, Scope: "global", Kind: "policy", Title: "退款政策", Content: "不支持退款", Enabled: true, Source: "human",
	}); createErr != nil {
		t.Fatalf("创建条目: %v", createErr)
	}
	// a 是无向量能力的回复器。
	a := NewAIReplier("cid", s, nil)
	// hits 是检索结果。
	hits := a.loadKnowledgeHits(ctx, ownerID, "cid", 0, "多久能发货")
	if len(hits) != 1 || !strings.Contains(hits[0].Content, "48 小时") {
		t.Fatalf("关键词命中不符: %+v", hits)
	}
}

// TestKnowledgeFallbackWhenEmbedderUnavailable embedding 失败时回落关键词，结果不减少。
func TestKnowledgeFallbackWhenEmbedderUnavailable(t *testing.T) {
	// s、cleanup 是带账号的测试 store。
	s, cleanup := newAIStore(t)
	defer cleanup()
	// ctx 是本地库上下文。
	ctx := context.Background()
	// ownerID 是账号所有者。
	ownerID, err := s.Cookies.GetOwnerID(ctx, "cid")
	if err != nil {
		t.Fatalf("GetOwnerID: %v", err)
	}
	// createErr 是创建条目失败原因。
	if createErr := s.KnowledgeEntries.Create(ctx, &db.KnowledgeEntry{
		UserID: ownerID, Scope: "global", Kind: "policy", Title: "发货时效", Content: "48 小时内发出", Enabled: true, Source: "human",
	}); createErr != nil {
		t.Fatalf("创建条目: %v", createErr)
	}
	// a 注入会失败的 embedder。
	a := NewAIReplier("cid", s, nil).WithKnowledgeVector(&fakeEmbedder{fail: true}, knowledge.NewMemoryVectorStore())
	// hits 是检索结果，必须仍有关键词命中。
	hits := a.loadKnowledgeHits(ctx, ownerID, "cid", 0, "多久能发货")
	if len(hits) != 1 {
		t.Fatalf("降级后应保留关键词命中: %+v", hits)
	}
}

// TestKnowledgeContextDefiniteFactPrecedesFAQ 确定事实段必须排在知识条目与 FAQ 之前。
func TestKnowledgeContextDefiniteFactPrecedesFAQ(t *testing.T) {
	// k 是带 FAQ 的语料配置。
	k := &aiKnowledgeConfig{FAQ: []aiFAQItem{{Category: "发货", Match: "发货", Answer: "以详情为准"}}}
	// live 是带货品档案事实与发货渠道的注入数据。
	live := liveKnowledge{
		DeliveryHint: "【该商品确定发货方式】百度网盘。",
		ProductFacts: []string{"构成：全 34 集"},
	}
	// ctx 是拼装后的知识上下文。
	ctx := k.buildKnowledgeContext("怎么发货", live)
	// productIdx 是货品事实段位置。
	productIdx := strings.Index(ctx, "构成：全 34 集")
	// faqIdx 是 FAQ 段位置。
	faqIdx := strings.Index(ctx, "店铺知识")
	if productIdx < 0 || faqIdx < 0 {
		t.Fatalf("两段都应存在: %s", ctx)
	}
	if productIdx > faqIdx {
		t.Fatalf("货品事实必须早于 FAQ: %s", ctx)
	}
}

// TestBuildKnowledgeEntryContext 覆盖条目拼接与空正文跳过。
func TestBuildKnowledgeEntryContext(t *testing.T) {
	// entries 含一条有效与一条空正文条目。
	entries := []*db.KnowledgeEntry{
		{ID: 1, Content: "48 小时内发出"},
		{ID: 2, Content: "  "},
	}
	// got 是拼接结果。
	got := buildKnowledgeEntryContext(entries)
	if !strings.Contains(got, "48 小时内发出") {
		t.Fatalf("缺有效条目: %s", got)
	}
	if strings.Contains(got, "- \n") {
		t.Fatalf("空条目不应输出: %s", got)
	}
	// 全空时返回空串。
	if empty := buildKnowledgeEntryContext([]*db.KnowledgeEntry{{ID: 3, Content: ""}}); empty != "" {
		t.Fatalf("全空应返回空串: %q", empty)
	}
}

// TestVectorHitIDsWithEmbedder 覆盖注入向量能力后的召回路径。
func TestVectorHitIDsWithEmbedder(t *testing.T) {
	// s、cleanup 是带账号的测试 store。
	s, cleanup := newAIStore(t)
	defer cleanup()
	// ctx 是本地库上下文。
	ctx := context.Background()
	// ownerID 是账号所有者。
	ownerID, err := s.Cookies.GetOwnerID(ctx, "cid")
	if err != nil {
		t.Fatalf("GetOwnerID: %v", err)
	}
	// createErr 是创建条目失败原因。
	if createErr := s.KnowledgeEntries.Create(ctx, &db.KnowledgeEntry{
		UserID: ownerID, Scope: "global", Kind: "policy", Title: "发货", Content: "48 小时", Enabled: true, Source: "human",
	}); createErr != nil {
		t.Fatalf("创建条目: %v", createErr)
	}
	// a 注入可用的 embedder 与内存索引。
	a := NewAIReplier("cid", s, nil).WithKnowledgeVector(&fakeEmbedder{}, knowledge.NewMemoryVectorStore())
	// hits 是检索结果，向量路径返回后仍应有命中。
	hits := a.loadKnowledgeHits(ctx, ownerID, "cid", 0, "发货")
	if len(hits) == 0 {
		t.Fatal("向量路径应返回命中")
	}
}

// TestKnowledgeScopePriority 货品条目必须排在账号与全局条目之前。
func TestKnowledgeScopePriority(t *testing.T) {
	// s、cleanup 是带账号的测试 store。
	s, cleanup := newAIStore(t)
	defer cleanup()
	// ctx 是本地库上下文。
	ctx := context.Background()
	// ownerID 是账号所有者。
	ownerID, err := s.Cookies.GetOwnerID(ctx, "cid")
	if err != nil {
		t.Fatalf("GetOwnerID: %v", err)
	}
	// 三条同关键词、不同作用域的条目。
	entries := []*db.KnowledgeEntry{
		{UserID: ownerID, Scope: "global", Kind: "policy", Title: "发货", Content: "全局发货说明", Enabled: true, Source: "human"},
		{UserID: ownerID, Scope: "account", ScopeID: "cid", Kind: "policy", Title: "发货", Content: "账号发货说明", Enabled: true, Source: "human"},
		{UserID: ownerID, Scope: "product", ScopeID: "1", Kind: "policy", Title: "发货", Content: "货品发货说明", Enabled: true, Source: "human"},
	}
	// entry 是当前待写入条目。
	for _, entry := range entries {
		// createErr 是创建条目失败原因。
		if createErr := s.KnowledgeEntries.Create(ctx, entry); createErr != nil {
			t.Fatalf("创建条目: %v", createErr)
		}
	}
	// a 是关键词-only 回复器。
	a := NewAIReplier("cid", s, nil)
	// hits 是检索结果。
	hits := a.loadKnowledgeHits(ctx, ownerID, "cid", 1, "发货")
	if len(hits) != 3 {
		t.Fatalf("应命中三条: %+v", hits)
	}
	if hits[0].Scope != "product" || hits[1].Scope != "account" || hits[2].Scope != "global" {
		t.Fatalf("作用域优先级不符: %s,%s,%s", hits[0].Scope, hits[1].Scope, hits[2].Scope)
	}
}
