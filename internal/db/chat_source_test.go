// chat_source_test.go 验证 chat_messages.source 的落库与默认值。
package db

import (
	"context"
	"path/filepath"
	"testing"
)

// newSourceTestStore 建立已应用全部迁移的临时 SQLite 存储，供来源字段测试复用。
func newSourceTestStore(t *testing.T) *Store {
	t.Helper()
	// database 是临时 sqlite 数据库，Open 会自动应用全部迁移。
	database, _, err := Open(context.Background(), filepath.Join(t.TempDir(), "source.db"))
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	return NewStore(database, DialectSQLite)
}

// TestChatMessageSourcePersisted 断言显式来源按原值落库并读回。
func TestChatMessageSourcePersisted(t *testing.T) {
	// store 是带迁移的临时存储。
	store := newSourceTestStore(t)
	// ctx 是用例取消边界。
	ctx := context.Background()
	// admin 是测试用户，列表查询的归属过滤依赖它。
	if _, err := store.Users.Create(ctx, "admin", "a@e.com", "pw"); err != nil {
		t.Fatalf("创建用户失败: %v", err)
	}
	// admin 和 userErr 保存测试用户与读取错误。
	admin, userErr := store.Users.GetByUsername(ctx, "admin")
	if userErr != nil {
		t.Fatalf("读取用户失败: %v", userErr)
	}
	// err 是账号写入错误。
	if err := store.Cookies.Save(ctx, "acc-1", "unb=1;", admin.ID); err != nil {
		t.Fatalf("写入账号失败: %v", err)
	}
	// session 是测试用的最小会话摘要。
	session := ChatSession{CookieID: "acc-1", ChatID: "chat-1", BuyerID: "buyer-1"}
	// message 是待写入的出站 AI 消息。
	message := ChatMessage{MessageKey: "key-ai", Direction: "outgoing", SenderID: "acc-1",
		SenderName: "我", MessageType: "text", Content: "在的", Status: "sent", Source: "ai", SentAt: 1}

	// saved 和 err 保存写入结果与错误；写入内部经 GetMessageByKey 读回，已覆盖单行查询。
	saved, _, err := store.Chats.SaveMessage(ctx, session, message, false)
	if err != nil {
		t.Fatalf("写入消息失败: %v", err)
	}
	if saved.Source != "ai" {
		t.Fatalf("source 读回 %q，期望 ai", saved.Source)
	}
	// listed 是从列表查询读回的消息，用于覆盖列表 SELECT 列清单。
	listed, listErr := store.Chats.ListMessages(ctx, admin.ID, "acc-1", "chat-1", 0, 10)
	if listErr != nil {
		t.Fatalf("读取消息列表失败: %v", listErr)
	}
	if len(listed) == 0 || listed[0].Source != "ai" {
		t.Fatalf("列表读回来源不一致: %+v", listed)
	}
}

// TestChatMessageSourceDefaultsToUnknown 断言未设置来源时落 unknown，而不是猜成人工。
func TestChatMessageSourceDefaultsToUnknown(t *testing.T) {
	// store 是带迁移的临时存储。
	store := newSourceTestStore(t)
	// ctx 是用例取消边界。
	ctx := context.Background()
	// 建用户与账号，满足 chat_messages 对 cookies 的外键约束。
	if _, err := store.Users.Create(ctx, "admin", "b@e.com", "pw"); err != nil {
		t.Fatalf("创建用户失败: %v", err)
	}
	// admin 和 userErr 保存测试用户与读取错误。
	admin, userErr := store.Users.GetByUsername(ctx, "admin")
	if userErr != nil {
		t.Fatalf("读取用户失败: %v", userErr)
	}
	// err 是账号写入错误。
	if err := store.Cookies.Save(ctx, "acc-2", "unb=2;", admin.ID); err != nil {
		t.Fatalf("写入账号失败: %v", err)
	}
	// session 是测试用的最小会话摘要。
	session := ChatSession{CookieID: "acc-2", ChatID: "chat-2", BuyerID: "buyer-2"}
	// message 是未显式设置来源的出站消息。
	message := ChatMessage{MessageKey: "key-raw", Direction: "outgoing", SenderID: "acc-2",
		SenderName: "我", MessageType: "text", Content: "你好", Status: "sent", SentAt: 1}

	// saved 和 err 保存写入结果与错误。
	saved, _, err := store.Chats.SaveMessage(ctx, session, message, false)
	if err != nil {
		t.Fatalf("写入消息失败: %v", err)
	}
	if saved.Source != "unknown" {
		t.Fatalf("source 读回 %q，期望 unknown", saved.Source)
	}
}
