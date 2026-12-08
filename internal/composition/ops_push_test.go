package composition

import (
	"context"
	"errors"
	"testing"

	opschatapp "xianyu-go/internal/application/opschat"
)

// fakeOpsSettings 是用户设置读取替身。
type fakeOpsSettings struct {
	// raw 是指定键的设置原文。
	raw string
	// err 是读取错误。
	err error
	// key 是最近一次读取的键名。
	key string
}

// GetUser 返回预置设置原文。
func (f *fakeOpsSettings) GetUser(_ context.Context, _ int64, key string) (string, error) {
	f.key = key
	return f.raw, f.err
}

// fakeChannelSender 记录推送调用并可对指定渠道返回错误。
type fakeChannelSender struct {
	// sent 是已发送的渠道与正文。
	sent []struct {
		// channelID 是渠道主键。
		channelID int64
		// body 是正文。
		body string
	}
	// failOn 是指定渠道的发送错误。
	failOn map[int64]error
}

// SendToChannel 记录一次渠道发送。
func (f *fakeChannelSender) SendToChannel(channelID int64, body string) error {
	// err、ok 是本次调用的错误、识别标志。
	if err, ok := f.failOn[channelID]; ok {
		return err
	}
	f.sent = append(f.sent, struct {
		channelID int64
		body      string
	}{channelID: channelID, body: body})
	return nil
}

// TestOpsPushNotifierFansOutToBoundChannels 验证按绑定渠道扇出并保留正文标题。
func TestOpsPushNotifierFansOutToBoundChannels(t *testing.T) {
	// settings 返回两条渠道且只开启动作推送。
	settings := &fakeOpsSettings{raw: `{"push_channels":[3,9],"push_actions":true}`}
	// sender 是发送替身。
	sender := &fakeChannelSender{}
	// notifier 是推送替身。
	notifier := opsPushNotifier{settings: settings, sender: sender}
	notifier.PushOpsEvent(context.Background(), opschatapp.OpsPushEvent{
		UserID: 7, ThreadID: 1, Kind: opschatapp.OpsPushAction, Title: "待确认动作 #5", Body: "回复「确认 5」执行",
	})
	if len(sender.sent) != 2 {
		t.Fatalf("应扇出到两个渠道，实际=%+v", sender.sent)
	}
	if sender.sent[0].channelID != 3 || sender.sent[1].channelID != 9 {
		t.Fatalf("渠道顺序不符: %+v", sender.sent)
	}
	if sender.sent[0].body != "待确认动作 #5\n回复「确认 5」执行" {
		t.Fatalf("正文应包含标题与内容: %q", sender.sent[0].body)
	}
	if settings.key != opschatapp.SettingAgentChannels {
		t.Fatalf("应读取绑定配置键，实际=%q", settings.key)
	}
}

// TestOpsPushNotifierSkipsDisabledKindAndUnbound 验证未绑定或类别关闭时不发送。
func TestOpsPushNotifierSkipsDisabledKindAndUnbound(t *testing.T) {
	// sender 是发送替身。
	sender := &fakeChannelSender{}
	// 类别未开启：仅绑定渠道。
	notifier := opsPushNotifier{settings: &fakeOpsSettings{raw: `{"push_channels":[3],"push_actions":true}`}, sender: sender}
	notifier.PushOpsEvent(context.Background(), opschatapp.OpsPushEvent{UserID: 7, Kind: opschatapp.OpsPushReply, Title: "回复", Body: "正文"})
	if len(sender.sent) != 0 {
		t.Fatalf("未开启的类别不得发送: %+v", sender.sent)
	}
	// 未绑定渠道。
	notifier = opsPushNotifier{settings: &fakeOpsSettings{raw: `{"push_actions":true}`}, sender: sender}
	notifier.PushOpsEvent(context.Background(), opschatapp.OpsPushEvent{UserID: 7, Kind: opschatapp.OpsPushAction, Title: "动作", Body: "正文"})
	if len(sender.sent) != 0 {
		t.Fatalf("未绑定渠道不得发送: %+v", sender.sent)
	}
}

// TestOpsPushNotifierKeepsSendingAfterChannelError 验证单渠道失败不影响其他渠道。
func TestOpsPushNotifierKeepsSendingAfterChannelError(t *testing.T) {
	// sender 让首个渠道失败。
	sender := &fakeChannelSender{failOn: map[int64]error{3: errors.New("network down")}}
	// notifier 是推送替身。
	notifier := opsPushNotifier{settings: &fakeOpsSettings{raw: `{"push_channels":[3,9],"push_failures":true}`}, sender: sender}
	notifier.PushOpsEvent(context.Background(), opschatapp.OpsPushEvent{UserID: 7, Kind: opschatapp.OpsPushFailure, Title: "失败", Body: "模型超时"})
	if len(sender.sent) != 1 || sender.sent[0].channelID != 9 {
		t.Fatalf("失败渠道不应阻断后续渠道: %+v", sender.sent)
	}
}

// TestOpsPushNotifierIgnoresSettingsError 验证设置读取失败时静默跳过。
func TestOpsPushNotifierIgnoresSettingsError(t *testing.T) {
	// sender 是发送替身。
	sender := &fakeChannelSender{}
	// notifier 是推送替身。
	notifier := opsPushNotifier{settings: &fakeOpsSettings{err: errors.New("db down")}, sender: sender}
	notifier.PushOpsEvent(context.Background(), opschatapp.OpsPushEvent{UserID: 7, Kind: opschatapp.OpsPushAction, Title: "动作", Body: "正文"})
	if len(sender.sent) != 0 {
		t.Fatalf("设置读取失败不得发送: %+v", sender.sent)
	}
}
