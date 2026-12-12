// ports.go 定义客服 Agent 运行时的输入模型与两个最小端口。
//
// 端口由本包按自身用例需要定义，由组合层用既有应用服务与模型 SDK 投影实现。

package agent

import (
	"context"
	"time"

	"xianyu-go/internal/capability"
)

// Session 是一次客服 Agent 运行的账号作用域。
// Preset 是该账号生效的能力档位；UserID 与 CookieID 是 Principal 的构造来源。
type Session struct {
	// UserID 是账号所属用户标识，用于数据隔离。
	UserID int64
	// CookieID 是当前账号标识；Agent 的全部工具调用都被锁定在该账号内。
	CookieID string
	// Preset 是该账号生效的能力档位。
	Preset capability.Preset
	// VisibleSkillNames 是本会话可见的动线名集合；nil 或空表示全部可见。
	// 由组合层按档位与启用状态填充，ToolSource 据此裁剪 skill_load 的返回。
	VisibleSkillNames []string
}

// SkillVisible 报告指定动线是否对当前会话可见；集合为空时视为全部可见。
func (s Session) SkillVisible(name string) bool {
	if len(s.VisibleSkillNames) == 0 {
		return true
	}
	// candidate 是当前遍历到的可见动线名。
	for _, candidate := range s.VisibleSkillNames {
		if candidate == name {
			return true
		}
	}
	return false
}

// ToolSchema 是暴露给模型的一次工具声明。
// Parameters 是 JSON Schema 对象，描述模型可填写的入参。
type ToolSchema struct {
	// Name 是能力名，必须与 capability.Catalog 登记的名字一致。
	Name string
	// Description 是给模型的中文用途说明。
	Description string
	// Parameters 是入参 JSON Schema；nil 表示该工具不接受入参。
	Parameters map[string]any
}

// ToolCall 是模型发起的一次工具调用。
type ToolCall struct {
	// ID 是模型给出的调用标识，回执消息必须原样带回。
	ID string
	// Name 是目标能力名。
	Name string
	// Args 是模型填写的入参；调用方不得直接信任其中的账号参数。
	Args map[string]any
}

// Message 是循环内的一条 chat 消息。
type Message struct {
	// Role 取 system / user / assistant / tool。
	Role string
	// Content 是消息正文；assistant 消息带工具调用时可为空。
	Content string
	// ToolCalls 是 assistant 消息携带的工具调用。
	ToolCalls []ToolCall
	// ToolCallID 是 tool 消息回执对应的调用标识。
	ToolCallID string
}

// SessionResolver 按账号解析客服 Agent 当前生效的会话配置。
//
// 端口由本包定义、由组合层投影实现：它回答「这个账号跑在哪一档」，不再回答「跑不跑」。
// 是否运行客服 Agent 已归并到统一 AI 开关，由回复链路的准入阶段判定；当前唯一的实现
// （组合层的 supportAgentSessions）在可解析时恒返回 enabled=true，仅依赖缺失等硬失败
// 才返回 false。三元返回值保留是为了不扩散改动到全部实现与测试替身。
//
// 解析发生在每次补全之前而不是账号启动时：管理界面的档位是即时生效的配置项，
// 若必须重启账号才能被观察到，那个配置就会在无声中失效。
type SessionResolver interface {
	// ResolveSession 返回账号当前生效的会话配置。
	// enabled 为 false 表示本端口自认不可用（依赖缺失等），调用方必须按未启用处理；
	// err 非空表示配置不可解析，调用方同样必须按未启用处理。
	ResolveSession(ctx context.Context, cookieID string) (session Session, enabled bool, err error)
}

// PriceGuard 提供商品维度的最低成交价，供报价与改价工具使用。
//
// 它是只读查询：不执行改价、不改变任何状态。下限口径与生成后价格守卫完全同源，
// 避免工具与守卫各算一套。返回 0 表示该商品不可报价（无本地商品、无标价或配置不可读）。
type PriceGuard interface {
	// FloorCents 返回指定账号下某商品允许的最低成交价（分）；0 表示不可报价。
	// cookieID 来自经过作用域断言的会话账号，不接受模型入参。
	FloorCents(ctx context.Context, cookieID, itemID string) (int64, error)
}

// ToolSource 是客服 Agent 可调用的能力工具集合。
type ToolSource interface {
	// Schemas 返回当前会话档位下被放行（Decision 为 allow）的工具声明；
	// 被拒绝或未登记的能力不得出现在结果里，从源头避免模型尝试越权调用。
	Schemas(ctx context.Context, session Session) []ToolSchema
	// Call 执行一次工具调用并返回给模型看的文本结果。
	// 未放行的调用必须返回错误且不得产生任何副作用。
	Call(ctx context.Context, session Session, call ToolCall) (string, error)
}

// StepRequest 是一次模型补全请求，携带可用的工具声明。
type StepRequest struct {
	// APIKey 是模型接口密钥，属敏感值，禁止写入日志。
	APIKey string
	// BaseURL 是接口基地址。
	BaseURL string
	// Model 是模型名。
	Model string
	// Temperature 是采样温度。
	Temperature float32
	// Messages 是按时间正序的完整消息列表。
	Messages []Message
	// Tools 是本次可用的工具声明；为空表示本轮要求模型直接作答。
	Tools []ToolSchema
	// Timeout 是本次补全的收口预算；0 表示由实现回落到内置默认值。
	Timeout time.Duration
}

// StepResult 是一次模型补全结果。
type StepResult struct {
	// Content 是模型给出的正文。
	Content string
	// ToolCalls 是模型请求执行的工具调用；非空时 Content 通常为空。
	ToolCalls []ToolCall
}

// ModelClient 是 Agent 循环使用的一次模型补全端口，需要支持函数调用。
type ModelClient interface {
	// Step 执行一次模型补全。
	Step(ctx context.Context, req StepRequest) (StepResult, error)
}

// StreamingModelClient 是可选端口：支持流式补全的模型客户端额外实现它。
// 未实现时循环退回 Step 的一次性补全，客服链路行为不变。
type StreamingModelClient interface {
	// StepStream 执行一次流式补全；每收到一段正文回调一次 onProgress，
	// 入参是截至当前的累积正文而非增量片段。
	StepStream(ctx context.Context, req StepRequest, onProgress func(accumulated string)) (StepResult, error)
}

// Observer 接收 Agent 循环的过程事件，用于向管理员展示进度。
// 全部方法必须是非阻塞的：实现方自行决定丢弃或异步投递，不得拖慢循环。
type Observer interface {
	// OnRound 在每次模型补全前回调当前回合序号，从 0 开始。
	OnRound(round int)
	// OnProgress 在流式补全收到正文时回调累积正文。
	OnProgress(accumulated string)
	// OnToolStart 在工具调用开始前回调。
	OnToolStart(call ToolCall)
	// OnToolEnd 在工具调用结束后回调；err 非空表示调用失败，elapsed 是耗时。
	OnToolEnd(call ToolCall, result string, err error, elapsed time.Duration)
}
