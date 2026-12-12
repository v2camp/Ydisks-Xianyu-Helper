// ai_scope.go AI 客服的三层可配置体系：边界（哪些意图交给 AI）、语料（FAQ 与
// 在售清单）、策略（报价兜底话术）。配置存放在系统设置的 JSON 键里，改配置即时
// 生效无需重启；未配置或配置非法时回落内置默认（仅砍价意图 + 内置投诉词表），
// 保证历史行为不变。

package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"xianyu-go/internal/engine/aimatch"
	"xianyu-go/internal/logsafe"
)

// 系统设置里的配置键名，均为非敏感普通值。
const (
	// settingAIScopeKey 是边界配置键：意图白名单 + 负向组合词。
	settingAIScopeKey = "ai_scope_config"
	// settingAIKnowledgeKey 是语料配置键：FAQ 问答 + 在售清单。
	settingAIKnowledgeKey = "ai_knowledge_config"
	// settingAIPolicyKey 是策略配置键：报价与拒绝兜底话术。
	settingAIPolicyKey = "ai_policy_config"
)

// aiIntentConfig 是边界配置中的一条意图。
type aiIntentConfig struct {
	// ID 是意图名，会写入对话历史 intent 字段。
	ID string `json:"id"`
	// Enabled 表示该意图是否参与判定；false 时整条忽略。
	Enabled bool `json:"enabled"`
	// AI 表示该意图命中时是否允许 AI 接管；false 时仅记录命中不接管。
	AI bool `json:"ai"`
	// Match 是该意图命中的组合词表达式（aimatch 语法）。
	Match string `json:"match"`
}

// aiScopeConfig 是边界配置整体。
type aiScopeConfig struct {
	// Intents 是按顺序判定的意图白名单。
	Intents []aiIntentConfig `json:"intents"`
	// Negative 是负向拦截组合词，命中即禁止 AI 接管。
	Negative string `json:"negative"`
}

// aiFAQItem 是语料配置中的一条问答知识。
type aiFAQItem struct {
	// Category 是知识所属分类，仅用于展示与日志。
	Category string `json:"category"`
	// Match 是该知识命中的组合词表达式。
	Match string `json:"match"`
	// Answer 是命中后注入给 AI 的知识原文。
	Answer string `json:"answer"`
}

// aiCatalogItem 是语料配置中的一条手工在售资源（历史兼容字段）。
// 前端编辑器将移除；动态列表为空时才回落该字段，解析必须保留以免配置炸。
type aiCatalogItem struct {
	// Title 是资源名称。
	Title string `json:"title"`
	// Detail 是资源的季数/版本/网盘等补充说明。
	Detail string `json:"detail"`
}

// aiKnowledgeConfig 是语料配置整体。
type aiKnowledgeConfig struct {
	// FAQ 是问答知识列表。
	FAQ []aiFAQItem `json:"faq"`
	// Catalog 是手工在售资源清单（历史兼容，动态列表为空时才回落）。
	Catalog []aiCatalogItem `json:"catalog"`
}

// aiPolicyConfig 是策略配置整体。
type aiPolicyConfig struct {
	// MinPriceReply 是最低价兜底话术模板，{amount} 会被替换为金额。
	MinPriceReply string `json:"min_price_reply"`
	// NoDiscountReply 是最低价不可再优惠时的兜底话术。
	NoDiscountReply string `json:"no_discount_reply"`
}

// aiCompiledIntent 是编译后的意图判定条目。
type aiCompiledIntent struct {
	// id 是意图名。
	id string
	// allowAI 表示命中后是否允许 AI 接管。
	allowAI bool
	// match 是编译后的组合词判定函数。
	match func(string) bool
}

// aiScope 是编译后的边界视图，未配置时由内置默认构造。
type aiScope struct {
	// negative 是负向拦截判定函数。
	negative func(string) bool
	// intents 是按顺序判定的意图列表。
	intents []aiCompiledIntent
	// fingerprint 是本次编译所用配置的指纹。
	// 归因时用它判断「行为变化是否由配置变更引起」；不含任何敏感值。
	fingerprint string
}

// builtinBargainExpr 是内置砍价意图对应的组合词表达式，与历史正则覆盖范围等价。
// 金额数字段用双引号包裹按正则匹配，避免与组合词语法符号冲突。
const builtinBargainExpr = "(便宜|优惠|少点|最低|砍价|降价|打折)|(能不能&(元|块))|(\"\\d+(\\.\\d+)?\\s*(元|块)\"&(卖|行|可以))"

// builtinComplaintExpr 是内置负向词表对应的组合词表达式：既有投诉纠纷词保持不变，
// 追加站外引流与平台处罚风险词，命中即禁止 AI 接管。只用竖线分隔字面词，不含正则元字符。
// 「转人工」类表达必须在内置词表内：买家明确要人工时由 AI 顶替回复，
// 既拖慢处理流程，也是中消协投诉的典型事由（2026-10-11 benchmark 实证漏拦）。
// 刻意不收录单独的「人工」二字，避免误伤「人工发货」「人工修改」等正常咨询。
//
// 退款类只收「动作表达」，不收「退款」二字本身：
// 负向判定先于意图判定执行，收录「退款」会把售前政策咨询（能退款吗、退款政策）
// 一并当售后纠纷拦掉，导致 refund 意图永远不可达（2026-10-17 复盘问题 F）。
// 「退货」保持整词：买家说到退货时已进入售后流程，应交人工。
const builtinComplaintExpr = "要退款|我退款|给我退|申请退款|已退款|退款吧|退掉|退下款|退了吧|退货|投诉|差评|举报|骗子|骗人|假货|被骗|维权|微信|加微|加V|维信|薇信|二维码|扫码|线下|站外|起诉|法院|报警|消协|工商|12315|侵权|盗版|违规|扣分|封号|申诉|转人工|人工客服|找人工|转接人工"

// 内置接管意图词表：命中即允许 AI 应答，收录真实聊天里高频且有确定答案的问法。
//
// 收录标准是「有确定事实源可依据」，不是「风险低」：
// 补偿性约束（fabricationGuard 枚举禁令、价格守卫、回避话术兜底）负责兜住越界，
// 词表只负责决定「这个问题值不值得交给 AI 答」。
const (
	// builtinOrderExpr 是订单/发货咨询意图，覆盖发货方式与网盘渠道问法。
	// 渠道词（百度/夸克/度盘/迅雷）与口语疑问句式（X 吗 / 什么盘）必须收录：
	// 真实买家以「有夸克吗」「百度吗」为主，只写「什么网盘」会大面积漏配。
	// 发货时效类问法也命中本意图，但答案边界由 fabricationGuard 第 5 条与卡密渠道事实锁定，
	// 不得因本意图放开而承诺「多久发出」「今天能否发出」。
	builtinOrderExpr = "发货|还没发|直接拍|拍下|提取码|网盘|什么盘|哪种盘|百度|度盘|夸克|迅雷|资源码|下载链接|链接|怎么下载|怎么发|什么时候发|多久发|发货方式|什么网盘|发网盘"
	// builtinInquiryExpr 是询价意图。「包邮」已迁到 builtinShippingExpr：
	// 它问的是运费归属，留在这里会与 shipping 同时命中，把单一意图打成 ambiguous。
	builtinInquiryExpr = "多少钱|什么价格|怎么卖|怎么购买|怎么下单"
	// builtinConsultExpr 是商品内容咨询意图。刻意不收「是什么」「啥」这类通用疑问词，
	// 否则「发货方式是什么」会同时命中 order 与 consult，把单一意图打成 ambiguous。
	builtinConsultExpr = "内容|适合|有效|真实|怎么用|讲什么|讲的什么"
	// builtinStockExpr 是内容完整性咨询意图，覆盖全集/完结/剧集范围的口语问法。
	// 末尾两项用双引号包成正则词，匹配「第 N 季」里的变动数字与中文数字。
	builtinStockExpr = `全集|全剧|完整版|完结|所有的|全吗|多少集|几集|更新完|更新了吗|单买|"第[一二三四五六七八九十\d]季"|"第\d+季"`
	// builtinRefundExpr 是售前退款政策咨询意图，只收咨询句式，不收「我要退款」这类动作表达；
	// 后者由 builtinComplaintExpr 负向拦截转人工，避免 AI 答复售后纠纷。
	builtinRefundExpr = "能退|可以退|能退吗|支持退|退吗|能不能退|退款吗|退钱吗|包退|无理由|退款政策"
	// builtinSpecExpr 是商品规格咨询意图，覆盖册数、版本、套装范围类问法。
	builtinSpecExpr = "几本|全册|第几册|上册|下册|套装|版本|新版|规格|大班|中班|小班|教材|尺寸|颜色|绿皮|黄皮"
	// builtinUsageExpr 是使用与时效咨询意图，覆盖兼容性与有效期类问法。
	builtinUsageExpr = "可以用吗|能用吗|支持吗|可以用|有效期|时间限制|到期|没到期|会员|试看|试一下|点读笔"
	// builtinShippingExpr 是运费与邮寄咨询意图，覆盖「运费多少、能不能寄、包不包邮」三类真实问法。
	// 与 builtinOrderExpr 分工：order 管「发没发、发什么渠道」，本意图只管运费归属与能否邮寄。
	// 不收单独的「快递」二字：它会误伤「快递上门取件」这类议价协商，用带动词的组合词限定。
	// 「自提」必须在内：仅自提商品的运费问法答案与包邮/不包邮完全不同。
	builtinShippingExpr = "运费|邮费|物流费|快递费|快递多少钱|快递多钱|走快递|发快递|寄到|运到|邮寄|能寄|可以寄|寄吗|包邮|自提"
)

// defaultScope 是 ai_scope_config 未配置时的内置边界：
// 除 spec 与 usage 两个缺事实源的意图外，其余正向意图全部允许 AI 接管；
// 负向词表为内置投诉词，是唯一代表「合规与安全拦截」的一层。
//
// 为什么放开 order / inquiry / consult：2026-11-01 用内置边界对 22 条真实买家消息
// 实测，17 条被判 no-intent，其中 11 条只命中 order（「有度盘的吗」「夸克？」「发网盘吗」），
// 负向词 0 命中——当时的白名单拦下的主力是发货渠道问句，而这正是卡密渠道事实最完整的一类。
// spec 与 usage 继续拦：前者依赖标题规格抽取覆盖率（A2），后者是有效期/会员类承诺，
// 两者都没有事实源，放开会直接放大编造。
var defaultScope = &aiScope{
	negative:    orMatchers(compileSafe(builtinComplaintExpr)),
	fingerprint: defaultScopeFingerprint,
	intents: []aiCompiledIntent{
		{id: IntentBargain, allowAI: true, match: compileSafe(builtinBargainExpr)},
		// 退款与完整性咨询命中即有 FAQ 或商品信息可依据，允许接管。
		{id: IntentRefund, allowAI: true, match: compileSafe(builtinRefundExpr)},
		{id: IntentStock, allowAI: true, match: compileSafe(builtinStockExpr)},
		// 运费咨询允许接管：平台运费标注（包邮/不包邮/仅自提）是确定事实，
		// 未标注时也有明确的「需另议、不得承诺包邮」口径，不会退化成编造。
		{id: IntentShipping, allowAI: true, match: compileSafe(builtinShippingExpr)},
		{id: IntentOrder, allowAI: true, match: compileSafe(builtinOrderExpr)},
		{id: IntentInquiry, allowAI: true, match: compileSafe(builtinInquiryExpr)},
		{id: IntentConsult, allowAI: true, match: compileSafe(builtinConsultExpr)},
		// 规格与时效类暂时只标注不接管：商品侧尚无确定的规格事实源，
		// 交给 AI 硬答会重演「答非所问」，待事实源补齐后再放开。
		{id: IntentSpec, allowAI: false, match: compileSafe(builtinSpecExpr)},
		{id: IntentUsage, allowAI: false, match: compileSafe(builtinUsageExpr)},
	},
}

// IntentDefault 是内置边界某条意图的开关期望值，供漂移检测与守卫测试共用同一份真相。
type IntentDefault struct {
	// ID 是意图标识。
	ID string
	// AllowAI 表示该意图命中时是否允许 AI 接管。
	AllowAI bool
}

// BuiltinIntentDefaults 返回内置边界各意图的开关快照，顺序与编译顺序一致。
// 返回新切片，调用方修改不会影响内置边界本身。
func BuiltinIntentDefaults() []IntentDefault {
	// out 是导出用的新切片，容量按内置意图数预分配。
	out := make([]IntentDefault, 0, len(defaultScope.intents))
	for _, intent := range defaultScope.intents { // intent 是当前遍历到的内置意图。
		out = append(out, IntentDefault{ID: intent.id, AllowAI: intent.allowAI})
	}
	return out
}

// intentPriority 是意图接管判定的优先级表：数值越小越优先。
// 多意图命中时，接管结论取最高优先级意图的 allowAI；hitIDs 仍返回全部命中用于归因。
//
// 排序依据是「越没有事实源越优先禁答」：
// 规格与时效无确定事实源，必须压过任何允许接管的意图，避免重演 11-07 编造集数；
// 售后与议价有明确边界（退款政策、价格守卫），排在内容咨询之前。
// 配置里自定义的意图不在表内，按 intentPriorityUnlisted 处理（最低优先）。
var intentPriority = map[string]int{
	IntentSpec:     10,
	IntentUsage:    10,
	IntentRefund:   20,
	IntentBargain:  30,
	IntentShipping: 40,
	IntentOrder:    50,
	IntentStock:    60,
	IntentInquiry:  70,
	IntentConsult:  80,
}

// intentPriorityUnlisted 是未登记意图（配置里自定义）的优先级，排在所有内置意图之后。
const intentPriorityUnlisted = 100

// priorityOf 返回意图的判定优先级；未登记的意图取最低优先。
func priorityOf(id string) int {
	// priority 是已登记意图的优先级；ok 表示该意图是否在表内。
	if priority, ok := intentPriority[id]; ok {
		return priority
	}
	return intentPriorityUnlisted
}

// compileSafe 编译组合词表达式并返回判定函数；编译失败时返回永远不判定的安全函数。
func compileSafe(expr string) func(string) bool { // fn 是编译产物；err 表示语法错误，此时按不命中处理并显式说明。
	fn, err := aimatch.Compile(expr)
	if err != nil {
		return func(string) bool { return false }
	}
	return fn
}

// orMatchers 把多个判定函数合并为「任一命中即命中」。
func orMatchers(matchers ...func(string) bool) func(string) bool {
	return func(text string) bool {
		// m 表示当前遍历到的判定函数。
		for _, m := range matchers {
			if m(text) {
				return true
			}
		}
		return false
	}
}

// loadScope 读取边界配置；未配置或解析失败时回落内置边界。
func (a *AIReplierImpl) loadScope(ctx context.Context) (*aiScope, error) {
	// raw 是边界配置的 JSON 原文；空值按内置处理。
	raw, err := a.store.Settings.Get(ctx, settingAIScopeKey)
	if err != nil {
		return nil, fmt.Errorf("读取 AI 边界配置失败: %w", err)
	}
	if strings.TrimSpace(raw) == "" {
		return defaultScope, nil
	}
	// cfgJson 是解析出的边界配置结构。
	var cfgJson aiScopeConfig
	if // err 是 JSON 解析错误。
	err := json.Unmarshal([]byte(raw), &cfgJson); err != nil {
		a.logger.Warn("AI 边界配置 JSON 非法，回落内置", "err", err)
		return defaultScope, nil
	}
	// scope 是正在装配的编译后边界。
	scope := &aiScope{negative: compileSafe(builtinComplaintExpr)}
	// negative 与 extra 合并：配置负向词在右，追加到内置词表之后。
	if strings.TrimSpace(cfgJson.Negative) != "" {
		scope.negative = orMatchers(scope.negative, compileSafe(cfgJson.Negative))
	}
	// intent 表示当前遍历到的意图配置。
	for _, intent := range cfgJson.Intents {
		if !intent.Enabled || strings.TrimSpace(intent.Match) == "" {
			continue
		}
		// match 是编译后的判定函数；编译失败时记告警并跳过该意图。
		match, compileErr := aimatch.Compile(intent.Match)
		if compileErr != nil {
			a.logger.Warn("AI 意图组合词非法，忽略该意图", "intent", intent.ID, "err", compileErr)
			continue
		}
		scope.intents = append(scope.intents, aiCompiledIntent{id: intent.ID, allowAI: intent.AI, match: match})
	}
	if len(scope.intents) == 0 {
		a.logger.Warn("AI 边界配置无可用意图，回落内置")
		return defaultScope, nil
	}
	scope.fingerprint = scopeFingerprint(raw, cfgJson)
	return scope, nil
}

// defaultScopeFingerprint 是未配置边界、回落内置时的指纹标识。
const defaultScopeFingerprint = "builtin-scope"

// scopeFingerprint 计算边界判定的配置指纹。
// 参与计算的是内置词表与配置原文，不含任何敏感值；结果仅用于归因比对，
// 让「行为变化」可以区分是模型波动还是配置变更。
func scopeFingerprint(raw string, cfg aiScopeConfig) string {
	// parts 是参与指纹的片段。
	parts := []string{builtinComplaintExpr, cfg.Negative, raw}
	// intent 是当前遍历到的意图配置。
	for _, intent := range cfg.Intents {
		parts = append(parts, strings.Join([]string{
			intent.ID,
			intent.Match,
			strconv.FormatBool(intent.Enabled),
			strconv.FormatBool(intent.AI),
		}, ":"))
	}
	return logsafe.ID(strings.Join(parts, "|"))
}

// decide 按边界判定文本是否允许 AI 接管，并返回命中的意图名。
// 负向命中或没有任何启用意图命中时不接管。
// 多意图命中时由 intentPriority 决定接管结论：取最保守（优先级最高）意图的 allowAI，
// 避免「只要有一个意图允许接管就接管」，从而让规格题不再被内容咨询拉起。
// hitIDs 返回全部命中意图，不做裁剪，保证归因口径不变。
func (s *aiScope) decide(text string) (takeover bool, hitIDs []string) {
	if s.negative(text) {
		return false, nil
	}
	// bestPriority 是当前命中的最高优先级数值；初始值比任何意图都低优先。
	bestPriority := intentPriorityUnlisted + 1
	// bestAllow 是最高优先级意图的接管开关；bestHit 表示是否已命中任何意图。
	bestAllow := false
	// bestHit 表示本次是否至少命中一个意图。
	bestHit := false
	// intent 表示当前遍历到的编译后意图。
	for _, intent := range s.intents {
		if intent.match(text) {
			hitIDs = append(hitIDs, intent.id)
			// priority 是该意图的判定优先级，数值越小越优先。
			priority := priorityOf(intent.id)
			// 同优先级时取更保守的结论：任一意图禁答即禁答，结论不依赖配置顺序。
			if priority < bestPriority || (priority == bestPriority && !intent.allowAI) {
				bestPriority = priority
				bestAllow = intent.allowAI
				bestHit = true
			}
		}
	}
	if !bestHit {
		return false, nil
	}
	return bestAllow, hitIDs
}

// loadKnowledge 读取语料配置；未配置时返回空语料。
func (a *AIReplierImpl) loadKnowledge(ctx context.Context) (*aiKnowledgeConfig, error) {
	// raw 是语料配置的 JSON 原文。
	raw, err := a.store.Settings.Get(ctx, settingAIKnowledgeKey)
	if err != nil {
		return nil, fmt.Errorf("读取 AI 语料配置失败: %w", err)
	}
	if strings.TrimSpace(raw) == "" {
		return &aiKnowledgeConfig{}, nil
	}
	// cfgJson 是解析出的语料配置。
	var cfgJson aiKnowledgeConfig
	if // err 是 JSON 解析错误。
	err := json.Unmarshal([]byte(raw), &cfgJson); err != nil {
		a.logger.Warn("AI 语料配置 JSON 非法，回落空语料", "err", err)
		return &aiKnowledgeConfig{}, nil
	}
	return &cfgJson, nil
}

// matchedFAQ 返回文本命中的 FAQ 条目（按配置顺序，最多 limit 条）。
func (k *aiKnowledgeConfig) matchedFAQ(text string, limit int) []aiFAQItem {
	// hits 是命中的 FAQ 列表。
	var hits []aiFAQItem
	// item 表示当前遍历到的 FAQ 条目。
	for _, item := range k.FAQ {
		if strings.TrimSpace(item.Answer) == "" || strings.TrimSpace(item.Match) == "" {
			continue
		}
		if compileSafe(item.Match)(text) {
			hits = append(hits, item)
			if len(hits) >= limit {
				break
			}
		}
	}
	return hits
}

// buildKnowledgeContext 把命中的 FAQ 与在售清单格式化成注入 system 的知识上下文。
// live 为动态查询结果：动态列表非空时优先注入并忽略手工 catalog；动态列表为空时
// 才回落手工 catalog（兼容历史配置）。库存摘要与发货推断按需追加。
// 段落顺序上发货推断固定置于最前：它是该商品的确定结论，必须早于并压过知识库里的
// 通用发货话术，否则模型会复述「以商品详情为准」的回避回答。
func (k *aiKnowledgeConfig) buildKnowledgeContext(text string, live liveKnowledge) string {
	// 段序与拆分前完全一致：确定事实 → 旧 FAQ → 在售清单 → 库存摘要。
	// 该组合保留给快照与测试复用；生产注入走 buildFactContext/FAQContext 的分段拼装。
	sections := []string{k.buildFactContext(live), k.buildFAQContext(text), k.buildCatalogContext(live)}
	// parts 是非空段落列表。
	parts := make([]string, 0, len(sections))
	// section 是当前分段文本。
	for _, section := range sections {
		if strings.TrimSpace(section) != "" {
			parts = append(parts, section)
		}
	}
	return strings.Join(parts, "\n\n")
}

// buildFactContext 拼装该商品的确定事实段（发货推断、货品档案、规格、运费、订单履约）。
// 这些是商品级结论，必须早于并压过知识库里的通用话术；不随知识来源切换而变化。
func (k *aiKnowledgeConfig) buildFactContext(live liveKnowledge) string {
	// parts 是确定事实段列表。
	var parts []string
	// 发货推断仅在有线索时注入，且固定排在所有知识段之前。
	if live.DeliveryHint != "" {
		parts = append(parts, live.DeliveryHint)
	}
	// 货品档案事实是稳定事实源，排在会变的商品标题事实之前，且必须先于知识库通用话术。
	if len(live.ProductFacts) > 0 {
		parts = append(parts, productFactInstruction+"：\n- "+strings.Join(live.ProductFacts, "\n- "))
	}
	// 商品规格事实与发货推断同级：都是该商品的确定事实，必须早于知识库通用话术。
	if len(live.ItemFacts) > 0 {
		parts = append(parts, liveItemFactInstruction+"：\n- "+strings.Join(live.ItemFacts, "\n- "))
	}
	// 运费事实独立成段：它带「不得承诺包邮」的硬约束，与规格事实的回答口径不同，不能混排。
	if live.ShippingFact != "" {
		parts = append(parts, shippingFactInstruction+"：\n- "+live.ShippingFact)
	}
	// 订单履约事实仅在该会话确实有订单且状态可判定时注入。
	if live.OrderFact != "" {
		parts = append(parts, orderFactInstruction+"：\n"+live.OrderFact)
	}
	return strings.Join(parts, "\n\n")
}

// buildFAQContext 把命中的旧语料 FAQ 拼成注入段；兼容期专用。
// 生产仅在知识条目未命中任何条目时调用它，保证同一问题不会出现两段互相覆盖的答案。
func (k *aiKnowledgeConfig) buildFAQContext(text string) string {
	// faqHits 是当前文本命中的 FAQ 条目。
	faqHits := k.matchedFAQ(text, 3)
	if len(faqHits) == 0 {
		return ""
	}
	// lines 是 FAQ 知识的逐行格式。
	lines := make([]string, 0, len(faqHits))
	// item 表示当前遍历到的 FAQ 条目。
	for _, item := range faqHits {
		lines = append(lines, "- "+strings.TrimSpace(item.Answer))
	}
	return "店铺知识（回答买家问题时必须以此为据）：\n" + strings.Join(lines, "\n")
}

// buildCatalogContext 拼装在售清单与库存摘要。
// 动态在售列表优先；为空时回落手工 catalog 兼容历史配置。
func (k *aiKnowledgeConfig) buildCatalogContext(live liveKnowledge) string {
	// parts 是在售与库存段列表。
	var parts []string
	if len(live.CatalogLines) > 0 {
		parts = append(parts, liveCatalogInstruction+"：\n"+strings.Join(live.CatalogLines, "\n"))
	} else if len(k.Catalog) > 0 {
		// catalogLines 是手工在售清单的逐行格式（历史配置兼容路径）。
		catalogLines := make([]string, 0, len(k.Catalog))
		// item 表示当前遍历到的在售资源。
		for _, item := range k.Catalog {
			// line 是单条资源的格式化描述，Detail 为空时只写标题。
			line := item.Title
			if strings.TrimSpace(item.Detail) != "" {
				line += "（" + strings.TrimSpace(item.Detail) + "）"
			}
			catalogLines = append(catalogLines, "- "+line)
		}
		parts = append(parts, "本店在售资源清单（买家问有没有/能否单买/第几季时依此回答，未在清单内的一律回答“暂时没有”）：\n"+strings.Join(catalogLines, "\n"))
	}
	// 库存摘要仅在查询成功且有数据卡组时注入。
	if len(live.StockLines) > 0 {
		parts = append(parts, liveStockInstruction+"：\n"+strings.Join(live.StockLines, "\n"))
	}
	return strings.Join(parts, "\n\n")
}

// loadPolicy 读取策略配置；未配置时回落内置话术。
func (a *AIReplierImpl) loadPolicy(ctx context.Context) (*aiPolicyConfig, error) {
	// raw 是策略配置的 JSON 原文。
	raw, err := a.store.Settings.Get(ctx, settingAIPolicyKey)
	if err != nil {
		return nil, fmt.Errorf("读取 AI 策略配置失败: %w", err)
	}
	// policy 是带内置兜底的策略结果。
	policy := &aiPolicyConfig{
		MinPriceReply:   "可以优惠的最低价格是 {amount} 元，低于这个价格暂时无法成交。",
		NoDiscountReply: "抱歉，当前价格已经是最低价，暂时不能再优惠了。",
	}
	if strings.TrimSpace(raw) == "" {
		return policy, nil
	}
	// cfgJson 是解析出的策略配置；非法时只记告警并保持内置兜底。
	var cfgJson aiPolicyConfig
	if // err 是 JSON 解析错误。
	err := json.Unmarshal([]byte(raw), &cfgJson); err != nil {
		a.logger.Warn("AI 策略配置 JSON 非法，回落内置话术", "err", err)
		return policy, nil
	}
	if strings.TrimSpace(cfgJson.MinPriceReply) != "" {
		policy.MinPriceReply = cfgJson.MinPriceReply
	}
	if strings.TrimSpace(cfgJson.NoDiscountReply) != "" {
		policy.NoDiscountReply = cfgJson.NoDiscountReply
	}
	return policy, nil
}
