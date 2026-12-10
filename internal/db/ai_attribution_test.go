package db

import (
	"context"
	"database/sql"
	"testing"
	"time"
)

// TestAttributionFreshness 验证 7 天窗口与全量统计的区分。
func TestAttributionFreshness(t *testing.T) {
	// database 是本用例使用的 SQLite 连接。
	database, openErr := sql.Open("sqlite", sqliteDSN(t.TempDir()+"/attribution.db"))
	if openErr != nil {
		t.Fatalf("打开内存库失败: %v", openErr)
	}
	defer database.Close()
	// ddl 是两张归因表的最小建表语句，只保留统计所需列。
	ddl := []string{
		`CREATE TABLE ai_decision_log (id INTEGER PRIMARY KEY AUTOINCREMENT, created_at TIMESTAMP)`,
		`CREATE TABLE ai_generation_log (id INTEGER PRIMARY KEY AUTOINCREMENT, created_at TIMESTAMP)`,
	}
	for _, statement := range ddl { // statement 是当前要执行的建表语句。
		if _, err := database.Exec(statement); err != nil {
			t.Fatalf("建表失败: %v", err)
		}
	}
	// now 是统计基准时刻。
	now := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	// seeds 是四行样本：两条窗口内决策、一条窗口外决策、一条窗口内生成。
	seeds := []struct {
		// table 是目标表名。
		table string
		// at 是写入时间。
		at time.Time
	}{
		{table: "ai_decision_log", at: now.Add(-1 * time.Hour)},
		{table: "ai_decision_log", at: now.Add(-6 * 24 * time.Hour)},
		{table: "ai_decision_log", at: now.Add(-10 * 24 * time.Hour)},
		{table: "ai_generation_log", at: now.Add(-2 * 24 * time.Hour)},
	}
	for _, seed := range seeds { // seed 是当前要插入的样本。
		if _, err := database.Exec(`INSERT INTO `+seed.table+` (created_at) VALUES (?)`, seed.at); err != nil {
			t.Fatalf("插入样本失败: %v", err)
		}
	}
	// store 是被测仓储集合。
	store := NewStore(database, DialectSQLite)
	// snapshot 是统计结果。
	snapshot, err := store.AIReply.AttributionFreshness(context.Background(), now)
	if err != nil {
		t.Fatalf("统计新鲜度失败: %v", err)
	}
	if snapshot.DecisionRows7d != 2 || snapshot.DecisionRowsTotal != 3 {
		t.Fatalf("决策表 7 天=%d 全量=%d，期望 2 与 3", snapshot.DecisionRows7d, snapshot.DecisionRowsTotal)
	}
	if snapshot.GenerationRows7d != 1 || snapshot.GenerationRowsTotal != 1 {
		t.Fatalf("生成表 7 天=%d 全量=%d，期望 1 与 1", snapshot.GenerationRows7d, snapshot.GenerationRowsTotal)
	}
}

// TestAttributionFreshnessEmptyTables 验证空表返回零值而不是错误。
func TestAttributionFreshnessEmptyTables(t *testing.T) {
	// database 是本用例使用的 SQLite 连接。
	database, openErr := sql.Open("sqlite", sqliteDSN(t.TempDir()+"/attribution-empty.db"))
	if openErr != nil {
		t.Fatalf("打开内存库失败: %v", openErr)
	}
	defer database.Close()
	// ddl 是两张空表的建表语句。
	ddl := []string{
		`CREATE TABLE ai_decision_log (id INTEGER PRIMARY KEY AUTOINCREMENT, created_at TIMESTAMP)`,
		`CREATE TABLE ai_generation_log (id INTEGER PRIMARY KEY AUTOINCREMENT, created_at TIMESTAMP)`,
	}
	for _, statement := range ddl { // statement 是当前要执行的建表语句。
		if _, err := database.Exec(statement); err != nil {
			t.Fatalf("建表失败: %v", err)
		}
	}
	// store 是被测仓储集合。
	store := NewStore(database, DialectSQLite)
	// snapshot 是统计结果，空表应全为 0。
	snapshot, err := store.AIReply.AttributionFreshness(context.Background(), time.Now().UTC())
	if err != nil {
		t.Fatalf("空表统计不应报错: %v", err)
	}
	if snapshot.DecisionRowsTotal != 0 || snapshot.GenerationRowsTotal != 0 {
		t.Fatalf("空表统计应为 0，实际 %+v", snapshot)
	}
}
