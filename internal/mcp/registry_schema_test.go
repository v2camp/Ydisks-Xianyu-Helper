// registry_schema_test.go 验证 MCP schema 投影对数组元素声明的处理。

package mcp

import (
	"testing"

	mcpproto "github.com/mark3labs/mcp-go/mcp"
)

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
