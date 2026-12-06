package toolkit

import (
	"context"
	"testing"

	"xianyu-go/internal/capability"
)

// testHandler 是注册表测试使用的最小工具处理器。
func testHandler(context.Context, *CallIdentity, Arguments) (any, error) {
	return "ok", nil
}

// TestRegistryRegisterAndLookup 验证按名查找、排序与重复名后写覆盖。
func TestRegistryRegisterAndLookup(t *testing.T) {
	// registry 是被测注册表。
	registry := NewRegistry()
	registry.RegisterTools(
		ToolDef{Name: "b_tool", Risk: capability.RiskRead, Handler: testHandler},
		ToolDef{Name: "a_tool", Risk: capability.RiskRead, Handler: testHandler},
	)
	// names 是按名排序后的工具名快照。
	if names := registry.Names(); len(names) != 2 || names[0] != "a_tool" || names[1] != "b_tool" {
		t.Fatalf("工具名排序错误: %v", names)
	}
	// def、ok 是按名查找结果及其命中标志。
	if def, ok := registry.Lookup("a_tool"); !ok || def.Name != "a_tool" {
		t.Fatalf("按名查找失败: %+v ok=%v", def, ok)
	}
	registry.RegisterTools(ToolDef{Name: "a_tool", Risk: capability.RiskWrite, Handler: testHandler})
	// def 是重复注册后的最新定义。
	if def, _ := registry.Lookup("a_tool"); def.Risk != capability.RiskWrite {
		t.Fatalf("重复注册应后写覆盖，实际=%q", def.Risk)
	}
}

// TestRegistryNilSafe 验证 nil 注册表不会 panic 且返回空结果。
func TestRegistryNilSafe(t *testing.T) {
	// registry 是未初始化的注册表指针。
	var registry *Registry
	if registry.Names() != nil || registry.Defs() != nil {
		t.Fatalf("nil 注册表应返回空结果")
	}
	// ok 表示查找是否命中；nil 注册表必须不命中。
	if _, ok := registry.Lookup("x"); ok {
		t.Fatalf("nil 注册表不应命中")
	}
}
