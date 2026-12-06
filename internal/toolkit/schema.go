package toolkit

// JSONSchema 把工具入参声明投影为模型可用的 JSON Schema 对象。
// 只描述业务入参；调用身份与账号作用域由消费方固定，不暴露给模型。
func (d ToolDef) JSONSchema() map[string]any {
	// properties 是入参名到属性声明的映射。
	properties := make(map[string]any, len(d.Args))
	// required 是必填入参名列表。
	required := make([]string, 0, len(d.Args))
	// spec 是当前待投影的入参声明。
	for _, spec := range d.Args {
		// property 是单个入参的 JSON Schema 声明。
		property := map[string]any{
			"type":        string(spec.Type),
			"description": spec.Description,
		}
		if len(spec.Enum) > 0 {
			property["enum"] = spec.Enum
		}
		if spec.Type == ArgArray && spec.ItemType != "" {
			property["items"] = map[string]any{"type": string(spec.ItemType)}
		}
		properties[spec.Name] = property
		if spec.Required {
			required = append(required, spec.Name)
		}
	}
	// schema 是最终投影出的对象型 JSON Schema。
	schema := map[string]any{"type": "object", "properties": properties}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}
