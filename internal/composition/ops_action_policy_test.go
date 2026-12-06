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

// TestOpsAutoApproveReader 验证缺失设置服务时免授权按关闭处理。
func TestOpsAutoApproveReader(t *testing.T) {
	// 读取器缺失服务时按关闭处理。
	if enabled, err := (opsAutoApproveReader{}).AutoApprove(context.Background(), 7); err != nil || enabled {
		t.Fatalf("缺失设置服务应关闭: enabled=%v err=%v", enabled, err)
	}
}
