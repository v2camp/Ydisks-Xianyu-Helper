// chat_ai_pause_test.go 验证会话级 AI 暂停的写入与归属过滤。
package db

import (
	"context"
	"testing"
)

// TestSetChatAIPause 覆盖归属命中、他人会话与恢复三种情形。
func TestSetChatAIPause(t *testing.T) {
	// store 是带迁移的临时存储。
	store := newSourceTestStore(t)
	// ctx 是用例取消边界。
	ctx := context.Background()
	// 建两个用户与各自账号，验证归属过滤。
	// err 是首个用户创建错误。
	if _, err := store.Users.Create(ctx, "owner", "o@e.com", "pw"); err != nil {
		t.Fatalf("创建用户失败: %v", err)
	}
	// owner 和 stranger 分别是会话所有者与另一个用户。
	owner, _ := store.Users.GetByUsername(ctx, "owner")
	// err 是第二个用户创建错误。
	if _, err := store.Users.Create(ctx, "stranger", "s@e.com", "pw"); err != nil {
		t.Fatalf("创建用户失败: %v", err)
	}
	// stranger 是与会话无关的另一个用户。
	stranger, _ := store.Users.GetByUsername(ctx, "stranger")
	// err 是账号写入错误。
	if err := store.Cookies.Save(ctx, "acc-1", "unb=1;", owner.ID); err != nil {
		t.Fatalf("写入账号失败: %v", err)
	}
	// session 是测试会话摘要。
	session := ChatSession{CookieID: "acc-1", ChatID: "chat-1", BuyerID: "buyer-1"}
	// err 是首个消息写入错误。
	if _, _, err := store.Chats.SaveMessage(ctx, session, ChatMessage{MessageKey: "k1", Direction: "incoming",
		SenderID: "buyer-1", SenderName: "买家", MessageType: "text", Content: "在吗", Status: "received", SentAt: 1}, true); err != nil {
		t.Fatalf("写入消息失败: %v", err)
	}

	// 他人写入必须返回未命中，且不修改状态。
	if matched, err := store.Chats.SetChatAIPause(ctx, stranger.ID, "acc-1", "chat-1", -1); err != nil || matched {
		t.Fatalf("他人写入 matched=%v err=%v，期望未命中", matched, err)
	}
	// 所有者写入必须命中并读回 -1。
	if matched, err := store.Chats.SetChatAIPause(ctx, owner.ID, "acc-1", "chat-1", -1); err != nil || !matched {
		t.Fatalf("所有者写入 matched=%v err=%v，期望命中", matched, err)
	}
	// paused 是写入后的会话摘要。
	paused, findErr := store.Chats.FindSession(ctx, owner.ID, "acc-1", "chat-1")
	if findErr != nil {
		t.Fatalf("读取会话失败: %v", findErr)
	}
	if paused.AIPausedUntil != -1 {
		t.Fatalf("暂停截止时间 %d，期望 -1", paused.AIPausedUntil)
	}
	// 恢复后必须回到 0。
	if _, err := store.Chats.SetChatAIPause(ctx, owner.ID, "acc-1", "chat-1", 0); err != nil {
		t.Fatalf("恢复失败: %v", err)
	}
	// resumed 是恢复后的会话摘要。
	resumed, _ := store.Chats.FindSession(ctx, owner.ID, "acc-1", "chat-1")
	if resumed.AIPausedUntil != 0 {
		t.Fatalf("恢复后暂停截止时间 %d，期望 0", resumed.AIPausedUntil)
	}
}
