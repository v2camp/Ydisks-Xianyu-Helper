package engine

import (
	"fmt"
	"strings"
	"testing"
)

// TestCheckScopeDrift 覆盖未配置、非法 JSON、基线一致、缺意图与开关相反五种输入。
func TestCheckScopeDrift(t *testing.T) {
	// cases 是输入配置原文到期望差异的映射。
	cases := []struct {
		name      string
		raw       string
		wantCount int
		wantParts []string
	}{
		{name: "未配置不算漂移", raw: "  ", wantCount: 0},
		{name: "非法 JSON 报一条", raw: "{not json", wantCount: 1, wantParts: []string{"无法解析"}},
		{
			name: "仅声明部分基线意图时其余报缺失",
			raw:  `{"intents":[{"id":"spec","enabled":true,"ai":false,"match":"几本"},{"id":"usage","enabled":true,"ai":false,"match":"有效期"}]}`,
			// 只声明两条基线意图，其余基线意图会被判为缺失。
			wantCount: len(BuiltinIntentDefaults()) - 2,
			wantParts: []string{"缺少意图"},
		},
		{
			name:      "缺 inquiry 报一条",
			raw:       `{"intents":[{"id":"bargain","enabled":true,"ai":true,"match":"便宜"}]}`,
			wantCount: len(BuiltinIntentDefaults()) - 1,
			wantParts: []string{"inquiry"},
		},
		{
			name: "规格开关与基线相反时报出",
			raw:  `{"intents":[{"id":"spec","enabled":true,"ai":true,"match":"几本"}]}`,
			// 其余基线意图缺失，加 spec 一条相反，共 len-1+1 条。
			wantCount: len(BuiltinIntentDefaults()),
			wantParts: []string{`意图 "spec" 线上允许接管，基线不允许接管`},
		},
	}
	for _, tc := range cases { // tc 是当前用例的输入与期望。
		// drift 是本次比较结果。
		drift := checkScopeDrift(tc.raw)
		if len(drift) != tc.wantCount {
			t.Fatalf("%s: 差异数=%d，期望 %d（实际 %v）", tc.name, len(drift), tc.wantCount, drift)
		}
		// joined 把差异拼成一段文本，便于断言关键片段。
		joined := strings.Join(drift, " | ")
		for _, part := range tc.wantParts { // part 是期望出现在差异文本里的片段。
			if !strings.Contains(joined, part) {
				t.Fatalf("%s: 差异文本缺少 %q，实际 %v", tc.name, part, drift)
			}
		}
	}
}

// TestCheckScopeDriftNoDriftWhenAligned 用完整基线构造配置，断言零差异。
func TestCheckScopeDriftNoDriftWhenAligned(t *testing.T) {
	// intents 是按基线逐条拼出的意图 JSON 片段。
	intents := make([]string, 0, len(BuiltinIntentDefaults()))
	for _, item := range BuiltinIntentDefaults() { // item 是基线里的意图期望。
		intents = append(intents, fmt.Sprintf(`{"id":%q,"enabled":true,"ai":%t,"match":"x"}`, item.ID, item.AllowAI))
	}
	// raw 是完整对齐基线的边界配置。
	raw := `{"intents":[` + strings.Join(intents, ",") + `]}`
	// drift 是完整对齐配置的比较结果，期望为空。
	drift := checkScopeDrift(raw)
	if len(drift) != 0 {
		t.Fatalf("完整对齐配置不应报漂移: %v", drift)
	}
}

// TestCheckScopeDriftIgnoresExtraIntent 验证线上多出的自定义意图不报漂移。
func TestCheckScopeDriftIgnoresExtraIntent(t *testing.T) {
	// raw 只包含一条基线不存在的自定义意图。
	raw := `{"intents":[{"id":"custom_intent","enabled":true,"ai":true,"match":"自定义"}]}`
	// drift 是本次比较结果；自定义意图不计入，只有基线缺失被报出。
	drift := checkScopeDrift(raw)
	for _, item := range drift { // item 是当前差异说明。
		if strings.Contains(item, "custom_intent") {
			t.Fatalf("自定义意图不应报漂移: %s", item)
		}
	}
	if len(drift) != len(BuiltinIntentDefaults()) {
		t.Fatalf("差异数=%d，期望全部基线意图缺失 %d 条", len(drift), len(BuiltinIntentDefaults()))
	}
}
