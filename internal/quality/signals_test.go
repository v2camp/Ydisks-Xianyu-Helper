package quality

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"xianyu-go/internal/db"
)

// seedSignalFixtures 建好账号与会话夹具，返回 store 与清理函数。
func seedSignalFixtures(t *testing.T) (*db.Store, func()) {
	t.Helper()
	// d、err 是临时数据库与打开失败原因。
	d, _, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "quality.db"))
	if err != nil {
		t.Fatalf("打开数据库: %v", err)
	}
	// store 是测试仓储。
	store := db.NewStore(d, db.DialectSQLite)
	// ctx 是夹具写入上下文。
	ctx := context.Background()
	// createErr 是创建管理员失败原因。
	if _, createErr := store.Users.Create(ctx, "admin", "a@e.com", "pw"); createErr != nil {
		t.Fatalf("创建管理员: %v", createErr)
	}
	// admin 是管理员用户。
	admin, err := store.Users.GetByUsername(ctx, "admin")
	if err != nil {
		t.Fatalf("读取管理员: %v", err)
	}
	// saveErr 是写入账号失败原因。
	if saveErr := store.Cookies.Save(ctx, "cid", "unb=1", admin.ID); saveErr != nil {
		t.Fatalf("写入账号: %v", saveErr)
	}
	return store, func() { d.Close() }
}

// insertMessage 写入一条会话消息。
func insertMessage(t *testing.T, store *db.Store, chatID, direction, content, source string, sentAt int64) {
	t.Helper()
	// ctx 是写入上下文。
	ctx := context.Background()
	// 会话行必须先存在（外键约束）。
	// err 是会话写入失败原因。
	if _, err := store.DB.ExecContext(ctx,
		`INSERT INTO chat_sessions (cookie_id, chat_id, last_message, last_message_at) VALUES ('cid', ?, ?, ?)
ON CONFLICT (cookie_id, chat_id) DO UPDATE SET last_message = excluded.last_message, last_message_at = excluded.last_message_at`,
		chatID, content, sentAt); err != nil {
		t.Fatalf("写入会话: %v", err)
	}
	// err 是消息写入失败原因。
	if _, err := store.DB.ExecContext(ctx,
		`INSERT INTO chat_messages (cookie_id, chat_id, message_key, direction, message_type, content, sent_at, source)
VALUES ('cid', ?, ?, ?, 'text', ?, ?, ?)`,
		chatID, chatID+"-"+direction+"-"+content, direction, content, sentAt, source); err != nil {
		t.Fatalf("写入消息: %v", err)
	}
}

// TestCollectSignalsPriority 断言主信号优先级与分页。
func TestCollectSignalsPriority(t *testing.T) {
	// store、cleanup 是测试仓储与清理函数。
	store, cleanup := seedSignalFixtures(t)
	defer cleanup()
	// now 是当前毫秒时间。
	now := time.Now().UnixMilli()
	// 会话 a：人工两次回复 → human-correction。
	insertMessage(t, store, "chat-a", "incoming", "能便宜点吗", "unknown", now-5000)
	insertMessage(t, store, "chat-a", "outgoing", "这个给你少 2 元", "manual", now-4000)
	insertMessage(t, store, "chat-a", "outgoing", "仅此一次", "manual", now-3000)
	// 会话 b：反复追问发货且回避 → delivery-deflection。
	insertMessage(t, store, "chat-b", "incoming", "是网盘发货吗", "unknown", now-5000)
	insertMessage(t, store, "chat-b", "outgoing", "以商品详情为准", "ai", now-4000)
	insertMessage(t, store, "chat-b", "incoming", "到底什么网盘", "unknown", now-3000)
	// 会话 c：无信号 → baseline。
	insertMessage(t, store, "chat-c", "incoming", "在吗", "unknown", now-2000)

	// signals、total、err 是查询结果。
	signals, total, err := CollectSignals(context.Background(), store.DB, 1, 7, 1, 20)
	if err != nil {
		t.Fatalf("采集信号: %v", err)
	}
	if total != 3 {
		t.Fatalf("会话数不符: %d", total)
	}
	if signals[0].Verdict != VerdictHumanCorrection {
		t.Fatalf("首条应为人工纠正: %+v", signals[0])
	}
	// 找到 chat-b 与 chat-c 的信号。
	byChat := map[string]Signal{}
	// signal 是当前会话信号。
	for _, signal := range signals {
		byChat[signal.ChatID] = signal
	}
	if byChat["chat-b"].Verdict != VerdictDeliveryDeflection {
		t.Fatalf("chat-b 应为发货回避: %+v", byChat["chat-b"])
	}
	if byChat["chat-c"].Verdict != VerdictBaseline {
		t.Fatalf("chat-c 应为对照: %+v", byChat["chat-c"])
	}
	// 分页：pageSize=2 时第二页只有一条。
	secondPage, secondTotal, err := CollectSignals(context.Background(), store.DB, 1, 7, 2, 2)
	if err != nil || secondTotal != 3 || len(secondPage) != 1 {
		t.Fatalf("分页不符: total=%d len=%d err=%v", secondTotal, len(secondPage), err)
	}
}

// TestCollectSignalsWindowAndOwnership 断言时间窗与归属过滤。
func TestCollectSignalsWindowAndOwnership(t *testing.T) {
	// store、cleanup 是测试仓储与清理函数。
	store, cleanup := seedSignalFixtures(t)
	defer cleanup()
	// now 是当前毫秒时间。
	now := time.Now().UnixMilli()
	// 窗口内与窗口外各一条。
	insertMessage(t, store, "chat-in", "incoming", "在吗", "unknown", now-1000)
	insertMessage(t, store, "chat-out", "incoming", "在吗", "unknown", now-30*24*3600*1000)
	// 窗口 7 天只应看到 chat-in。
	signals, total, err := CollectSignals(context.Background(), store.DB, 1, 7, 1, 20)
	if err != nil || total != 1 || signals[0].ChatID != "chat-in" {
		t.Fatalf("时间窗过滤不符: total=%d signals=%+v err=%v", total, signals, err)
	}
	// 其他用户看不到任何会话。
	otherSignals, otherTotal, err := CollectSignals(context.Background(), store.DB, 999, 7, 1, 20)
	if err != nil || otherTotal != 0 || len(otherSignals) != 0 {
		t.Fatalf("归属过滤不符: total=%d err=%v", otherTotal, err)
	}
}

// TestCollectSignalsSingleDenial 一次明确否定即视为人工纠正，不要求两次人工回复。
func TestCollectSignalsSingleDenial(t *testing.T) {
	// store、cleanup 是测试仓储与清理函数。
	store, cleanup := seedSignalFixtures(t)
	defer cleanup()
	// now 是当前毫秒时间。
	now := time.Now().UnixMilli()
	// 一条买家提问 + 一条商家明确否定。
	insertMessage(t, store, "chat-d", "incoming", "能便宜吗", "unknown", now-2000)
	insertMessage(t, store, "chat-d", "outgoing", "机器人瞎回复，这个 3 元", "manual", now-1000)
	// signals 是采集结果。
	signals, _, err := CollectSignals(context.Background(), store.DB, 1, 7, 1, 20)
	if err != nil || len(signals) != 1 {
		t.Fatalf("采集失败: %+v err=%v", signals, err)
	}
	if signals[0].Verdict != VerdictHumanCorrection {
		t.Fatalf("单次否定应为人工纠正: %+v", signals[0])
	}
}
