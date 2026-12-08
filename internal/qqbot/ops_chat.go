// ops_chat.go 定义 QQ 入站消息进入运营 Agent 对话的可选端口与路由。
//
// 边界：本文件只描述「非命令文本可以交给谁处理」，不读取任何设置、
// 不执行 Agent、不落库；开关、白名单与回合执行由组合层注入的实现负责。
package qqbot

import (
	"context"
	"strings"
)

// OpsChatInbound 是远程运营对话的入站消息。SenderOpenID 是白名单判定依据。
type OpsChatInbound struct {
	// SenderOpenID 是发送者 openid。
	SenderOpenID string
	// GroupOpenID 是群聊标识；单聊场景为空。
	GroupOpenID string
	// Content 是归一化后的消息正文。
	Content string
	// IsGroup 表示消息来自群聊。
	IsGroup bool
}

// OpsChatResponder 处理远程运营对话并返回待回复文本。
// handled 为假表示不归本通道处理，网关会回落到命令服务；err 非空表示处理失败。
type OpsChatResponder interface {
	Respond(ctx context.Context, inbound OpsChatInbound) (reply string, handled bool, err error)
}

// SetOpsChat 注入远程运营对话处理器；由组合层在构造后调用，nil 表示不启用。
// 该端点是可选运行时依赖：未装配时非命令文本仍按命令服务给出帮助文案。
func (g *Gateway) SetOpsChat(responder OpsChatResponder) {
	if g != nil {
		g.opsChat = responder
	}
}

// tryOpsChat 把非命令文本交给远程运营对话处理器。
// 返回值 handled 表示本次消息是否已处理并完成回复；err 表示处理或回复失败。
func (g *Gateway) tryOpsChat(message InboundMessage, inboundIsNew bool) (handled bool, err error) {
	if g == nil || g.opsChat == nil || g.lifecycleCtx == nil {
		return false, nil
	}
	// 已识别的命令优先走命令服务，避免「对话」「会话」等别名被 Agent 抢占。
	if ParseCommand(message.Content) != CommandUnknown {
		return false, nil
	}
	// reply 是运营 Agent 给出的回复文本。
	reply, accepted, respondErr := g.opsChat.Respond(g.lifecycleCtx, OpsChatInbound{
		SenderOpenID: message.SenderOpenID, GroupOpenID: message.GroupOpenID,
		Content: NormalizeInboundText(message.Content), IsGroup: message.GroupOpenID != "",
	})
	if respondErr != nil {
		// 处理失败给出通用失败提示，不再回落到命令帮助，避免误导用户。
		if replyErr := g.replyMessage(message, FormatFailure()); replyErr != nil {
			return true, replyErr
		}
		return true, nil
	}
	if !accepted {
		return false, nil
	}
	// clipped 是按平台长度上限截断后的回复文本。
	clipped := clipRunes(reply, MaxReplyRunes)
	if strings.TrimSpace(clipped) == "" {
		clipped = "已处理，但本次没有产生回复内容。"
	}
	// replyErr 是本次被动回复的结果；只有发送成功才记录出站。
	replyErr := g.replyMessage(message, clipped)
	if replyErr == nil && inboundIsNew {
		g.recordOutbound(message, clipped)
	}
	return true, replyErr
}
