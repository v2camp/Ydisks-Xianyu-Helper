// qq_ops_chat.go 把 QQ 非命令文本接入运营 Agent 对话。
//
// 边界：本文件只读取用户级开关与白名单，回合执行与落库全部交给 opschat.ThreadService。
package runtime

import (
	"context"
	"log/slog"
	"time"

	"xianyu-go/internal/db"
	qqbot "xianyu-go/internal/qqbot"
)

// opsChatTurnTimeout 是单条 QQ 消息触发运营 Agent 回合的预算；QQ 被动回复窗口为 5 分钟。
const opsChatTurnTimeout = 100 * time.Second

// opsChatThreads 是运营 Agent 回合的窄端口，便于测试替换具体线程服务。
type opsChatThreads interface {
	// SendRemoteMessage 写入一条远程消息并同步返回应回给该通道的文本。
	SendRemoteMessage(ctx context.Context, userID int64, channel, content string) (string, error)
}

// opsChatResponder 是 QQ 网关调用运营 Agent 的窄适配器。
type opsChatResponder struct {
	// store 提供用户级开关与白名单读取。
	store *db.Store
	// threads 是运营 Agent 回合端口；nil 表示不启用远程对话。
	threads opsChatThreads
	// userID 是网关所属本地用户。
	userID int64
	// logger 记录设置读取与回合失败。
	logger *slog.Logger
}

// Respond 处理一条 QQ 消息：开关关闭或发送者不在白名单时返回 handled=false，回落到命令服务。
func (r opsChatResponder) Respond(ctx context.Context, inbound qqbot.OpsChatInbound) (string, bool, error) {
	if r.store == nil || r.store.UserSettings == nil || r.threads == nil || r.userID <= 0 || ctx == nil {
		return "", false, nil
	}
	// enabled 是 QQ 进入 Agent 对话的开关原文；读取失败按关闭处理。
	enabled, err := r.store.UserSettings.GetForUser(ctx, r.userID, settingQQBotAgentConversation)
	if err != nil || !isTruthySetting(enabled) {
		return "", false, nil
	}
	// 白名单与命令服务同源：空名单拒绝所有发送者，避免任何人借此驱动写工具。
	authorizer := qqAuthorizer{store: r.store, userID: r.userID, logger: r.logger}
	if !authorizer.Allowed(ctx, inbound.SenderOpenID) {
		return "", false, nil
	}
	// turnCtx 是本次远程回合的预算上下文；超时按失败文案回给发送者。
	turnCtx, cancel := context.WithTimeout(ctx, opsChatTurnTimeout)
	defer cancel()
	// reply 是运营 Agent 应回给发送者的文本。
	reply, sendErr := r.threads.SendRemoteMessage(turnCtx, r.userID, "qq", inbound.Content)
	if sendErr != nil {
		if r.logger != nil {
			r.logger.Warn("QQ 运营对话处理失败", "user_id", r.userID, "err", sendErr)
		}
		return "", true, sendErr
	}
	return reply, true, nil
}
