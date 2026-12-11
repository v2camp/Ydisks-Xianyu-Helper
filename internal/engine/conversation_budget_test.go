package engine

import "testing"

// TestTrimConversationHistoryKeepsNewest 验证超预算时从最旧开始丢弃，且最新一轮永远保留。
func TestTrimConversationHistoryKeepsNewest(t *testing.T) {
	// turns 是四轮历史，每轮 10 个字符。
	turns := []ConversationTurn{
		{Role: "user", Content: "0123456789"},
		{Role: "assistant", Content: "0123456789"},
		{Role: "user", Content: "0123456789"},
		{Role: "assistant", Content: "0123456789"},
	}
	// 预算 25 只能容纳两轮（20 ≤ 25 < 30）。
	if got := trimConversationHistory(turns, 25); len(got) != 2 {
		t.Fatalf("保留轮数=%d，期望 2", len(got))
	}
	// 预算 0 表示不裁剪。
	if got := trimConversationHistory(turns, 0); len(got) != 4 {
		t.Fatalf("预算为 0 时不裁剪，得到 %d 轮", len(got))
	}
	// 空历史不 panic。
	if got := trimConversationHistory(nil, 10); len(got) != 0 {
		t.Fatalf("空历史应返回空，得到 %d 轮", len(got))
	}
}

// TestTrimConversationHistoryKeepsSingleOversizedTurn 验证单轮就超预算时仍保留该轮，
// 不能把历史裁成空数组——否则模型会丢失当前上下文。
func TestTrimConversationHistoryKeepsSingleOversizedTurn(t *testing.T) {
	// single 是一轮远超预算的历史。
	single := []ConversationTurn{{Role: "user", Content: "0123456789"}}
	// got 是裁剪后保留的历史。
	got := trimConversationHistory(single, 3)
	if len(got) != 1 {
		t.Fatalf("单轮超预算仍应保留，得到 %d 轮", len(got))
	}
}

// TestResolveHistoryRuneBudget 覆盖预算配置的默认值、关闭与非法回落。
func TestResolveHistoryRuneBudget(t *testing.T) {
	// cases 是环境变量原文到期望预算的映射；0 表示不裁剪。
	cases := []struct {
		raw  string
		want int
	}{
		{raw: "", want: defaultConversationBudgetRunes},
		{raw: "0", want: 0},
		{raw: "800", want: 800},
		{raw: "-5", want: defaultConversationBudgetRunes},
		{raw: "abc", want: defaultConversationBudgetRunes},
	}
	for _, tc := range cases { // tc 是当前用例的环境变量与期望预算。
		t.Setenv(conversationBudgetEnv, tc.raw)
		// got 是当前配置解析出的字符预算。
		if got := resolveHistoryRuneBudget(); got != tc.want {
			t.Fatalf("raw=%q 得到 %d，期望 %d", tc.raw, got, tc.want)
		}
	}
}
