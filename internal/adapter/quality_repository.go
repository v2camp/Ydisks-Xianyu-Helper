// quality_repository.go 把会话消息仓储适配成质量视图用例需要的最小接口。
//
// 适配器负责把数据库行模型转换为应用模型，避免应用层感知持久化结构。
package adapter

import (
	"context"
	"time"

	qualityinsightapp "xianyu-go/internal/application/qualityinsight"
	"xianyu-go/internal/db"
)

// QualityRepository 是质量视图仓储适配器。
type QualityRepository struct {
	// store 是会话消息只读仓储。
	store *db.QualitySessions
}

// NewQualityRepository 构造质量视图仓储适配器；store 为 nil 时返回 nil。
func NewQualityRepository(store *db.QualitySessions) *QualityRepository {
	if store == nil {
		return nil
	}
	return &QualityRepository{store: store}
}

// LoadMessages 加载时间窗内的会话消息并转换为应用模型。
func (r *QualityRepository) LoadMessages(ctx context.Context, userID int64, cookieID string, sinceMillis int64) ([]qualityinsightapp.Message, error) {
	// rows、err 是数据库行与失败原因。
	rows, err := r.store.LoadMessages(ctx, userID, cookieID, sinceMillis)
	if err != nil {
		return nil, err
	}
	return toQualityMessages(rows), nil
}

// LoadChatMessages 加载单会话消息并转换为应用模型。
func (r *QualityRepository) LoadChatMessages(ctx context.Context, userID int64, cookieID, chatID string, limit int) ([]qualityinsightapp.Message, error) {
	// rows、err 是数据库行与失败原因。
	rows, err := r.store.LoadChatMessages(ctx, userID, cookieID, chatID, limit)
	if err != nil {
		return nil, err
	}
	return toQualityMessages(rows), nil
}

// toQualityMessages 把数据库行转换为应用模型；时间由毫秒还原为 Time。
func toQualityMessages(rows []db.QualityMessage) []qualityinsightapp.Message {
	// messages 是转换后的应用模型切片。
	messages := make([]qualityinsightapp.Message, 0, len(rows))
	// row 是当前数据库行。
	for _, row := range rows {
		messages = append(messages, qualityinsightapp.Message{
			CookieID: row.CookieID, ChatID: row.ChatID, Direction: row.Direction,
			MessageType: row.MessageType, Content: row.Content, Source: row.Source,
			SentAt: time.UnixMilli(row.SentAtMillis),
		})
	}
	return messages
}
