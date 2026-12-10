package engine

import (
	"log/slog"
	"testing"

	"xianyu-go/internal/db"
)

// TestEvaluateAttributionFreshness 覆盖断流、单表为空与两表都有行三种组合。
func TestEvaluateAttributionFreshness(t *testing.T) {
	// cases 是新鲜度快照到期望结论的映射。
	cases := []struct {
		name       string
		in         db.AttributionFreshness
		wantStale  bool
		wantReason string
	}{
		{
			name:       "两表都断流即报警",
			in:         db.AttributionFreshness{},
			wantStale:  true,
			wantReason: "两张归因表近 7 天都没有新行",
		},
		{
			name:       "仅决策表有行时提示生成表",
			in:         db.AttributionFreshness{DecisionRows7d: 3},
			wantStale:  false,
			wantReason: "ai_generation_log 近 7 天没有新行",
		},
		{
			name:       "仅生成表有行时提示决策表",
			in:         db.AttributionFreshness{GenerationRows7d: 2},
			wantStale:  false,
			wantReason: "ai_decision_log 近 7 天没有新行",
		},
		{
			name:      "两表都有行不报警",
			in:        db.AttributionFreshness{DecisionRows7d: 1, GenerationRows7d: 1},
			wantStale: false,
		},
	}
	for _, tc := range cases { // tc 是当前用例的新鲜度快照与期望结论。
		// stale、reason 是判定结论与说明。
		stale, reason := evaluateAttributionFreshness(tc.in)
		if stale != tc.wantStale {
			t.Fatalf("%s: stale=%v，期望 %v", tc.name, stale, tc.wantStale)
		}
		if reason != tc.wantReason {
			t.Fatalf("%s: reason=%q，期望 %q", tc.name, reason, tc.wantReason)
		}
	}
}

// TestResolveAttributionProbeIntervalHours 覆盖周期配置的默认值、关闭与非法回落。
func TestResolveAttributionProbeIntervalHours(t *testing.T) {
	// cases 是环境变量原文到期望小时数的映射；0 表示关闭。
	cases := []struct {
		raw  string
		want int
	}{
		{raw: "", want: defaultAttributionProbeIntervalHours},
		{raw: "0", want: 0},
		{raw: "6", want: 6},
		{raw: "-1", want: defaultAttributionProbeIntervalHours},
		{raw: "abc", want: defaultAttributionProbeIntervalHours},
	}
	for _, tc := range cases { // tc 是当前用例的环境变量与期望周期。
		t.Setenv(attributionProbeIntervalEnv, tc.raw)
		// got 是当前配置解析出的周期小时数。
		if got := resolveAttributionProbeIntervalHours(); got != tc.want {
			t.Fatalf("raw=%q 得到 %d，期望 %d", tc.raw, got, tc.want)
		}
	}
}

// TestNewAttributionProbeDisabled 验证周期为 0 或存储缺失时返回 nil。
func TestNewAttributionProbeDisabled(t *testing.T) {
	t.Setenv(attributionProbeIntervalEnv, "0")
	// disabled 是关闭态下构造出的探针。
	if disabled := NewAttributionProbe(nil, slog.New(slog.DiscardHandler)); disabled != nil {
		t.Fatal("周期为 0 时应返回 nil")
	}
	t.Setenv(attributionProbeIntervalEnv, "24")
	// missing 是存储缺失时构造出的探针。
	if missing := NewAttributionProbe(nil, slog.New(slog.DiscardHandler)); missing != nil {
		t.Fatal("存储缺失时应返回 nil")
	}
}
