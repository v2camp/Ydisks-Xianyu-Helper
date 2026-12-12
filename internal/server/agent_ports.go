package server

import (
	"context"

	agentadminapp "xianyu-go/internal/application/agentadmin"
	chatapp "xianyu-go/internal/application/chat"
	opschatapp "xianyu-go/internal/application/opschat"
)

// AgentSupportPort 定义客服 Agent 配置接口消费的最小用例能力：
// 租户级默认档位与账号级档位覆盖的读取与保存。
// 它只处理档位，不暴露开关键、能力清单、工具名或模型凭证——客服 Agent 是否运行
// 由统一 AI 开关决定，不在本端口的职责范围内。
type AgentSupportPort interface {
	// TenantSettings 返回租户级默认档位；未配置或取值非法时按平台默认收敛。
	TenantSettings(context.Context, int64) (agentadminapp.TenantConfig, error)
	// UpdateTenantSettings 保存租户级默认档位；档位非法时返回错误且不落库。
	UpdateTenantSettings(context.Context, int64, agentadminapp.TenantConfig) error
	// AccountSettings 返回指定账号最终生效的档位，并标注来源是账号级覆盖还是继承租户。
	AccountSettings(context.Context, int64, string) (agentadminapp.EffectiveConfig, error)
	// UpdateAccountOverride 保存账号级档位覆盖；档位为空表示恢复完全继承。
	UpdateAccountOverride(context.Context, int64, string, agentadminapp.AccountOverride) error
}

// AgentConversationPort 定义客服接管会话的只读查询能力。
// 它单独成端口而不是扩展 ChatPort，避免给全部聊天测试替身增加必须实现的方法。
type AgentConversationPort interface {
	// ListTakeoverSessions 按用户归属读取被 AI 回复过的会话，附带接管轮次近似值。
	ListTakeoverSessions(context.Context, int64, *chatapp.SessionCursor, int) (chatapp.TakeoverSessionPage, error)
}

// OpsAgentPort 定义运营 Agent 对话接口消费的最小用例能力：会话分页、消息分页与 Web 人工发送。
// 它不暴露凭据、平台客户端或数据库模型。
type OpsAgentPort interface {
	// List 分页读取运营会话。
	List(context.Context, int64, int, int) (opschatapp.ConversationPage, error)
	// Messages 读取指定用户会话的消息页。
	Messages(context.Context, int64, int64, int64, int) (opschatapp.MessagePage, error)
	// Send 发送一条 Web 人工消息。
	Send(context.Context, opschatapp.SendInput) (opschatapp.Message, opschatapp.Conversation, error)
}

// agentSupportApplication 返回客服 Agent 配置用例。
func (server *Server) agentSupportApplication() AgentSupportPort {
	return server.applicationServiceSet().agentSupport
}

// agentConversationApplication 返回客服接管会话只读查询用例。
func (server *Server) agentConversationApplication() AgentConversationPort {
	return server.applicationServiceSet().agentConversation
}

// opsAgentApplication 返回运营 Agent 对话用例。
func (server *Server) opsAgentApplication() OpsAgentPort {
	return server.applicationServiceSet().opsAgent
}
