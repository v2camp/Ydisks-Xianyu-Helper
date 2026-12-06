// outgoing_source_test.go 验证出站消息来源在聊天层的写入。
package chat

import (
	"context"
	"testing"

	"xianyu-go/internal/db"
)

// TestRecordOutgoingMessageSentWritesSource 断言旁路写入的来源按原值落库，人工发送默认 manual。
func TestRecordOutgoingMessageSentWritesSource(t *testing.T) {
	// store 和 cleanup 保存测试存储及其释放函数。
	store, cleanup := chatTestStore(t)
	defer cleanup()
	// service 是绑定测试存储的聊天服务。
	service := New(store)
	// ctx 是用例取消边界。
	ctx := context.Background()
	// session 是测试会话摘要，账号来自 chatTestStore 的种子数据。
	session := db.ChatSession{CookieID: "account-1", ChatID: "chat-1", BuyerID: "buyer-1"}
	// aiErr 是 AI 回复旁路写入结果。
	if _, aiErr := service.RecordOutgoingMessageSent(ctx, session, "key-ai", "text", "在的", "ai"); aiErr != nil {
		t.Fatalf("写入 AI 出站消息失败: %v", aiErr)
	}
	// manualMessage 是人工发送创建的本地待发送消息。
	manualMessage, manualErr := service.CreateOutgoing(ctx, session, "人工回复")
	if manualErr != nil {
		t.Fatalf("创建人工出站消息失败: %v", manualErr)
	}
	if manualMessage.Source != "manual" {
		t.Fatalf("人工消息来源 %q，期望 manual", manualMessage.Source)
	}
	// owner 是测试数据所有者，用于列表查询的归属过滤。
	owner, ownerErr := store.Users.GetByUsername(ctx, "owner")
	if ownerErr != nil {
		t.Fatalf("读取测试用户失败: %v", ownerErr)
	}
	// rows 和 listErr 保存读回的消息列表与错误。
	rows, listErr := store.Chats.ListMessages(ctx, owner.ID, session.CookieID, session.ChatID, 0, 20)
	if listErr != nil {
		t.Fatalf("读取消息列表失败: %v", listErr)
	}
	// aiSource 记录列表中的 AI 消息来源。
	aiSource := ""
	// row 是列表中的单条消息。
	for _, row := range rows {
		if row.MessageKey == "key-ai" {
			aiSource = row.Source
		}
	}
	if aiSource != "ai" {
		t.Fatalf("AI 消息来源 %q，期望 ai", aiSource)
	}
}
