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
	// properties、ok 是投影出的属性映射及其类型断言结果。
	properties, ok := def.JSONSchema()["properties"].(map[string]any)
	if !ok {
		t.Fatalf("properties 投影类型错误: %+v", def.JSONSchema())
	}
	// prop、ok 是对象数组入参的属性声明及其类型断言结果。
	prop, ok := properties["actions"].(map[string]any)
	if !ok {
		t.Fatalf("缺少 actions 属性声明: %+v", properties)
	}
	// items、ok 是数组元素 schema 及其类型断言结果。
	items, ok := prop["items"].(map[string]any)
	if !ok {
		t.Fatalf("缺少 items 元素 schema: %+v", prop)
	}
	if items["type"] != "object" {
		t.Fatalf("数组元素类型应为 object，实际 %v", items["type"])
	}
	// allowed、allowedOK 是元素 schema 附加属性开关及其类型断言结果，用于确认 ItemSchema 未被裁剪。
	if allowed, allowedOK := items["additionalProperties"].(bool); !allowedOK || !allowed {
		t.Fatalf("数组元素应保留 ItemSchema 的 additionalProperties，实际 %+v", items)
	}
}

// TestToolDefJSONSchemaItemSchemaWithoutItemType 验证仅声明 ItemSchema 时元素 schema 仍按 ItemSchema 投影。
func TestToolDefJSONSchemaItemSchemaWithoutItemType(t *testing.T) {
	// def 是只声明 ItemSchema、未声明 ItemType 的对象数组入参示例工具。
	def := ToolDef{Name: "demo", Args: []ArgSpec{{
		Name: "actions", Type: ArgArray, Required: true,
		ItemSchema: map[string]any{"type": "object", "properties": map[string]any{"action_type": map[string]any{"type": "string"}}},
	}}}
	// properties、ok 是投影出的属性映射及其类型断言结果。
	properties, ok := def.JSONSchema()["properties"].(map[string]any)
	if !ok {
		t.Fatalf("properties 投影类型错误: %+v", def.JSONSchema())
	}
	// prop、ok 是数组入参的属性声明及其类型断言结果。
	prop, ok := properties["actions"].(map[string]any)
	if !ok {
		t.Fatalf("缺少 actions 属性声明: %+v", properties)
	}
	// items、ok 是数组元素 schema 及其类型断言结果。
	items, ok := prop["items"].(map[string]any)
	if !ok {
		t.Fatalf("缺少 items 元素 schema: %+v", prop)
	}
	if items["type"] != "object" {
		t.Fatalf("仅声明 ItemSchema 时元素类型应为 object，实际 %v", items["type"])
	}
}

// TestToolDefJSONSchemaArrayWithoutItemDeclarationsOmitsItems 验证 ItemSchema 与 ItemType 都为空时不输出 items，保持既有工具 schema 不变。
func TestToolDefJSONSchemaArrayWithoutItemDeclarationsOmitsItems(t *testing.T) {
	// def 是既不声明 ItemSchema 也不声明 ItemType 的数组入参示例工具。
	def := ToolDef{Name: "demo", Args: []ArgSpec{{Name: "tags", Type: ArgArray}}}
	// properties、ok 是投影出的属性映射及其类型断言结果。
	properties, ok := def.JSONSchema()["properties"].(map[string]any)
	if !ok {
		t.Fatalf("properties 投影类型错误: %+v", def.JSONSchema())
	}
	// prop、ok 是数组入参的属性声明及其类型断言结果。
	prop, ok := properties["tags"].(map[string]any)
	if !ok {
		t.Fatalf("缺少 tags 属性声明: %+v", properties)
	}
	// items、present 是 items 键的值与存在性；未声明元素类型时该键不应出现。
	if items, present := prop["items"]; present {
		t.Fatalf("未声明元素类型时不应输出 items，实际 %+v", items)
	}
}
