package market

import (
	"math"
	"strings"
	"time"
	"unicode/utf8"
)

// 机会分各维度上限；总分为 0 到 100。
const (
	// maxPriceGapScore 是价差维度上限。
	maxPriceGapScore = 40
	// maxVelocityScore 是热度增速维度上限。
	maxVelocityScore = 20
	// maxFreshnessScore 是新鲜度维度上限。
	maxFreshnessScore = 15
	// maxSellerScore 是卖家质量维度上限。
	maxSellerScore = 10
	// maxContentScore 是内容完整度维度上限。
	maxContentScore = 5
	// maxCrowdingPenalty 是供给拥挤惩罚上限。
	maxCrowdingPenalty = 15
	// maxRiskPenalty 是风险惩罚上限。
	maxRiskPenalty = 60
	// velocityReferencePerHour 是热度增速达到满分所需的每小时想要增量。
	velocityReferencePerHour = 5.0
	// freshnessHalfLifeHours 是新鲜度指数衰减的时间常数。
	freshnessHalfLifeHours = 24.0
)

// ListingFacts 是评分所需的商品事实。
type ListingFacts struct {
	// ItemID 是平台商品标识。
	ItemID string
	// Title 是商品标题，用于判断内容完整度。
	Title string
	// CategoryID 是平台类目标识。
	CategoryID string
	// SellerKind 是卖家类型：personal、shop 或 unknown。
	SellerKind string
	// PriceCents 是商品标价，单位分。
	PriceCents int64
	// WantDeltaPerHour 是每小时想要增量；M1 无数据时为 0。
	WantDeltaPerHour float64
	// PublishedAt 是平台上架时间，Unix 毫秒；未知时为 0。
	PublishedAt int64
	// DescriptionLength 是描述文本的字符数。
	DescriptionLength int
	// RiskFlags 是已识别的风险标记。
	RiskFlags []RiskFlag
}

// ClusterFacts 是评分所需的同款簇事实。
type ClusterFacts struct {
	// Key 是簇键。
	Key string
	// MedianCents 是簇内价格中位数，单位分。
	MedianCents int64
	// Size 是簇内商品数量。
	Size int
}

// ScoreBreakdown 是机会分拆解；Total 为最终得分。
type ScoreBreakdown struct {
	// PriceGap 是价差得分。
	PriceGap int
	// Velocity 是热度增速得分。
	Velocity int
	// Freshness 是新鲜度得分。
	Freshness int
	// SellerQuality 是卖家质量得分。
	SellerQuality int
	// ContentQuality 是内容完整度得分。
	ContentQuality int
	// CrowdingPenalty 是供给拥挤惩罚。
	CrowdingPenalty int
	// RiskPenalty 是风险惩罚。
	RiskPenalty int
	// Total 是最终机会分，0 到 100。
	Total int
}

// ScoreOpportunity 计算确定性的机会分拆解。
// 簇规模小于 3 时不计算价差，避免用商品自身价格伪造市场参考。
func ScoreOpportunity(facts ListingFacts, cluster ClusterFacts, now time.Time) ScoreBreakdown {
	// breakdown 是累积的评分结果。
	var breakdown ScoreBreakdown
	if cluster.Size >= 3 && cluster.MedianCents > 0 && facts.PriceCents > 0 {
		// gap 是相对中位价的降价比例。
		gap := float64(cluster.MedianCents-facts.PriceCents) / float64(cluster.MedianCents)
		breakdown.PriceGap = roundScore(clamp01(gap) * maxPriceGapScore)
	}
	breakdown.Velocity = roundScore(clamp01(facts.WantDeltaPerHour/velocityReferencePerHour) * maxVelocityScore)
	if facts.PublishedAt > 0 {
		// hours 是上架至今的小时数，未来时间按 0 处理。
		hours := float64(now.UnixMilli()-facts.PublishedAt) / float64(time.Hour/time.Millisecond)
		if hours < 0 {
			hours = 0
		}
		breakdown.Freshness = roundScore(math.Exp(-hours/freshnessHalfLifeHours) * maxFreshnessScore)
	}
	switch facts.SellerKind {
	case "shop":
		breakdown.SellerQuality = maxSellerScore
	case "personal":
		breakdown.SellerQuality = 7
	default:
		breakdown.SellerQuality = 4
	}
	// hasTitle、hasDesc 是内容完整度的两个条件。
	hasTitle := utf8.RuneCountInString(strings.TrimSpace(facts.Title)) >= 10
	// hasDesc 是描述是否达到完整度阈值的判断结果。
	hasDesc := facts.DescriptionLength >= 50
	switch {
	case hasTitle && hasDesc:
		breakdown.ContentQuality = maxContentScore
	case hasTitle || hasDesc:
		breakdown.ContentQuality = 3
	}
	if cluster.Size > 1 {
		breakdown.CrowdingPenalty = roundScore(clamp01(float64(cluster.Size-1)/10) * maxCrowdingPenalty)
	}
	// penalty 是风险标记累计扣分。
	penalty := 0
	// flag 是当前参与扣分的风险标记。
	for _, flag := range facts.RiskFlags {
		penalty += riskPenaltyOf(flag)
	}
	if penalty > maxRiskPenalty {
		penalty = maxRiskPenalty
	}
	breakdown.RiskPenalty = penalty
	// total 是正向得分扣减惩罚后的结果。
	total := breakdown.PriceGap + breakdown.Velocity + breakdown.Freshness +
		breakdown.SellerQuality + breakdown.ContentQuality - breakdown.CrowdingPenalty - breakdown.RiskPenalty
	if total < 0 {
		total = 0
	}
	breakdown.Total = total
	return breakdown
}

// clamp01 把浮点值限制在 0 到 1。
func clamp01(value float64) float64 {
	if value < 0 {
		return 0
	}
	if value > 1 {
		return 1
	}
	return value
}

// roundScore 把浮点得分四舍五入为整数。
func roundScore(value float64) int {
	return int(math.Round(value))
}
