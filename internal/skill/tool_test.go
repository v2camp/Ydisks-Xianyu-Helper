// tool_test.go 验证 skill_load 的三类返回与「披露不授权」语义。
package skill

import (
	"context"
	"strings"
	"testing"

	"xianyu-go/internal/capability"
	"xianyu-go/internal/toolkit"
)

// loadToolFor 构造注册表并返回绑定可见性闭包的 skill_load 工具定义。
func loadToolFor(t *testing.T, visible Visibility) (toolkit.ToolDef, *Catalog) {
	t.Helper()
	// capabilities 是测试能力目录。
	capabilities := testCapabilities(t)
	// catalog、err 是动线注册表与构造失败原因。
	catalog, err := NewCatalog(capabilities,
		Skill{Name: "support.bargain", Description: "议价", Procedure: "先查底价再报价", Capabilities: []string{"order_list", "adjust_price"}, ConfirmPolicy: ConfirmNone},
	)
	if err != nil {
		t.Fatalf("注册动线失败: %v", err)
	}
	// registry 是工具注册表。
	registry := toolkit.NewRegistry()
	RegisterLoadTool(registry, catalog, visible)
	// def、ok 是注册后的工具定义与命中标志。
	def, ok := registry.Lookup(LoadToolName)
	if !ok {
		t.Fatalf("skill_load 未注册")
	}
	return def, catalog
}

// TestSkillLoadToolReturnsProcedure 命中时返回 L2 正文。
func TestSkillLoadToolReturnsProcedure(t *testing.T) {
	// def 是 skill_load 工具。
	def, _ := loadToolFor(t, nil)
	// result、err 是调用结果与失败原因。
	result, err := def.Handler(context.Background(), &toolkit.CallIdentity{UserID: 7}, toolkit.Arguments{"skill_name": "support.bargain"})
	if err != nil {
		t.Fatalf("调用失败: %v", err)
	}
	// payload 是结果映射。
	payload, ok := result.(map[string]any)
	if !ok || !strings.Contains(payload["procedure"].(string), "先查底价") {
		t.Fatalf("应返回流程正文: %+v", result)
	}
}

// TestSkillLoadToolUnknownName 未登记的动线返回明确错误且不含正文。
func TestSkillLoadToolUnknownName(t *testing.T) {
	// def 是 skill_load 工具。
	def, _ := loadToolFor(t, nil)
	// result、err 是调用结果与失败原因。
	result, err := def.Handler(context.Background(), &toolkit.CallIdentity{UserID: 7}, toolkit.Arguments{"skill_name": "support.missing"})
	if err == nil {
		t.Fatalf("未登记动线应报错")
	}
	if !strings.Contains(err.Error(), "support.missing") {
		t.Fatalf("错误应包含动线名: %v", err)
	}
	if result != nil {
		t.Fatalf("拒绝路径不得返回正文: %+v", result)
	}
}

// TestSkillLoadToolInvisible 可见性闭包拒绝时返回错误且不含正文。
func TestSkillLoadToolInvisible(t *testing.T) {
	// visible 是全部拒绝的可见性闭包。
	visible := func(string) bool { return false }
	// def 是绑定拒绝闭包的工具。
	def, _ := loadToolFor(t, visible)
	// result、err 是调用结果与失败原因。
	result, err := def.Handler(context.Background(), &toolkit.CallIdentity{UserID: 7}, toolkit.Arguments{"skill_name": "support.bargain"})
	if err == nil {
		t.Fatalf("不可见动线应报错")
	}
	if result != nil || strings.Contains(err.Error(), "先查底价") {
		t.Fatalf("拒绝路径不得泄露正文: result=%+v err=%v", result, err)
	}
}

// TestSkillLoadDoesNotGrantCapability 披露正文不改变能力求值：
// 正文提到的 advanced 能力在 readonly 档位仍被拒绝。
func TestSkillLoadDoesNotGrantCapability(t *testing.T) {
	// def 是 skill_load 工具；先加载一次正文，模拟模型已看到流程。
	def, _ := loadToolFor(t, nil)
	// loadErr 是加载动线正文的失败原因。
	if _, loadErr := def.Handler(context.Background(), &toolkit.CallIdentity{UserID: 7}, toolkit.Arguments{"skill_name": "support.bargain"}); loadErr != nil {
		t.Fatalf("加载失败: %v", loadErr)
	}
	// capabilities 是重新构造的同构能力目录，用于独立求值。
	capabilities := testCapabilities(t)
	// principal 是 readonly 档的客服身份。
	principal := capability.Principal{Kind: capability.PrincipalSupportAgent, UserID: 7, CookieID: "cid", Preset: capability.PresetReadonly}
	// decision 是正文提到的 advanced 能力的求值结果。
	decision := capability.Evaluate(capabilities, capability.Request{Principal: principal, Capability: "adjust_price"})
	if decision == capability.DecisionAllow {
		t.Fatalf("披露正文不应放行 advanced 能力")
	}
}

// TestSkillLoadToolMissingArg 缺少 skill_name 时返回参数错误且不含正文。
func TestSkillLoadToolMissingArg(t *testing.T) {
	// def 是 skill_load 工具。
	def, _ := loadToolFor(t, nil)
	// result、err 是调用结果与失败原因。
	result, err := def.Handler(context.Background(), &toolkit.CallIdentity{UserID: 7}, toolkit.Arguments{})
	if err == nil || result != nil {
		t.Fatalf("缺参应报错且不返回正文: result=%+v err=%v", result, err)
	}
}

// TestRegisterLoadToolNilRegistrar 空注册器不 panic。
func TestRegisterLoadToolNilRegistrar(t *testing.T) {
	// catalog、err 是注册表与构造失败原因。
	catalog, err := NewCatalog(testCapabilities(t))
	if err != nil {
		t.Fatalf("构造失败: %v", err)
	}
	RegisterLoadTool(nil, catalog, nil)
}
