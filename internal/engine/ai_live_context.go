// ai_live_context.go AI 回复时从本地库动态注入的在售清单、卡密库存与发货方式线索。
// 设计目标：问答口径跟随真实商品与发货配置，而不是过期的手工 catalog；
// 所有查询只读本地库，失败时降级为不注入并记 Debug，绝不阻断 AI 回复。
// 敏感约束：卡密正文只在计数时短暂读取，禁止写入提示词与日志。

package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"xianyu-go/internal/db"
)

// liveKnowledge 是一次 AI 回复构造提示词时动态查询到的注入数据。
type liveKnowledge struct {
	// CatalogLines 是动态在售列表行（已格式化为「- 标题（价格）」）；空表示无商品或查询失败。
	CatalogLines []string
	// StockLines 是卡密库存摘要行（组名 + 剩余未用张数）；空表示无数据卡组或查询失败。
	StockLines []string
	// DeliveryHint 是按商品线索推断的发货方式说明；空表示无任何线索不注入。
	DeliveryHint string
	// DeliverySource 是发货渠道的来源简码，见 deliverySourceCard 等常量。
	// 它是判断「卡密渠道能力是否真正启用」的唯一依据：只有 card-channel 才是事实，
	// delivery-config 与 item-text 都仍是从文本里猜的。
	DeliverySource string
	// DeliveryChannels 是识别出的渠道名列表，便于归因时核对具体渠道。
	DeliveryChannels []string
	// ItemFacts 是商品标题中可直接引用的规格事实（集数/册数/册套范围）；空表示无可抽取事实。
	// 它与商品标题的差别在于「被显式声明为事实」：标题里的规格混在营销文案中，
	// 模型时常看到却不敢用，导致同一商品出现「说不准」与「就是34集」两种相反回答。
	ItemFacts []string
	// ShippingFact 是当前商品的运费事实（平台标注 包邮/不包邮/仅自提，或未标注时的另议口径）。
	// 空表示商品不在本地库、没有可断言的事实；非空时按确定事实注入并优先于店铺通用话术。
	// 它与 ItemFacts 分开的理由：运费问法需要「不能承诺包邮」的硬约束，规格问法不需要。
	ShippingFact string
	// OrderFact 是当前会话在本商品的履约事实说明；空表示无订单或状态不可判定，不注入。
	OrderFact string
	// ProductFacts 是货品档案里的结构化事实行（「键：值」）；空表示该商品没有档案或档案关闭。
	// 它与 ItemFacts 的区别是来源：ItemFacts 来自会变的货架商品标题，ProductFacts 来自稳定的档案。
	ProductFacts []string
	// ProductPricePolicy 是货品档案的底价策略；nil 表示回落账号级折扣配置。
	ProductPricePolicy *productPricePolicy
}

// productPricePolicy 是货品档案的底价策略，取值含义随 Mode 变化。
type productPricePolicy struct {
	// Mode 是策略模式：percent / amount / fixed。
	Mode string
	// Value 是策略取值：percent 为百分比，amount/fixed 为分。
	Value int
}

// productFactInstruction 是货品档案事实段的注入指令。
// 必须显式声明「优先于商品描述与店铺通用说明」：档案是稳定事实源，而商品描述会随上下架变化。
const productFactInstruction = "本商品货品档案事实（来自运营维护的货品档案，可直接回答，优先于商品描述与店铺通用说明）"

// 发货渠道来源简码。区分「事实」与「文本规则」是本项目的核心归因维度：
// 业务方问「发货能力建设好并替换原来的文本规则了吗」，答案就在这个字段的分布上。
const (
	// deliverySourceCard 表示渠道来自卡密正文识别，属权威事实。
	deliverySourceCard = "card-channel"
	// deliverySourceConfig 表示渠道来自自动化发货配置的模板消息，仍属文本规则。
	deliverySourceConfig = "delivery-config"
	// deliverySourceItemText 表示渠道来自商品描述关键词探测，是最弱的文本规则。
	deliverySourceItemText = "item-text"
	// deliverySourceNone 表示没有任何渠道线索。
	deliverySourceNone = "none"
)

// DeliverySourceCard 是卡密识别出的权威渠道来源简码，导出给评测链路重建事实使用。
const DeliverySourceCard = deliverySourceCard

// deliveryInference 是一次发货方式推断的结果与其事实来源。
type deliveryInference struct {
	// Hint 是注入提示词的发货说明；空表示无任何线索。
	Hint string
	// Source 是来源简码。
	Source string
	// Channels 是识别出的渠道名列表。
	Channels []string
}

// deliveryAnswerConstraint 是回答发货方式类问题时必须写入 prompt 的系统约束。
// 目的：禁止模型声称全店统一渠道；有确定渠道时必须直答，无线索时才统一兜底。
// 必须点明「优先于店铺通用说明」：知识库会同时注入「以商品详情页说明为准」的通用话术，
// 不声明优先级时模型会错选后者，复述成回避回答（2026-10-11 生产样本实证）。
const deliveryAnswerConstraint = "回答发货方式、什么网盘、怎么发类问题时：若提示词给出了当前商品的确定发货渠道，必须直接明确回答该渠道（如「这款发百度网盘」）；该结论优先于店铺通用说明与商品描述，不得回答「以商品详情为准」或「以发货消息为准」。禁止声称全店统一支持某渠道。只有当前商品没有任何渠道线索时，才回答「不同商品发货方式不同，以商品详情和拍下的发货消息为准」。"

// deliveryHintAuthoritativeFormat 是卡密正文已确定渠道时的发货说明模板（参数为渠道与发送方式）。
// 「优先于店铺通用说明」一句不可省略，理由同 deliveryAnswerConstraint。
const deliveryHintAuthoritativeFormat = "【该商品确定发货方式】%s。" +
	"以上是该商品的确定事实，优先于店铺通用说明与商品描述；买家问到网盘或发货方式时必须直接回答，" +
	"不得回答「以商品详情为准」或「以发货消息为准」。"

// fulfillmentAnswerConstraint 是回答付款与发货进度类问题时必须写入 prompt 的系统约束。
// 与 deliveryAnswerConstraint 分工：后者管「发什么渠道」，本约束管「发了没有、发过没有」。
// 「不得反推未付款」是硬要求：无订单记录的原因可能是同步延迟或买家付的是别的商品，
// 由机器断言买家未付款既是事实错误，也容易激化纠纷。
const fulfillmentAnswerConstraint = "回答付款、发货进度、链接失效、提取码类问题时：提示词给出本会话订单事实时，必须按该事实回答，不得改口说「以发货消息为准」；没有订单事实时，不得断言买家未付款或未下单，应请其确认订单状态或转人工核实。禁止推测物流单号，禁止承诺补偿金额或具体发出时间。"

// shippingAnswerConstraint 是回答运费与邮寄类问题时必须写入 prompt 的系统约束。
// 与 deliveryAnswerConstraint 同构：平台标注是确定事实必须直答，未标注时必须明确另议。
// 「禁止承诺包邮」是硬要求：包邮承诺无法事后追偿，且买家会把它当作成交条件；
// 2026-10-18 复盘的议价会话里，模型在无标注时主动送包邮正是这类事故的雏形。
const shippingAnswerConstraint = "回答运费、邮费、包邮、能不能邮寄类问题时：提示词给出本商品运费口径时，必须按该口径直接回答（包邮则答包邮；不包邮则说明运费由买家承担、金额以拍下时页面显示为准；仅自提则说明不发快递）；该结论优先于店铺通用说明与商品描述。提示词未给出运费口径时必须回答「运费需要和您单独确认，以拍下时页面显示为准」，禁止承诺包邮，禁止编造运费金额。"

// liveCatalogInstruction 是动态在售列表的注入指令文案。
const liveCatalogInstruction = "本店在售列表（买家问有没有/单买/第几季时依此回答，不在列表的回答暂时没有）"

// liveStockInstruction 是卡密库存摘要的注入指令文案。
const liveStockInstruction = "库存参考（仅用于回答“还有货吗”类问题）"

// liveItemFactInstruction 是商品规格事实的注入指令文案。
// 「可直接回答」一句不可省略：标题里的规格混在营销文案中，不显式声明为事实时
// 模型会退回「以商品详情为准」的回避回答（2026-10-17 复盘问题 B）。
const liveItemFactInstruction = "本商品确定事实（来自商品标题与平台标注，可直接回答，无需再说以详情为准）"

// shippingFactInstruction 是运费事实段的注入指令文案。
// 「不得承诺包邮」一句不可省略：运费是买家最容易索要的让步项，模型天然倾向用
// 「可以包邮」换成交，但商品未标注包邮时这就是实际损失，且平台不支持事后追偿。
const shippingFactInstruction = "本商品运费口径（回答运费、邮费、包邮、能不能邮寄时以此为准，优先于店铺通用说明；不得承诺包邮，不得编造运费金额）"

// deliveryChannelKeywords 是发货渠道关键词到展示名的映射（按优先级去重）。
// 展示名用于提示词，与平台私聊敏感词解耦。
var deliveryChannelKeywords = []struct {
	// keyword 是在商品描述/模板文案/卡组名中探测的子串。
	keyword string
	// label 是命中后写入提示词的渠道展示名。
	label string
}{
	{keyword: "夸克", label: "夸克网盘"},
	{keyword: "百度", label: "百度网盘"},
	{keyword: "迅雷", label: "迅雷"},
	{keyword: "网盘码", label: "网盘"},
	{keyword: "网盘", label: "网盘"},
	{keyword: "资源码", label: "资源码"},
	{keyword: "提取码", label: "提取码"},
	{keyword: "链接", label: "链接"},
}

// deliveryStepwisePatterns 是描述里表示分步发送的模式子串（先发码/后发链接类）。
var deliveryStepwisePatterns = []string{
	"先发码", "先发资源码", "先发链接", "后发码", "后发资源码", "后发链接",
	"稍后发码", "稍后发资源码", "稍后发链接", "分步发送",
}

// loadLiveKnowledge 汇总动态在售列表、库存摘要、商品事实、订单履约与发货推断。
// chatID 用于关联订单（orders.chat_id 是订单与会话的天然关联键）；itemID 用于串单防线。
// 任一查询失败只跳过对应段落并记 Debug，返回值始终可用于拼装提示词。
func (a *AIReplierImpl) loadLiveKnowledge(ctx context.Context, chatID, itemID string) liveKnowledge {
	// live 是本次动态注入数据的累积结果。
	var live liveKnowledge
	// catalogLines、err 是动态在售列表查询结果；失败降级为不注入，不阻断回复。
	if catalogLines, err := a.loadLiveCatalogLines(ctx); err != nil {
		a.logger.Debug("动态在售列表查询失败，降级为不注入", "err", err)
	} else {
		live.CatalogLines = catalogLines
	}
	// stockLines、err 是卡密库存摘要查询结果；失败降级为不注入。
	if stockLines, err := a.loadCardStockLines(ctx); err != nil {
		a.logger.Debug("卡密库存摘要查询失败，降级为不注入", "err", err)
	} else {
		live.StockLines = stockLines
	}
	// 商品事实来自标题与平台标注；查询失败时保持为空，不阻断回复。
	live.ItemFacts, live.ShippingFact = a.loadItemFacts(ctx, itemID)
	// 货品档案事实来自稳定档案；查询失败或档案缺失时保持为空，不阻断回复。
	live.ProductFacts, live.ProductPricePolicy = a.loadProductFacts(ctx, itemID)
	// orderFact、err 是当前会话的履约事实；失败降级为不注入。
	if orderFact, err := a.loadOrderFulfillment(ctx, chatID, itemID); err != nil {
		a.logger.Debug("订单履约事实查询失败，降级为不注入", "err", err)
	} else {
		live.OrderFact = orderFact
	}
	// inference、err 是发货方式推断结果及其来源；失败降级为不注入。
	if inference, err := a.inferDeliveryProvenance(ctx, itemID); err != nil {
		a.logger.Debug("发货方式推断查询失败，降级为不注入", "err", err)
	} else {
		live.DeliveryHint = inference.Hint
		live.DeliverySource = inference.Source
		live.DeliveryChannels = inference.Channels
	}
	return live
}

// loadItemFacts 汇总商品标题中的规格事实与平台运费标注。
// 返回的 specFacts 是规格事实（可为空），shipping 是运费事实（商品不存在时为空）。
// 两者分开返回：运费需要独立的「不得承诺包邮」约束，不能混进规格段。
// 商品不存在或查询错误时两者都为空，按「无事实」处理。
func (a *AIReplierImpl) loadItemFacts(ctx context.Context, itemID string) (specFacts []string, shipping string) {
	// item、err 是当前商品记录；缺失时没有可抽取的标题。
	item, err := a.store.Items.Get(ctx, a.cookieID, itemID)
	if err != nil {
		if !errors.Is(err, db.ErrNotFound) {
			a.logger.Debug("商品事实查询失败，降级为不注入", "err", err)
		}
		return nil, ""
	}
	if item == nil {
		return nil, ""
	}
	// facts 是标题中抽取到的规格事实。
	facts := extractItemSpecFacts(item.ItemTitle)
	// shipping 是平台运费标注整理出的事实；未标注时给出「需另议」口径。
	shipping = formatShippingFact(extractTradePostInfo(item.ItemDetail), true)
	if len(facts) == 0 {
		return nil, shipping
	}
	return facts, shipping
}

// loadProductFacts 读取货品档案并整理成注入事实行与底价策略。
// 解析顺序：先按 item 绑定精确命中，未命中再走自动化规则绑定的卡券兜底。
// 任一环节失败只记 Debug 并返回空，绝不阻断 AI 回复。
func (a *AIReplierImpl) loadProductFacts(ctx context.Context, itemID string) ([]string, *productPricePolicy) {
	if strings.TrimSpace(itemID) == "" {
		return nil, nil
	}
	// profile、err 是按 item 绑定解析出的档案；未绑定属正常情况，不记错误日志。
	profile, err := a.store.ProductProfiles.FindByItem(ctx, a.cookieID, itemID)
	if err != nil && !errors.Is(err, db.ErrNotFound) {
		a.logger.Debug("货品档案按 item 查询失败，降级为不注入", "err", err)
		return nil, nil
	}
	// 未按 item 命中时，用自动化规则绑定的卡券兜底解析档案。
	if errors.Is(err, db.ErrNotFound) || profile == nil {
		// cardIDs 是该商品自动化规则绑定的卡券标识。
		cardIDs, cardErr := a.productCardIDs(ctx, itemID)
		if cardErr != nil {
			a.logger.Debug("货品档案卡券兜底查询失败，降级为不注入", "err", cardErr)
			return nil, nil
		}
		// ownerID 是账号所有者，用于把卡券解析限制在本用户范围内。
		ownerID, ownerErr := a.store.Cookies.GetOwnerID(ctx, a.cookieID)
		if ownerErr != nil {
			return nil, nil
		}
		// cardID 是第一个能解析到档案的卡券标识。
		for _, cardID := range cardIDs {
			// byCard、findErr 是按卡券解析出的档案。
			byCard, findErr := a.store.ProductProfiles.FindByCardID(ctx, ownerID, cardID)
			if findErr == nil && byCard != nil {
				profile = byCard
				break
			}
		}
	}
	if profile == nil {
		return nil, nil
	}
	// facts 是拼装好的事实行。
	facts := buildProductFactLines(profile)
	// policy 是档案的底价策略；模式非法时返回 nil，回落账号级配置。
	policy := productPolicyFromProfile(profile)
	return facts, policy
}

// productCardIDs 收集该商品自动化规则里绑定的卡券标识。
// 只读本地规则与动作，不触达平台；查询失败返回错误供调用方降级。
func (a *AIReplierImpl) productCardIDs(ctx context.Context, itemID string) ([]int64, error) {
	// ownerID 是当前账号所属用户主键，用于隔离规则查询。
	ownerID, err := a.store.Cookies.GetOwnerID(ctx, a.cookieID)
	if err != nil {
		return nil, err
	}
	// rules 是该用户在当前账号下的规则。
	rules, _, err := a.store.Automation.ListPageForUser(ctx, db.AutomationRuleListFilter{UserID: ownerID, CookieID: a.cookieID})
	if err != nil {
		return nil, err
	}
	// cardIDs 是收集到的卡券标识，按出现顺序去重。
	cardIDs := make([]int64, 0, 4)
	// seen 记录已加入的卡券标识，避免重复解析。
	seen := make(map[int64]struct{}, 4)
	// rule 是当前遍历到的规则。
	for _, rule := range rules {
		if rule.ItemID != "" && rule.ItemID != itemID {
			continue
		}
		// action 是当前遍历到的动作。
		// action 是当前遍历到的动作。
		for _, action := range rule.Actions {
			if !action.Enabled || action.CardID <= 0 {
				continue
			}
			// ok 表示该卡券是否已被收集过。
			if _, ok := seen[action.CardID]; ok {
				continue
			}
			seen[action.CardID] = struct{}{}
			cardIDs = append(cardIDs, action.CardID)
		}
	}
	return cardIDs, nil
}

// buildProductFactLines 把档案的结构化字段展开成「键：值」事实行。
// JSON 解析失败只跳过该段，不让一条脏数据抹掉整份档案。
func buildProductFactLines(profile *db.ProductProfile) []string {
	// lines 是累积的事实行。
	lines := make([]string, 0, 8)
	// 名称本身也是可引用事实，放最前便于模型识别这是哪个货品。
	if name := strings.TrimSpace(profile.Name); name != "" {
		lines = append(lines, "货品名称："+name)
	}
	lines = append(lines, flattenJSONFacts(profile.SpecsJSON)...)
	lines = append(lines, flattenJSONFacts(profile.DeliveryJSON)...)
	// afterSales 是去空白后的售后口径；为空不输出该行。
	if afterSales := strings.TrimSpace(profile.AfterSales); afterSales != "" {
		lines = append(lines, "售后口径："+afterSales)
	}
	// 底价策略也转成事实行，避免模型只看到账号级折扣而与档案策略矛盾。
	if policy := productPolicyFromProfile(profile); policy != nil {
		lines = append(lines, formatProductPolicyFact(policy))
	}
	return lines
}

// flattenJSONFacts 把 JSON 对象展开成「键：值」行，按原始顺序不保留。
// 只接受字符串与标量值；嵌套结构递归展开一层，超出范围的复杂值跳过。
func flattenJSONFacts(raw string) []string {
	// trimmed 是去掉空白的原文；空串直接返回。
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	// obj 是解析后的 JSON 对象。
	// obj 是解析后的 JSON 对象；解析失败视为没有可读事实。
	var obj map[string]any
	// err 是 JSON 解析失败原因。
	if err := json.Unmarshal([]byte(trimmed), &obj); err != nil {
		return nil
	}
	// keys 是稳定的键序列，保证同一档案每次注入顺序一致。
	keys := make([]string, 0, len(obj))
	// key 是当前遍历到的 JSON 键。
	for key := range obj {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	// lines 是展开后的事实行。
	lines := make([]string, 0, len(keys))
	// key 是当前遍历到的有序键。
	for _, key := range keys {
		// value 是当前键的标量化文本；无法标量化的跳过。
		value := scalarText(obj[key])
		if value == "" {
			continue
		}
		lines = append(lines, key+"："+value)
	}
	return lines
}

// scalarText 把 JSON 标量转成可读文本；对象与数组返回空串表示跳过。
func scalarText(value any) string {
	// typed 是当前标量值的具体类型。
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	case float64:
		// 整数值去掉多余小数位，避免「34.000000」这类噪音。
		if typed == math.Trunc(typed) {
			return strconv.FormatInt(int64(typed), 10)
		}
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case bool:
		if typed {
			return "是"
		}
		return "否"
	default:
		return ""
	}
}

// productPolicyFromProfile 把档案三列转成底价策略；模式非法时返回 nil 回落账号配置。
func productPolicyFromProfile(profile *db.ProductProfile) *productPricePolicy {
	// mode 是去空白后的策略模式。
	mode := strings.TrimSpace(profile.MinPriceMode)
	switch mode {
	case "percent", "amount", "fixed":
		return &productPricePolicy{Mode: mode, Value: profile.MinPriceValue}
	default:
		return nil
	}
}

// formatProductPolicyFact 把底价策略转成提示词可读的事实行。
func formatProductPolicyFact(policy *productPricePolicy) string {
	switch policy.Mode {
	case "percent":
		return fmt.Sprintf("底价策略：最多优惠 %d%%（最低成交价按售价折算）", policy.Value)
	case "amount":
		return fmt.Sprintf("底价策略：最多优惠 %d 分", policy.Value)
	case "fixed":
		return fmt.Sprintf("底价策略：最低成交价 %.2f 元", float64(policy.Value)/100)
	default:
		return ""
	}
}

// loadOrderFulfillment 查询当前会话在本商品的最近订单并整理成履约事实。
// 无订单时返回空串：买家可能付的是别的商品，凭空给出「没有订单」会误导回复。
func (a *AIReplierImpl) loadOrderFulfillment(ctx context.Context, chatID, itemID string) (string, error) {
	// order、err 是最近一笔订单；nil 表示该会话在本商品没有成交记录。
	order, err := a.store.Orders.FindLatestForFulfillment(ctx, a.cookieID, chatID, itemID)
	if err != nil {
		return "", err
	}
	if order == nil {
		return "", nil
	}
	return formatOrderFulfillment(order), nil
}

// loadLiveCatalogLines 查询当前账号在售商品并格式化为「- 标题（价格）」行。
// ctx 控制取消；返回空切片表示当前无在售商品（调用方可回落手工 catalog）。
func (a *AIReplierImpl) loadLiveCatalogLines(ctx context.Context) ([]string, error) {
	// items、err 是当前账号全部未删除商品；本地库查询，无网络。
	items, err := a.store.Items.AllForCookie(ctx, a.cookieID)
	if err != nil {
		return nil, err
	}
	// lines 是格式化后的在售列表行。
	lines := make([]string, 0, len(items))
	// item 表示当前遍历到的商品行。
	for _, item := range items {
		// title 是去空白后的商品标题；空标题跳过，避免注入无意义行。
		title := strings.TrimSpace(item.ItemTitle)
		if title == "" {
			continue
		}
		// price 是去空白后的价格文本；为空时只写标题。
		price := strings.TrimSpace(item.ItemPrice)
		if price == "" {
			lines = append(lines, "- "+title)
			continue
		}
		lines = append(lines, fmt.Sprintf("- %s（%s）", title, price))
	}
	return lines, nil
}

// loadCardStockLines 查询启用的数据卡密组并汇总「组名：N 张」库存行。
// 只统计非空卡密行数，绝不把卡密正文写入返回值、提示词或日志。
func (a *AIReplierImpl) loadCardStockLines(ctx context.Context) ([]string, error) {
	// ownerID 是当前账号所属用户主键；库存按用户隔离。
	ownerID, err := a.store.Cookies.GetOwnerID(ctx, a.cookieID)
	if err != nil {
		return nil, err
	}
	// cards、err 是用户全部卡密组脱敏摘要；DataContent 仅供本地计数。
	cards, err := a.store.Cards.AllForUserSummary(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	// lines 是格式化后的库存摘要行。
	lines := make([]string, 0, len(cards))
	// card 表示当前遍历到的卡密组。
	for _, card := range cards {
		// 停用组或非数据组没有“剩余张数”语义，跳过。
		if !card.Enabled || card.Type != "data" {
			continue
		}
		// name 是去空白后的组名；空名回退为未命名组，保证行可读。
		name := strings.TrimSpace(card.Name)
		if name == "" {
			name = "未命名组"
		}
		// count 是该组剩余未用的非空卡密行数。
		count := countNonEmptyLines(card.DataContent)
		lines = append(lines, fmt.Sprintf("- %s：%d 张", name, count))
	}
	return lines, nil
}

// countNonEmptyLines 统计卡密正文中非空行的数量，代表剩余未用张数。
// 函数只读取行是否为空，不保留也不返回任何卡密内容。
func countNonEmptyLines(content string) int {
	// count 是累计的非空行数。
	count := 0
	// line 表示当前遍历到的原始行。
	for _, line := range strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		if strings.TrimSpace(line) != "" {
			count++
		}
	}
	return count
}

// deliveryCodeKeywords 是卡密/资源码类内容关键词，用于识别先码后链顺序。
var deliveryCodeKeywords = []string{"资源码", "提取码", "网盘码", "卡密", "激活码"}

// deliveryLinkKeywords 是链接类内容关键词，用于识别先码后链顺序。
var deliveryLinkKeywords = []string{"链接", "网盘", "url", "http"}

// inferDeliveryHints 按商品标题/描述/详情与发货配置推断发货方式说明。
// 无线索时返回空串（调用方不注入）；来源 b 查询失败时降级为只用来源 a。
// 需要区分事实来源时改用 inferDeliveryProvenance。
func (a *AIReplierImpl) inferDeliveryHints(ctx context.Context, itemID string) (string, error) {
	// inference 是带来源的完整推断结果。
	inference, err := a.inferDeliveryProvenance(ctx, itemID)
	if err != nil {
		return "", err
	}
	return inference.Hint, nil
}

// inferDeliveryProvenance 返回发货推断结果及其事实来源。
//
// 来源判定是本次归因埋点的核心：只有走卡密渠道识别的结果才来自**事实**，
// 配置模板与商品描述关键词都属于**文本规则**。业务方问「发货能力建设好并替换掉
// 原来的文本规则了吗」，答案只能来自这里的三档分布，不能靠读提示词推断。
func (a *AIReplierImpl) inferDeliveryProvenance(ctx context.Context, itemID string) (deliveryInference, error) {
	// corpus 是收集到的全部线索文本（商品文案 + 模板消息 + 卡组名）。
	var corpus strings.Builder
	// multiMessage 是发货模板最大消息条数；大于 1 时标注分条发送。
	multiMessage := 0
	// codeThenLink 表示模板消息按先资源码后链接的顺序发送。
	codeThenLink := false
	// item、err 是当前商品详情；不存在时只用发货配置线索。
	if item, err := a.store.Items.Get(ctx, a.cookieID, itemID); err == nil && item != nil {
		corpus.WriteString(item.ItemTitle)
		corpus.WriteString("\n")
		corpus.WriteString(item.ItemDescription)
		corpus.WriteString("\n")
		corpus.WriteString(item.ItemDetail)
	} else if err != nil && !errors.Is(err, db.ErrNotFound) {
		return deliveryInference{}, err
	}
	// sourceB 表示是否成功读到自动化发货配置（来源 b）；查询失败降级为只用来源 a。
	// cardIDs 是发货规则绑定的卡券标识，用于读取卡密自身识别出的权威渠道。
	sourceB, cardIDs, configErr := a.appendDeliveryConfigClues(ctx, itemID, &corpus, &multiMessage, &codeThenLink)
	if configErr != nil {
		a.logger.Debug("发货配置线索查询失败，降级为只用商品描述", "err", configErr)
		sourceB = false
	}
	// authoritative 是卡密正文识别出的确定渠道，优先于文案关键词探测。
	var authoritative []string
	if len(cardIDs) > 0 {
		// channels、err 是卡券渠道查询结果；失败只记日志，回落到文案探测。
		channels, err := a.store.Cards.DeliveryChannelsByIDs(ctx, cardIDs)
		if err != nil {
			a.logger.Debug("卡券发货渠道查询失败，降级为文案探测", "err", err)
		} else {
			authoritative = channels
		}
	}
	// text 是汇总后的线索全文，用于关键词与模式探测。
	text := corpus.String()
	// stepwise 表示线索含分步发送模式（描述模式或模板先码后链）。
	stepwise := containsAny(text, deliveryStepwisePatterns) || codeThenLink
	// channels 是去重后的渠道展示名；有权威渠道时以它为准。
	channels := authoritative
	if len(channels) == 0 {
		channels = detectDeliveryChannels(text)
	}
	// source 是本次渠道的来源简码：卡密渠道属事实，其余都是文本规则。
	source := deliverySourceNone
	switch {
	case len(authoritative) > 0:
		source = deliverySourceCard
	case len(channels) > 0 && sourceB:
		source = deliverySourceConfig
	case len(channels) > 0:
		source = deliverySourceItemText
	}
	// 无任何渠道且无分条/分步线索时不注入，但仍保留来源以便归因。
	if len(channels) == 0 && multiMessage <= 1 && !stepwise {
		return deliveryInference{Source: source}, nil
	}
	return deliveryInference{
		Hint:     formatDeliveryHint(channels, stepwise, multiMessage, sourceB, len(authoritative) > 0),
		Source:   source,
		Channels: channels,
	}, nil
}

// appendDeliveryConfigClues 把商品相关自动化规则绑定的模板消息与卡组名追加进线索文本。
// 返回是否读到发货配置来源与该商品绑定的卡券标识集合；多条消息时抬高 multiMessage，并探测先码后链顺序。
// 卡券标识用于读取卡密自身识别出的权威发货渠道，比文案关键词探测更可靠。
func (a *AIReplierImpl) appendDeliveryConfigClues(ctx context.Context, itemID string, corpus *strings.Builder, multiMessage *int, codeThenLink *bool) (bool, []int64, error) {
	// ownerID 是当前账号所属用户主键，用于隔离自动化规则查询。
	ownerID, err := a.store.Cookies.GetOwnerID(ctx, a.cookieID)
	if err != nil {
		return false, nil, err
	}
	// rules、err 是该用户在当前账号下的规则；再按商品过滤出相关发货规则。
	rules, _, err := a.store.Automation.ListPageForUser(ctx, db.AutomationRuleListFilter{UserID: ownerID, CookieID: a.cookieID})
	if err != nil {
		return false, nil, err
	}
	// found 表示是否命中该商品（或账号级）的自动化规则。
	found := false
	// cardIDs 是本次收集到的卡券标识，含动作直接绑定与模板变量绑定两类来源。
	cardIDs := make([]int64, 0, 4)
	// rule 表示当前遍历到的自动化规则。
	for _, rule := range rules {
		// 只关心绑定到本商品或账号级（ItemID 为空）的规则。
		if rule.ItemID != "" && rule.ItemID != itemID {
			continue
		}
		found = true
		// action 表示当前遍历到的规则动作。
		for _, action := range rule.Actions {
			if !action.Enabled {
				continue
			}
			// 动作直接绑定的卡券是发货主体，其渠道即该商品的发货渠道。
			if action.CardID > 0 {
				cardIDs = append(cardIDs, action.CardID)
			}
			corpus.WriteString(action.MessageTemplate)
			corpus.WriteString("\n")
			corpus.WriteString(action.CardName)
			corpus.WriteString("\n")
			corpus.WriteString(action.DeliveryTemplateName)
			corpus.WriteString("\n")
			// msgs 是该动作的模板消息列表，用于先码后链顺序探测。
			msgs := action.TemplateMessages
			// msg 表示当前遍历到的模板消息正文。
			for _, msg := range msgs {
				corpus.WriteString(msg)
				corpus.WriteString("\n")
			}
			// binding 表示当前遍历到的卡密变量绑定。
			for _, binding := range action.TemplateBindings {
				// 模板变量引用的卡券同样参与发货，其渠道一并计入。
				if binding.CardID > 0 {
					cardIDs = append(cardIDs, binding.CardID)
				}
				corpus.WriteString(binding.CardName)
				corpus.WriteString("\n")
			}
			// 多条模板消息体现分条发送（先码后链等）。
			if len(msgs) > *multiMessage {
				*multiMessage = len(msgs)
			}
			// 模板消息先出现码类内容、后出现链接类内容时视为先码后链。
			if len(msgs) > 1 && !*codeThenLink && isCodeThenLinkOrder(msgs) {
				*codeThenLink = true
			}
		}
	}
	return found, cardIDs, nil
}

// detectDeliveryChannels 扫描线索文本并按优先级返回去重后的渠道展示名。
func detectDeliveryChannels(text string) []string {
	// channels 是按探测顺序去重的渠道展示名。
	channels := make([]string, 0, 3)
	// seen 记录已加入的展示名，避免「网盘码」「网盘」重复输出。
	seen := make(map[string]struct{}, 3)
	// entry 表示当前遍历到的渠道关键词项。
	for _, entry := range deliveryChannelKeywords {
		if !strings.Contains(text, entry.keyword) {
			continue
		}
		// seen 表示该展示名是否已加入过；ok 是查表命中标记。
		if _, ok := seen[entry.label]; ok {
			continue
		}
		seen[entry.label] = struct{}{}
		channels = append(channels, entry.label)
	}
	return channels
}

// formatDeliveryHint 把渠道、分步、分条线索拼成一行发货方式说明。
// sourceB 表示是否含发货配置来源，影响括号里的推断依据描述。
// authoritative 表示渠道来自卡密正文本身（确定事实），此时提示词会明确要求 AI 直接回答。
func formatDeliveryHint(channels []string, stepwise bool, multiMessage int, sourceB bool, authoritative bool) string {
	// parts 是提示词中跟在前缀后的分号段落。
	parts := make([]string, 0, 3)
	if len(channels) > 0 {
		parts = append(parts, strings.Join(channels, "、"))
	}
	// multi 表示是否标注分 N 条消息发送。
	multi := multiMessage > 1
	if multi {
		// note 是分条发送说明；先码后链模式在括号中点明。
		note := fmt.Sprintf("分 %d 条消息发送", multiMessage)
		if stepwise {
			note += "（先资源码后链接）"
		}
		parts = append(parts, note)
	} else if stepwise {
		parts = append(parts, "分步发送")
	}
	// detail 是拼接好的渠道与发送方式说明。
	detail := strings.Join(parts, "；")
	if authoritative {
		// 卡密正文自带渠道，属确定事实：输出结论式文案并显式声明优先级，
		// 避免与知识库中「以商品详情页说明为准」的通用话术冲突时被模型错选。
		return fmt.Sprintf(deliveryHintAuthoritativeFormat, detail)
	}
	// basis 是括号里的推断依据：按发货配置或仅按描述，两种情况都只作参考。
	basis := "按描述/发货配置推断，仅参考"
	if !sourceB {
		basis = "按描述推断，仅参考"
	}
	return fmt.Sprintf("该商品发货方式（%s）：%s", basis, detail)
}

// isCodeThenLinkOrder 判断模板消息是否按先资源码后链接的顺序发送。
// 规则：靠前消息含码类关键词且更靠后消息含链接类关键词即视为先码后链。
func isCodeThenLinkOrder(messages []string) bool {
	// firstLink 是第一条含链接类关键词的消息下标；-1 表示尚未出现。
	firstLink := -1
	// lastCode 是最后一条含码类关键词的消息下标；-1 表示尚未出现。
	lastCode := -1
	// index、message 表示当前遍历到的消息位置与正文。
	for index, message := range messages {
		if containsAny(message, deliveryCodeKeywords) {
			lastCode = index
		}
		if firstLink < 0 && containsAny(message, deliveryLinkKeywords) {
			firstLink = index
		}
	}
	return lastCode >= 0 && firstLink >= 0 && lastCode < firstLink
}

// containsAny 判断 text 是否包含 patterns 中任一子串。
func containsAny(text string, patterns []string) bool {
	// pattern 表示当前遍历到的模式子串。
	for _, pattern := range patterns {
		if strings.Contains(text, pattern) {
			return true
		}
	}
	return false
}
