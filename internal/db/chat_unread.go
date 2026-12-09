// chat_unread.go 承载会话未读统计：把「本地有没有数据」与「有多少未读」分开表达，
// 供会话同步在本地无数据时回退平台红点。此处独立成文件，避免 chat.go 越过 800 行门禁。
package db

import (
	"context"
	"database/sql"
)

// CountUnreadUserMessages 返回入站真实用户未读数；无消息行时返回 sql.ErrNoRows 供调用方回退平台红点。
func (s *ChatStore) CountUnreadUserMessages(ctx context.Context, cookieID, chatID string) (int, error) {
	// count 是入站真实用户消息里的未读条数；total 是该会话的本地消息总条数。
	var count, total int
	// err 保存聚合查询错误；以会话行左连接消息，保证「有消息但全部已读」也能返回 0 而不是回退平台红点。
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(m.id),
		COUNT(CASE WHEN m.direction='incoming' AND m.message_type<>'system' AND m.read_status<>2 THEN 1 END)
		FROM chat_sessions s LEFT JOIN chat_messages m ON m.cookie_id=s.cookie_id AND m.chat_id=s.chat_id
		WHERE s.cookie_id=? AND s.chat_id=?`, cookieID, chatID).Scan(&total, &count)
	if err != nil {
		return 0, err
	}
	if total == 0 {
		// 本地没有这条会话的任何消息（例如刚登录尚未回灌历史），交由调用方回退平台红点。
		return 0, sql.ErrNoRows
	}
	return count, nil
}
