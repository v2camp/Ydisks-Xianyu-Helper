// ops_push.go 把运营 Agent 事件按用户绑定推送到通知渠道。
//
// 边界：本文件只做「读绑定 + 逐渠道发送 + 记日志」，不决定推送时机，也不改写回合结果。
package composition

import (
	"context"
	"log/slog"

	opschatapp "xianyu-go/internal/application/opschat"
)

// opsSettingsReader 是用户级设置读取的窄端口，便于测试替换设置服务。
type opsSettingsReader interface {
	// GetUser 读取指定用户的一项设置原文。
	GetUser(ctx context.Context, userID int64, key string) (string, error)
}

// opsChannelSender 是通知器的窄端口，便于测试替换具体发送实现。
type opsChannelSender interface {
	// SendToChannel 向指定通知渠道发送一条文本。
	SendToChannel(channelID int64, body string) error
}

// opsPushNotifier 读取用户绑定并把运营事件扇出到多个通知渠道。
type opsPushNotifier struct {
	// settings 读取用户级通道绑定配置；nil 时静默跳过。
	settings opsSettingsReader
	// sender 是通知渠道发送器；nil 时静默跳过。
	sender opsChannelSender
	// logger 记录单渠道发送失败，不影响其他渠道。
	logger *slog.Logger
}

// PushOpsEvent 按绑定配置推送一条运营事件；未绑定或类别被关闭时不发送。
func (n opsPushNotifier) PushOpsEvent(ctx context.Context, event opschatapp.OpsPushEvent) {
	if n.settings == nil || n.sender == nil || ctx == nil || event.UserID <= 0 {
		return
	}
	// raw 是通道绑定设置原文；读取失败按未绑定处理。
	raw, err := n.settings.GetUser(ctx, event.UserID, opschatapp.SettingAgentChannels)
	if err != nil {
		return
	}
	// binding 是解析后的绑定快照。
	binding := opschatapp.ParseAgentSettings(raw)
	if len(binding.PushChannelIDs) == 0 || !binding.PushAllowed(event.Kind) {
		return
	}
	// body 是一条推送的正文：标题单独成行，便于各渠道预览。
	body := event.Title + "\n" + event.Body
	// channelID 是当前待发送的通知渠道主键。
	for _, channelID := range binding.PushChannelIDs {
		// sendErr 是单渠道发送错误；失败只记录日志，不影响其他渠道。
		if sendErr := n.sender.SendToChannel(channelID, body); sendErr != nil && n.logger != nil {
			n.logger.Warn("推送运营事件失败", "user_id", event.UserID, "channel_id", channelID, "kind", event.Kind, "err", sendErr)
		}
	}
}
