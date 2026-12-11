package quality

import (
	"testing"
	"time"
)

// message 构造一条文本消息；at 是相对基准的分钟偏移，便于表达会话内顺序。
func message(chatID, direction, source, content string, at int) Message {
	return Message{
		CookieID: "cid", ChatID: chatID, Direction: direction, MessageType: "text",
		Content: content, Source: source, SentAt: time.UnixMilli(int64(at) * 60000),
	}
}

// TestBuildSignalsPriority 断言主信号优先级：人工纠正压过发货回避，无信号回落对照。
func TestBuildSignalsPriority(t *testing.T) {
	// messages 是三个会话的消息，顺序与真实加载一致（会话内时间升序）。
	messages := []Message{
		message("chat-a", "incoming", "unknown", "能便宜点吗", 1),
		message("chat-a", "outgoing", "manual", "这个给你少 2 元", 2),
		message("chat-a", "outgoing", "manual", "仅此一次", 3),
		message("chat-b", "incoming", "unknown", "是网盘发货吗", 1),
		message("chat-b", "outgoing", "ai", "以商品详情为准", 2),
		message("chat-b", "incoming", "unknown", "到底什么网盘", 3),
		message("chat-c", "incoming", "unknown", "在吗", 1),
	}
	// signals 是聚合结果。
	signals := BuildSignals(messages)
	if len(signals) != 3 {
		t.Fatalf("会话数不符: %d", len(signals))
	}
	if signals[0].ChatID != "chat-a" || signals[0].Verdict != VerdictHumanCorrection {
		t.Fatalf("首条应为人工纠正: %+v", signals[0])
	}
	// byChat 便于按会话断言。
	byChat := map[string]Signal{}
	// signal 是当前会话信号。
	for _, signal := range signals {
		byChat[signal.ChatID] = signal
	}
	if byChat["chat-b"].Verdict != VerdictDeliveryDeflection {
		t.Fatalf("chat-b 应为发货回避: %+v", byChat["chat-b"])
	}
	if byChat["chat-c"].Verdict != VerdictBaseline {
		t.Fatalf("chat-c 应为对照: %+v", byChat["chat-c"])
	}
	if byChat["chat-a"].MessageCount != 3 {
		t.Fatalf("消息条数不符: %+v", byChat["chat-a"])
	}
}

// TestBuildSignalsSingleDenial 一次明确否定即视为人工纠正，不要求两次人工回复。
func TestBuildSignalsSingleDenial(t *testing.T) {
	// signals 是聚合结果。
	signals := BuildSignals([]Message{
		message("chat-d", "incoming", "unknown", "能便宜吗", 1),
		message("chat-d", "outgoing", "manual", "机器人瞎回复，这个 3 元", 2),
	})
	if len(signals) != 1 || signals[0].Verdict != VerdictHumanCorrection {
		t.Fatalf("单次否定应为人工纠正: %+v", signals)
	}
}

// TestBuildSignalsIgnoresNonText 非文本消息只计数，不参与语义分类。
func TestBuildSignalsIgnoresNonText(t *testing.T) {
	// image 是图片消息，正文含发货词也不应触发信号。
	image := Message{CookieID: "cid", ChatID: "chat-e", Direction: "incoming", MessageType: "image", Content: "怎么发货"}
	// signals 是聚合结果。
	signals := BuildSignals([]Message{image})
	if len(signals) != 1 || signals[0].Verdict != VerdictBaseline || signals[0].MessageCount != 1 {
		t.Fatalf("非文本消息应只计数: %+v", signals)
	}
}

// TestPaginate 断言标签过滤与分页边界。
func TestPaginate(t *testing.T) {
	// signals 是三条不同标签的信号。
	signals := []Signal{
		{ChatID: "a", Verdict: VerdictHumanCorrection},
		{ChatID: "b", Verdict: VerdictBaseline},
		{ChatID: "c", Verdict: VerdictBaseline},
	}
	// pageSignals、total 是第二页结果。
	pageSignals, total := Paginate(signals, VerdictBaseline, 1, 1)
	if total != 2 || len(pageSignals) != 1 || pageSignals[0].ChatID != "b" {
		t.Fatalf("过滤分页不符: total=%d page=%+v", total, pageSignals)
	}
	// 越界页返回空切片但总数不变。
	empty, emptyTotal := Paginate(signals, "", 9, 20)
	if emptyTotal != 3 || len(empty) != 0 || empty == nil {
		t.Fatalf("越界页不符: total=%d page=%v", emptyTotal, empty)
	}
}

// TestCountByVerdict 断言五个标签都预置为 0，避免概览缺键。
func TestCountByVerdict(t *testing.T) {
	// counts 是统计结果。
	counts := CountByVerdict([]Signal{{Verdict: VerdictAutoFailed}, {Verdict: VerdictBaseline}})
	if len(counts) != 5 {
		t.Fatalf("应预置五个标签: %+v", counts)
	}
	if counts[VerdictAutoFailed] != 1 || counts[VerdictBaseline] != 1 || counts[VerdictRepeatAsk] != 0 {
		t.Fatalf("计数不符: %+v", counts)
	}
}
