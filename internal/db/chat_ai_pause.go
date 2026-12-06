// chat_ai_pause.go 保存会话级 AI 暂停状态的写入口。
package db

import (
	"context"
	"strings"
)

// SetChatAIPause 设置会话级 AI 暂停截止时间，返回是否命中当前用户可写的会话。
// userID 用于归属过滤；until 取 0 表示恢复、-1 表示一直暂停、正数表示暂停到该 Unix 秒。
func (s *ChatStore) SetChatAIPause(ctx context.Context, userID int64, cookieID, chatID string, until int64) (bool, error) {
	// result、err 保存带归属子查询的更新结果与错误，避免越权修改他人会话。
	result, err := s.DB.ExecContext(ctx, `UPDATE chat_sessions SET ai_paused_until=?
		WHERE cookie_id=? AND chat_id=?
		  AND EXISTS(SELECT 1 FROM cookies c WHERE c.id=chat_sessions.cookie_id AND c.user_id=?)`,
		until, strings.TrimSpace(cookieID), strings.TrimSpace(chatID), userID)
	if err != nil {
		return false, err
	}
	// affected 是命中的会话数量；零行表示会话不存在或不属于当前用户。
	affected, affectedErr := result.RowsAffected()
	if affectedErr != nil {
		return false, affectedErr
	}
	return affected > 0, nil
}
