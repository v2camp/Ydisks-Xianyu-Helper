package engine

import "testing"

// TestDecideUsesHighestPriorityIntent 验证多意图命中时由优先级决定接管，且命中集合不裁剪。
func TestDecideUsesHighestPriorityIntent(t *testing.T) {
	// cases 是输入文本到期望结论的映射。
	cases := []struct {
		name         string
		text         string
		wantTakeover bool
		wantHits     []string
	}{
		{name: "规格题优先于内容咨询", text: "这是第几册，讲的什么", wantTakeover: false, wantHits: []string{IntentSpec, IntentConsult}},
		{name: "议价与运费都允许时仍接管", text: "包邮吗，能便宜点吗", wantTakeover: true, wantHits: []string{IntentBargain, IntentShipping}},
		{name: "单独规格题不接管", text: "一共几本", wantTakeover: false, wantHits: []string{IntentSpec}},
		{name: "退款咨询仍接管", text: "能退款吗", wantTakeover: true, wantHits: []string{IntentRefund}},
	}
	for _, tc := range cases { // tc 是当前用例的输入文本与期望结论。
		// takeover、hits 是本次判定结论与完整命中集合。
		takeover, hits := defaultScope.decide(tc.text)
		if takeover != tc.wantTakeover {
			t.Fatalf("%s: takeover=%v，期望 %v（hits=%v）", tc.name, takeover, tc.wantTakeover, hits)
		}
		if len(hits) != len(tc.wantHits) {
			t.Fatalf("%s: hits=%v，期望 %v", tc.name, hits, tc.wantHits)
		}
		// hit 是期望命中的意图；实际集合必须包含它。
		for _, hit := range tc.wantHits {
			// found 表示该意图是否出现在实际命中集合里。
			found := false
			for _, actual := range hits { // actual 是实际命中的意图 id。
				if actual == hit {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("%s: 命中集合缺少 %s，实际 %v", tc.name, hit, hits)
			}
		}
	}
}

// TestIntentPriorityCoversAllBuiltinIntents 验证每个内置意图都有显式优先级，
// 防止新增意图时忘记排序而被静默放到最低优先。
func TestIntentPriorityCoversAllBuiltinIntents(t *testing.T) {
	for _, intent := range defaultScope.intents { // intent 是当前遍历到的内置意图。
		if _, ok := intentPriority[intent.id]; !ok {
			t.Fatalf("意图 %s 缺少优先级登记", intent.id)
		}
	}
}

// TestPriorityOfUnlistedIntent 验证自定义意图按最低优先处理。
func TestPriorityOfUnlistedIntent(t *testing.T) {
	// got 是未登记意图的优先级。
	got := priorityOf("custom_intent")
	if got != intentPriorityUnlisted {
		t.Fatalf("未登记意图优先级=%d，期望 %d", got, intentPriorityUnlisted)
	}
	// listed 是已登记意图的优先级，必须小于未登记值。
	listed := priorityOf(IntentSpec)
	if listed >= intentPriorityUnlisted {
		t.Fatalf("内置意图优先级=%d，应小于未登记值 %d", listed, intentPriorityUnlisted)
	}
}

// TestDecideSamePriorityPrefersConservative 同优先级意图的结论必须取更保守的一方。
// spec 与 usage 同为优先级 10，若结论随配置顺序变化，同一句话会因配置重排而改变接管行为。
func TestDecideSamePriorityPrefersConservative(t *testing.T) {
	// matchAll 是恒命中的判定函数，用于让两个意图同时命中。
	matchAll := func(string) bool { return true }
	// orders 是同一组意图的三种排列，覆盖「先命中禁答」与「先命中放行」两种顺序。
	orders := [][]aiCompiledIntent{
		{{id: IntentSpec, allowAI: true, match: matchAll}, {id: IntentUsage, allowAI: false, match: matchAll}},
		{{id: IntentUsage, allowAI: false, match: matchAll}, {id: IntentSpec, allowAI: true, match: matchAll}},
		{{id: IntentSpec, allowAI: false, match: matchAll}, {id: IntentUsage, allowAI: true, match: matchAll}},
	}
	for index, intents := range orders { // index、intents 是排列序号与当前意图列表。
		// scope 是本轮构造的边界视图，负向判定恒不命中。
		scope := &aiScope{negative: func(string) bool { return false }, intents: intents}
		// takeover、hits 是判定结论与完整命中集合。
		if takeover, hits := scope.decide("同时命中两个同级意图"); takeover || len(hits) != 2 {
			t.Fatalf("排列 %d: 同优先级应取禁答，takeover=%v hits=%v", index, takeover, hits)
		}
	}
}
