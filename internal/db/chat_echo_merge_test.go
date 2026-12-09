// chat_echo_merge_test.go 验证平台回显与本地临时行并轨的唯一性语义。
package db

import (
	"context"
	"testing"
)

// TestSaveMessageMergesOutgoingEcho 断言平台回显不再产生第二行，且来源随临时行保留。
func TestSaveMessageMergesOutgoingEcho(t *testing.T) {
	// store 是带迁移的临时存储。
	store := newSourceTestStore(t)
	// ctx 是用例取消边界。
	ctx := context.Background()
	// err 是用户或账号准备阶段的失败原因。
	// err 是用户准备阶段的失败原因。
	if _, err := store.Users.Create(ctx, "owner", "o@e.com", "pw"); err != nil {
		t.Fatalf("创建用户失败: %v", err)
	}
	// owner 是账号所有者。
	owner, _ := store.Users.GetByUsername(ctx, "owner")
	// err 是账号写入失败原因。
	// err 是账号写入失败原因。
	if err := store.Cookies.Save(ctx, "acc-1", "unb=1;", owner.ID); err != nil {
		t.Fatalf("写入账号失败: %v", err)
	}
	// session 是回显并轨使用的会话。
	session := ChatSession{CookieID: "acc-1", ChatID: "chat-1", BuyerID: "buyer-1"}
	// local 是 AI 发送时写入的本地临时行。
	local := ChatMessage{MessageKey: "sent-abc", Direction: "outgoing", SenderID: "acc-1", SenderName: "我",
		MessageType: "text", Content: "是的，就是电子版资源", Status: "sent", Source: "ai", SentAt: 1_700_000_000_000}
	// inserted 表示临时行是否首次写入；err 是写入失败原因。
	if _, inserted, err := store.Chats.SaveMessage(ctx, session, local, false); err != nil || !inserted {
		t.Fatalf("写入临时行 inserted=%v err=%v", inserted, err)
	}

	// echo 是平台回显：键为平台消息 ID，内容相同，时间晚 300 毫秒。
	echo := local
	echo.MessageKey = "4446209626439.PNM"
	echo.Source = ""
	echo.SentAt = local.SentAt + 300
	// stored 是并轨后的行，第二次返回值表示本次是否新建。
	stored, inserted, err := store.Chats.SaveMessage(ctx, session, echo, false)
	if err != nil {
		t.Fatalf("并轨失败: %v", err)
	}
	if inserted {
		t.Fatalf("并轨不应新建行")
	}
	if stored == nil || stored.MessageKey != echo.MessageKey {
		t.Fatalf("并轨后应返回平台键行: %+v", stored)
	}
	if stored.Source != "ai" {
		t.Fatalf("并轨后来源丢失: %q", stored.Source)
	}

	// 统计断言：同一会话同一内容的出站行必须只有 1 行。
	// rows 是该会话的出站行数量。
	rows, countErr := store.Chats.ListMessages(ctx, owner.ID, "acc-1", "chat-1", 0, 50)
	if countErr != nil {
		t.Fatalf("读取消息失败: %v", countErr)
	}
	if len(rows) != 1 {
		t.Fatalf("并轨后仍有 %d 行，期望 1 行", len(rows))
	}

	// 重复回显必须保持幂等：再次写入同一平台键仍是 1 行。
	if _, again, againErr := store.Chats.SaveMessage(ctx, session, echo, false); againErr != nil || again {
		t.Fatalf("重复回显 inserted=%v err=%v", again, againErr)
	}
	// after 是重复回显后的行数。
	after, _ := store.Chats.ListMessages(ctx, owner.ID, "acc-1", "chat-1", 0, 50)
	if len(after) != 1 {
		t.Fatalf("重复回显后 %d 行，期望 1 行", len(after))
	}
}

// TestSaveMessageKeepsDistinctOutgoingWhenContentDiffers 断言内容不同不会被误并轨。
func TestSaveMessageKeepsDistinctOutgoingWhenContentDiffers(t *testing.T) {
	// store 是带迁移的临时存储。
	store := newSourceTestStore(t)
	// ctx 是用例取消边界。
	ctx := context.Background()
	// err 是内容不同用例的准备阶段失败原因。
	if _, err := store.Users.Create(ctx, "owner", "o@e.com", "pw"); err != nil {
		t.Fatalf("创建用户失败: %v", err)
	}
	// owner 是账号所有者。
	owner, _ := store.Users.GetByUsername(ctx, "owner")
	// err 是内容不同用例写入账号失败原因。
	if err := store.Cookies.Save(ctx, "acc-1", "unb=1;", owner.ID); err != nil {
		t.Fatalf("写入账号失败: %v", err)
	}
	// session 是测试会话。
	session := ChatSession{CookieID: "acc-1", ChatID: "chat-1", BuyerID: "buyer-1"}
	// local 是本地临时行。
	local := ChatMessage{MessageKey: "sent-xyz", Direction: "outgoing", SenderID: "acc-1", SenderName: "我",
		MessageType: "text", Content: "本地原文", Status: "sent", Source: "ai", SentAt: 1_700_000_000_000}
	// err 是临时行写入失败原因。
	if _, _, err := store.Chats.SaveMessage(ctx, session, local, false); err != nil {
		t.Fatalf("写入临时行失败: %v", err)
	}
	// echo 是平台改写过内容的回显，不应并轨。
	echo := local
	echo.MessageKey = "5550001112223.PNM"
	echo.Content = "平台改写后的原文"
	echo.SentAt = local.SentAt + 300
	// inserted 表示内容不同时是否新建；err 是写入失败原因。
	if _, inserted, err := store.Chats.SaveMessage(ctx, session, echo, false); err != nil || !inserted {
		t.Fatalf("内容不同仍应新建: inserted=%v err=%v", inserted, err)
	}
	// rows 是两行并存的现状，属于已登记的内容改写限制。
	rows, _ := store.Chats.ListMessages(ctx, owner.ID, "acc-1", "chat-1", 0, 50)
	if len(rows) != 2 {
		t.Fatalf("内容不同时行数 %d，期望 2", len(rows))
	}
}

// TestSaveMessageMergesLocalManualEcho 断言人工发送的 local- 占位行同样被回显并轨。
func TestSaveMessageMergesLocalManualEcho(t *testing.T) {
	// store 是带迁移的临时存储。
	store := newSourceTestStore(t)
	// ctx 是用例取消边界。
	ctx := context.Background()
	// err 是用户准备阶段的失败原因。
	if _, err := store.Users.Create(ctx, "owner", "o@e.com", "pw"); err != nil {
		t.Fatalf("创建用户失败: %v", err)
	}
	// owner 是账号所有者。
	owner, _ := store.Users.GetByUsername(ctx, "owner")
	// err 是账号写入失败原因。
	if err := store.Cookies.Save(ctx, "acc-1", "unb=1;", owner.ID); err != nil {
		t.Fatalf("写入账号失败: %v", err)
	}
	// session 是测试会话。
	session := ChatSession{CookieID: "acc-1", ChatID: "chat-1", BuyerID: "buyer-1"}
	// local 是人工发送时写入的 local- 前缀占位行。
	local := ChatMessage{MessageKey: "local-manual-1", Direction: "outgoing", SenderID: "acc-1", SenderName: "我",
		MessageType: "text", Content: "人工回复的原文", Status: "sent", Source: "manual", SentAt: 1_700_000_500_000}
	// err 是占位行写入失败原因。
	if _, _, err := store.Chats.SaveMessage(ctx, session, local, false); err != nil {
		t.Fatalf("写入占位行失败: %v", err)
	}
	// echo 是平台回显，键为平台消息 ID。
	echo := local
	echo.MessageKey = "7777000111222.PNM"
	echo.Source = ""
	echo.SentAt = local.SentAt + 200
	// stored 是并轨后的行。
	stored, inserted, err := store.Chats.SaveMessage(ctx, session, echo, false)
	if err != nil {
		t.Fatalf("并轨失败: %v", err)
	}
	if inserted || stored == nil || stored.Source != "manual" {
		t.Fatalf("local- 并轨结果异常: inserted=%v stored=%+v", inserted, stored)
	}
	// rows 是并轨后的全部消息，必须只剩 1 行。
	rows, _ := store.Chats.ListMessages(ctx, owner.ID, "acc-1", "chat-1", 0, 50)
	if len(rows) != 1 {
		t.Fatalf("local- 并轨后 %d 行，期望 1", len(rows))
	}
}
