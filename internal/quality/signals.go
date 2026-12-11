// Package quality 把真实会话转成可操作的客服质量信号，供运营 Agent 读取。
// 信号是启发式初筛，进入优化动作前必须人工确认；本包不写入任何业务表。
package quality

import (
	"context"
	"database/sql"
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

// CollectSignals 汇总时间窗内的会话信号，按标签优先级排序后分页返回。
// userID 用于归属过滤；days 是时间窗天数；page 从 1 开始；pageSize 为单页条数。
func CollectSignals(ctx context.Context, db *sql.DB, userID int64, days, page, pageSize int) ([]Signal, int, error) {
	if db == nil || userID <= 0 {
		return nil, 0, nil
	}
	if days <= 0 {
		days = 7
	}
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	// since 是时间窗起点，chat_messages.sent_at 为 Unix 毫秒。
	since := time.Now().AddDate(0, 0, -days).UnixMilli()
	// query 按账号归属过滤并保证会话内消息有序。
	query := `SELECT m.cookie_id, m.chat_id, m.direction, m.message_type, m.content, m.sent_at, COALESCE(m.source, 'unknown')
FROM chat_messages m
JOIN cookies c ON c.id = m.cookie_id
WHERE c.user_id = ? AND m.sent_at >= ?
ORDER BY m.cookie_id, m.chat_id, m.sent_at, m.id`
	// rows、err 是消息结果集与失败原因。
	rows, err := db.QueryContext(ctx, query, userID, since)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	// signals 是按会话聚合的信号。
	signals := make([]Signal, 0, 32)
	// current 是正在聚合的会话信号。
	var current *Signal
	// allVerdicts 是该会话命中的标签集合。
	for rows.Next() {
		// cookieID、chatID、direction、messageType、content、sentAt、source 是当前消息字段。
		var cookieID, chatID, direction, messageType, content, source string
		// sentAt 是消息时间（Unix 毫秒）。
		var sentAt int64
		// scanErr 是当前行扫描失败原因。
		if scanErr := rows.Scan(&cookieID, &chatID, &direction, &messageType, &content, &sentAt, &source); scanErr != nil {
			return nil, 0, scanErr
		}
		if current == nil || current.CookieID != cookieID || current.ChatID != chatID {
			if current != nil {
				finalizeSignal(current)
				signals = append(signals, *current)
			}
			current = &Signal{CookieID: cookieID, ChatID: chatID, SentAt: time.UnixMilli(sentAt)}
		}
		current.MessageCount++
		current.SentAt = time.UnixMilli(sentAt)
		if messageType != "text" {
			continue
		}
		if direction == "incoming" {
			current.BuyerText = content
			current.verdicts = append(current.verdicts, classifyBuyer(content)...)
			continue
		}
		current.SellerText = content
		current.verdicts = append(current.verdicts, classifySeller(content, source)...)
	}
	if current != nil {
		finalizeSignal(current)
		signals = append(signals, *current)
	}
	// err 是遍历结果集失败原因。
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	// 按主信号优先级、再按时间倒序排序，保证运营先看到最严重的问题。
	sort.Slice(signals /* 按信号优先级与时间排序 */, func(i, j int) bool {
		pi, pj := verdictPriority[signals[i].Verdict], verdictPriority[signals[j].Verdict]
		if pi == pj {
			return signals[i].SentAt.After(signals[j].SentAt)
		}
		return pi < pj
	})
	// 分页。
	total := len(signals)
	// start 是当前页起始下标。
	start := (page - 1) * pageSize
	if start >= total {
		return []Signal{}, total, nil
	}
	// end 是当前页结束下标。
	end := start + pageSize
	if end > total {
		end = total
	}
	return signals[start:end], total, nil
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
