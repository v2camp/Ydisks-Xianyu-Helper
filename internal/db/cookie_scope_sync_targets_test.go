package db

import (
	"context"
	"database/sql"
	"testing"
)

// TestListEnabledSyncTargetsFiltersDisabled 验证只返回启用账号，且不包含任何凭证字段。
func TestListEnabledSyncTargetsFiltersDisabled(t *testing.T) {
	// database 是本用例使用的内存 SQLite 连接。
	database, openErr := sql.Open("sqlite", sqliteDSN(t.TempDir()+"/sync-targets.db"))
	if openErr != nil {
		t.Fatalf("打开内存库失败: %v", openErr)
	}
	defer database.Close()
	// ddl 是建表语句：cookies 需要 id 与 user_id，cookie_status 只用于启用状态过滤。
	ddl := []string{
		`CREATE TABLE cookies (id TEXT PRIMARY KEY, user_id INTEGER NOT NULL, value TEXT NOT NULL)`,
		`CREATE TABLE cookie_status (cookie_id TEXT PRIMARY KEY, enabled INTEGER NOT NULL)`,
	}
	for _, statement := range ddl { // statement 是当前要执行的建表语句。
		if _, err := database.Exec(statement); err != nil {
			t.Fatalf("建表失败: %v", err)
		}
	}
	// 插入三行：启用账号、显式禁用账号、没有状态行（按 COALESCE 视为启用）。
	seeds := []string{
		`INSERT INTO cookies (id, user_id, value) VALUES ('acc-on', 7, 'cipher')`,
		`INSERT INTO cookies (id, user_id, value) VALUES ('acc-off', 7, 'cipher')`,
		`INSERT INTO cookies (id, user_id, value) VALUES ('acc-unset', 8, 'cipher')`,
		`INSERT INTO cookie_status (cookie_id, enabled) VALUES ('acc-on', 1)`,
		`INSERT INTO cookie_status (cookie_id, enabled) VALUES ('acc-off', 0)`,
	}
	for _, statement := range seeds { // statement 是当前要执行的插入语句。
		if _, err := database.Exec(statement); err != nil {
			t.Fatalf("插入数据失败: %v", err)
		}
	}
	// store 是被测仓储集合。
	store := NewStore(database, DialectSQLite)
	// targets 是查询结果。
	targets, err := store.Cookies.ListEnabledSyncTargets(context.Background())
	if err != nil {
		t.Fatalf("查询同步目标失败: %v", err)
	}
	if len(targets) != 2 {
		t.Fatalf("目标数=%d，期望 2（启用与无状态行）", len(targets))
	}
	// byID 把结果按账号标识索引，便于断言归属。
	byID := make(map[string]int64, len(targets))
	for _, target := range targets { // target 是当前查询到的同步目标。
		byID[target.CookieID] = target.UserID
	}
	// exists 表示禁用账号是否意外出现在结果里。
	if _, exists := byID["acc-off"]; exists {
		t.Fatal("禁用账号不应出现在同步目标里")
	}
	if byID["acc-on"] != 7 || byID["acc-unset"] != 8 {
		t.Fatalf("归属解析错误: %+v", byID)
	}
}
