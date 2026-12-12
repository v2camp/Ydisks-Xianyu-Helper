package skill

// ConfirmPolicy 是动线执行写操作时的确认策略，描述「模型提议后如何落地」。
//
// 它只声明节奏，不实现状态机：none 直接执行只读动作；propose 产出待确认提议
// （运营 Web 的 propose_ 链路）；async-confirm 是无人值守通道的异步确认扩展位，
// 本期不实现具体状态机。
type ConfirmPolicy string

const (
	// ConfirmNone 表示全部动作都是只读或已受档位约束，不需要额外确认。
	ConfirmNone ConfirmPolicy = "none"
	// ConfirmPropose 表示写操作产出待人工确认的提议，确认后才执行。
	ConfirmPropose ConfirmPolicy = "propose"
	// ConfirmAsync 表示不可逆写操作的异步确认扩展位，本期不实现。
	ConfirmAsync ConfirmPolicy = "async-confirm"
)

// Valid 报告确认策略是否为本包登记的取值。
func (p ConfirmPolicy) Valid() bool {
	return p == ConfirmNone || p == ConfirmPropose || p == ConfirmAsync
}

// Skill 是一条可复用的 Agent 动线声明。
//
// 动线是「为完成一个业务目标的多步骤流程」，介于单个能力（capability）与整次会话之间：
// 能力回答「能做某个动作」，动线回答「先做什么、后做什么、用哪些能力、以什么知识为据」。
type Skill struct {
	// Name 是动线稳定标识，使用小写点分命名（如 support.bargain），全局唯一。
	Name string
	// Description 是一句话用途，进入 L1 常驻摘要，必须让模型能判断「何时该加载它」。
	Description string
	// Procedure 是 L2 完整流程说明，仅在 skill_load 命中时进入上下文。
	// 它写业务步骤与注意事项，不写代码、不含凭证与个案信息。
	Procedure string
	// Capabilities 是动线引用的能力名，全部必须在 capability 目录中已登记。
	Capabilities []string
	// ConfirmPolicy 是该动线执行写操作时的确认策略。
	ConfirmPolicy ConfirmPolicy
}

// Summary 是一条动线的 L1 元数据视图，刻意不含 Procedure。
type Summary struct {
	// Name 是动线标识。
	Name string
	// Description 是一句话用途。
	Description string
}
