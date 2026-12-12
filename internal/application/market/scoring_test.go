package market

import (
	"testing"
	"time"
)

// TestScoreOpportunityPriceGap 验证价差、卖家与内容得分的固定计算口径。
func TestScoreOpportunityPriceGap(t *testing.T) {
	// facts 是标价显著低于市场中位价的商品事实。
	facts := ListingFacts{
		ItemID: "item-1", Title: "123456789012", CategoryID: "cat-1",
		SellerKind: "shop", PriceCents: 2500, DescriptionLength: 60,
	}
	// cluster 是含 5 件商品的同款簇。
	cluster := ClusterFacts{Key: "cat-1:fp", MedianCents: 10000, Size: 5}
	// got 是评分拆解。
	got := ScoreOpportunity(facts, cluster, time.UnixMilli(1_700_000_000_000))
	if got.PriceGap != 30 || got.Velocity != 0 || got.Freshness != 0 {
		t.Fatalf("价差/热度/新鲜度不符: %+v", got)
	}
	if got.SellerQuality != 10 || got.ContentQuality != 5 {
		t.Fatalf("卖家或内容得分不符: %+v", got)
	}
	if got.CrowdingPenalty != 6 || got.RiskPenalty != 0 || got.Total != 39 {
		t.Fatalf("拥挤惩罚或总分不符: %+v", got)
	}
}

// TestScoreOpportunityInsufficientCluster 验证样本不足时不得用自身价格计算价差。
func TestScoreOpportunityInsufficientCluster(t *testing.T) {
	// facts 是缺少标题与描述的商品事实。
	facts := ListingFacts{ItemID: "item-1", SellerKind: "unknown", PriceCents: 2500}
	// cluster 只有 2 件商品，低于样本门槛。
	cluster := ClusterFacts{Key: "cat-1:fp", MedianCents: 10000, Size: 2}
	// got 是评分拆解。
	got := ScoreOpportunity(facts, cluster, time.UnixMilli(1_700_000_000_000))
	if got.PriceGap != 0 {
		t.Fatalf("样本不足时价差应为 0，实际 %d", got.PriceGap)
	}
	if got.CrowdingPenalty != 2 || got.SellerQuality != 4 || got.Total != 2 {
		t.Fatalf("样本不足时其余维度不符: %+v", got)
	}
}

// TestScoreOpportunityCrowdingPenalty 验证簇规模达到 11 时拥挤惩罚封顶。
func TestScoreOpportunityCrowdingPenalty(t *testing.T) {
	// got 是簇规模 11 的评分拆解。
	got := ScoreOpportunity(
		ListingFacts{ItemID: "item-1", PriceCents: 1000},
		ClusterFacts{Key: "cat-1:fp", MedianCents: 2000, Size: 11},
		time.UnixMilli(1_700_000_000_000),
	)
	if got.CrowdingPenalty != 15 {
		t.Fatalf("拥挤惩罚应封顶 15，实际 %d", got.CrowdingPenalty)
	}
}

// TestScoreOpportunityRiskPenaltyCappedAt60 验证多项风险叠加时惩罚封顶 60。
func TestScoreOpportunityRiskPenaltyCappedAt60(t *testing.T) {
	// facts 命中全部六类风险。
	facts := ListingFacts{
		ItemID: "item-1", RiskFlags: []RiskFlag{
			RiskCopyrightSuspected, RiskOffsiteContact, RiskLowPriceBait,
			RiskCategoryMismatch, RiskNewSeller, RiskMissingDescription,
		},
	}
	// got 是风险封顶后的评分拆解。
	got := ScoreOpportunity(facts, ClusterFacts{Size: 1}, time.UnixMilli(1_700_000_000_000))
	if got.RiskPenalty != 60 {
		t.Fatalf("风险惩罚应封顶 60，实际 %d", got.RiskPenalty)
	}
}

// TestScoreOpportunityNeverNegative 验证惩罚大于正向得分时总分归零。
func TestScoreOpportunityNeverNegative(t *testing.T) {
	// facts 是高价且命中全部风险的商品。
	facts := ListingFacts{
		ItemID: "item-1", PriceCents: 20000, RiskFlags: []RiskFlag{
			RiskCopyrightSuspected, RiskOffsiteContact, RiskLowPriceBait,
			RiskCategoryMismatch, RiskNewSeller, RiskMissingDescription,
		},
	}
	// got 是总分归零后的评分拆解。
	got := ScoreOpportunity(facts, ClusterFacts{MedianCents: 10000, Size: 11}, time.UnixMilli(1_700_000_000_000))
	if got.Total != 0 {
		t.Fatalf("总分不应为负，实际 %d", got.Total)
	}
}

// TestScoreOpportunityFreshnessNeedsPublishedAt 验证缺少上架时间时新鲜度为 0，24 小时内按指数衰减计分。
func TestScoreOpportunityFreshnessNeedsPublishedAt(t *testing.T) {
	// now 是固定时间基准。
	now := time.UnixMilli(1_700_000_000_000)
	// missing 是缺少上架时间的事实。
	missing := ScoreOpportunity(ListingFacts{ItemID: "item-1"}, ClusterFacts{Size: 1}, now)
	if missing.Freshness != 0 {
		t.Fatalf("缺少上架时间时新鲜度应为 0，实际 %d", missing.Freshness)
	}
	// dayAgo 是 24 小时前上架的事实。
	dayAgo := ScoreOpportunity(
		ListingFacts{ItemID: "item-2", PublishedAt: now.Add(-24 * time.Hour).UnixMilli()},
		ClusterFacts{Size: 1}, now,
	)
	if dayAgo.Freshness != 6 {
		t.Fatalf("24 小时前上架的新鲜度应为 6，实际 %d", dayAgo.Freshness)
	}
}

// TestDetectRiskFlags 验证侵权、站外引导、低价与描述过短四类风险可被识别且不重复。
func TestDetectRiskFlags(t *testing.T) {
	// flags 是同时命中多类风险的商品文本。
	flags := DetectRiskFlags("影视课程破解版", "加微信领取，永久会员", 500)
	// seen 用于断言同一风险只出现一次。
	seen := make(map[RiskFlag]int, len(flags))
	// flag 是当前遍历到的命中风险标记。
	for _, flag := range flags {
		seen[flag]++
	}
	// want 是当前断言应出现的风险标记。
	for _, want := range []RiskFlag{RiskCopyrightSuspected, RiskOffsiteContact, RiskLowPriceBait, RiskMissingDescription} {
		if seen[want] != 1 {
			t.Fatalf("风险 %s 应恰好出现一次，实际 %d（全部：%v）", want, seen[want], flags)
		}
	}
}
