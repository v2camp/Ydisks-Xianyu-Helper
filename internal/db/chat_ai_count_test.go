// chat_ai_count_test.go 验证会话摘要里的 AI 回复条数。
package db

import (
	"context"
	"testing"
)

// TestSessionAIReplyCount 断言每个会话只统计自己的 AI 出站消息，人工与入站消息不计入。
func TestSessionAIReplyCount(t *testing.T) {
	// store 是带迁移的临时存储。
	store := newSourceTestStore(t)
	// ctx 是用例取消边界。
	ctx := context.Background()
	// err 是用户创建错误。
	if _, err := store.Users.Create(ctx, "owner", "o@e.com", "pw"); err != nil {
		t.Fatalf("创建用户失败: %v", err)
	}
	// owner 是会话所有者。
	owner, _ := store.Users.GetByUsername(ctx, "owner")
	// err 是账号写入错误。
	if err := store.Cookies.Save(ctx, "acc-1", "unb=1;", owner.ID); err != nil {
		t.Fatalf("写入账号失败: %v", err)
	}
	// session 是本次统计的会话。
	session := ChatSession{CookieID: "acc-1", ChatID: "chat-1", BuyerID: "buyer-1"}
	// messages 覆盖AI、人工与入站三类，仅第一条应被计入。
	messages := []ChatMessage{
		{MessageKey: "ai-1", Direction: "outgoing", SenderID: "acc-1", SenderName: "我", MessageType: "text", Content: "在的", Status: "sent", Source: "ai", SentAt: 10},
		{MessageKey: "manual-1", Direction: "outgoing", SenderID: "acc-1", SenderName: "我", MessageType: "text", Content: "人工", Status: "sent", Source: "manual", SentAt: 20},
		{MessageKey: "in-1", Direction: "incoming", SenderID: "buyer-1", SenderName: "买家", MessageType: "text", Content: "在吗", Status: "received", SentAt: 30},
	}
	// message 是当前待写入的消息。
	for _, message := range messages {
		// err 是消息写入错误。
		if _, _, err := store.Chats.SaveMessage(ctx, session, message, true); err != nil {
			t.Fatalf("写入消息失败: %v", err)
		}
	}
	// found 是带计数的会话摘要。
	found, findErr := store.Chats.FindSession(ctx, owner.ID, "acc-1", "chat-1")
	if findErr != nil {
		t.Fatalf("读取会话失败: %v", findErr)
	}
	if found.AIReplyCount != 1 {
		t.Fatalf("AI 回复条数 %d，期望 1", found.AIReplyCount)
	}
	// listed 覆盖列表查询的计数，分页查询由同一列清单保证。
	listed, listErr := store.Chats.ListSessions(ctx, owner.ID, "acc-1", 10)
	if listErr != nil {
		t.Fatalf("读取会话列表失败: %v", listErr)
	}
	if len(listed) != 1 || listed[0].AIReplyCount != 1 {
		t.Fatalf("列表计数不一致: %+v", listed)
	}
}
