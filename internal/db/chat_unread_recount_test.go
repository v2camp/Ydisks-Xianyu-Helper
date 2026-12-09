// chat_unread_recount_test.go 验证 00077 存量未读重算只影响有本地消息行的会话。
package db

import (
	"context"
	"path/filepath"
	"testing"
)

// TestRecountSessionUnreadMigration 断言误判留下的红点被本地真实未读覆盖，空会话保持平台值。
func TestRecountSessionUnreadMigration(t *testing.T) {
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
	// systemOnly 是只有系统卡片、却被平台红点写成 2 的会话。
	systemOnly := ChatSession{CookieID: "acc-1", ChatID: "chat-system-only", BuyerID: "b1", UnreadCount: 2}
	// empty 是没有任何消息行、应保留平台红点的会话。
	empty := ChatSession{CookieID: "acc-1", ChatID: "chat-empty", BuyerID: "b2", UnreadCount: 3}
	// session 是当前待建立的会话。
	for _, session := range []ChatSession{systemOnly, empty} {
		// err 是会话建立失败原因。
		if err := store.Chats.UpsertSession(ctx, session); err != nil {
			t.Fatalf("建立会话失败: %v", err)
		}
	}
	// sysMessage 是该会话唯一的一条系统卡片消息。
	sysMessage := ChatMessage{MessageKey: "sys-1", Direction: "incoming", SenderID: "b1", SenderName: "买家",
		MessageType: "system", Content: "对方完成了评价", Status: "received", SentAt: 1_700_000_000_000}
	// saveErr 是系统消息写入失败原因。
	if _, _, saveErr := store.Chats.SaveMessage(ctx, systemOnly, sysMessage, false); saveErr != nil {
		t.Fatalf("写入系统消息失败: %v", saveErr)
	}
	// 执行重算迁移。
	for _, statement := range migrationStatements(t, filepath.Join("migrations", "sqlite", "00077_recount_session_unread.sql")) {
		// execErr 是迁移语句执行失败原因。
		if _, execErr := store.DB.ExecContext(ctx, statement); execErr != nil {
			t.Fatalf("执行迁移失败: %v\n%s", execErr, statement)
		}
	}
	// fixed 是重算后的系统卡片会话。
	fixed, err := store.Chats.FindSession(ctx, owner.ID, "acc-1", "chat-system-only")
	if err != nil || fixed.UnreadCount != 0 {
		t.Fatalf("系统卡片会话未读数应重算为 0: %+v err=%v", fixed, err)
	}
	// kept 是保留平台红点的空会话。
	kept, err := store.Chats.FindSession(ctx, owner.ID, "acc-1", "chat-empty")
	if err != nil || kept.UnreadCount != 3 {
		t.Fatalf("空会话应保留平台红点: %+v err=%v", kept, err)
	}
}
