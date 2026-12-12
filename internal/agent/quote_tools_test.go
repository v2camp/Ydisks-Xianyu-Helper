// quote_tools_test.go 覆盖报价与改价工具的档位门控、价格守卫复用与内部信息不外泄。
package agent

import (
	"context"
	"strings"
	"testing"

	"xianyu-go/internal/capability"
)

// quoteTools 构造带报价能力的工具集与底价替身。
func quoteTools(t *testing.T, floorCents int64) (*Tools, *fakePriceGuard) {
	t.Helper()
	// catalog 是含订单、商品与报价能力的目录。
	catalog, err := capability.NewCatalog(
		capability.Spec{Name: capability.CapOrderList, Risk: capability.RiskRead, Scope: capability.ScopeAccount, MinPreset: capability.PresetReadonly},
		capability.Spec{Name: capability.CapItemGet, Risk: capability.RiskRead, Scope: capability.ScopeAccount, MinPreset: capability.PresetReadonly},
		capability.Spec{Name: capability.CapQuote, Risk: capability.RiskQuote, Scope: capability.ScopeAccount, MinPreset: capability.PresetStandard},
		capability.Spec{Name: capability.CapAdjustPrice, Risk: capability.RiskWrite, Scope: capability.ScopeAccount, MinPreset: capability.PresetAdvanced},
	)
	if err != nil {
		t.Fatalf("构造目录失败: %v", err)
	}
	// guard 是固定下限的底价替身。
	guard := &fakePriceGuard{floorCents: floorCents}
	return NewTools(catalog, &fakeOrderPorts{}, &fakeItemPorts{}, guard, nil), guard
}

// TestQuoteCapabilitiesPresetGate 报价在 standard 档可见，改价仅 advanced 档可见。
func TestQuoteCapabilitiesPresetGate(t *testing.T) {
	// tools 是待测工具集。
	tools, _ := quoteTools(t, 8000)
	// readonly、standard、advanced 是三档被放行的工具名集合。
	readonly := toolNames(tools.Schemas(context.Background(), sessionFor("cid-own", capability.PresetReadonly)))
	// standard 是标准档被放行的工具名集合。
	standard := toolNames(tools.Schemas(context.Background(), sessionFor("cid-own", capability.PresetStandard)))
	// advanced 是高级档被放行的工具名集合。
	advanced := toolNames(tools.Schemas(context.Background(), sessionFor("cid-own", capability.PresetAdvanced)))
	if readonly[capability.CapQuote] || readonly[capability.CapAdjustPrice] {
		t.Fatalf("只读档不应下发报价能力: %v", readonly)
	}
	if !standard[capability.CapQuote] || standard[capability.CapAdjustPrice] {
		t.Fatalf("标准档应只有报价、无改价: %v", standard)
	}
	if !advanced[capability.CapQuote] || !advanced[capability.CapAdjustPrice] {
		t.Fatalf("高级档应同时下发报价与改价: %v", advanced)
	}
}

// TestAdjustPriceCallsBeyondPresetRejected 未放行的能力即使被调用也必须拒绝。
func TestAdjustPriceCallsBeyondPresetRejected(t *testing.T) {
	// tools 是待测工具集。
	tools, _ := quoteTools(t, 8000)
	// session 是标准档会话：改价未放行。
	session := sessionFor("cid-own", capability.PresetStandard)
	// err 是越档调用的拒绝原因。
	if _, err := tools.Call(context.Background(), session, ToolCall{Name: capability.CapAdjustPrice, Args: map[string]any{"item_id": "i1", "price_cents": 8500}}); err == nil {
		t.Fatalf("标准档调用改价应被拒绝")
	}
}

// TestAdjustPriceReusesPriceGuard 低于下限被拒、等于下限放行。
func TestAdjustPriceReusesPriceGuard(t *testing.T) {
	// tools 是待测工具集，下限 8000 分。
	tools, _ := quoteTools(t, 8000)
	// session 是高级档会话。
	session := sessionFor("cid-own", capability.PresetAdvanced)
	// 低于下限：allowed 必须为 false。
	lowResult, err := tools.Call(context.Background(), session, ToolCall{Name: capability.CapAdjustPrice, Args: map[string]any{"item_id": "i1", "price_cents": 7999}})
	if err != nil {
		t.Fatalf("调用失败: %v", err)
	}
	if !strings.Contains(lowResult, `"allowed":false`) {
		t.Fatalf("低于下限应拒绝: %s", lowResult)
	}
	// 等于下限：allowed 必须为 true。
	equalResult, err := tools.Call(context.Background(), session, ToolCall{Name: capability.CapAdjustPrice, Args: map[string]any{"item_id": "i1", "price_cents": 8000}})
	if err != nil {
		t.Fatalf("调用失败: %v", err)
	}
	if !strings.Contains(equalResult, `"allowed":true`) {
		t.Fatalf("等于下限应放行: %s", equalResult)
	}
}

// TestQuoteToolResultNeverLeaksInternals 工具结果只含价格数字，不含内部标识。
func TestQuoteToolResultNeverLeaksInternals(t *testing.T) {
	// tools 是待测工具集。
	tools, _ := quoteTools(t, 8000)
	// session 是标准档会话。
	session := sessionFor("cid-own", capability.PresetStandard)
	// result 是报价查询结果。
	result, err := tools.Call(context.Background(), session, ToolCall{Name: capability.CapQuote, Args: map[string]any{"item_id": "i1"}})
	if err != nil {
		t.Fatalf("调用失败: %v", err)
	}
	// forbidden 是不得出现在工具结果中的内部标识。
	forbidden := []string{"minimumAllowedPrice", "minimum_allowed_price", "CapAdjustPrice", "productPricePolicy", "preset"}
	// word 是当前待检查的敏感字样。
	for word := range forbidden {
		if strings.Contains(result, forbidden[word]) {
			t.Fatalf("工具结果泄露内部标识 %q: %s", forbidden[word], result)
		}
	}
}

// TestQuoteToolsRejectMissingDependency 底价端口缺失时调用返回错误而非静默成功。
func TestQuoteToolsRejectMissingDependency(t *testing.T) {
	// catalog 是含报价与改价能力的目录（仅用于验证底价端口缺失路径）。
	catalog, err := capability.NewCatalog(
		capability.Spec{Name: capability.CapQuote, Risk: capability.RiskQuote, Scope: capability.ScopeAccount, MinPreset: capability.PresetStandard},
		capability.Spec{Name: capability.CapAdjustPrice, Risk: capability.RiskWrite, Scope: capability.ScopeAccount, MinPreset: capability.PresetAdvanced},
	)
	if err != nil {
		t.Fatalf("构造目录失败: %v", err)
	}
	// tools 是底价端口缺失的工具集。
	tools := NewTools(catalog, &fakeOrderPorts{}, &fakeItemPorts{}, nil, nil)
	// callErr 是依赖缺失时的调用失败原因。
	if _, callErr := tools.Call(context.Background(), sessionFor("cid-own", capability.PresetStandard), ToolCall{Name: capability.CapQuote, Args: map[string]any{"item_id": "i1"}}); callErr == nil {
		t.Fatalf("底价端口缺失应报错")
	}
	// adjustErr 是改价调用在底价端口缺失时的失败原因；高级档会话可触达改价。
	if _, adjustErr := tools.Call(context.Background(), sessionFor("cid-own", capability.PresetAdvanced), ToolCall{Name: capability.CapAdjustPrice, Args: map[string]any{"item_id": "i1", "price_cents": 8000}}); adjustErr == nil {
		t.Fatalf("底价端口缺失时改价应报错")
	}
}

// TestQuoteToolErrorPaths 覆盖报价工具的全部错误路径，确保缺参、缺依赖与不可报价都明确失败。
func TestQuoteToolErrorPaths(t *testing.T) {
	// session 是高级档会话，改价已放行。
	session := sessionFor("cid-own", capability.PresetAdvanced)
	// cases 是错误路径用例。
	cases := []struct {
		// name 是用例名。
		name string
		// call 是待执行的工具调用。
		call ToolCall
	}{
		{"报价缺商品", ToolCall{Name: capability.CapQuote, Args: map[string]any{}}},
		{"改价缺商品", ToolCall{Name: capability.CapAdjustPrice, Args: map[string]any{"price_cents": 8000}}},
		{"改价非正", ToolCall{Name: capability.CapAdjustPrice, Args: map[string]any{"item_id": "i1", "price_cents": 0}}},
	}
	// tools 是底价正常返回的工具集。
	tools, _ := quoteTools(t, 8000)
	// c 是当前用例。
	for _, c := range cases {
		// err 是缺参或依赖缺失导致的调用失败原因。
		if _, err := tools.Call(context.Background(), session, c.call); err == nil {
			t.Fatalf("%s 应报错", c.name)
		}
	}
	// zeroTools 是下限为 0（不可报价）的工具集。
	zeroTools, _ := quoteTools(t, 0)
	// err 是不可报价商品被拒绝的原因。
	if _, err := zeroTools.Call(context.Background(), session, ToolCall{Name: capability.CapAdjustPrice, Args: map[string]any{"item_id": "i1", "price_cents": 8000}}); err == nil {
		t.Fatalf("不可报价商品应报错")
	}
	// failingTools 是底价查询会失败的字母工具集。
	failingTools, guard := quoteTools(t, 8000)
	guard.err = context.DeadlineExceeded
	// err 是底价查询失败导致的调用失败原因。
	if _, err := failingTools.Call(context.Background(), session, ToolCall{Name: capability.CapQuote, Args: map[string]any{"item_id": "i1"}}); err == nil {
		t.Fatalf("底价查询失败应向上返回错误")
	}
	// err 是底价查询失败时改价被拒绝的原因。
	if _, err := failingTools.Call(context.Background(), session, ToolCall{Name: capability.CapAdjustPrice, Args: map[string]any{"item_id": "i1", "price_cents": 8000}}); err == nil {
		t.Fatalf("底价查询失败时改价应报错")
	}
}

// toolNames 把工具声明列表转换为名称集合。
func toolNames(schemas []ToolSchema) map[string]bool {
	// names 是名称集合。
	names := make(map[string]bool, len(schemas))
	// schema 是当前工具声明。
	for _, schema := range schemas {
		names[schema.Name] = true
	}
	return names
}
