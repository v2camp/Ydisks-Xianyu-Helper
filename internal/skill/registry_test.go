// registry_test.go 验证动线注册表的校验、L1/L2 分离与摘要稳定性。
package skill

import (
	"strings"
	"testing"

	"xianyu-go/internal/capability"
)

// testCapabilities 构造只含订单查询与改价两组能力的目录，供注册表校验使用。
func testCapabilities(t *testing.T) *capability.Catalog {
	t.Helper()
	// catalog、err 是测试能力目录与构造失败原因。
	catalog, err := capability.NewCatalog(
		capability.Spec{Name: "order_list", Risk: capability.RiskRead, Scope: capability.ScopeAccount, MinPreset: capability.PresetReadonly},
		capability.Spec{Name: "order_get", Risk: capability.RiskRead, Scope: capability.ScopeAccount, MinPreset: capability.PresetReadonly},
		capability.Spec{Name: "adjust_price", Risk: capability.RiskWrite, Scope: capability.ScopeAccount, MinPreset: capability.PresetAdvanced},
	)
	if err != nil {
		t.Fatalf("构造能力目录失败: %v", err)
	}
	return catalog
}

// TestCatalogRejectsUnknownCapability 引用未登记能力的动线必须注册失败。
func TestCatalogRejectsUnknownCapability(t *testing.T) {
	// capabilities 是测试能力目录。
	capabilities := testCapabilities(t)
	// skill 是引用了不存在能力的动线。
	skill := Skill{
		Name: "support.bad", Description: "非法动线", Procedure: "步骤",
		Capabilities: []string{"not_registered"}, ConfirmPolicy: ConfirmNone,
	}
	// err 是注册表的构造结果；此处期望失败。
	if _, err := NewCatalog(capabilities, skill); err == nil {
		t.Fatalf("引用未登记能力应失败")
	}
}

// TestCatalogRejectsInvalidName 名称不符合点分小写格式时注册失败。
func TestCatalogRejectsInvalidName(t *testing.T) {
	// capabilities 是测试能力目录。
	capabilities := testCapabilities(t)
	// skill 是名称含大写的动线。
	skill := Skill{Name: "Support.Bad", Description: "非法名", Procedure: "步骤", ConfirmPolicy: ConfirmNone}
	// err 是注册表的构造结果；此处期望失败。
	if _, err := NewCatalog(capabilities, skill); err == nil {
		t.Fatalf("非法名称应失败")
	}
}

// TestCatalogSummariesExcludeProcedure L1 摘要只含名称与用途，绝不泄露流程正文。
func TestCatalogSummariesExcludeProcedure(t *testing.T) {
	// capabilities 是测试能力目录。
	capabilities := testCapabilities(t)
	// skill 是带完整流程正文的动线。
	skill := Skill{
		Name: "support.bargain", Description: "议价与报价", Procedure: "第一步：确认底价；第二步：报出价格",
		Capabilities: []string{"order_list"}, ConfirmPolicy: ConfirmNone,
	}
	// catalog、err 是注册表与构造失败原因。
	catalog, err := NewCatalog(capabilities, skill)
	if err != nil {
		t.Fatalf("注册失败: %v", err)
	}
	// summaries 是 L1 摘要。
	summaries := catalog.Summaries()
	if len(summaries) != 1 || summaries[0].Name != "support.bargain" {
		t.Fatalf("摘要不符: %+v", summaries)
	}
	if strings.Contains(summaries[0].Description, "第一步") {
		t.Fatalf("摘要不应包含流程正文: %+v", summaries[0])
	}
}

// TestCatalogProcedureReturnsBody L2 正文按名返回，未登记返回明确错误。
func TestCatalogProcedureReturnsBody(t *testing.T) {
	// capabilities 是测试能力目录。
	capabilities := testCapabilities(t)
	// skill 是待查动线。
	skill := Skill{Name: "ops.shelf", Description: "铺货架", Procedure: "先查库存再发布", ConfirmPolicy: ConfirmPropose}
	// catalog、err 是注册表与构造失败原因。
	catalog, err := NewCatalog(capabilities, skill)
	if err != nil {
		t.Fatalf("注册失败: %v", err)
	}
	// procedure 是读出的流程正文。
	procedure, err := catalog.Procedure("ops.shelf")
	if err != nil || procedure != "先查库存再发布" {
		t.Fatalf("正文不符: %q err=%v", procedure, err)
	}
	// 未登记名称必须报错。
	if _, err := catalog.Procedure("ops.missing"); err == nil {
		t.Fatalf("未登记动线应报错")
	}
}

// TestCatalogSummariesStableOrder 摘要按名称字典序稳定输出。
func TestCatalogSummariesStableOrder(t *testing.T) {
	// capabilities 是测试能力目录。
	capabilities := testCapabilities(t)
	// 逆序注册两条动线。
	catalog, err := NewCatalog(capabilities,
		Skill{Name: "support.z", Description: "z", Procedure: "p", ConfirmPolicy: ConfirmNone},
		Skill{Name: "support.a", Description: "a", Procedure: "p", ConfirmPolicy: ConfirmNone},
	)
	if err != nil {
		t.Fatalf("注册失败: %v", err)
	}
	// summaries 是摘要列表。
	summaries := catalog.Summaries()
	if summaries[0].Name != "support.a" || summaries[1].Name != "support.z" {
		t.Fatalf("摘要未按字典序: %+v", summaries)
	}
}

// TestCatalogRejectsIncompleteDeclarations 缺描述、缺正文、确认策略非法都必须失败。
func TestCatalogRejectsIncompleteDeclarations(t *testing.T) {
	// capabilities 是测试能力目录。
	capabilities := testCapabilities(t)
	// cases 是非法声明用例。
	cases := []struct {
		// name 是用例名。
		name string
		// skill 是非法动线。
		skill Skill
	}{
		{"缺描述", Skill{Name: "support.a", Procedure: "p", ConfirmPolicy: ConfirmNone}},
		{"缺正文", Skill{Name: "support.a", Description: "d", ConfirmPolicy: ConfirmNone}},
		{"确认策略非法", Skill{Name: "support.a", Description: "d", Procedure: "p", ConfirmPolicy: "weird"}},
	}
	// c 是当前用例。
	for _, c := range cases {
		// err 是注册失败原因；本用例期望失败。
		if _, err := NewCatalog(capabilities, c.skill); err == nil {
			t.Fatalf("%s 应注册失败", c.name)
		}
	}
}

// TestCatalogNilReceiver nil 注册表不 panic：摘要为空、正文返回错误。
func TestCatalogNilReceiver(t *testing.T) {
	// nilCatalog 是未装配的注册表。
	var nilCatalog *Catalog
	if nilCatalog.Summaries() != nil {
		t.Fatalf("nil 注册表摘要应为空")
	}
	// err 是取正文的失败原因；nil 注册表必须报错。
	if _, err := nilCatalog.Procedure("x"); err == nil {
		t.Fatalf("nil 注册表取正文应报错")
	}
}

// TestSupportSkillsReferenceRegisteredCapabilities 客服内置动线必须能注册成功，
// 且 L1 摘要不含流程步骤。
func TestSupportSkillsReferenceRegisteredCapabilities(t *testing.T) {
	// capabilities 是平台真实能力目录，用于校验动线引用。
	capabilities, err := capability.PlatformCatalog()
	if err != nil {
		t.Fatalf("构造平台目录失败: %v", err)
	}
	// catalog、err 是注册结果与失败原因。
	catalog, err := NewCatalog(capabilities, SupportSkills()...)
	if err != nil {
		t.Fatalf("客服动线注册失败: %v", err)
	}
	// summaries 是 L1 摘要。
	summaries := catalog.Summaries()
	if len(summaries) < 2 {
		t.Fatalf("客服动线数量不足: %d", len(summaries))
	}
	// summary 是当前摘要。
	for _, summary := range summaries {
		if strings.Contains(summary.Description, "调用") || strings.Contains(summary.Description, "1.") {
			t.Fatalf("L1 摘要不应含流程步骤: %+v", summary)
		}
	}
}

// TestCatalogWithoutCapabilityIndex 传 nil 能力目录时跳过能力校验，仅做声明自洽校验。
func TestCatalogWithoutCapabilityIndex(t *testing.T) {
	// skill 是引用任意能力的动线。
	skill := Skill{Name: "support.a", Description: "d", Procedure: "p", Capabilities: []string{"any"}, ConfirmPolicy: ConfirmNone}
	// err 是注册结果；nil 能力目录应允许通过。
	if _, err := NewCatalog(nil, skill); err != nil {
		t.Fatalf("nil 能力目录应跳过能力校验: %v", err)
	}
}

// TestCatalogRejectsDuplicateName 同名动线重复登记必须失败。
func TestCatalogRejectsDuplicateName(t *testing.T) {
	// capabilities 是测试能力目录。
	capabilities := testCapabilities(t)
	// dup 是重复名称的动线。
	dup := Skill{Name: "support.a", Description: "a", Procedure: "p", ConfirmPolicy: ConfirmNone}
	// err 是重复登记失败原因。
	if _, err := NewCatalog(capabilities, dup, dup); err == nil {
		t.Fatalf("重复名称应失败")
	}
}

// TestCatalogCapabilitiesReturnsCopy 验证能力名查询返回副本且未登记动线返回空。
// 消费方据此计算档位要求，返回内部切片会让外部修改污染只读注册表。
func TestCatalogCapabilitiesReturnsCopy(t *testing.T) {
	// capabilities 是测试能力目录。
	capabilities := testCapabilities(t)
	// catalog 是登记了一条动线的注册表。
	catalog, err := NewCatalog(capabilities, Skill{
		Name: "support.a", Description: "a", Procedure: "p", ConfirmPolicy: ConfirmNone,
		Capabilities: []string{"order_list"},
	})
	if err != nil {
		t.Fatalf("登记动线失败: %v", err)
	}
	// got 是该动线引用的能力名。
	got := catalog.Capabilities("support.a")
	if len(got) != 1 || got[0] != "order_list" {
		t.Fatalf("能力名不符: %v", got)
	}
	// 修改返回值不得影响注册表内部状态。
	got[0] = "tampered"
	if /* again 是重新读取的能力名列表。 */ again := catalog.Capabilities("support.a"); again[0] != "order_list" {
		t.Fatalf("返回值必须是副本，实际 %v", again)
	}
	if /* missing 是未登记动线的能力名查询结果。 */ missing := catalog.Capabilities("support.missing"); len(missing) != 0 {
		t.Fatalf("未登记动线应返回空: %v", missing)
	}
}
