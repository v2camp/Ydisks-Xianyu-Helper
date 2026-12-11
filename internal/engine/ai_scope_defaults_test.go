package engine

import "testing"

// TestBuiltinIntentDefaultsMatchesDefaultScope 验证导出快照与内置边界一一对应，
// 防止漂移检测与守卫测试各自维护一份期望表。
func TestBuiltinIntentDefaultsMatchesDefaultScope(t *testing.T) {
	// defaults 是导出快照。
	defaults := BuiltinIntentDefaults()
	if len(defaults) != len(defaultScope.intents) {
		t.Fatalf("条目数=%d，期望 %d", len(defaults), len(defaultScope.intents))
	}
	for index, item := range defaults { // item 是当前遍历到的导出条目。
		if item.ID != defaultScope.intents[index].id {
			t.Fatalf("第 %d 项意图 id=%q，期望 %q", index, item.ID, defaultScope.intents[index].id)
		}
		if item.AllowAI != defaultScope.intents[index].allowAI {
			t.Fatalf("意图 %s 的 AllowAI=%v，期望 %v", item.ID, item.AllowAI, defaultScope.intents[index].allowAI)
		}
	}
}

// TestBuiltinIntentDefaultsReturnsCopy 验证调用方修改快照不会污染内置边界。
func TestBuiltinIntentDefaultsReturnsCopy(t *testing.T) {
	// first 是第一次取到的快照；修改它之后再取一次应仍是原值。
	first := BuiltinIntentDefaults()
	first[0].AllowAI = !first[0].AllowAI
	// second 是第二次取到的快照。
	second := BuiltinIntentDefaults()
	if second[0].AllowAI != defaultScope.intents[0].allowAI {
		t.Fatal("导出切片与内置边界共享底层数组，修改会污染基线")
	}
}
