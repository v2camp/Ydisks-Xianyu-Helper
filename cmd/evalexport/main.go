// evalexport 只读导出客服 Agent 与自动发货的事故样本全记录，供离线评测建设样本库。
//
// 用法：
//
//	go run ./cmd/evalexport -dsn "postgres://user:pass@host:5432/db?sslmode=disable" -out /tmp/evalexport
//	go run ./cmd/evalexport -dsn "sqlite://data/xianyu_data.db" -out /tmp/evalexport
//
// 输出两个文件：
//   - report.md：人类可读的逐会话全记录，含按生产链路重建的系统提示
//   - samples.jsonl：结构化样本，账号与会话标识已哈希，供后续评测 runner 消费
//
// 本命令只读：不写业务表、不调用模型、不修改任何生产数据。
// 连接串中的凭证与查询参数经 logsafe 收敛后再打印。
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"xianyu-go/internal/db"
	"xianyu-go/internal/evalexport"
	"xianyu-go/internal/logsafe"
)

// exportTimeout 是单次命令行的导出总超时，避免在慢查询上无限等待。
const exportTimeout = 120 * time.Second

// main 是导出 CLI 的进程入口，只做参数解析与一次导出调用。
func main() {
	// dsn 是数据库连接串，需带 scheme（postgres:// 或 sqlite://）。
	// 命令行未给时回落到环境变量 EVALEXPORT_DSN，便于用 --env-file 传递而不让凭证进入进程参数。
	dsn := flag.String("dsn", "", "数据库连接串，如 postgres://user:pass@host:5432/db?sslmode=disable")
	// outDir 是导出物目录；不存在时自动创建。
	outDir := flag.String("out", "/tmp/evalexport", "输出目录")
	// limit 是单个导出的会话数上限，用于控制报告体积。
	limit := flag.Int("limit", 50, "最多导出的会话数")
	flag.Parse()

	// effectiveDSN 是最终生效的连接串：命令行优先，其次环境变量。
	effectiveDSN := strings.TrimSpace(*dsn)
	if effectiveDSN == "" {
		effectiveDSN = strings.TrimSpace(os.Getenv("EVALEXPORT_DSN"))
	}
	if effectiveDSN == "" {
		fmt.Println("用法: evalexport -dsn <database-url> [-out <dir>] [-limit <n>]")
		os.Exit(2)
	}
	// err 是导出主流程的失败原因；非 nil 时打印脱敏文本并按非零码退出。
	if err := runOnce(effectiveDSN, *outDir, *limit); err != nil {
		fmt.Printf("导出失败: %s\n", logsafe.Error(err))
		os.Exit(1)
	}
}

// runOnce 打开只读连接、构造存储并执行一次导出，最后打印摘要。
// dsn 是连接串，outDir 是输出目录，limit 是会话数上限。
func runOnce(dsn, outDir string, limit int) error {
	// ctx 是本命令的总超时上下文。
	ctx, cancel := context.WithTimeout(context.Background(), exportTimeout)
	defer cancel()

	fmt.Printf("连接 %s ...\n", evalexport.MaskDSN(dsn))
	// database、dialect、err 是打开的连接池、方言与失败原因。
	// 使用只读打开：本工具不得在生产库上触发迁移。
	database, dialect, err := db.OpenReadOnly(ctx, dsn)
	if err != nil {
		return fmt.Errorf("打开数据库失败: %w", err)
	}
	defer database.Close()

	// summary 是本次导出的结果摘要。
	summary, exportErr := evalexport.Export(ctx, db.NewStore(database, dialect), evalexport.Options{
		OutDir:   outDir,
		Limit:    limit,
		DSNLabel: evalexport.MaskDSN(dsn),
	})
	if exportErr != nil {
		return exportErr
	}
	if summary.Sessions == 0 {
		fmt.Println("未发现可导出的会话：该库既无 AI 对话记录，也无自动化失败记录。")
		return nil
	}
	fmt.Printf("导出 %d 个会话\n", summary.Sessions)
	fmt.Printf("报告: %s\n样本: %s\n", summary.ReportPath, summary.SamplesPath)
	return nil
}
