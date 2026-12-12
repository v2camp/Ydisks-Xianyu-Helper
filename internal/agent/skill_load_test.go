// skill_load_test.go 覆盖客服侧动线加载的可见性、正文返回与拒绝路径。
package agent

import (
	"context"
	"strings"
	"testing"

	"xianyu-go/internal/capability"
	"xianyu-go/internal/skill"
)

// supportSkillTools 构造带客服动线的工具集。
func supportSkillTools(t *testing.T) *Tools {
	t.Helper()
	// platform 是平台能力目录。
	platform, err := capability.PlatformCatalog()
	if err != nil {
		t.Fatalf("构造平台目录失败: %v", err)
	}
	// catalog、catalogErr 是客服动线注册表与构造失败原因。
	catalog, catalogErr := skill.NewCatalog(platform, skill.SupportSkills()...)
	if catalogErr != nil {
		t.Fatalf("构造动线注册表失败: %v", catalogErr)
	}
	return NewTools(platform, &fakeOrderPorts{}, &fakeItemPorts{}, &fakePriceGuard{floorCents: 8000}, catalog)
}

// TestSupportSkillLoadReturnsProcedure 命中时返回流程正文。
func TestSupportSkillLoadReturnsProcedure(t *testing.T) {
	// tools 是带动线的工具集。
	tools := supportSkillTools(t)
	// session 是只读档会话，未限定可见名单。
	session := sessionFor("cid-own", capability.PresetReadonly)
	// result、err 是调用结果与失败原因。
	result, err := tools.Call(context.Background(), session, ToolCall{Name: capability.CapSkillLoad, Args: map[string]any{"skill_name": "support.bargain"}})
	if err != nil {
		t.Fatalf("加载失败: %v", err)
	}
	if !strings.Contains(result, "quote_price") {
		t.Fatalf("应返回议价流程正文: %s", result)
	}
}

// TestSupportSkillLoadInvisible 会话可见名单不含该动线时拒绝且不泄露正文。
func TestSupportSkillLoadInvisible(t *testing.T) {
	// tools 是带动线的工具集。
	tools := supportSkillTools(t)
	// session 是仅可见售后动线的会话。
	session := sessionFor("cid-own", capability.PresetReadonly)
	session.VisibleSkillNames = []string{"support.aftersales"}
	// result、err 是调用结果与失败原因。
	result, err := tools.Call(context.Background(), session, ToolCall{Name: capability.CapSkillLoad, Args: map[string]any{"skill_name": "support.bargain"}})
	if err == nil || result != "" {
		t.Fatalf("不可见动线应拒绝且不返回正文: result=%q err=%v", result, err)
	}
}

// TestSupportSkillLoadErrorPaths 缺参、未登记动线都返回错误且不泄露正文。
func TestSupportSkillLoadErrorPaths(t *testing.T) {
	// tools 是带动线的工具集。
	tools := supportSkillTools(t)
	// session 是只读档会话。
	session := sessionFor("cid-own", capability.PresetReadonly)
	// cases 是错误路径用例。
	cases := []struct {
		// name 是用例名。
		name string
		// args 是调用入参。
		args map[string]any
	}{
		{"缺参", map[string]any{}},
		{"未登记动线", map[string]any{"skill_name": "support.missing"}},
	}
	// c 是当前用例。
	for _, c := range cases {
		// result、err 是调用结果与失败原因。
		result, err := tools.Call(context.Background(), session, ToolCall{Name: capability.CapSkillLoad, Args: c.args})
		if err == nil || result != "" {
			t.Fatalf("%s 应拒绝且不返回正文: result=%q err=%v", c.name, result, err)
		}
	}
}

// TestSupportSkillLoadWithoutCatalog 动线注册表缺失时返回错误而非静默成功。
func TestSupportSkillLoadWithoutCatalog(t *testing.T) {
	// platform 是平台能力目录。
	platform, err := capability.PlatformCatalog()
	if err != nil {
		t.Fatalf("构造平台目录失败: %v", err)
	}
	// tools 是无动线注册表的工具集。
	tools := NewTools(platform, &fakeOrderPorts{}, &fakeItemPorts{}, &fakePriceGuard{floorCents: 8000}, nil)
	// callErr 是注册表缺失时的调用失败原因。
	if _, callErr := tools.Call(context.Background(), sessionFor("cid-own", capability.PresetReadonly), ToolCall{Name: capability.CapSkillLoad, Args: map[string]any{"skill_name": "support.bargain"}}); callErr == nil {
		t.Fatalf("注册表缺失应报错")
	}
}
