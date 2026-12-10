package toolkit

import "testing"

// TestValidateArguments 验证未知键、必填、类型、枚举与数组元素校验。
func TestValidateArguments(t *testing.T) {
	// def 是带必填、可选、枚举与数组的示例工具。
	def := ToolDef{Name: "demo", Args: []ArgSpec{
		{Name: "account_id", Type: ArgString, Required: true},
		{Name: "mode", Type: ArgString, Enum: []string{"free", "fixed"}},
		{Name: "count", Type: ArgInteger},
		{Name: "flags", Type: ArgArray, ItemType: ArgString},
		{Name: "location", Type: ArgObject},
	}}
	// cases 是逐项断言的入参与期望结果。
	cases := []struct {
		// name 是用例名称。
		name string
		// args 是待校验的模型入参。
		args map[string]any
		// wantErr 表示是否期望返回参数错误。
		wantErr bool
	}{
		{name: "valid", args: map[string]any{"account_id": "acc", "mode": "free", "count": float64(2), "flags": []any{"a"}, "location": map[string]any{"city": "杭州"}}},
		{name: "missing-required", args: map[string]any{}, wantErr: true},
		{name: "unknown-key", args: map[string]any{"account_id": "acc", "api_key": "x"}, wantErr: true},
		{name: "wrong-type", args: map[string]any{"account_id": float64(1)}, wantErr: true},
		{name: "non-integer", args: map[string]any{"account_id": "acc", "count": 1.5}, wantErr: true},
		{name: "enum", args: map[string]any{"account_id": "acc", "mode": "other"}, wantErr: true},
		{name: "array-element", args: map[string]any{"account_id": "acc", "flags": []any{float64(1)}}, wantErr: true},
	}
	// item 是当前待断言的用例。
	for _, item := range cases {
		// err 是严格校验返回的参数错误。
		err := ValidateArguments(def, item.args)
		if item.wantErr && err == nil {
			t.Fatalf("%s: 应返回参数错误", item.name)
		}
		if !item.wantErr && err != nil {
			t.Fatalf("%s: 不应返回错误: %v", item.name, err)
		}
	}
}

// TestValidateArgumentsAcceptsObjectArrayItems 验证严格校验放行元素为对象的数组入参。
func TestValidateArgumentsAcceptsObjectArrayItems(t *testing.T) {
	// def 是带对象数组入参的示例工具。
	def := ToolDef{Name: "demo", Args: []ArgSpec{{Name: "actions", Type: ArgArray, Required: true, ItemType: ArgObject}}}
	// args 是元素为对象、其中含数字字段的模型入参。
	args := map[string]any{"actions": []any{map[string]any{"action_type": "send_card", "card_id": float64(3)}}}
	// err 是严格校验返回的参数错误，对象元素必须被放行。
	if err := ValidateArguments(def, args); err != nil {
		t.Fatalf("对象数组应通过校验，实际 %v", err)
	}
}

// TestValidateArgumentsRejectsObjectArrayWithScalarItems 验证对象数组仍拒绝标量元素。
func TestValidateArgumentsRejectsObjectArrayWithScalarItems(t *testing.T) {
	// def 是带对象数组入参的示例工具。
	def := ToolDef{Name: "demo", Args: []ArgSpec{{Name: "actions", Type: ArgArray, Required: true, ItemType: ArgObject}}}
	// args 是元素为字符串的模型入参。
	args := map[string]any{"actions": []any{"send_card"}}
	// err 是严格校验返回的参数错误，标量元素必须被拒绝。
	if err := ValidateArguments(def, args); err == nil {
		t.Fatalf("对象数组的标量元素应返回参数错误")
	}
}
