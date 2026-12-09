// chat_unread_count_test.go 验证会话未读统计的回退边界：只有「本地没有任何消息行」才回退平台红点。
package db

import (
	"context"
	"database/sql"
	"errors"
	"testing"
)

// TestCountUnreadUserMessagesKeepsZeroWhenOnlySystemMessages 复现「只有系统卡片的会话被误判为无本地数据」。
// 这类会话本地一条真实用户入站消息都没有，但平台仍有红点；本地已读时必须展示 0，
// 否则每次刷新都会把平台 redPoint 抄回来，表现为「已读刷新后又未读」。
func TestCountUnreadUserMessagesKeepsZeroWhenOnlySystemMessages(t *testing.T) {
	// store 是带迁移的临时存储。
	store := newSourceTestStore(t)
	// ctx 是用例取消边界。
	ctx := context.Background()
	// err 是用户与账号准备阶段的失败原因。
	if _, err := store.Users.Create(ctx, "owner", "o@e.com", "pw"); err != nil {
		t.Fatalf("创建用户失败: %v", err)
	}
	// owner 是账号所有者。
	owner, _ := store.Users.GetByUsername(ctx, "owner")
	// err 是账号写入失败原因。
	if err := store.Cookies.Save(ctx, "acc-1", "unb=1;", owner.ID); err != nil {
		t.Fatalf("写入账号失败: %v", err)
	}
	// session 是只含系统卡片的会话。
	session := ChatSession{CookieID: "acc-1", ChatID: "chat-system-only", BuyerID: "buyer-1"}
	// seeds 覆盖入站/出站系统卡片与一条出站文本，均不含真实用户入站消息。
	seeds := []ChatMessage{
		{MessageKey: "sys-in-1", Direction: "incoming", SenderID: "buyer-1", SenderName: "买家", MessageType: "system", Content: "对方完成了评价", Status: "received", SentAt: 1_700_000_000_000},
		{MessageKey: "sys-out-1", Direction: "outgoing", SenderID: "acc-1", SenderName: "我", MessageType: "system", Content: "我完成了评价", Status: "sent", SentAt: 1_700_000_001_000},
		{MessageKey: "text-out-1", Direction: "outgoing", SenderID: "acc-1", SenderName: "我", MessageType: "text", Content: "在的", Status: "sent", SentAt: 1_700_000_002_000},
	}
	// seed 是当前待写入的种子消息。
	for _, seed := range seeds {
		// message 是当前待写入的种子消息。
		message := seed
		// saveErr 是种子消息写入失败原因。
		if _, _, saveErr := store.Chats.SaveMessage(ctx, session, message, false); saveErr != nil {
			t.Fatalf("写入种子消息失败: %v", saveErr)
		}
	}

	// count 和 err 必须表示「有数据且已读」：0 且无错误。
	count, err := store.Chats.CountUnreadUserMessages(ctx, "acc-1", "chat-system-only")
	if err != nil {
		t.Fatalf("只有系统卡片的会话不应回退平台红点，实际错误: %v", err)
	}
	if count != 0 {
		t.Fatalf("只有系统卡片时应为 0，实际=%d", count)
	}
}

// TestCountUnreadUserMessagesFallsBackOnlyWithoutAnyRow 验证无任何本地消息行时才返回 ErrNoRows。
func TestCountUnreadUserMessagesFallsBackOnlyWithoutAnyRow(t *testing.T) {
	// store 是带迁移的临时存储。
	store := newSourceTestStore(t)
	// ctx 是用例取消边界。
	ctx := context.Background()
	// err 是用户与账号准备阶段的失败原因。
	if _, err := store.Users.Create(ctx, "owner", "o@e.com", "pw"); err != nil {
		t.Fatalf("创建用户失败: %v", err)
	}
	// owner 是账号所有者。
	owner, _ := store.Users.GetByUsername(ctx, "owner")
	// err 是账号写入失败原因。
	if err := store.Cookies.Save(ctx, "acc-1", "unb=1;", owner.ID); err != nil {
		t.Fatalf("写入账号失败: %v", err)
	}
	// session 是没有消息行的空会话。
	session := ChatSession{CookieID: "acc-1", ChatID: "chat-empty", BuyerID: "buyer-1"}
	// err 是空会话建立失败原因；会话行存在但没有任何消息。
	if err := store.Chats.UpsertSession(ctx, session); err != nil {
		t.Fatalf("建立会话失败: %v", err)
	}
	// count 和 err 应是回退信号。
	count, err := store.Chats.CountUnreadUserMessages(ctx, "acc-1", "chat-empty")
	if count != 0 || !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("空会话应回退平台红点: count=%d err=%v", count, err)
	}
}

// TestCountUnreadUserMessagesCountsUnreadUserMessages 验证真实未读仍被正确统计。
func TestCountUnreadUserMessagesCountsUnreadUserMessages(t *testing.T) {
	// store 是带迁移的临时存储。
	store := newSourceTestStore(t)
	// ctx 是用例取消边界。
	ctx := context.Background()
	// err 是用户与账号准备阶段的失败原因。
	if _, err := store.Users.Create(ctx, "owner", "o@e.com", "pw"); err != nil {
		t.Fatalf("创建用户失败: %v", err)
	}
	// owner 是账号所有者。
	owner, _ := store.Users.GetByUsername(ctx, "owner")
	// err 是账号写入失败原因。
	if err := store.Cookies.Save(ctx, "acc-1", "unb=1;", owner.ID); err != nil {
		t.Fatalf("写入账号失败: %v", err)
	}
	// session 是有未读入站消息的会话。
	session := ChatSession{CookieID: "acc-1", ChatID: "chat-unread", BuyerID: "buyer-1"}
	// message 是一条未读的入站真实用户消息。
	message := ChatMessage{MessageKey: "in-1", Direction: "incoming", SenderID: "buyer-1", SenderName: "买家",
		MessageType: "text", Content: "在吗", Status: "received", SentAt: 1_700_000_000_000}
	// saveErr 是入站消息写入失败原因。
	if _, _, saveErr := store.Chats.SaveMessage(ctx, session, message, true); saveErr != nil {
		t.Fatalf("写入入站消息失败: %v", saveErr)
	}
	// count 和 err 是统计结果。
	count, err := store.Chats.CountUnreadUserMessages(ctx, "acc-1", "chat-unread")
	if err != nil || count != 1 {
		t.Fatalf("未读统计异常: count=%d err=%v", count, err)
	}
}
