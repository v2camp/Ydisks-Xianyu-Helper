// Package toolkit 定义与协议无关的工具声明、入参视图与执行入口。
// MCP 与运营 Agent 共用这一份定义，避免同一动作出现两套 Schema 与 Handler。
package toolkit

import (
	"context"

	"xianyu-go/internal/capability"
)

// ArgType 是工具入参的 JSON Schema 基础类型。
type ArgType string

const (
	// ArgString 是字符串类型入参。
	ArgString ArgType = "string"
	// ArgBoolean 是布尔类型入参。
	ArgBoolean ArgType = "boolean"
	// ArgInteger 是整数类型入参。
	ArgInteger ArgType = "integer"
	// ArgNumber 是数字类型入参。
	ArgNumber ArgType = "number"
	// ArgArray 是数组类型入参，元素类型由 ArgSpec.ItemType 指定，
	// 元素为对象等复杂结构时由 ArgSpec.ItemSchema 给出完整元素 schema。
	ArgArray ArgType = "array"
	// ArgObject 是对象类型入参，用于键值表或命令映射。
	ArgObject ArgType = "object"
)

// ArgSpec 描述一个工具入参的名称、类型、中文说明、必填性与枚举值。
type ArgSpec struct {
	// Name 是入参 JSON 键名，使用稳定 snake_case。
	Name string
	// Type 是入参 JSON 类型。
	Type ArgType
	// Description 是给模型或 Harness 的中文业务说明。
	Description string
	// Required 表示该入参是否必填。
	Required bool
	// Enum 非空时把字符串入参限制为枚举值之一。
	Enum []string
	// ItemType 在 Type=ArgArray 时指定元素类型，默认字符串。
	ItemType ArgType
	// ItemSchema 在 Type=ArgArray 且元素为对象等复杂结构时给出完整元素 JSON Schema；
	// 非空时优先于 ItemType，两套 schema 投影都原样使用该片段。
	ItemSchema map[string]any
}

// CallIdentity 是调用者身份视图；MCP 与运营 Agent 共用，Source 为不透明来源标签。
type CallIdentity struct {
	// UserID 是调用者数据归属用户标识，所有工具用例都以该身份执行。
	UserID int64
	// Source 是调用来源标签，例如 persisted、environment、ops_web。
	Source string
}

// HandlerFunc 是工具业务处理器：接收调用身份与已解析入参，返回可 JSON 序列化的结果。
// 返回的错误由消费方归一为协议响应；处理器不得自行构造协议响应。
type HandlerFunc func(ctx context.Context, identity *CallIdentity, args Arguments) (any, error)

// ToolDef 是一个工具的完整注册定义。
type ToolDef struct {
	// Name 是工具名，按域前缀蛇形命名。
	Name string
	// Description 是工具的中文用途与风险说明。
	Description string
	// Destructive 为 true 时 MCP 投影会要求显式 confirm=true。
	Destructive bool
	// Risk 是该工具的危险等级；权威来源是 capability.ToolRiskTable。
	Risk capability.Risk
	// Args 是工具业务入参定义。
	Args []ArgSpec
	// Handler 是工具业务处理器。
	Handler HandlerFunc
}
