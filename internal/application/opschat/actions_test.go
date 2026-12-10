// actions_test.go 验证运营写动作白名单的开放边界。
// 白名单同时约束模型可见的 propose_ 工具与确认后的执行器，任何写入都必须先在这里登记。

package opschat

import "testing"

// TestWriteToolAllowedRuleTools 验证自动化规则的创建与更新进入运营写白名单。
// 删除与触发类型计数不属于运营写动作，必须保持拒绝，避免模型绕过确认链路或做无意义统计。
func TestWriteToolAllowedRuleTools(t *testing.T) {
	// name 是应被允许的规则写工具名。
	for _, name := range []string{"rule_create", "rule_update"} {
		if !WriteToolAllowed(name) {
			t.Fatalf("规则写工具 %s 应进入运营写白名单", name)
		}
	}
	// name 是不属于运营写动作的规则工具名。
	for _, name := range []string{"rule_delete", "rule_list", "rule_preview", "rule_trigger_counts"} {
		if WriteToolAllowed(name) {
			t.Fatalf("规则工具 %s 不应进入运营写白名单", name)
		}
	}
}
