// simulate.go 提供聊天内试跑用例：生成一条回复但不投递。
package chat

import (
	"context"
	"strings"
)

// SimulationInput 是一次试跑请求。
type SimulationInput struct {
	// AccountID 是会话所属账号标识。
	AccountID string
	// ChatID 是平台聊天会话标识，用于取对话历史与商品上下文。
	ChatID string
	// ItemID 是本次试跑绑定的商品标识；为空时准入层直接跳过。
	ItemID string
	// Message 是假设的买家问题。
	Message string
}

// SimulationOutcome 是一次试跑的结论；字段与引擎试跑结果同构，不含凭证。
type SimulationOutcome struct {
	// Takeover 表示该消息是否会被 AI 接管；为假时不产生模型调用。
	Takeover bool
	// HitIntents 是命中的意图名。
	HitIntents []string
	// Intent 是意图标签。
	Intent string
	// Model 是实际调用的模型名。
	Model string
	// SystemPrompt 是按生产链路拼装的系统提示全文。
	SystemPrompt string
	// Reply 是模型原稿。
	Reply string
	// GuardedReply 是过守卫后的文本。
	GuardedReply string
	// GuardReason 是守卫改写原因。
	GuardReason string
	// GuardHit 表示回复被守卫改写。
	GuardHit bool
	// LatencyMS 是模型调用耗时毫秒。
	LatencyMS int64
	// Warnings 是配置读取降级说明。
	Warnings []string
}

// Simulate 用当前生效配置试跑一条假设消息；只读，不发送也不写任何归因表。
// 账号归属由调用方在进入用例前完成，与聊天其余用例如出一辙。
func (s *Service) Simulate(ctx context.Context, input SimulationInput) (SimulationOutcome, error) {
	// accountID 和 chatID 是去空白后的账号与会话标识。
	accountID, chatID := strings.TrimSpace(input.AccountID), strings.TrimSpace(input.ChatID)
	// message 是去空白后的假设买家问题。
	message := strings.TrimSpace(input.Message)
	if s == nil || s.repository == nil || accountID == "" || message == "" {
		return SimulationOutcome{}, ErrInvalidInput
	}
	return s.repository.SimulateReply(ctx, accountID, chatID, strings.TrimSpace(input.ItemID), message)
}
