// simulate.go 用生产提示与模型配置试跑一次回复，只读且不投递。
package engine

import (
	"context"
	"time"
)

// SimulationResult 是一次试跑的结果；除 Reply 与 GuardedReply 外都来自生产链路的同源构件。
type SimulationResult struct {
	// Takeover 表示该消息在生产判定链下是否允许 AI 接管；为假时不调用模型。
	Takeover bool
	// HitIntents 是按配置顺序命中的意图名。
	HitIntents []string
	// Intent 是写入对话历史的意图标签。
	Intent string
	// Model 是本次调用的模型标识。
	Model string
	// SystemPrompt 是按生产链路拼装出的 system 提示全文，供人工核对。
	SystemPrompt string
	// Reply 是模型原稿，未经生成后守卫改写。
	Reply string
	// GuardedReply 是过守卫后的文本；与 Reply 不同即表示被改写。
	GuardedReply string
	// GuardReason 是守卫改写原因；未改写时为空。
	GuardReason string
	// GuardHit 表示本次回复被生成后守卫改写或拦截。
	GuardHit bool
	// LatencyMS 是模型调用耗时毫秒；未调用模型时为 0。
	LatencyMS int64
	// Warnings 是配置读取的降级说明，保证缺失透明。
	Warnings []string
}

// Simulate 用当前生效配置试跑一条买家消息的完整生成过程。
// 方法只读：不发送、不写 ai_decision_log / ai_generation_log / ai_conversations / chat_messages。
// m 需要带 ChatID、ItemID 与 Text；未通过边界判定时不调用模型，直接返回判定结论以省下模型调用。
func (a *AIReplierImpl) Simulate(ctx context.Context, m ChatMessage) (*SimulationResult, error) {
	// snap 是本条消息在生产链路下的完整提示组成。
	snap, err := a.ExportPromptSnapshot(ctx, m)
	if err != nil {
		return nil, err
	}
	// result 是逐步填充的试跑结果，先带上判定层与提示原文。
	result := &SimulationResult{
		Takeover: snap.Takeover, HitIntents: snap.HitIntents, Intent: snap.Intent,
		Model: snap.Model, SystemPrompt: snap.SystemPrompt, Warnings: snap.Warnings,
	}
	if !snap.Takeover {
		return result, nil
	}
	// aiCfg 是模型调用所需的密钥、地址与模型名；密钥只交给生成器。
	aiCfg, cfgErr := a.globalAIConfig(ctx)
	if cfgErr != nil {
		return nil, cfgErr
	}
	result.Model = aiCfg.Model
	// historyTurns 是交给生成器的既有对话历史，保持时间正序。
	historyTurns := make([]ConversationTurn, 0, len(snap.History))
	// turn 是当前待转换的历史轮次。
	for _, turn := range snap.History {
		historyTurns = append(historyTurns, ConversationTurn{Role: turn.Role, Content: turn.Content})
	}
	// startedAt 是生成开始时刻，用于计算本次耗时。
	startedAt := time.Now()
	// content、genErr 是模型原稿与调用错误。
	content, genErr := a.gen.Generate(ctx, GenerateRequest{
		APIKey: aiCfg.APIKey, BaseURL: aiCfg.BaseURL, Model: aiCfg.Model,
		Temperature: defaultAIGeneratorTemperature, System: snap.SystemPrompt,
		History: historyTurns, Current: m.Text,
	})
	result.LatencyMS = time.Since(startedAt).Milliseconds()
	if genErr != nil {
		return nil, genErr
	}
	result.Reply = content
	// live 是与生产同一份实时事实，守卫据此断言渠道、规格与运费。
	live := a.loadLiveKnowledge(ctx, m.ChatID, m.ItemID)
	// guarded、source、hit 是守卫改写结果、改写来源与是否改写。
	guarded, source, hit := ApplyReplyGuardsForEval(content, liveGuardFacts(live), m.Text)
	result.GuardedReply, result.GuardHit = guarded, hit
	if hit {
		result.GuardReason = source
	}
	return result, nil
}

// liveGuardFacts 把实时知识裁剪成守卫断言所需的最小事实集合。
func liveGuardFacts(live liveKnowledge) PromptLiveFacts {
	return PromptLiveFacts{
		DeliverySource:   live.DeliverySource,
		DeliveryChannels: live.DeliveryChannels,
		ItemFacts:        live.ItemFacts,
		ShippingFact:     live.ShippingFact,
	}
}
