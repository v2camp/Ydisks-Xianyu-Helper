// ops_turn_log_test.go 验证运营回合埋点的写入、倒序读取与用户隔离。

package db

import (
	"context"
	"path/filepath"
	"testing"

	opschatapp "xianyu-go/internal/application/opschat"
)

// newOpsTurnLogTestStore 构造已完成迁移的 SQLite 回合埋点仓储。
func newOpsTurnLogTestStore(t *testing.T) *OpsTurnLogStore {
	t.Helper()
	// database、dialect、err 是打开的测试连接池、方言与失败原因。
	database, dialect, err := Open(context.Background(), filepath.Join(t.TempDir(), "ops-turn-log.db"))
	if err != nil {
		t.Fatalf("打开测试库失败: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	return &OpsTurnLogStore{DB: database, Dialect: dialect}
}

// TestOpsTurnLogAppendAndList 验证回合埋点可写入并按用户倒序读回。
func TestOpsTurnLogAppendAndList(t *testing.T) {
	// store 是本次测试使用的 SQLite 埋点仓储。
	store := newOpsTurnLogTestStore(t)
	// ctx 是测试用例统一的上下文。
	ctx := context.Background()
	// err 是本次调用的失败原因。
	if err := store.AppendTurnLog(ctx, opschatapp.TurnLogEntry{
		UserID: 7, ThreadID: 42, Status: "failed",
		ErrorKind: opschatapp.TurnErrorBudgetExhausted, RoundsUsed: 4, ToolCalls: 6,
		DurationMS: 61000, CreatedAt: 1700000000000,
	}); err != nil {
		t.Fatalf("AppendTurnLog: %v", err)
	}
	// rows 是读回的埋点列表。
	rows, err := store.ListTurnLogs(ctx, 7, 10)
	if err != nil {
		t.Fatalf("ListTurnLogs: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(rows))
	}
	if rows[0].ErrorKind != opschatapp.TurnErrorBudgetExhausted || rows[0].DurationMS != 61000 || rows[0].ToolCalls != 6 {
		t.Fatalf("row = %+v", rows[0])
	}
}

// TestOpsTurnLogOrdersByCreatedAtDesc 验证多条埋点按创建时间倒序返回。
func TestOpsTurnLogOrdersByCreatedAtDesc(t *testing.T) {
	// store 是本次测试使用的 SQLite 埋点仓储。
	store := newOpsTurnLogTestStore(t)
	// ctx 是测试用例统一的上下文。
	ctx := context.Background()
	// createdAt 是按顺序写入的时间戳。
	for _, createdAt := range []int64{1000, 3000, 2000} {
		// err 是本次调用的失败原因。
		if err := store.AppendTurnLog(ctx, opschatapp.TurnLogEntry{
			UserID: 7, ThreadID: 42, Status: "completed", CreatedAt: createdAt,
		}); err != nil {
			t.Fatalf("AppendTurnLog: %v", err)
		}
	}
	// rows 是读回的埋点列表。
	rows, err := store.ListTurnLogs(ctx, 7, 10)
	if err != nil {
		t.Fatalf("ListTurnLogs: %v", err)
	}
	// want 是期望的倒序时间戳。
	want := []int64{3000, 2000, 1000}
	if len(rows) != len(want) {
		t.Fatalf("rows = %d, want %d", len(rows), len(want))
	}
	// index 是当前遍历的位置。
	for index, row := range rows {
		if row.CreatedAt != want[index] {
			t.Fatalf("第 %d 条 CreatedAt = %d, want %d", index, row.CreatedAt, want[index])
		}
	}
}

// TestOpsTurnLogIsolatesUsers 验证埋点按用户隔离，不串他人数据。
func TestOpsTurnLogIsolatesUsers(t *testing.T) {
	// store 是本次测试使用的 SQLite 埋点仓储。
	store := newOpsTurnLogTestStore(t)
	// ctx 是测试用例统一的上下文。
	ctx := context.Background()
	// err 是本次调用的失败原因。
	if err := store.AppendTurnLog(ctx, opschatapp.TurnLogEntry{UserID: 7, ThreadID: 42, Status: "completed", CreatedAt: 1000}); err != nil {
		t.Fatalf("AppendTurnLog: %v", err)
	}
	// rows 是另一个用户的读回结果。
	rows, err := store.ListTurnLogs(ctx, 999, 10)
	if err != nil {
		t.Fatalf("ListTurnLogs: %v", err)
	}
	if len(rows) != 0 {
		t.Fatalf("其他用户读到 %d 条埋点", len(rows))
	}
}
