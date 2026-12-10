package composition

import (
	"context"
	"testing"

	"xianyu-go/internal/capability"
)

// TestOpsActionPolicy 验证写工具默认要求确认、确认后放行，未登记工具拒绝。
func TestOpsActionPolicy(t *testing.T) {
	// policy 是使用平台目录构造的动作策略。
	policy, err := newOpsActionPolicy()
	if err != nil {
		t.Fatalf("构造动作策略失败: %v", err)
	}
	// decision、risk、evalErr 是未确认求值结果。
	decision, risk, evalErr := policy.Evaluate(context.Background(), 7, "item_update", false)
	if evalErr != nil || decision != capability.DecisionRequireConfirm || risk != capability.RiskWrite {
		t.Fatalf("写工具未确认求值不符: decision=%q risk=%q err=%v", decision, risk, evalErr)
	}
	// decision 是已确认求值结果。
	decision, _, _ = policy.Evaluate(context.Background(), 7, "item_update", true)
	if decision != capability.DecisionAllow {
		t.Fatalf("写工具已确认应放行: %q", decision)
	}
	// decision 是未登记工具求值结果。
	decision, _, _ = policy.Evaluate(context.Background(), 7, "admin_user_delete", true)
	if decision != capability.DecisionDeny {
		t.Fatalf("未登记工具必须拒绝: %q", decision)
	}
}

// TestOpsActionPolicyRuleDomain 用真实平台目录验证规则域与发布动作的确认语义。
//
// 这是运营侧「创建/更新自动化规则」可用性的端到端用例：它不使用提案端口替身，
// 而是直接走组合根构造的真实动作策略，证明能力目录确实登记了规则写能力。
// 删除类与非白名单工具必须保持拒绝，避免模型一步毁掉规则。
func TestOpsActionPolicyRuleDomain(t *testing.T) {
	// policy 是使用平台目录与危险等级表构造的真实动作策略。
	policy, err := newOpsActionPolicy()
	if err != nil {
		t.Fatalf("构造动作策略失败: %v", err)
	}
	// cases 是逐个断言的求值场景。
	cases := []struct {
		// name 是场景名称。
		name string
		// tool 是目标工具名。
		tool string
		// confirmed 表示管理员是否已显式确认。
		confirmed bool
		// want 是期望决策。
		want capability.Decision
		// wantRisk 是期望危险等级。
		wantRisk capability.Risk
	}{
		{name: "规则创建未确认要求确认", tool: "rule_create", want: capability.DecisionRequireConfirm, wantRisk: capability.RiskWrite},
		{name: "规则创建确认后放行", tool: "rule_create", confirmed: true, want: capability.DecisionAllow, wantRisk: capability.RiskWrite},
		{name: "规则更新未确认要求确认", tool: "rule_update", want: capability.DecisionRequireConfirm, wantRisk: capability.RiskWrite},
		{name: "规则更新确认后放行", tool: "rule_update", confirmed: true, want: capability.DecisionAllow, wantRisk: capability.RiskWrite},
		{name: "规则删除即使确认也拒绝", tool: "rule_delete", confirmed: true, want: capability.DecisionDeny, wantRisk: ""},
		{name: "规则删除未确认拒绝", tool: "rule_delete", want: capability.DecisionDeny, wantRisk: ""},
		{name: "单条发布未确认要求确认", tool: "item_publish_single", want: capability.DecisionRequireConfirm, wantRisk: capability.RiskWrite},
		{name: "单条发布确认后放行", tool: "item_publish_single", confirmed: true, want: capability.DecisionAllow, wantRisk: capability.RiskWrite},
	}
	// tc 是当前断言的场景。
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// decision、risk、evalErr 是真实策略求值结果。
			decision, risk, evalErr := policy.Evaluate(context.Background(), 7, tc.tool, tc.confirmed)
			if evalErr != nil {
				t.Fatalf("求值失败: %v", evalErr)
			}
			if decision != tc.want || risk != tc.wantRisk {
				t.Fatalf("决策不符: decision=%q risk=%q want=%q/%q", decision, risk, tc.want, tc.wantRisk)
			}
		})
	}
}

// TestOpsAutoApproveReader 验证缺失设置服务时免授权按关闭处理。
func TestOpsAutoApproveReader(t *testing.T) {
	// 读取器缺失服务时按关闭处理。
	if enabled, err := (opsAutoApproveReader{}).AutoApprove(context.Background(), 7); err != nil || enabled {
		t.Fatalf("缺失设置服务应关闭: enabled=%v err=%v", enabled, err)
	}
}
