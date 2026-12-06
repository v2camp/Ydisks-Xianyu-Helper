package db

import (
	"context"
	"path/filepath"
	"testing"
)

// newOpsThreadTestStore 构造已完成迁移的 SQLite 测试仓储。
func newOpsThreadTestStore(t *testing.T) *OpsThreadStore {
	t.Helper()
	// database、dialect、err 是打开的测试连接池、方言与失败原因。
	database, dialect, err := Open(context.Background(), filepath.Join(t.TempDir(), "ops-threads.db"))
	if err != nil {
		t.Fatalf("打开测试库失败: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	return &OpsThreadStore{DB: database, Dialect: dialect}
}

// TestOpsThreadGetOrCreateAndAppend 验证同日线程复用、跨日新建与消息摘要推进。
func TestOpsThreadGetOrCreateAndAppend(t *testing.T) {
	// store 是本次测试使用的 SQLite 线程仓储。
	store := newOpsThreadTestStore(t)
	// ctx 是测试用例统一的上下文。
	ctx := context.Background()
	// first、err 是首次创建的今日线程与失败原因。
	first, err := store.GetOrCreateThread(ctx, 7, "2026-12-06", 1000)
	if err != nil {
		t.Fatalf("创建今日线程失败: %v", err)
	}
	// again、err 是同一天再次读取的线程与失败原因。
	again, err := store.GetOrCreateThread(ctx, 7, "2026-12-06", 2000)
	if err != nil || again.ID != first.ID {
		t.Fatalf("同日线程应复用: first=%d again=%d err=%v", first.ID, again.ID, err)
	}
	// message、updated、err 是追加的消息、推进后的线程与失败原因。
	message, updated, err := store.AppendMessage(ctx, OpsThreadMessage{
		ThreadID: first.ID, Actor: "admin", SourceChannel: "web", Direction: "inbound", Content: "你好", Status: "sent",
	}, 3000)
	if err != nil {
		t.Fatalf("追加消息失败: %v", err)
	}
	if message.ID <= 0 || updated.LastMessageAt != 3000 || updated.LastMessagePreview != "你好" {
		t.Fatalf("消息或摘要未推进: message=%+v thread=%+v", message, updated)
	}
	// nextDay、err 是跨日创建的线程与失败原因。
	nextDay, err := store.GetOrCreateThread(ctx, 7, "2026-12-07", 4000)
	if err != nil || nextDay.ID == first.ID {
		t.Fatalf("跨日应新建线程: first=%d next=%d err=%v", first.ID, nextDay.ID, err)
	}
}

// TestOpsThreadListMessagesEnforcesOwnership 验证跨用户读取线程时返回不存在。
func TestOpsThreadListMessagesEnforcesOwnership(t *testing.T) {
	// store 是本次测试使用的 SQLite 线程仓储。
	store := newOpsThreadTestStore(t)
	// ctx 是测试用例统一的上下文。
	ctx := context.Background()
	// thread、err 是创建的线程与失败原因。
	thread, err := store.GetOrCreateThread(ctx, 7, "2026-12-06", 1000)
	if err != nil {
		t.Fatalf("创建线程失败: %v", err)
	}
	// ownershipErr 是跨用户读取线程的预期失败原因。
	if _, ownershipErr := store.GetThread(ctx, 8, thread.ID); ownershipErr == nil {
		t.Fatalf("跨用户读取线程应失败")
	}
	// messagesErr 是跨用户读取消息的预期失败原因。
	if _, messagesErr := store.ListMessages(ctx, 8, thread.ID, 0, 20); messagesErr == nil {
		t.Fatalf("跨用户读取消息应失败")
	}
}
