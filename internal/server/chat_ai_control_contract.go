// chat_ai_control_contract.go 定义会话级 AI 暂停的 HTTP 契约。
package server

// aiControlRequest 是会话级 AI 暂停与恢复的请求体。
type aiControlRequest struct {
	// AccountID 是会话所属账号标识。
	AccountID string `json:"account_id"`
	// ChatID 是平台聊天会话标识。
	ChatID string `json:"chat_id"`
	// Paused 为真表示暂停，为假表示恢复。
	Paused bool `json:"paused"`
	// DurationMinutes 是暂停时长：负数表示一直暂停，0 表示默认 120 分钟，正数表示分钟数。
	DurationMinutes int `json:"duration_minutes"`
}

// aiControlResponse 是暂停状态写入后的响应体。
type aiControlResponse struct {
	// AIPausedUntil 是写入后的暂停截止时间：0=未暂停，-1=一直暂停，正数=Unix 秒。
	AIPausedUntil int64 `json:"ai_paused_until"`
}
