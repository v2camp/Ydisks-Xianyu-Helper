// quality_sessions.go 提供客服质量分析所需的会话消息加载能力。
//
// 该仓储只做「按归属与时间窗取消息」，不做任何语义判定；
// 信号分类在 internal/quality，编排与过滤在 internal/application/qualityinsight。
package db

import (
	"context"
	"database/sql"
)

// QualityMessage 是参与信号分析的一条消息行；不包含任何凭证字段。
type QualityMessage struct {
	// CookieID 是账号标识。
	CookieID string
	// ChatID 是会话标识。
	ChatID string
	// Direction 是消息方向：incoming 表示买家。
	Direction string
	// MessageType 是消息类型。
	MessageType string
	// Content 是消息正文。
	Content string
	// Source 是回复来源；历史行为空，统一读成 unknown。
	Source string
	// SentAtMillis 是消息时间（Unix 毫秒）。
	SentAtMillis int64
}

// QualitySessions 是会话消息的只读仓储。
type QualitySessions struct {
	// DB 是底层连接；只执行查询。
	DB *sql.DB
	// Dialect 是方言标识，保证与其它仓储构造一致。
	Dialect Dialect
}

// LoadMessages 按用户归属与时间窗返回已排序的会话消息。
// userID 是归属用户；cookieID 非空时只取该账号；sinceMillis 是时间窗起点。
// 排序为账号、会话、时间升序，供上层顺序聚合。
func (q *QualitySessions) LoadMessages(ctx context.Context, userID int64, cookieID string, sinceMillis int64) ([]QualityMessage, error) {
	if userID <= 0 {
		return nil, nil
	}
	// query 按归属过滤，保证同一会话的消息连续且有序。
	query := `SELECT m.cookie_id, m.chat_id, m.direction, m.message_type, m.content, m.sent_at, COALESCE(m.source, 'unknown')
FROM chat_messages m
JOIN cookies c ON c.id = m.cookie_id
WHERE c.user_id = ? AND m.sent_at >= ?`
	// args 是查询参数。
	args := []any{userID, sinceMillis}
	if cookieID != "" {
		query += ` AND m.cookie_id = ?`
		args = append(args, cookieID)
	}
	query += ` ORDER BY m.cookie_id, m.chat_id, m.sent_at, m.id`
	// rows、err 是结果集与查询失败原因。
	rows, err := q.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	// messages 是加载到的消息。
	messages := make([]QualityMessage, 0, 256)
	for rows.Next() {
		// message 是当前行。
		var message QualityMessage
		// scanErr 是当前行扫描失败原因。
		if scanErr := rows.Scan(&message.CookieID, &message.ChatID, &message.Direction,
			&message.MessageType, &message.Content, &message.SentAtMillis, &message.Source); scanErr != nil {
			return nil, scanErr
		}
		messages = append(messages, message)
	}
	// err 是遍历结果集失败原因。
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return messages, nil
}

// LoadChatMessages 返回单会话最近 limit 条消息，按时间升序；accountID 与 chatID 都必填。
func (q *QualitySessions) LoadChatMessages(ctx context.Context, userID int64, cookieID, chatID string, limit int) ([]QualityMessage, error) {
	if userID <= 0 || cookieID == "" || chatID == "" || limit <= 0 {
		return nil, nil
	}
	// query 先按时间倒序取最近 limit 条，外层再升序还原对话顺序。
	query := `SELECT * FROM (
    SELECT m.cookie_id, m.chat_id, m.direction, m.message_type, m.content, m.sent_at, COALESCE(m.source, 'unknown') AS src
    FROM chat_messages m
    JOIN cookies c ON c.id = m.cookie_id
    WHERE c.user_id = ? AND m.cookie_id = ? AND m.chat_id = ?
    ORDER BY m.sent_at DESC, m.id DESC
    LIMIT ?
) latest ORDER BY sent_at ASC`
	// rows、err 是结果集与查询失败原因。
	rows, err := q.DB.QueryContext(ctx, query, userID, cookieID, chatID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	// messages 是加载到的消息。
	messages := make([]QualityMessage, 0, limit)
	for rows.Next() {
		// message 是当前行。
		var message QualityMessage
		// scanErr 是当前行扫描失败原因。
		if scanErr := rows.Scan(&message.CookieID, &message.ChatID, &message.Direction,
			&message.MessageType, &message.Content, &message.SentAtMillis, &message.Source); scanErr != nil {
			return nil, scanErr
		}
		messages = append(messages, message)
	}
	// err 是遍历结果集失败原因。
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return messages, nil
}
