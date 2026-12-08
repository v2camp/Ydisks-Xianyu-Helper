package runtime

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"xianyu-go/internal/db"
	qqbot "xianyu-go/internal/qqbot"
)

// fakeOpsChatThreads 是运营回合端口替身，记录收到的通道与正文。
type fakeOpsChatThreads struct {
	// channel 是最近一次收到的来源通道。
	channel string
	// content 是最近一次收到的正文。
	content string
	// userID 是最近一次收到的用户标识。
	userID int64
	// reply 是返回的回复文本。
	reply string
	// err 是固定错误。
	err error
}

// SendRemoteMessage 记录调用并返回预置结果。
func (f *fakeOpsChatThreads) SendRemoteMessage(_ context.Context, userID int64, channel, content string) (string, error) {
	f.userID, f.channel, f.content = userID, channel, content
	return f.reply, f.err
}

// newOpsChatTestStore 构造带用户设置的内存数据库。
func newOpsChatTestStore(t *testing.T) *db.Store {
	t.Helper()
	// database、err 是测试数据库、本次调用的错误。
	database, _, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "qq-ops-chat.db"))
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	// store 是测试用存储快照。
	store := db.NewStore(database, db.DialectSQLite)
	// err 是本次调用的错误。
	if _, err := store.DB.Exec(`INSERT INTO users (id, username, email, password_hash) VALUES (7, 'ops-chat-admin', 'ops-chat@example.com', 'hash')`); err != nil {
		t.Fatalf("创建用户失败: %v", err)
	}
	return store
}

// TestOpsChatResponderRequiresSwitch 验证开关关闭时不接管消息。
func TestOpsChatResponderRequiresSwitch(t *testing.T) {
	// store 是内存设置库。
	store := newOpsChatTestStore(t)
	// err 是本次调用的错误。
	if err := store.UserSettings.SetForUser(context.Background(), 7, settingQQBotCommandOpenIDs, "user-openid-1"); err != nil {
		t.Fatalf("写入白名单失败: %v", err)
	}
	// threads 是回合替身。
	threads := &fakeOpsChatThreads{reply: "不应调用"}
	// responder 是被测处理器。
	responder := opsChatResponder{store: store, threads: threads, userID: 7}
	// reply、handled 是处理器结果。
	reply, handled, err := responder.Respond(context.Background(), qqbot.OpsChatInbound{SenderOpenID: "user-openid-1", Content: "在吗"})
	if err != nil || handled || reply != "" || threads.channel != "" {
		t.Fatalf("开关关闭时不得接管: reply=%q handled=%v err=%v", reply, handled, err)
	}
}

// TestOpsChatResponderRequiresWhitelist 验证白名单外的发送者不被接管。
func TestOpsChatResponderRequiresWhitelist(t *testing.T) {
	// store 是内存设置库，开启对话但白名单只有另一个发送者。
	store := newOpsChatTestStore(t)
	// err 是本次调用的错误。
	if err := store.UserSettings.SetForUser(context.Background(), 7, settingQQBotAgentConversation, "1"); err != nil {
		t.Fatalf("写入开关失败: %v", err)
	}
	// err 是本次调用的错误。
	if err := store.UserSettings.SetForUser(context.Background(), 7, settingQQBotCommandOpenIDs, "someone-else"); err != nil {
		t.Fatalf("写入白名单失败: %v", err)
	}
	// threads 是回合替身。
	threads := &fakeOpsChatThreads{reply: "不应调用"}
	// responder 是被测处理器。
	responder := opsChatResponder{store: store, threads: threads, userID: 7}
	// reply、handled 是处理器结果。
	reply, handled, err := responder.Respond(context.Background(), qqbot.OpsChatInbound{SenderOpenID: "user-openid-1", Content: "在吗"})
	if err != nil || handled || reply != "" || threads.channel != "" {
		t.Fatalf("白名单外发送者不得接管: reply=%q handled=%v err=%v", reply, handled, err)
	}
}

// TestOpsChatResponderForwardsAllowedMessage 验证开关与白名单都通过后交给运营回合。
func TestOpsChatResponderForwardsAllowedMessage(t *testing.T) {
	// store 是开启对话并放行发送者的内存设置库。
	store := newOpsChatTestStore(t)
	// err 是本次调用的错误。
	if err := store.UserSettings.SetForUser(context.Background(), 7, settingQQBotAgentConversation, "1"); err != nil {
		t.Fatalf("写入开关失败: %v", err)
	}
	// err 是本次调用的错误。
	if err := store.UserSettings.SetForUser(context.Background(), 7, settingQQBotCommandOpenIDs, "user-openid-1,user-openid-2"); err != nil {
		t.Fatalf("写入白名单失败: %v", err)
	}
	// threads 是返回固定回复的回合替身。
	threads := &fakeOpsChatThreads{reply: "今天有 2 笔待发货"}
	// responder 是被测处理器。
	responder := opsChatResponder{store: store, threads: threads, userID: 7}
	// reply、handled 是处理器结果。
	reply, handled, err := responder.Respond(context.Background(), qqbot.OpsChatInbound{SenderOpenID: "user-openid-2", Content: "有多少待发货"})
	if err != nil || !handled {
		t.Fatalf("放行消息应被接管: handled=%v err=%v", handled, err)
	}
	if reply != "今天有 2 笔待发货" || threads.channel != "qq" || threads.content != "有多少待发货" || threads.userID != 7 {
		t.Fatalf("回合调用参数不符: reply=%q threads=%+v", reply, threads)
	}
}

// TestOpsChatResponderReportsThreadFailure 验证回合失败时返回 handled 与错误，由网关回失败提示。
func TestOpsChatResponderReportsThreadFailure(t *testing.T) {
	// store 是开启对话并放行发送者的内存设置库。
	store := newOpsChatTestStore(t)
	// err 是本次调用的错误。
	if err := store.UserSettings.SetForUser(context.Background(), 7, settingQQBotAgentConversation, "true"); err != nil {
		t.Fatalf("写入开关失败: %v", err)
	}
	// err 是本次调用的错误。
	if err := store.UserSettings.SetForUser(context.Background(), 7, settingQQBotCommandOpenIDs, "user-openid-1"); err != nil {
		t.Fatalf("写入白名单失败: %v", err)
	}
	// threads 返回固定错误。
	threads := &fakeOpsChatThreads{err: errors.New("turn failed")}
	// responder 是被测处理器。
	responder := opsChatResponder{store: store, threads: threads, userID: 7}
	// reply、handled、err 是处理器结果。
	reply, handled, err := responder.Respond(context.Background(), qqbot.OpsChatInbound{SenderOpenID: "user-openid-1", Content: "查订单"})
	if !handled || err == nil || reply != "" {
		t.Fatalf("回合失败应返回 handled 与错误: reply=%q handled=%v err=%v", reply, handled, err)
	}
}
