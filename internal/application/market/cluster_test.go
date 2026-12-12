package market

import "testing"

// TestNormalizeTitleRemovesNoiseAndPunctuation 验证噪音词与标点被剔除，只保留核心词。
func TestNormalizeTitleRemovesNoiseAndPunctuation(t *testing.T) {
	// got 是归一化后的标题。
	got := NormalizeTitle("【秒发】全新 某课程 包更新！")
	if got != "某课程" {
		t.Fatalf("归一化结果=%q，期望 %q", got, "某课程")
	}
}

// TestTitleFingerprintStableAcrossNoise 验证仅噪音不同的标题指纹一致，核心词不同则指纹不同。
func TestTitleFingerprintStableAcrossNoise(t *testing.T) {
	// first、second 是仅噪音不同的两条归一化标题。
	first := NormalizeTitle("【秒发】全新 某课程 包更新！")
	// second 是另一条仅噪音不同的归一化标题。
	second := NormalizeTitle("某课程 现货 特价")
	if TitleFingerprint(first) != TitleFingerprint(second) {
		t.Fatalf("噪音不应改变指纹: %q vs %q", TitleFingerprint(first), TitleFingerprint(second))
	}
	if TitleFingerprint(first) == TitleFingerprint(NormalizeTitle("另一门课程")) {
		t.Fatal("核心词不同的标题不应得到相同指纹")
	}
}

// TestTokenSimilarityIdenticalIsOne 验证相同标题相似度为 1、无关标题为 0。
func TestTokenSimilarityIdenticalIsOne(t *testing.T) {
	// got 是相同标题的字符集合相似度，应为 1。
	if got := TokenSimilarity("考研数学资料", "考研数学资料"); got != 1 {
		t.Fatalf("相同标题相似度应为 1，实际 %v", got)
	}
	// got 是无关标题的字符集合相似度，应为 0。
	if got := TokenSimilarity("苹果手机", "考研资料"); got != 0 {
		t.Fatalf("无关标题相似度应为 0，实际 %v", got)
	}
}

// TestClusterListingsMergesSimilarTitlesWithinCategory 验证同款不同措辞合并为一个簇并取价格中位数。
func TestClusterListingsMergesSimilarTitlesWithinCategory(t *testing.T) {
	// clusters 是两条同款商品聚类后的结果。
	clusters := ClusterListings([]ClusterItem{
		{ItemID: "item-a", CategoryID: "cat-1", Title: "2025考研数学全程班课程资料", PriceCents: 1000},
		{ItemID: "item-b", CategoryID: "cat-1", Title: "2025考研数学全程班网课资料", PriceCents: 1200},
	})
	if len(clusters) != 1 {
		t.Fatalf("同款标题应合并为 1 簇，实际 %d", len(clusters))
	}
	if len(clusters[0].ItemIDs) != 2 {
		t.Fatalf("簇内应有 2 件商品，实际 %d", len(clusters[0].ItemIDs))
	}
	if clusters[0].MedianCents != 1100 {
		t.Fatalf("价格中位数应为 1100，实际 %d", clusters[0].MedianCents)
	}
	// fpA、fpB 是两条标题各自的指纹；簇键应取二者字典序较小者。
	fpA := TitleFingerprint(NormalizeTitle("2025考研数学全程班课程资料"))
	// fpB 是第二条标题的指纹。
	fpB := TitleFingerprint(NormalizeTitle("2025考研数学全程班网课资料"))
	// wantKey 是按字典序较小指纹推算出的期望簇键。
	wantKey := "cat-1:" + fpA
	if fpB < fpA {
		wantKey = "cat-1:" + fpB
	}
	if clusters[0].Key != wantKey {
		t.Fatalf("簇键应取类目与组内最小指纹: got=%q want=%q", clusters[0].Key, wantKey)
	}
}

// TestClusterListingsKeepsCategoriesSeparate 验证相同标题在不同类目下不得合并。
func TestClusterListingsKeepsCategoriesSeparate(t *testing.T) {
	// clusters 是相同标题分属两个类目的聚类结果。
	clusters := ClusterListings([]ClusterItem{
		{ItemID: "item-a", CategoryID: "cat-1", Title: "同一份资料", PriceCents: 1000},
		{ItemID: "item-b", CategoryID: "cat-2", Title: "同一份资料", PriceCents: 1000},
	})
	if len(clusters) != 2 {
		t.Fatalf("跨类目不应合并，实际簇数 %d", len(clusters))
	}
}
