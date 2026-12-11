package evalexport

import (
	"context"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"xianyu-go/internal/db"
)

const (
	// intervalEnv 是导出周期的小时数环境变量名。
	intervalEnv = "XIANYU_EVALEXPORT_INTERVAL_HOURS"
	// outDirEnv 是导出目录的环境变量名。
	outDirEnv = "XIANYU_EVALEXPORT_DIR"
	// defaultIntervalHours 是未配置时的默认周期：一周一次。样本按周刷新足以支撑回归线。
	defaultIntervalHours = 168
	// defaultOutDir 是默认输出目录；`/data/` 已被 .gitignore 覆盖，产物不会入库。
	defaultOutDir = "data/evalexport"
	// defaultSessionLimit 是单次导出的会话数上限，控制报告体积。
	defaultSessionLimit = 200
	// scheduledExportTimeout 是单次导出允许的最长耗时，避免拖死调度循环。
	scheduledExportTimeout = 10 * time.Minute
)

// Scheduler 按固定周期执行样本导出。
//
// 并发与生命周期（AGENTS 1.6）：
//   - 归属：由组合根登记为生命周期组件，StartFunc 启 goroutine、CloseFunc 等待退出。
//   - 取消：Run 持有共享生命周期 ctx，取消即停止循环并关闭 done。
//   - 等待：WaitContext 在 done 关闭前阻塞，关闭流程据此 Join。
//   - 失败语义：导出失败只记日志并等下一个周期，不向上抛错终止进程。
type Scheduler struct {
	// store 是导出使用的只读存储；构造函数保证非 nil。
	store *db.Store
	// logger 记录每轮导出结果，不含凭证内容。
	logger *slog.Logger
	// interval 是导出周期，构造期固化。
	interval time.Duration
	// outDir 是产物目录。
	outDir string
	// limit 是单次导出的会话数上限。
	limit int
	// runOnce 保证一个 Scheduler 只启动一个由 ctx 管理的循环。
	runOnce sync.Once
	// done 在循环退出后关闭，供关闭流程等待 goroutine 收束。
	done chan struct{}
}

// NewScheduler 构造周期导出器；store 为 nil 或周期配置为 0 时返回 nil，表示显式关闭。
func NewScheduler(store *db.Store, logger *slog.Logger) *Scheduler {
	// hours 是本次生效的周期小时数，0 表示关闭。
	hours := resolveIntervalHours()
	if store == nil || hours <= 0 {
		return nil
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Scheduler{
		store:    store,
		logger:   logger,
		interval: time.Duration(hours) * time.Hour,
		outDir:   resolveOutDir(),
		limit:    defaultSessionLimit,
		done:     make(chan struct{}),
	}
}

// resolveIntervalHours 读取周期配置：默认一周，0 保留为关闭，非法或负值回落默认。
func resolveIntervalHours() int {
	// raw 是环境变量原文。
	raw := strings.TrimSpace(os.Getenv(intervalEnv))
	if raw == "" {
		return defaultIntervalHours
	}
	// hours 是解析后的小时数；parseErr 表示不是合法整数。
	hours, parseErr := strconv.Atoi(raw)
	if parseErr != nil || hours < 0 {
		return defaultIntervalHours
	}
	return hours
}

// resolveOutDir 读取输出目录配置，空值回落默认目录。
func resolveOutDir() string {
	// dir 是环境变量里的目录。
	dir := strings.TrimSpace(os.Getenv(outDirEnv))
	if dir == "" {
		return defaultOutDir
	}
	return dir
}

// Run 阻塞执行周期导出，直到 ctx 取消。
// 先等满一个周期再导出：避免启动期与迁移、自检、首次同步叠加抢占数据库。
func (s *Scheduler) Run(ctx context.Context) {
	s.runOnce.Do(func() {
		defer close(s.done)
		for {
			if !sleepUntilNextCycle(ctx, s.interval) {
				return
			}
			s.exportOnce(ctx)
		}
	})
}

// exportOnce 执行一轮导出；失败只记日志，不影响后续周期。
func (s *Scheduler) exportOnce(ctx context.Context) {
	// exportCtx、cancel 是本轮导出的独立超时预算。
	exportCtx, cancel := context.WithTimeout(ctx, scheduledExportTimeout)
	defer cancel()
	// summary、err 是本轮导出结果与失败原因。
	summary, err := Export(exportCtx, s.store, Options{OutDir: s.outDir, Limit: s.limit, DSNLabel: "运行中实例"})
	if err != nil {
		s.logger.Warn("周期导出样本失败", "err", err, "out_dir", s.outDir)
		return
	}
	if summary.Sessions == 0 {
		s.logger.Info("周期导出样本：库内暂无可导出会话", "out_dir", s.outDir)
		return
	}
	s.logger.Info("周期导出样本完成", "sessions", summary.Sessions,
		"report", summary.ReportPath, "samples", summary.SamplesPath)
}

// WaitContext 在循环退出前阻塞，供生命周期关闭流程 Join；ctx 先到期时返回其错误。
func (s *Scheduler) WaitContext(ctx context.Context) error {
	select {
	case <-s.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// sleepUntilNextCycle 等待一个周期；返回 false 表示 ctx 已取消、循环应退出。
func sleepUntilNextCycle(ctx context.Context, interval time.Duration) bool {
	// timer 是本周期的计时器，提前退出时由 defer 回收。
	timer := time.NewTimer(interval)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
