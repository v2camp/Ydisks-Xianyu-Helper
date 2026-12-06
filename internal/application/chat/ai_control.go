// ai_control.go 提供会话级 AI 暂停与恢复用例。
package chat

import (
	"context"
	"strings"
	"time"
)

// AIControlInput 是一次会话级 AI 控制请求。
type AIControlInput struct {
	// AccountID 是会话所属账号标识。
	AccountID string
	// ChatID 是平台聊天会话标识。
	ChatID string
	// Paused 为真表示暂停，为假表示恢复。
	Paused bool
	// DurationMinutes 是暂停时长：负数表示一直暂停，0 表示默认 120 分钟，正数表示分钟数。
	DurationMinutes int
}

// defaultPauseMinutes 是未指定时长时的暂停分钟数，约等于一个工作时段。
const defaultPauseMinutes = 120

// foreverPausedUntil 是「一直暂停」在 chat_sessions.ai_paused_until 中的取值。
const foreverPausedUntil int64 = -1

// SetAIControl 暂停或恢复指定会话的 AI 回复，返回写入后的暂停截止时间。
// 暂停只影响自动回复，消息落库与实时推送不受影响。
func (s *Service) SetAIControl(ctx context.Context, userID int64, input AIControlInput) (int64, error) {
	// accountID 和 chatID 是去空白后的账号与会话标识。
	accountID, chatID := strings.TrimSpace(input.AccountID), strings.TrimSpace(input.ChatID)
	if s == nil || s.repository == nil || userID <= 0 || accountID == "" || chatID == "" {
		return 0, ErrInvalidInput
	}
	// until 是本次写入的暂停截止时间；恢复写 0。
	until := int64(0)
	if input.Paused {
		// now 是本次暂停的时间基准。
		now := time.Now().UTC()
		switch {
		case input.DurationMinutes < 0:
			until = foreverPausedUntil
		case input.DurationMinutes == 0:
			until = now.Add(defaultPauseMinutes * time.Minute).Unix()
		default:
			until = now.Add(time.Duration(input.DurationMinutes) * time.Minute).Unix()
		}
	}
	// matched 和 err 保存归属命中的会话与写入错误。
	matched, err := s.repository.SetChatAIPause(ctx, userID, accountID, chatID, until)
	if err != nil {
		return 0, err
	}
	if !matched {
		return 0, ErrChatSessionNotFound
	}
	return until, nil
}
