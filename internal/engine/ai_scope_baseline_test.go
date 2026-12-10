package engine

import "testing"

// TestDefaultScopeIntentSwitches 锁定内置边界的意图开关，防止 spec/usage 被静默放开。
//
// 期望值与 docs/SDD.md A7 及 2026-12-11 线上对齐结果一致：
// 只有 spec 与 usage 两个无事实源的意图不允许 AI 接管。
// 线上 ai_scope_config 使用运营自定义意图 id（delivery/product_qa/fulfillment），
// 与内置 id 不同名，因此本测试只断言内置基线，不比对线上配置。
func TestDefaultScopeIntentSwitches(t *testing.T) {
	// want 是意图 id 到「是否允许 AI 接管」的期望表。
	want := map[string]bool{
		IntentBargain:  true,
		IntentRefund:   true,
		IntentStock:    true,
		IntentShipping: true,
		IntentOrder:    true,
		IntentInquiry:  true,
		IntentConsult:  true,
		IntentSpec:     false,
		IntentUsage:    false,
	}
	// got 是内置边界实际编译出的开关表，键为意图 id。
	got := make(map[string]bool, len(defaultScope.intents))
	for _, intent := range defaultScope.intents { // intent 是当前遍历到的编译后意图。
		got[intent.id] = intent.allowAI
	}
	for id, allow := range want { // id 与 allow 是期望表里的意图 id 与其是否允许接管。
		// value 是该意图在内置边界中的实际开关；ok 表示意图是否存在。
		value, ok := got[id]
		if !ok {
			t.Fatalf("内置边界缺少意图 %s", id)
		}
		if value != allow {
			t.Fatalf("意图 %s 的 allowAI=%v，期望 %v", id, value, allow)
		}
	}
}
