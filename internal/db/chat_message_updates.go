// chat_message_updates.go 保存按消息键补齐展示分类、内容与媒体时长的窄更新。
package db

import "context"

// UpdateMessageContent 用历史接口暴露的富媒体分类与地址纠正已持久化占位消息。
// ctx 控制数据库更新生命周期；cookieID 和 key 定位消息；messageType 和 content 是新的非敏感展示内容。
func (s *ChatStore) UpdateMessageContent(ctx context.Context, cookieID, key, messageType, content string) error {
	// err 保存更新消息展示分类与内容地址时的数据库错误。
	_, err := s.DB.ExecContext(ctx, `UPDATE chat_messages SET message_type=?,content=?
		WHERE cookie_id=? AND message_key=?`, messageType, content, cookieID, key)
	return err
}

// UpdateMessageMediaDuration 用历史载荷中的秒级时长补齐已持久化语音消息。
// ctx 控制数据库更新生命周期；cookieID 和 key 定位消息；duration 以秒为单位，零值代表平台未提供。
func (s *ChatStore) UpdateMessageMediaDuration(ctx context.Context, cookieID, key string, duration int64) error {
	// err 保存更新富媒体时长时的数据库错误，调用方据此决定是否返回历史刷新失败。
	_, err := s.DB.ExecContext(ctx, `UPDATE chat_messages SET media_duration=?
		WHERE cookie_id=? AND message_key=?`, duration, cookieID, key)
	return err
}
