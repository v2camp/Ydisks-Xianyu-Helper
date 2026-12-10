package db

import (
	"context"
	"fmt"
	"time"
)

// attributionWindow 是归因新鲜度的统计窗口：近 7 天没有新行即视为可疑。
const attributionWindow = 7 * 24 * time.Hour

// AttributionFreshness 是两张归因表的新鲜度快照，用于判断埋点是否断流。
// 只统计行数不取时间值：时间列在两种方言里的扫描类型不同，行数足以判定断流。
type AttributionFreshness struct {
	// DecisionRows7d 是 ai_decision_log 近 7 天的行数。
	DecisionRows7d int
	// GenerationRows7d 是 ai_generation_log 近 7 天的行数。
	GenerationRows7d int
	// DecisionRowsTotal 是 ai_decision_log 的全量行数。
	DecisionRowsTotal int
	// GenerationRowsTotal 是 ai_generation_log 的全量行数。
	GenerationRowsTotal int
}

// AttributionFreshness 统计两张归因表在 now 之前 7 天内与全量的行数。
// now 由调用方提供便于测试；查询带时间下界，可命中 created_at 索引，不做全表扫描。
func (a *AIReply) AttributionFreshness(ctx context.Context, now time.Time) (AttributionFreshness, error) {
	// snapshot 是本轮统计结果。
	var snapshot AttributionFreshness
	// cutoff 是统计窗口的起点，按 UTC 传入以对齐 created_at 的存储语义。
	cutoff := now.Add(-attributionWindow).UTC()
	// decisionErr 是决策表统计失败原因。
	if decisionErr := a.DB.QueryRowContext(ctx, `
		SELECT COUNT(*), COALESCE(SUM(CASE WHEN created_at >= ? THEN 1 ELSE 0 END), 0)
		FROM ai_decision_log`, cutoff).Scan(&snapshot.DecisionRowsTotal, &snapshot.DecisionRows7d); decisionErr != nil {
		return snapshot, fmt.Errorf("统计 ai_decision_log 新鲜度失败: %w", decisionErr)
	}
	// generationErr 是生成表统计失败原因。
	if generationErr := a.DB.QueryRowContext(ctx, `
		SELECT COUNT(*), COALESCE(SUM(CASE WHEN created_at >= ? THEN 1 ELSE 0 END), 0)
		FROM ai_generation_log`, cutoff).Scan(&snapshot.GenerationRowsTotal, &snapshot.GenerationRows7d); generationErr != nil {
		return snapshot, fmt.Errorf("统计 ai_generation_log 新鲜度失败: %w", generationErr)
	}
	return snapshot, nil
}
