package toolkit

import "testing"

// TestToolDefJSONSchema 验证入参声明被投影为模型可用的 JSON Schema。
func TestToolDefJSONSchema(t *testing.T) {
	// def 是覆盖字符串、整数、数组与必填项的示例工具。
	def := ToolDef{Name: "demo", Args: []ArgSpec{
		{Name: "account_id", Type: ArgString, Required: true, Description: "账号"},
		{Name: "page", Type: ArgInteger, Description: "页码"},
		{Name: "tags", Type: ArgArray, ItemType: ArgString, Description: "标签"},
	}}
	// schema 是被测投影结果。
	schema := def.JSONSchema()
	if schema["type"] != "object" {
		t.Fatalf("根类型错误: %+v", schema)
	}
	// properties、ok 是属性映射及其类型断言结果。
	properties, ok := schema["properties"].(map[string]any)
	if !ok || len(properties) != 3 {
		t.Fatalf("属性投影错误: %+v", schema)
	}
	// required、ok 是必填名列表及其类型断言结果。
	required, ok := schema["required"].([]string)
	if !ok || len(required) != 1 || required[0] != "account_id" {
		t.Fatalf("必填投影错误: %+v", schema)
	}
}

// TestToolDefJSONSchemaObjectArrayItems 验证数组入参可声明对象元素并原样投影完整元素 schema。
func TestToolDefJSONSchemaObjectArrayItems(t *testing.T) {
	// def 是带对象数组入参的示例工具。
	def := ToolDef{Name: "demo", Args: []ArgSpec{{
		Name: "actions", Type: ArgArray, Required: true, ItemType: ArgObject,
		ItemSchema: map[string]any{"type": "object", "additionalProperties": true},
	}}}
	// prop 是对象数组入参投影出的属性声明。
	prop := def.JSONSchema()["properties"].(map[string]any)["actions"].(map[string]any)
	// items 是数组元素 schema。
	items := prop["items"].(map[string]any)
	if items["type"] != "object" {
		t.Fatalf("数组元素类型应为 object，实际 %v", items["type"])
	}
	// allowed 是元素 schema 中附加属性开关，用于确认 ItemSchema 未被裁剪。
	if allowed, _ := items["additionalProperties"].(bool); !allowed {
		t.Fatalf("数组元素应保留 ItemSchema 的 additionalProperties，实际 %+v", items)
	}
}

// TestToolDefJSONSchemaArrayItemsDefaultString 验证未声明 ItemSchema 时数组元素仍按字符串投影。
func TestToolDefJSONSchemaArrayItemsDefaultString(t *testing.T) {
	// def 是仅声明 ItemType 为空的数组入参的示例工具。
	def := ToolDef{Name: "demo", Args: []ArgSpec{{Name: "tags", Type: ArgArray}}}
	// prop 是数组入参投影出的属性声明。
	prop := def.JSONSchema()["properties"].(map[string]any)["tags"].(map[string]any)
	// items 是数组元素 schema。
	items, ok := prop["items"].(map[string]any)
	if !ok || items["type"] != "string" {
		t.Fatalf("默认数组元素类型应为 string，实际 %+v", prop["items"])
	}
}
