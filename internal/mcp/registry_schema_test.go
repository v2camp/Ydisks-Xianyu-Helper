// registry_schema_test.go 验证 MCP schema 投影对数组元素声明的处理。

package mcp

import (
	"testing"

	mcpproto "github.com/mark3labs/mcp-go/mcp"
)

// lookupToolDef 在端点注册表中按名查找工具定义，缺失时直接判定测试失败。
func lookupToolDef(t *testing.T, endpoint *Endpoint, name string) ToolDef {
	t.Helper()
	// def 是注册表中的当前工具定义。
	for _, def := range endpoint.ToolDefs() {
		if def.Name == name {
			return def
		}
	}
	t.Fatalf("工具 %s 未注册", name)
	return ToolDef{}
}

// arrayArgItems 取出指定工具某个数组入参的元素 schema，缺失时判定测试失败。
func arrayArgItems(t *testing.T, endpoint *Endpoint, toolName, argName string) map[string]any {
	t.Helper()
	// def 是被测工具定义。
	def := lookupToolDef(t, endpoint, toolName)
	// properties 是工具入参名到属性 schema 的映射。
	properties, ok := def.JSONSchema()["properties"].(map[string]any)
	if !ok {
		t.Fatalf("工具 %s 的 schema 缺少 properties: %+v", toolName, def.JSONSchema())
	}
	// property 是目标入参的属性 schema。
	property, ok := properties[argName].(map[string]any)
	if !ok {
		t.Fatalf("工具 %s 缺少入参 %s 的声明", toolName, argName)
	}
	// items 是数组元素 schema。
	items, ok := property["items"].(map[string]any)
	if !ok {
		t.Fatalf("工具 %s 的入参 %s 缺少 items 声明: %+v", toolName, argName, property)
	}
	return items
}

// TestPropertyOptionObjectArrayItems 验证对象数组入参在 MCP schema 中原样保留 ItemSchema。
func TestPropertyOptionObjectArrayItems(t *testing.T) {
	// tool 是应用单个入参声明后生成的 MCP 工具 schema。
	tool := mcpproto.NewTool("demo", propertyOption(ArgSpec{
		Name: "actions", Type: ArgArray, Required: true, ItemType: ArgObject,
		ItemSchema: map[string]any{"type": "object", "additionalProperties": true},
	}))
	// prop、ok 是数组入参的属性声明及其存在性。
	prop, ok := tool.InputSchema.Properties["actions"].(map[string]any)
	if !ok {
		t.Fatalf("缺少 actions 属性声明: %+v", tool.InputSchema.Properties)
	}
	// items、ok 是数组元素 schema 及其存在性。
	items, ok := prop["items"].(map[string]any)
	if !ok || items["type"] != "object" {
		t.Fatalf("数组元素类型应为 object，实际 %+v", prop["items"])
	}
	// allowed 是元素 schema 的附加属性开关，用于确认 ItemSchema 未被裁剪。
	if allowed, _ := items["additionalProperties"].(bool); !allowed {
		t.Fatalf("数组元素应保留 ItemSchema 的 additionalProperties，实际 %+v", items)
	}
}

// TestPropertyOptionArrayItemsDefaultString 验证未声明 ItemSchema 时数组元素仍投影为字符串。
func TestPropertyOptionArrayItemsDefaultString(t *testing.T) {
	// tool 是未声明元素类型的数组入参生成的 MCP 工具 schema。
	tool := mcpproto.NewTool("demo", propertyOption(ArgSpec{Name: "tags", Type: ArgArray}))
	// prop 是数组入参的属性声明。
	prop, ok := tool.InputSchema.Properties["tags"].(map[string]any)
	if !ok {
		t.Fatalf("缺少 tags 属性声明: %+v", tool.InputSchema.Properties)
	}
	// items 是数组元素 schema。
	items, ok := prop["items"].(map[string]any)
	if !ok || items["type"] != "string" {
		t.Fatalf("默认数组元素类型应为 string，实际 %+v", prop["items"])
	}
}
