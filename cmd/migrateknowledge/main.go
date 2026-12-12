// migrateknowledge 把旧语料配置（ai_knowledge_config 的 FAQ）一次性迁入知识条目表。
//
// 用法：
//
//	go run ./cmd/migrateknowledge <database-url> [--dry-run]
//
// 迁移是幂等的：重复执行不会产生重复条目；未配置旧语料的用户新增 0 条。
// 本命令只写 knowledge_entries，不改动旧配置本身；回滚只需删除新增条目。
// 注意：连接串打开时会执行既有 goose 迁移，仅在升级窗口对目标库使用。
package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"xianyu-go/internal/db"
	"xianyu-go/internal/engine"
	"xianyu-go/internal/logsafe"
)

// main 是迁移命令入口；参数与运行错误统一以退出码表达。
func main() {
	// args 是去掉程序名后的命令行参数。
	args := os.Args[1:]
	if len(args) == 0 {
		fmt.Println("用法: migrateknowledge <database-url> [--dry-run]")
		os.Exit(1)
	}
	// dryRun 表示只统计可迁移条数而不写入。
	dryRun := false
	// url 是目标数据库连接串。
	url := ""
	// arg 是当前遍历到的参数。
	for _, arg := range args {
		if strings.TrimSpace(arg) == "--dry-run" {
			dryRun = true
			continue
		}
		if url == "" {
			url = arg
		}
	}
	if url == "" {
		fmt.Println("缺少数据库连接串")
		os.Exit(1)
	}
	// ctx、cancel 是本次迁移的总预算。
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	// database、dialect、err 是数据库连接、方言与失败原因。
	database, dialect, err := db.Open(ctx, url)
	if err != nil {
		fmt.Printf("打开数据库失败: %s\n", logsafe.Error(err))
		os.Exit(1)
	}
	defer database.Close()
	// store 是本次迁移使用的仓储集合。
	store := db.NewStore(database, dialect)
	// users 是待迁移用户列表。
	users, err := store.Admin.ListUsers(ctx)
	if err != nil {
		fmt.Printf("读取用户列表失败: %s\n", logsafe.Error(err))
		os.Exit(1)
	}
	if dryRun {
		fmt.Printf("dry-run：将检查 %d 个用户的旧语料，不写入任何数据\n", len(users))
	}
	// total 是本次新增条目总数。
	total := 0
	// user 是当前待迁移用户。
	for _, user := range users {
		if dryRun {
			continue
		}
		// created、migrateErr 是该用户新增条数与失败原因。
		created, migrateErr := engine.MigrateLegacyFAQ(ctx, store, user.ID)
		if migrateErr != nil {
			fmt.Printf("用户 %d 迁移失败: %s\n", user.ID, logsafe.Error(migrateErr))
			os.Exit(1)
		}
		if created > 0 {
			fmt.Printf("用户 %d 新增 %d 条知识条目\n", user.ID, created)
		}
		total += created
	}
	if dryRun {
		fmt.Println("dry-run 完成，未写入数据")
		return
	}
	fmt.Printf("迁移完成，共新增 %d 条知识条目\n", total)
}
