// chat_ai_control_contract.go 定义会话级 AI 暂停与试跑的 HTTP 契约。
package server

import chatapp "xianyu-go/internal/application/chat"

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

// simulateRequest 是聊天内试跑的请求体。
type simulateRequest struct {
	// AccountID 是会话所属账号标识。
	AccountID string `json:"account_id"`
	// ChatID 是平台聊天会话标识，用于取对话历史与商品上下文。
	ChatID string `json:"chat_id"`
	// ItemID 是本次试跑绑定的商品标识；为空时准入层直接跳过。
	ItemID string `json:"item_id"`
	// Message 是假设的买家问题。
	Message string `json:"message"`
}

// simulateResponse 是试跑结果，含判定链、模型原稿与守卫后文本。
type simulateResponse struct {
	// Takeover 表示该消息是否会被 AI 接管。
	Takeover bool `json:"takeover"`
	// HitIntents 是命中的意图名。
	HitIntents []string `json:"hit_intents"`
	// Intent 是意图标签。
	Intent string `json:"intent"`
	// Model 是实际调用的模型名。
	Model string `json:"model"`
	// SystemPrompt 是按生产链路拼装的系统提示全文。
	SystemPrompt string `json:"system_prompt"`
	// Reply 是模型原稿。
	Reply string `json:"reply"`
	// GuardedReply 是过守卫后的文本。
	GuardedReply string `json:"guarded_reply"`
	// GuardReason 是守卫改写原因。
	GuardReason string `json:"guard_reason"`
	// GuardHit 表示回复被守卫改写。
	GuardHit bool `json:"guard_hit"`
	// LatencyMS 是模型调用耗时毫秒。
	LatencyMS int64 `json:"latency_ms"`
	// Warnings 是配置读取降级说明。
	Warnings []string `json:"warnings"`
	// NotRun 是本次试跑没有经过的生产环节，避免结论被当成线上行为。
	NotRun []string `json:"not_run"`
}

// newSimulateResponse 把应用层试跑结果转换为 HTTP DTO，并固定声明未经过的环节。
func newSimulateResponse(outcome chatapp.SimulationOutcome) simulateResponse {
	// notRun 是试跑刻意跳过的生产环节，前端必须原样展示。
	notRun := []string{"防抖", "发送限流闸门", "报价绑定", "真实投递", "回显确认"}
	// warnings 为空时输出空切片而不是 null。
	warnings := outcome.Warnings
	if warnings == nil {
		warnings = []string{}
	}
	// hitIntents 为空时输出空切片而不是 null。
	hitIntents := outcome.HitIntents
	if hitIntents == nil {
		hitIntents = []string{}
	}
	return simulateResponse{
		Takeover: outcome.Takeover, HitIntents: hitIntents, Intent: outcome.Intent, Model: outcome.Model,
		SystemPrompt: outcome.SystemPrompt, Reply: outcome.Reply, GuardedReply: outcome.GuardedReply,
		GuardReason: outcome.GuardReason, GuardHit: outcome.GuardHit, LatencyMS: outcome.LatencyMS,
		Warnings: warnings, NotRun: notRun,
	}
}
