// ai.go AI 回复实现（优先级3）。调用 OpenAI 兼容 chat completions 接口。
// 使用商品信息、对话历史和确定性的价格边界生成回复。

package engine

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"xianyu-go/internal/db"
	"xianyu-go/internal/knowledge"
	"xianyu-go/internal/logsafe"
	"xianyu-go/internal/netguard"
)

// defaultAIBaseURL 用于本次流程后续判断的defaultAIBaseURL
const (
	defaultAIBaseURL = "https://dashscope.aliyuncs.com/compatible-mode/v1"
	defaultAIModel   = "qwen-plus"
)

// newAIHTTPClient 用于本次流程后续判断的newAIHTTPClient
var newAIHTTPClient = func(baseURL string) (*http.Client, error) {
	return netguard.ConfiguredEndpointHTTPClient(baseURL, 30*time.Second)
}

// AIReplierImpl AI 回复实现。
type AIReplierImpl struct {
	cookieID string
	store    *db.Store
	logger   *slog.Logger
	// gen 是模型生成接缝；默认实现为单次 chat completions，客服 Agent Loop 可替换它。
	gen AIGenerator
	// knowledgeEmbedder 是知识库向量化能力；nil 时知识检索只走关键词。
	knowledgeEmbedder knowledge.Embedder
	// knowledgeVectors 是知识条目向量索引；nil 时知识检索只走关键词。
	knowledgeVectors knowledge.VectorStore
	// knowledgeMu 保护 knowledgeTried 与 knowledgeEpoch，避免并发首条消息重复装配。
	knowledgeMu sync.Mutex
	// knowledgeTried 表示本实例已尝试解析 embedding 配置。
	knowledgeTried bool
	// knowledgeEpoch 是上次尝试装配时的索引代数。
	knowledgeEpoch int64
	// keyProvider 是模型密钥的带 TTL 缓存；nil 时回落到进程级共享实例。
	// 它只缓存密钥字符串，不改变闸门判定，也不影响审计的 fail-closed 语义。
	keyProvider *AIKeyProvider
}

// NewAIReplier 构造。
// gens 是可选生成器，最多只取第一个：不传或传 nil 时使用默认单次补全实现，
// 从而让既有调用点无需改动。
func NewAIReplier(cookieID string, store *db.Store, logger *slog.Logger, gens ...AIGenerator) *AIReplierImpl {
	if logger == nil {
		logger = slog.Default()
	}
	// gen 是本次使用的模型生成接缝。
	gen := AIGenerator(NewDefaultAIGenerator())
	if len(gens) > 0 && gens[0] != nil {
		gen = gens[0]
	}
	return &AIReplierImpl{
		cookieID: cookieID,
		store:    store,
		logger:   logger.With("account", cookieID, "subsys", "ai"),
		gen:      gen,
		// keyProvider 复用进程级共享缓存：同一进程内所有账号共用一个实例，设置写入才能统一失效。
		keyProvider: DefaultAIKeyProvider(),
	}
}

// Reply 实现 AIReplier 接口。
//
// 闸门口径：生效值 = 全局总闸 && 账号开关；账号没有 ai_reply_settings 行时视为跟随总闸（默认开启）。
// 闸门关闭也要写 ai_decision_log：只有区分 master-off 与 account-off，
// 才能回答「这条消息为什么没有 AI 回复」。
func (a *AIReplierImpl) Reply(ctx context.Context, m ChatMessage) (*ReplyResult, error) {
	// cfg 是账号级 AI 配置；无显式行时返回跟随总闸的默认护栏，永不返回 nil。
	cfg, err := a.store.AIReply.Get(ctx, a.cookieID)
	if err != nil {
		return nil, err
	}
	// master 是全局总闸；与账号开关分开读取，便于归因区分关闭来源。
	master, err := a.store.AIReply.MasterEnabled(ctx)
	if err != nil {
		return nil, err
	}
	// gateReason 是本次被闸门提前拦下的原因简码；空串表示未被闸门拦下。
	// 取值来自 ai_reason.go 的常量，保证 reason 只有一处权威定义。
	gateReason := ""
	switch {
	case !master:
		gateReason = AIReasonMasterOff
	case !cfg.AIEnabled:
		gateReason = AIReasonAccountOff
	}
	if gateReason != "" {
		a.recordDecision(ctx, m, "", nil, false, false, false, "", gateReason)
		return nil, nil
	}
	// scope 是编译后的 AI 边界（意图白名单 + 负向组合词），未配置时回落内置砍价范围。
	scope, err := a.loadScope(ctx)
	if err != nil {
		return nil, err
	}
	// extraKeywords 是运维可扩展的投诉负向词表（来自设置 ai_complaint_keywords），
	// 与内置/配置负向词独立追加判定；读取失败或非法项已安全回落，不会导致漏拦。
	extraKeywords, kwErr := a.loadComplaintKeywords(ctx)
	if kwErr != nil {
		a.logger.Warn("读取投诉扩展词表失败，回落内置词表", "err", kwErr)
	}
	// takeover 表示当前消息是否允许 AI 接管；hitIDs 是按配置顺序命中的意图名。
	// 边界策略：负向命中（内置/配置/扩展词表任一）一票否决；命中启用意图才接管。
	// negHit 表示内置与配置负向词表是否命中。
	negHit := scope.negative(m.Text)
	// extraHit 表示扩展投诉负向词表是否命中。
	extraHit := intentBlockedByExtra(extraKeywords, m.Text)
	// takeover、hitIDs 是边界判定的结果：是否放行与命中的意图名，顺序与配置一致。
	takeover, hitIDs := scope.decide(m.Text)
	// userIntent 是写入对话历史的真实意图标签（多命中/零命中分别归并到 ambiguous/chitchat）。
	userIntent := primaryIntentLabel(hitIDs)
	if extraHit {
		userIntent = IntentComplaint
	}
	// 接管与不接管都必须留痕：否则评测发现回复不合格时，
	// 无法回答「这条消息当时为什么被放行或拦下」。
	a.recordDecision(ctx, m, scope.fingerprint, hitIDs, negHit, extraHit, takeover && !extraHit, userIntent, "")
	if !takeover || extraHit {
		return nil, nil
	}
	// aiCfg、err 用于本次流程后续判断的人工智能Cfg、err
	aiCfg, err := a.globalAIConfig(ctx)
	if err != nil {
		return nil, fmt.Errorf("读取全局 AI 配置失败: %w", err)
	}
	if aiCfg.APIKey == "" {
		a.logger.Warn("AI 已启用但未配置 APIKey")
		return nil, nil
	}

	// 取商品信息和当前会话状态构造 system prompt。
	itemTitle, itemPrice, itemDesc := a.itemInfo(ctx, m.ItemID)
	// history、bargainCount、isBargain、err 用于本次流程后续判断的history、bargainCount、isBargain、err
	history, bargainCount, isBargain, err := a.conversationContext(ctx, m)
	if err != nil {
		return nil, fmt.Errorf("读取 AI 对话历史失败: %w", err)
	}
	if isBargain {
		bargainCount++
	}
	// withinBargainLimit 用于本次流程后续判断的withinBargain上限
	withinBargainLimit := !isBargain || bargainCount <= cfg.MaxBargainRounds
	// live 先于提示词构造加载：底价策略来自货品档案，提示词文案必须与实际下限一致。
	// 它是动态注入数据（在售列表/库存摘要/商品事实/货品档案/订单履约/发货推断），查询失败已降级为空。
	live := a.loadLiveKnowledge(ctx, m.ChatID, m.ItemID)
	// systemPrompt 用于本次流程后续判断的系统Prompt
	systemPrompt := buildSystemPrompt(
		cfg.CustomPrompts, itemTitle, itemPrice, itemDesc,
		cfg.MaxDiscountPercent, cfg.MaxDiscountAmount, cfg.MaxBargainRounds, bargainCount, cfg.AutoAdjustPriceEnabled,
		live.ProductPricePolicy,
	)
	if !withinBargainLimit {
		systemPrompt += "\n当前买家已经超过最大砍价轮次。不得继续降价，只能礼貌说明价格不再优惠。"
	}
	// knowledge 是语料配置（FAQ 问答与手工在售清单兼容字段）。
	knowledge, err := a.loadKnowledge(ctx)
	if err != nil {
		return nil, err
	}
	// knowledgeCtx 是命中 FAQ 与在售清单拼装的知识上下文；非空时注入 system 让 AI 有据可答。
	knowledgeCtx := knowledge.buildKnowledgeContext(m.Text, live)
	if knowledgeCtx != "" {
		systemPrompt += "\n\n" + knowledgeCtx
	}
	// 知识条目按关键词与向量融合结果注入，排在确定事实之后。
	systemPrompt += a.knowledgeEntryPrompt(ctx, m)
	// 发货方式回答约束始终注入，防止模型声称全店统一渠道。
	systemPrompt += "\n\n" + deliveryAnswerConstraint
	// 履约类回答约束始终注入：订单事实存在时必须按事实答，不存在时不得反推买家未付款。
	systemPrompt += "\n\n" + fulfillmentAnswerConstraint
	// 运费类回答约束始终注入：未标注时必须答「需另议」，禁止主动承诺包邮。
	systemPrompt += "\n\n" + shippingAnswerConstraint
	// policy 是策略配置（报价/拒绝兜底话术），未配置时回落内置文案。
	policy, err := a.loadPolicy(ctx)
	if err != nil {
		return nil, err
	}

	// 调模型并取首个候选文本；生成器可替换（默认单次问答，客服 Agent 为带工具回合的 Loop）。
	// historyTurns 是交给生成器的既有对话历史，保持时间正序。
	historyTurns := make([]ConversationTurn, 0, len(history))
	// message 是当前遍历到的历史消息。
	for _, message := range history {
		historyTurns = append(historyTurns, ConversationTurn{Role: message.Role, Content: message.Content})
	}
	// 按字符预算裁掉最旧轮次，防止长会话把提示词无限撑大；预算为 0 时保持原样。
	historyTurns = trimConversationHistory(historyTurns, resolveHistoryRuneBudget())
	// startedAt 是生成开始时刻，用于计算本次耗时。
	startedAt := time.Now()
	// content、err 分别是模型返回的首个候选文本及其调用失败原因。
	content, err := a.gen.Generate(ctx, GenerateRequest{
		APIKey:      aiCfg.APIKey,
		BaseURL:     aiCfg.BaseURL,
		Model:       aiCfg.Model,
		Temperature: defaultAIGeneratorTemperature,
		System:      systemPrompt,
		History:     historyTurns,
		Current:     m.Text,
	})
	if err != nil {
		return nil, err
	}
	// reply、markerPrice、markerOK 是模型产出与结构化报价标记；空文本视为无可用产出。
	reply, markerPrice, markerOK := extractExecutableOffer(content)
	if reply == "" {
		// 模型没有产出任何内容：同样必须留痕，
		// 否则「买家收到空回复」这类问题事后完全无法归因。
		a.recordGeneration(ctx, m, aiCfg.Model, systemPrompt, answerSourceEmpty, "", live, "", time.Since(startedAt))
		return nil, nil
	}
	// outcome 是生成后守卫的产出：最终文本、答案来源、拦截原因与改价提案。
	outcome := a.applyAnswerGuards(answerGuardInput{
		Reply:              reply,
		ItemPrice:          itemPrice,
		MinimumPrice:       minimumAllowedPrice(itemPrice, cfg.MaxDiscountPercent, cfg.MaxDiscountAmount, withinBargainLimit, live.ProductPricePolicy),
		MarkerPrice:        markerPrice,
		MarkerOK:           markerOK,
		WithinBargainLimit: withinBargainLimit,
		AutoAdjustPrice:    cfg.AutoAdjustPriceEnabled,
		Policy:             policy,
		Live:               live,
		BuyerText:          m.Text,
		ChatID:             m.ChatID,
		ItemID:             m.ItemID,
	})
	// reply 是守卫之后的最终外发文本。
	reply = outcome.Reply
	// 生成归因必须先于对话落库：落库失败会直接返回，届时这条回复的事实来源就丢了。
	a.recordGeneration(ctx, m, aiCfg.Model, systemPrompt, outcome.Source, outcome.Reason, live, reply, time.Since(startedAt))
	if m.ChatID != "" && m.ItemID != "" {
		if // err 用于本次流程后续判断的err
		err := a.store.AIReply.AddConversationExchange(ctx, a.cookieID, m.ChatID, m.SenderUserID, m.ItemID,
			db.AIConversationMessage{Role: "user", Content: m.Text, Intent: userIntent, BargainCount: bargainCount},
			db.AIConversationMessage{Role: "assistant", Content: reply, Intent: "reply", BargainCount: bargainCount},
		); err != nil {
			return nil, fmt.Errorf("保存 AI 对话失败: %w", err)
		}
	}
	return &ReplyResult{Text: reply, AutoPriceQuote: outcome.Quote}, nil
}

// answerGuardInput 是生成后守卫的输入；字段按职责分组，避免调用点出现长参数表。
type answerGuardInput struct {
	// Reply 是模型产出的原始文本。
	Reply string
	// ItemPrice 是商品标价，用于判定报价是否高于标价。
	ItemPrice float64
	// MinimumPrice 是本轮允许的最低报价。
	MinimumPrice float64
	// MarkerPrice、MarkerOK 是模型结构化报价标记的值与是否存在。
	MarkerPrice float64
	MarkerOK    bool
	// WithinBargainLimit 表示是否仍在允许砍价的轮次内。
	WithinBargainLimit bool
	// AutoAdjustPrice 表示商家是否开启真实改价。
	AutoAdjustPrice bool
	// Policy 是策略话术配置（最低价/拒绝兜底文案）。
	Policy *aiPolicyConfig
	// Live 是本次注入的事实集合。
	Live liveKnowledge
	// BuyerText 是买家问句，事实兜底按它做话题门控。
	BuyerText string
	// ChatID、ItemID 仅用于日志定位，不参与判定。
	ChatID string
	ItemID string
}

// guardedAnswer 是生成后守卫的产出。
type guardedAnswer struct {
	// Reply 是最终外发文本。
	Reply string
	// Source 是答案来源简码，见 answerSourceLLM 等常量。
	Source string
	// Reason 是拦截原因简码；未拦截时为空。
	Reason string
	// Quote 是仅在真实改价通过校验时返回的执行提案。
	Quote *AIPriceQuoteProposal
}

// applyAnswerGuards 在模型生成之后、外发之前应用两层确定性守卫：
// 价格守卫（报价越界即整段替换为策略话术）与事实兜底（已有确定事实时不许回避）。
//
// 顺序不可颠倒：价格守卫是策略结论，事实兜底是文案纠正；
// 反过来会让兜底改写覆盖已经生效的价格结论与结构化报价。
func (a *AIReplierImpl) applyAnswerGuards(in answerGuardInput) guardedAnswer {
	// out 是逐层守卫后的产出。
	out := guardedAnswer{Reply: in.Reply, Source: answerSourceLLM}
	// markerUnsafe 表示结构化报价突破最低价或高于商品标价，必须和正文越界同样拦截。
	markerUnsafe := in.MarkerOK && (in.MarkerPrice+0.0001 < in.MinimumPrice || in.MarkerPrice > in.ItemPrice+0.0001)
	// offered、unsafe 是正文中出现的报价与是否越界。
	offered, unsafe := unsafeOfferedPrice(out.Reply, in.MinimumPrice)
	if unsafe || markerUnsafe {
		if markerUnsafe {
			offered = in.MarkerPrice
		}
		a.logger.Warn("AI 报价超过折扣边界，使用安全回复", "offered", offered, "minimum", in.MinimumPrice)
		if in.MinimumPrice >= in.ItemPrice || !in.WithinBargainLimit {
			out.Reply = noDiscountReply(in.Policy)
			out.Source = answerSourceNoDiscount
			out.Reason = "no-discount-scope"
		} else {
			out.Reply = minPriceReply(in.Policy, in.MinimumPrice)
			out.Source = answerSourceMinPrice
			out.Reason = "offer-below-minimum"
			if in.AutoAdjustPrice {
				out.Quote = &AIPriceQuoteProposal{PriceCents: priceToCents(in.MinimumPrice)}
			}
		}
	} else if in.AutoAdjustPrice && in.MarkerOK && in.MarkerPrice > 0 && in.MarkerPrice+0.0001 < in.ItemPrice && replyContainsOfferedPrice(out.Reply, in.MarkerPrice) {
		out.Quote = &AIPriceQuoteProposal{PriceCents: priceToCents(in.MarkerPrice)}
	}
	// 合规兜底与事实兜底都只对「仍是模型原稿且未附带改价提案」的回复生效：
	// 策略话术是结论、改价提案带结构化报价，两者都不该被文案改写覆盖。
	if out.Source == answerSourceLLM && out.Quote == nil {
		// 合规兜底先跑：禁语与无依据承诺属硬风险，优先级高于文案纠正。
		// guarded、changed 是合规兜底后的文本与是否发生改写。
		if guarded, changed := guardCompliance(out.Reply, in.Live); changed {
			out.Reply = guarded
			out.Source = answerSourcePolicyCompliance
			out.Reason = "compliance-guard"
			a.logger.Info("AI 回复含合规禁语或无依据承诺，已改写为默认话术", "chat_id", in.ChatID, "item_id", in.ItemID)
		}
		// 事实兜底：合规改写后的文本仍可继续纠正回避话术。
		// guarded、changed 是事实兜底后的文本与是否发生改写。
		if guarded, changed := guardDeflection(out.Reply, in.Live, in.BuyerText); changed {
			out.Reply = guarded
			out.Source = answerSourcePolicyGuard
			out.Reason = "deflection-guard"
			a.logger.Info("AI 回复回避了已注入事实，已改写为事实结论", "chat_id", in.ChatID, "item_id", in.ItemID)
		}
	}
	return out
}

// noDiscountReply 返回拒绝兜底话术：优先策略配置，缺省用内置文案。
func noDiscountReply(policy *aiPolicyConfig) string {
	if policy != nil && policy.NoDiscountReply != "" {
		return policy.NoDiscountReply
	}
	return "抱歉，当前价格已经是最低价，暂时不能再优惠了。"
}

// minPriceReply 返回最低价话术：优先策略模板，模板缺 {amount} 占位时用内置文案。
func minPriceReply(policy *aiPolicyConfig, minimumPrice float64) string {
	// template 是策略配置的最低价模板。
	template := ""
	if policy != nil {
		template = policy.MinPriceReply
	}
	if !strings.Contains(template, "{amount}") {
		template = "可以优惠的最低价格是 {amount} 元，低于这个价格暂时无法成交。"
	}
	return strings.ReplaceAll(template, "{amount}", fmt.Sprintf("%.2f", minimumPrice))
}

// recordDecision 记录一次接管决策的归因信息。
// 埋点失败只记 Debug，绝不影响回复链路；不接管的消息同样留痕，
// 否则「为什么这条没被接管」永远无法回答。
// fingerprint 是判定所用边界配置的指纹，用于区分模型波动与配置变更。
// gateReason 是闸门提前拦下的原因简码（AIReasonMasterOff / AIReasonAccountOff）；空串表示本次走正常的边界判定。
func (a *AIReplierImpl) recordDecision(ctx context.Context, m ChatMessage, fingerprint string, hitIDs []string, negHit, extraHit, takeover bool, intentLabel, gateReason string) {
	// preview 是买家消息的截断预览，仅供人读定位，不承担审计作用。
	preview := m.Text
	// runes 是按字符计数的切片，避免中文被按字节截断成乱码。
	if runes := []rune(preview); len(runes) > 60 {
		preview = string(runes[:60]) + "…"
	}
	// reason 是判定原因简码，供聚合统计使用；闸门拦下时直接采用调用方给出的原因。
	reason := gateReason
	if reason == "" {
		reason = AIReasonTaken
		switch {
		case extraHit:
			reason = AIReasonExtraNegative
		case negHit:
			reason = AIReasonNegative
		case !takeover:
			reason = AIReasonNoIntent
		}
	}
	// err 是归因写入失败原因；失败只记 Debug。
	err := a.store.AIReply.AddDecisionLog(ctx, db.AIDecisionRecord{
		CookieID:          a.cookieID,
		ChatID:            m.ChatID,
		ItemID:            m.ItemID,
		MessageHash:       logsafe.ID(m.Text),
		MessagePreview:    preview,
		Takeover:          takeover,
		HitIntents:        hitIDs,
		NegativeHit:       negHit,
		ExtraHit:          extraHit,
		IntentLabel:       intentLabel,
		Reason:            reason,
		ConfigFingerprint: fingerprint,
	})
	if err != nil {
		a.logger.Debug("写入 AI 决策归因失败", "err", err)
	}
}

// 生成答案来源简码：区分「模型写的」与「策略话术替换的」。
// 业务方问「这条到底是策略给的还是模型给的」，答案就是这个字段的分布。
const (
	// answerSourceLLM 表示答案由模型生成。
	answerSourceLLM = "llm"
	// answerSourceNoDiscount 表示报价越界且不可再降，答案由拒绝兜底话术产生。
	answerSourceNoDiscount = "policy-no-discount"
	// answerSourceMinPrice 表示报价越界，答案由最低价话术模板产生。
	answerSourceMinPrice = "policy-min-price"
	// answerSourceEmpty 表示模型没有产出任何内容。
	answerSourceEmpty = "empty"
	// answerSourcePolicyGuard 表示模型有产出但含回避话术，答案已被事实结论改写。
	// 与价格守卫同理：不单列就会把确定性兜底的产出记成模型能力。
	answerSourcePolicyGuard = "policy-guard"
	// answerSourcePolicyCompliance 表示模型有产出但含合规禁语或无依据承诺，
	// 答案已被确定性合规话术改写。与 policy-guard 分开，便于归因区分「推诿」与「越界承诺」。
	answerSourcePolicyCompliance = "policy-compliance"
)

// recordGeneration 记录一次生成的归因：谁答的、依据什么。
//
// 这是回答两类业务追问的唯一依据：
//  1. 「这条是策略话术还是模型自己答的」——看 answerSource。价格守卫会整段替换
//     模型原稿，不区分就会把策略产出的答案当成模型能力。
//  2. 「发货是靠事实还是靠文本规则猜的」——看 groundingSource。只有 card-channel
//     是卡密事实，delivery-config 与 item-text 都仍然是从文本里探测出来的。
//
// 埋点失败只记 Debug，绝不影响回复链路。
func (a *AIReplierImpl) recordGeneration(ctx context.Context, m ChatMessage, model, systemPrompt, answerSource, guardReason string, live liveKnowledge, reply string, latency time.Duration) {
	// groundingSource 是事实来源简码；动态查询失败时为空，统一归为无。
	groundingSource := live.DeliverySource
	if groundingSource == "" {
		groundingSource = deliverySourceNone
	}
	// err 是写入失败原因。
	err := a.store.AIReply.AddGenerationLog(ctx, db.AIGenerationRecord{
		CookieID:        a.cookieID,
		ChatID:          m.ChatID,
		ItemID:          m.ItemID,
		MessageHash:     logsafe.ID(m.Text),
		MessagePreview:  truncateForLog(m.Text, 60),
		AnswerSource:    answerSource,
		Guarded:         answerSource != answerSourceLLM && answerSource != answerSourceEmpty,
		GuardReason:     guardReason,
		GroundingSource: groundingSource,
		GroundingDetail: strings.Join(live.DeliveryChannels, "、"),
		Model:           model,
		PromptHash:      logsafe.ID(systemPrompt),
		LatencyMS:       latency.Milliseconds(),
		ReplyPreview:    truncateForLog(reply, 120),
	})
	if err != nil {
		a.logger.Debug("写入 AI 生成归因失败", "err", err)
	}
}

// truncateForLog 按字符截断文本用于日志预览，避免中文被按字节截成乱码。
func truncateForLog(text string, limit int) string {
	// runes 是按字符计数的切片。
	if runes := []rune(text); len(runes) > limit {
		return string(runes[:limit]) + "…"
	}
	return text
}

// conversationContext 封装conversation上下文业务协调。
func (a *AIReplierImpl) conversationContext(ctx context.Context, m ChatMessage) ([]db.AIConversationMessage, int, bool, error) {
	// isBargain 用于本次流程后续判断的isBargain
	isBargain := bargainMessageRe.MatchString(strings.ToLower(m.Text))
	if m.ChatID == "" || m.ItemID == "" {
		return nil, 0, isBargain, nil
	}
	// history、err 用于本次流程后续判断的history、err
	history, err := a.store.AIReply.ConversationHistory(ctx, a.cookieID, m.ChatID, m.ItemID, 10)
	if err != nil {
		return nil, 0, isBargain, err
	}
	// count、err 用于本次流程后续判断的count、err
	count, err := a.store.AIReply.CurrentBargainCount(ctx, a.cookieID, m.ChatID, m.ItemID)
	return history, count, isBargain, err
}

// globalAIConfig 用于本次流程后续判断的globalAI配置
type globalAIConfig struct {
	APIKey  string
	BaseURL string
	Model   string
}

// intentBlockedByExtra 判断文本是否命中扩展投诉负向词表中的任一正则；命中即阻止 AI 接管。
func intentBlockedByExtra(extra []*regexp.Regexp, text string) bool {
	// re 表示当前遍历到的扩展负向正则。
	for _, re := range extra {
		if re.MatchString(text) {
			return true
		}
	}
	return false
}

// loadComplaintKeywords 从设置读取可扩展的投诉负向词表并解析为已校验正则。
// 读取失败返回错误（调用方记告警并回落内置词表）；空值解析为 nil（同样回落内置，宁可多拦不可少拦）。
func (a *AIReplierImpl) loadComplaintKeywords(ctx context.Context) ([]*regexp.Regexp, error) {
	// raw 是设置 ai_complaint_keywords 的原始字符串值。
	raw, err := a.store.Settings.Get(ctx, "ai_complaint_keywords")
	if err != nil {
		return nil, err
	}
	return ParseComplaintKeywords(raw, a.logger), nil
}

// globalAIConfig 读取一次 AI 回复所需的模型配置。
// 密钥走带 TTL 的 provider：命中缓存不产生新的 security_audit_logs 行，
// 未命中仍由 ReadSensitiveSetting 做 fail-closed 审计（审计写失败即拒绝读取）。
func (a *AIReplierImpl) globalAIConfig(ctx context.Context) (*globalAIConfig, error) {
	// apiKey、err 是解密后的全局模型密钥；provider 为 nil 时回落进程级共享实例。
	// 该值只交给模型客户端，禁止写入日志与错误信息。
	apiKey, err := a.aiKeyProvider().Get(ctx, a.store, a.cookieID, "ai_api_key", "settings.use", "ai_reply")
	if err != nil {
		return nil, err
	}
	// baseURL、err 用于本次流程后续判断的baseURL、err；按账号所有者读取用户级 AI 配置。
	baseURL, err := a.store.GetUserSettingForAccount(ctx, a.cookieID, "ai_api_url")
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(baseURL) == "" {
		baseURL, err = a.store.GetUserSettingForAccount(ctx, a.cookieID, "ai_base_url")
		if err != nil {
			return nil, err
		}
	}
	// model、err 用于本次流程后续判断的model、err
	model, err := a.store.GetUserSettingForAccount(ctx, a.cookieID, "ai_model")
	if err != nil {
		return nil, err
	}

	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = defaultAIBaseURL
	}
	model = strings.TrimSpace(model)
	if model == "" {
		model = defaultAIModel
	}
	return &globalAIConfig{
		APIKey:  strings.TrimSpace(apiKey),
		BaseURL: baseURL,
		Model:   model,
	}, nil
}

// aiKeyProvider 返回本实例使用的密钥缓存；未显式装配时回落进程级共享实例，保证永不为 nil。
func (a *AIReplierImpl) aiKeyProvider() *AIKeyProvider {
	if a.keyProvider != nil {
		return a.keyProvider
	}
	return DefaultAIKeyProvider()
}

// itemInfo 取商品标题/价格/描述。
// 描述经过清洗：平台详情是 UI JSON（图片、标签、埋点参数），整段注入只会挤占
// 提示词预算并误导模型；人工填写的描述保持原样。可引用的规格事实另走 ItemFacts 注入。
func (a *AIReplierImpl) itemInfo(ctx context.Context, itemID string) (title string, price float64, desc string) {
	// it、err 用于本次流程后续判断的it、err
	it, err := a.store.Items.Get(ctx, a.cookieID, itemID)
	if err != nil || it == nil {
		return "商品信息获取失败", 0, "暂无商品描述"
	}
	title = it.ItemTitle
	if title == "" {
		title = "未知商品"
	}
	price = parsePrice(it.ItemPrice)
	desc = sanitizeItemDescription(it.ItemDescription, it.ItemDetail)
	return
}

// buildSystemPrompt 构造 system 提示词。
// 自定义 prompt 只替换业务文案，价格和轮次安全约束始终由后端追加。
// buildSystemPrompt 封装build系统Prompt业务协调。
func buildSystemPrompt(customPrompts, itemTitle string, itemPrice float64, itemDesc string, maxDiscountPercent, maxDiscountAmount, maxBargainRounds, bargainCount int, autoAdjustPriceEnabled bool, productPolicy *productPricePolicy) string {
	// base 用于本次流程后续判断的base
	var base string
	if strings.TrimSpace(customPrompts) != "" {
		base = strings.NewReplacer(
			"{item_title}", itemTitle,
			"{item_price}", fmt.Sprintf("%.2f", itemPrice),
			"{item_description}", itemDesc,
		).Replace(customPrompts)
	} else {
		base = fmt.Sprintf(`你是闲鱼卖家的自动回复助手。请根据商品信息友好地回复买家。

商品信息：
- 标题：%s
- 价格：%.2f 元
- 描述：%s

要求：
1. 语气友好自然，像真人卖家
2. 回答简洁，不要过长
3. 不要编造商品没有的功能
4. 直接回复内容，不要加引号或解释`, itemTitle, itemPrice, itemDesc)
	}
	// 价格约束文案按是否有货品档案策略分流，保证提示词与守卫使用的下限一致。
	var priceRule string
	if productPolicy != nil {
		priceRule = formatProductPriceRule(itemPrice, productPolicy, bargainCount, maxBargainRounds)
	} else {
		priceRule = fmt.Sprintf(`

不可覆盖的价格安全规则：
- 原价 %.2f 元；最多优惠 %d%%，且最多优惠 %d 元；两个上限必须同时满足。
- 任一优惠上限为 0 时不得降价。
- 当前砍价轮次 %d，最多允许 %d 轮。
- 回复报价必须带“元”，不得给出低于允许最低价的价格。`, itemPrice, maxDiscountPercent, maxDiscountAmount, bargainCount, maxBargainRounds)
	}
	// prompt 保存基础业务文案与后端不可覆盖的价格安全规则。
	prompt := base + priceRule
	if autoAdjustPriceEnabled {
		prompt += `
- 如果本轮明确承诺了一个可成交价格，必须在回复末尾额外输出 [[AUTO_PRICE:金额]]，金额保留两位小数；没有明确报价时不得输出该标记。该标记由系统移除，买家不会看到。`
	}
	prompt += `
- 对“是不是 / 有没有 / 支持吗 / 可以吗”这类是非问句，必须先给出明确的“是”或“不是”再补充依据，不得只回答“是的”造成二义。
- 遇到否定式提问（如“不是 X 吧”）：按字面含义先确认是或不是，再解释，禁止直接回答“是的”。`
	// fabricationGuard 是枚举式禁止编造清单，取代原先抽象的「不得断言未覆盖事实」。
	prompt += fabricationGuard
	return prompt
}

// fabricationGuard 是枚举式「禁止编造」清单。
//
// 为什么不用抽象表述：2026-10-11 benchmark 实测，原「商品信息没有覆盖的事实不得断言」
// 这类抽象约束**没有拦住任何一次编造**——模型照样输出「支持七天无理由退货」「包邮」
// 「24 小时内发出」，以及跨维度的「手机和电脑都能看」。
// 根因是模型不知道「哪些事实算未覆盖」，于是按礼貌性措辞自行补全。
// 改为逐项枚举 + 给出唯一允许的默认话术后，约束才真正可执行。
const fabricationGuard = `

以下事实提示中未提供，被问到时**一律不得编造**，只能回答「具体以商品详情页和平台规则为准」：
1. 退换货政策：是否支持七天无理由、期限多久、是否支持退换
2. 运费与是否包邮
3. 发票
4. 赠品与额外优惠
5. 具体发货时效（多久发出、今天能否发出）
6. 订单当前是否已发货、物流状态与单号
7. 商品授权、正版或任何资质
8. 设备与文件格式兼容性
以上各项与商品信息冲突时，商品信息优先；商品信息未覆盖时，禁止用「应该是」「一般都」「通常」等措辞变相编造。`

// priceRe 用于本次流程后续判断的priceRe
var priceRe = regexp.MustCompile(`[^\d.]`)

// bargainMessageRe 用于本次流程后续判断的bargain消息Re
var bargainMessageRe = regexp.MustCompile(`(?i)(便宜|优惠|少点|最低|砍价|降价|打折|能不能.*(?:元|块)|\d+(?:\.\d+)?\s*(?:元|块).*(?:卖|行|可以))`)

// offeredPriceRe 用于本次流程后续判断的offeredPriceRe
var offeredPriceRe = regexp.MustCompile(`(\d+(?:\.\d+)?)\s*(?:元|块)`)

// executableOfferRe 只接受模型按约定输出的单个两位小数自动改价标记。
var executableOfferRe = regexp.MustCompile(`\[\[AUTO_PRICE:(\d+(?:\.\d{1,2})?)\]\]`)

// internalOfferMarkerRe 匹配任意格式的内部报价标记，确保模型格式错误时也不会泄露给买家。
var internalOfferMarkerRe = regexp.MustCompile(`\[\[AUTO_PRICE:[^\]]*\]\]`)

// extractExecutableOffer 从模型输出移除内部报价标记，并返回可校验的十进制金额。
func extractExecutableOffer(content string) (string, float64, bool) {
	// matches 是模型输出中所有结构化报价标记；只有恰好一个标记才可执行。
	matches := executableOfferRe.FindAllStringSubmatch(content, -1)
	// visible 是删除所有内部标记后真正发送给买家的文本。
	visible := strings.TrimSpace(internalOfferMarkerRe.ReplaceAllString(content, ""))
	if len(matches) != 1 {
		return visible, 0, false
	}
	// price 是标记中的元金额；err 表示模型输出无法解析为有限十进制数。
	price, err := strconv.ParseFloat(matches[0][1], 64)
	if err != nil || math.IsNaN(price) || math.IsInf(price, 0) {
		return visible, 0, false
	}
	return visible, price, true
}

// priceToCents 把已经通过边界校验的元金额四舍五入为整数分。
func priceToCents(price float64) int64 {
	return int64(math.Round(price * 100))
}

// replyContainsOfferedPrice 判断内部执行价格是否与买家可见正文中的元/块报价一致。
func replyContainsOfferedPrice(reply string, target float64) bool {
	// match 是正文中当前待比较的显式价格匹配结果。
	for _, match := range offeredPriceRe.FindAllStringSubmatch(reply, -1) {
		// price 是买家可见的报价金额；err 表示该匹配无法解析为数值。
		price, err := strconv.ParseFloat(match[1], 64)
		if err == nil && math.Abs(price-target) < 0.0001 {
			return true
		}
	}
	return false
}

// unsafeOfferedPrice 封装unsafeOfferedPrice业务协调。
func unsafeOfferedPrice(reply string, minimum float64) (float64, bool) {
	if minimum <= 0 {
		return 0, false
	}
	// match 表示当前遍历过程中的match
	for _, match := range offeredPriceRe.FindAllStringSubmatch(reply, -1) {
		// value、err 用于本次流程后续判断的value、err
		value, err := strconv.ParseFloat(match[1], 64)
		if err == nil && value+0.0001 < minimum {
			return value, true
		}
	}
	return 0, false
}

// truncateAIContent 封装truncateAI内容业务协调。
func truncateAIContent(content string) string {
	// maxRunes 用于本次流程后续判断的maxRunes
	const maxRunes = 2000
	// runes 用于本次流程后续判断的runes
	runes := []rune(content)
	if len(runes) <= maxRunes {
		return content
	}
	return string(runes[:maxRunes])
}

// parsePrice 移除非数字字符后转换为 float。
func parsePrice(s string) float64 {
	// cleaned 用于本次流程后续判断的cleaned
	cleaned := priceRe.ReplaceAllString(s, "")
	if cleaned == "" {
		return 0
	}
	// f 用于本次流程后续判断的f
	f, _ := strconv.ParseFloat(cleaned, 64)
	return f
}
