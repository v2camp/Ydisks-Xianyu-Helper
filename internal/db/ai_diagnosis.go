// ai_diagnosis.go 提供聊天内 AI 诊断所需的只读归因查询。
package db

import (
	"context"
	"strings"
)

// AIDiagnosisRecord 是一条 AI 归因记录；decision 与 generation 共用结构，未适用字段保持零值。
// Kind 取 decision 或 generation，用于前端区分「为什么接管」与「答了什么」。
type AIDiagnosisRecord struct {
	// Kind 是记录类别。
	Kind string
	// Reason 是决策原因码，仅 decision 记录有值。
	Reason string
	// Takeover 表示该轮是否由 AI 接管，仅 decision 记录有值。
	Takeover bool
	// MessagePreview 是买家消息的截断预览。
	MessagePreview string
	// ReplyPreview 是 AI 回复的截断预览，仅 generation 记录有值。
	ReplyPreview string
	// AnswerSource 是答案来源，仅 generation 记录有值。
	AnswerSource string
	// Guarded 表示回复被生成后守卫改写，仅 generation 记录有值。
	Guarded bool
	// GuardReason 是守卫改写原因。
	GuardReason string
	// GroundingSource 是事实来源维度。
	GroundingSource string
	// Model 是实际调用的模型名。
	Model string
	// LatencyMS 是生成耗时毫秒。
	LatencyMS int64
	// CreatedAt 是记录创建时间的 Unix 秒。
	CreatedAt int64
}

// createdEpochExpr 返回把归因表时间列转为 Unix 秒的方言表达式。
// 两个方言的列都是 timestamp without time zone 且按 UTC 存储，直接扫描为整数会失败或差 8 小时。
func createdEpochExpr(dialect Dialect, column string) string {
	if dialect == DialectSQLite {
		return "CAST(strftime('%s', " + column + ") AS INTEGER)"
	}
	return "CAST(EXTRACT(EPOCH FROM " + column + ") AS BIGINT)"
}

// ListAIDecisions 按用户归属读取指定会话最近的接管决策记录，最新的排在最前。
func (s *ChatStore) ListAIDecisions(ctx context.Context, userID int64, cookieID, chatID string, limit int) ([]AIDiagnosisRecord, error) {
	// createdExpr 是方言相关的创建时间表达式。
	createdExpr := createdEpochExpr(s.Dialect, "d.created_at")
	// query 通过 cookies 归属过滤，禁止越权读取其他用户的会话归因。
	query := `SELECT d.reason,d.takeover,d.message_preview,` + createdExpr + `
		FROM ai_decision_log d JOIN cookies c ON c.id=d.cookie_id
		WHERE c.user_id=? AND d.cookie_id=? AND d.chat_id=?
		ORDER BY d.id DESC LIMIT ?`
	// rows 和 err 保存查询结果与错误。
	rows, err := s.DB.QueryContext(ctx, query, userID, strings.TrimSpace(cookieID), strings.TrimSpace(chatID), normalizeDiagnosisLimit(limit))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	// result 保存按时间倒序的决策记录。
	result := make([]AIDiagnosisRecord, 0, limit)
	for rows.Next() {
		// record 是当前扫描出的决策记录。
		record := AIDiagnosisRecord{Kind: "decision"}
		// scanErr 是当前行的字段映射错误。
		if scanErr := rows.Scan(&record.Reason, &record.Takeover, &record.MessagePreview, &record.CreatedAt); scanErr != nil {
			return nil, scanErr
		}
		result = append(result, record)
	}
	return result, rows.Err()
}

// ListAIGenerations 按用户归属读取指定会话最近的生成记录，最新的排在最前。
func (s *ChatStore) ListAIGenerations(ctx context.Context, userID int64, cookieID, chatID string, limit int) ([]AIDiagnosisRecord, error) {
	// createdExpr 是方言相关的创建时间表达式。
	createdExpr := createdEpochExpr(s.Dialect, "g.created_at")
	// query 通过 cookies 归属过滤；guard_reason 与 grounding_source 是解释回复来源的关键字段。
	query := `SELECT g.answer_source,g.guarded,g.guard_reason,g.grounding_source,g.model,g.latency_ms,g.reply_preview,` + createdExpr + `
		FROM ai_generation_log g JOIN cookies c ON c.id=g.cookie_id
		WHERE c.user_id=? AND g.cookie_id=? AND g.chat_id=?
		ORDER BY g.id DESC LIMIT ?`
	// rows 和 err 保存查询结果与错误。
	rows, err := s.DB.QueryContext(ctx, query, userID, strings.TrimSpace(cookieID), strings.TrimSpace(chatID), normalizeDiagnosisLimit(limit))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	// result 保存按时间倒序的生成记录。
	result := make([]AIDiagnosisRecord, 0, limit)
	for rows.Next() {
		// record 是当前扫描出的生成记录。
		record := AIDiagnosisRecord{Kind: "generation"}
		// scanErr 是当前行的字段映射错误。
		if scanErr := rows.Scan(&record.AnswerSource, &record.Guarded, &record.GuardReason, &record.GroundingSource,
			&record.Model, &record.LatencyMS, &record.ReplyPreview, &record.CreatedAt); scanErr != nil {
			return nil, scanErr
		}
		result = append(result, record)
	}
	return result, rows.Err()
}

// normalizeDiagnosisLimit 把诊断查询条数收敛到 1–200，默认 50。
func normalizeDiagnosisLimit(limit int) int {
	if limit <= 0 || limit > 200 {
		return 50
	}
	return limit
}
