package db

import (
	"context"
	"testing"
	"time"
)

// seedQualityMessage 写入一条会话与消息；sentAtMillis 是消息时间。
func seedQualityMessage(t *testing.T, store *Store, cookieID, chatID, direction, content, source string, sentAtMillis int64) {
	t.Helper()
	// ctx 是写入上下文。
	ctx := context.Background()
	// 会话行必须先存在（外键约束）。
	// err 是会话写入失败原因。
	if _, err := store.DB.ExecContext(ctx,
		`INSERT INTO chat_sessions (cookie_id, chat_id, last_message, last_message_at) VALUES (?, ?, ?, ?)
ON CONFLICT (cookie_id, chat_id) DO UPDATE SET last_message = excluded.last_message, last_message_at = excluded.last_message_at`,
		cookieID, chatID, content, sentAtMillis); err != nil {
		t.Fatalf("写入会话: %v", err)
	}
	// err 是消息写入失败原因。
	if _, err := store.DB.ExecContext(ctx,
		`INSERT INTO chat_messages (cookie_id, chat_id, message_key, direction, message_type, content, sent_at, source)
VALUES (?, ?, ?, ?, 'text', ?, ?, ?)`,
		cookieID, chatID, chatID+"-"+direction+"-"+content, direction, content, sentAtMillis, source); err != nil {
		t.Fatalf("写入消息: %v", err)
	}
}

// TestMultiDB_QualitySessions 覆盖质量视图的消息加载：时间窗、账号过滤与归属隔离。
func TestMultiDB_QualitySessions(t *testing.T) {
	// target 是当前方言数据库目标。
	for _, target := range allTestTargets(t) {
		t.Run(target.name, func(t *testing.T) {
			defer target.cleanup()
			// ctx 只用于当前测试的仓储调用。
			ctx := context.Background()
			// userID、cookieID 是消息归属账号。
			userID, cookieID := seedAccount(t, target.store)
			// now 是当前毫秒时间。
			now := time.Now().UnixMilli()
			// 窗口内两条、窗口外一条。
			seedQualityMessage(t, target.store, cookieID, "chat-in", "incoming", "在吗", "unknown", now-2000)
			seedQualityMessage(t, target.store, cookieID, "chat-in", "outgoing", "在的", "ai", now-1000)
			seedQualityMessage(t, target.store, cookieID, "chat-old", "incoming", "很久以前", "unknown", now-30*24*3600*1000)

			// rows、err 是窗口内的消息与失败原因。
			rows, err := target.store.QualitySessions.LoadMessages(ctx, userID, "", now-7*24*3600*1000)
			if err != nil {
				t.Fatalf("加载消息: %v", err)
			}
			if len(rows) != 2 {
				t.Fatalf("时间窗过滤不符: %d", len(rows))
			}
			if rows[0].ChatID != "chat-in" || rows[0].SentAtMillis > rows[1].SentAtMillis {
				t.Fatalf("排序不符: %+v", rows)
			}
			if rows[1].Source != "ai" {
				t.Fatalf("来源读取不符: %+v", rows[1])
			}

			// 账号过滤：不存在的账号返回空。
			none, err := target.store.QualitySessions.LoadMessages(ctx, userID, "other-account", now-7*24*3600*1000)
			if err != nil || len(none) != 0 {
				t.Fatalf("账号过滤不符: n=%d err=%v", len(none), err)
			}
			// 归属隔离：其他用户看不到任何消息。
			foreign, err := target.store.QualitySessions.LoadMessages(ctx, userID+1000, "", now-7*24*3600*1000)
			if err != nil || len(foreign) != 0 {
				t.Fatalf("归属隔离不符: n=%d err=%v", len(foreign), err)
			}

			// 单会话明细：limit 取最近 N 条且按时间升序。
			detail, err := target.store.QualitySessions.LoadChatMessages(ctx, userID, cookieID, "chat-in", 1)
			if err != nil {
				t.Fatalf("加载明细: %v", err)
			}
			if len(detail) != 1 || detail[0].Content != "在的" {
				t.Fatalf("明细 limit 不符: %+v", detail)
			}
			// 归属不符的账号不得读到该会话。
			foreignDetail, err := target.store.QualitySessions.LoadChatMessages(ctx, userID+1000, cookieID, "chat-in", 10)
			if err != nil || len(foreignDetail) != 0 {
				t.Fatalf("明细归属隔离不符: n=%d err=%v", len(foreignDetail), err)
			}
		})
	}
}
