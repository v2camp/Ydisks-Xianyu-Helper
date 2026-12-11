// Package quality 把真实会话转成可操作的客服质量信号，供运营 Agent 读取。
//
// 本包是纯分析层：只接收已加载的消息切片，不访问数据库、不写入任何业务表。
// 数据加载在 internal/db，投影与分页编排在 internal/application/qualityinsight。
// 信号是启发式初筛，进入优化动作前必须人工确认。
package quality

import (
	"sort"
	"strings"
	"time"
)

// 信号标签。优先级从高到低，用于同一会话的主信号判定。
const (
	// VerdictAutoFailed 表示自动发货失败。
	VerdictAutoFailed = "auto-failed"
	// VerdictHumanCorrection 表示人工纠正：人工多次回复或明确否定机器人。
	VerdictHumanCorrection = "human-correction"
	// VerdictDeliveryDeflection 表示发货回避：买家反复追问且回复使用统一回避话术。
	VerdictDeliveryDeflection = "delivery-deflection"
	// VerdictRepeatAsk 表示重复追问：同一会话内多次问同类问题。
	VerdictRepeatAsk = "repeat-ask"
	// VerdictBaseline 是对照信号，避免只看失败样本。
	VerdictBaseline = "baseline"
)

// verdictPriority 是主信号优先级；数值越小越优先。
var verdictPriority = map[string]int{
	VerdictAutoFailed:         0,
	VerdictHumanCorrection:    1,
	VerdictDeliveryDeflection: 2,
	VerdictRepeatAsk:          3,
	VerdictBaseline:           4,
}

// robotDenialMarkers 是商家明确否定机器人回复的表述。
var robotDenialMarkers = []string{"机器人瞎回复", "瞎回复", "机器人乱", "机器人回错", "机器人说错", "不是这么回", "别乱说"}

// deflectionMarkers 是发货类回复中的统一回避话术。
var deflectionMarkers = []string{"以商品详情", "拍下后的发货消息", "具体以"}

// deliveryAskingWords 是买家询问发货渠道的常见词。
var deliveryAskingWords = []string{"网盘", "夸克", "度盘", "百度", "怎么发", "怎么发货", "发货"}

// Message 是参与信号分析的一条会话消息；与持久化模型解耦，由调用方按时间升序提供。
type Message struct {
	// CookieID 是账号标识。
	CookieID string
	// ChatID 是会话标识。
	ChatID string
	// Direction 是消息方向：incoming 表示买家，其它表示卖家。
	Direction string
	// MessageType 是消息类型；只有 text 参与语义分类。
	MessageType string
	// Content 是消息正文。
	Content string
	// Source 是回复来源（manual/ai/keyword/plugin/api/default/unknown）。
	Source string
	// SentAt 是消息时间。
	SentAt time.Time
}

// Signal 是一条会话级质量信号。
type Signal struct {
	// CookieID 是账号标识。
	CookieID string
	// ChatID 是会话标识。
	ChatID string
	// Verdict 是主信号标签。
	Verdict string
	// Verdicts 是命中的全部标签。
	Verdicts []string
	// BuyerText 是最近一条买家文本消息。
	BuyerText string
	// SellerText 是最近一条卖家文本消息。
	SellerText string
	// SentAt 是最近一条消息时间。
	SentAt time.Time
	// MessageCount 是该会话的消息条数。
	MessageCount int
	// verdicts 是聚合过程中的原始标签；收敛后清空，不对外输出。
	verdicts []string
}

// BuildSignals 把按时间升序的会话消息聚合成信号，按主信号优先级、再按时间倒序排序。
// messages 必须已按账号、会话、时间升序排列；乱序输入会把同一会话拆分或错并。
func BuildSignals(messages []Message) []Signal {
	// signals 是按会话聚合的信号。
	signals := make([]Signal, 0, 32)
	// current 是正在聚合的会话信号。
	var current *Signal
	// message 是当前遍历到的消息。
	for _, message := range messages {
		if current == nil || current.CookieID != message.CookieID || current.ChatID != message.ChatID {
			if current != nil {
				finalizeSignal(current)
				signals = append(signals, *current)
			}
			current = &Signal{CookieID: message.CookieID, ChatID: message.ChatID, SentAt: message.SentAt}
		}
		current.MessageCount++
		current.SentAt = message.SentAt
		if message.MessageType != "text" {
			continue
		}
		if message.Direction == "incoming" {
			current.BuyerText = message.Content
			current.verdicts = append(current.verdicts, classifyBuyer(message.Content)...)
			continue
		}
		current.SellerText = message.Content
		current.verdicts = append(current.verdicts, classifySeller(message.Content, message.Source)...)
	}
	if current != nil {
		finalizeSignal(current)
		signals = append(signals, *current)
	}
	// 按主信号优先级、再按时间倒序排序，保证运营先看到最严重的问题。
	sort.SliceStable(signals /* 按信号优先级与时间排序 */, func(i, j int) bool {
		pi, pj := verdictPriority[signals[i].Verdict], verdictPriority[signals[j].Verdict]
		if pi == pj {
			return signals[i].SentAt.After(signals[j].SentAt)
		}
		return pi < pj
	})
	return signals
}

// Paginate 按标签过滤后分页；空 verdict 表示不过滤。
// 返回当前页信号与过滤后的总数，page 从 1 开始。
func Paginate(signals []Signal, verdict string, page, pageSize int) ([]Signal, int) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	// filtered 是过滤后的信号集合。
	filtered := signals
	if verdict != "" {
		filtered = make([]Signal, 0, len(signals))
		// signal 是当前待过滤信号。
		for _, signal := range signals {
			if signal.Verdict == verdict {
				filtered = append(filtered, signal)
			}
		}
	}
	// total 是过滤后的总数。
	total := len(filtered)
	// start 是当前页起始下标。
	start := (page - 1) * pageSize
	if start >= total {
		return []Signal{}, total
	}
	// end 是当前页结束下标。
	end := start + pageSize
	if end > total {
		end = total
	}
	return filtered[start:end], total
}

// CountByVerdict 统计各主信号的数量，用于质量指标概览。
func CountByVerdict(signals []Signal) map[string]int {
	// counts 是标签到数量的映射，五个标签都预置为 0。
	counts := map[string]int{
		VerdictAutoFailed:         0,
		VerdictHumanCorrection:    0,
		VerdictDeliveryDeflection: 0,
		VerdictRepeatAsk:          0,
		VerdictBaseline:           0,
	}
	// signal 是当前待统计信号。
	for _, signal := range signals {
		counts[signal.Verdict]++
	}
	return counts
}

// classifyBuyer 返回买家文本触发的信号。
func classifyBuyer(content string) []string {
	// asking 表示该消息是否在问发货。
	asking := false
	// word 是当前发货问法关键词。
	for _, word := range deliveryAskingWords {
		if strings.Contains(content, word) {
			asking = true
			break
		}
	}
	if !asking {
		return nil
	}
	return []string{"delivery-ask"}
}

// classifySeller 返回卖家文本触发的信号。
// 持久化来源取值是 manual/ai/keyword/plugin/api/default（见 db.normalizedMessageSource），
// 不存在 human；人工介入记为 manual-reply，明确否定记为 human-denial，分别计数。
func classifySeller(content, source string) []string {
	// verdicts 是命中的标签。
	verdicts := make([]string, 0, 2)
	if source == "manual" {
		verdicts = append(verdicts, "manual-reply")
	}
	// marker 是当前否定表述。
	for _, marker := range robotDenialMarkers {
		if strings.Contains(content, marker) {
			verdicts = append(verdicts, "human-denial")
			break
		}
	}
	// marker 是当前回避话术。
	for _, marker := range deflectionMarkers {
		if strings.Contains(content, marker) {
			verdicts = append(verdicts, VerdictDeliveryDeflection)
			break
		}
	}
	return verdicts
}

// finalizeSignal 把会话内累积的标签收敛成主信号。
func finalizeSignal(signal *Signal) {
	// asks、deflections、manualReply、denials 是启发式计数。
	asks, deflections, manualReply, denials := 0, 0, 0, 0
	// verdict 是当前原始标签。
	for _, verdict := range signal.verdicts {
		switch verdict {
		case "delivery-ask":
			asks++
		case VerdictDeliveryDeflection:
			deflections++
		case "manual-reply":
			manualReply++
		case "human-denial":
			denials++
		}
	}
	// verdicts 是去重后的最终标签集合。
	verdicts := make([]string, 0, 3)
	// 一次明确否定即视为高置信人工纠正；没有否定时要求至少两次人工介入。
	if denials >= 1 || manualReply >= 2 {
		verdicts = append(verdicts, VerdictHumanCorrection)
	}
	if asks >= 2 && deflections >= 1 {
		verdicts = append(verdicts, VerdictDeliveryDeflection)
	}
	if asks >= 2 {
		verdicts = append(verdicts, VerdictRepeatAsk)
	}
	if len(verdicts) == 0 {
		verdicts = append(verdicts, VerdictBaseline)
	}
	signal.Verdicts = verdicts
	// 主信号取优先级最高者。
	signal.Verdict = verdicts[0]
	// verdict 是当前候选标签。
	for _, verdict := range verdicts[1:] {
		if verdictPriority[verdict] < verdictPriority[signal.Verdict] {
			signal.Verdict = verdict
		}
	}
	signal.verdicts = nil
}
