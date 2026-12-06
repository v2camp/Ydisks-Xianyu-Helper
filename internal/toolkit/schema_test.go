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
