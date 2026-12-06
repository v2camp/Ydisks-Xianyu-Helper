// chat_diagnosis.go 把 AI 归因查询适配为聊天诊断应用端口。
package adapter

import (
	"context"

	chatapp "xianyu-go/internal/application/chat"
	"xianyu-go/internal/db"
)

// ListAIDecisions 读取指定会话的接管决策记录并转换为应用层模型。
func (r chatRepository) ListAIDecisions(ctx context.Context, userID int64, accountID, chatID string, limit int) ([]chatapp.DiagnosisRecord, error) {
	// rows 和 err 保存数据库归因记录及查询错误。
	rows, err := r.store.Chats.ListAIDecisions(ctx, userID, accountID, chatID, limit)
	if err != nil {
		return nil, err
	}
	return chatDiagnosisRecords(rows), nil
}

// ListAIGenerations 读取指定会话的生成记录并转换为应用层模型。
func (r chatRepository) ListAIGenerations(ctx context.Context, userID int64, accountID, chatID string, limit int) ([]chatapp.DiagnosisRecord, error) {
	// rows 和 err 保存数据库归因记录及查询错误。
	rows, err := r.store.Chats.ListAIGenerations(ctx, userID, accountID, chatID, limit)
	if err != nil {
		return nil, err
	}
	return chatDiagnosisRecords(rows), nil
}

// chatDiagnosisRecords 把数据库归因记录转换为应用层记录。
func chatDiagnosisRecords(rows []db.AIDiagnosisRecord) []chatapp.DiagnosisRecord {
	// records 保存脱离数据库模型的应用层归因记录。
	records := make([]chatapp.DiagnosisRecord, 0, len(rows))
	// row 是当前待转换的数据库归因记录。
	for _, row := range rows {
		records = append(records, chatapp.DiagnosisRecord{
			Kind: row.Kind, Reason: row.Reason, Takeover: row.Takeover, MessagePreview: row.MessagePreview,
			ReplyPreview: row.ReplyPreview, AnswerSource: row.AnswerSource, Guarded: row.Guarded,
			GuardReason: row.GuardReason, GroundingSource: row.GroundingSource, Model: row.Model,
			LatencyMS: row.LatencyMS, CreatedAt: row.CreatedAt,
		})
	}
	return records
}

// SetChatAIPause 设置会话级 AI 暂停截止时间，返回是否命中当前用户可写的会话。
func (r chatRepository) SetChatAIPause(ctx context.Context, userID int64, accountID, chatID string, until int64) (bool, error) {
	return r.store.Chats.SetChatAIPause(ctx, userID, accountID, chatID, until)
}
