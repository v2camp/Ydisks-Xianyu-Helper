// toolkit_alias.go 把 MCP 工具层对共享工具目录的依赖收敛为类型别名。
// 业务工具代码继续使用原有短名，实际类型与入参错误由 internal/toolkit 提供。
package mcp

import "xianyu-go/internal/toolkit"

// 工具声明类型统一复用共享目录，避免 MCP 与运营 Agent 各自维护一份。
type (
	// ArgType 是工具入参 JSON 类型。
	ArgType = toolkit.ArgType
	// ArgSpec 是工具入参声明。
	ArgSpec = toolkit.ArgSpec
	// HandlerFunc 是工具业务处理器。
	HandlerFunc = toolkit.HandlerFunc
	// ToolDef 是工具完整定义。
	ToolDef = toolkit.ToolDef
	// Arguments 是工具入参视图。
	Arguments = toolkit.Arguments
	// CallIdentity 是调用者身份视图。
	CallIdentity = toolkit.CallIdentity
)

const (
	// ArgString 是字符串入参。
	ArgString = toolkit.ArgString
	// ArgBoolean 是布尔入参。
	ArgBoolean = toolkit.ArgBoolean
	// ArgInteger 是整数入参。
	ArgInteger = toolkit.ArgInteger
	// ArgNumber 是数字入参。
	ArgNumber = toolkit.ArgNumber
	// ArgArray 是数组入参。
	ArgArray = toolkit.ArgArray
	// ArgObject 是对象入参。
	ArgObject = toolkit.ArgObject
)

// InvalidArgument 复用共享目录的中文入参错误构造。
var InvalidArgument = toolkit.InvalidArgument
