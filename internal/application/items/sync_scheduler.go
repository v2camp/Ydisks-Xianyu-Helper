package items

import (
	"context"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// syncIntervalEnv 是商品周期同步的小时数环境变量名。
const syncIntervalEnv = "XIANYU_ITEM_SYNC_INTERVAL_HOURS"

// defaultSyncIntervalHours 是未配置时的默认同步周期：一天一次。
// 同步是全量拉取，过密会触发平台限流；一天足够覆盖改价与下架。
const defaultSyncIntervalHours = 24

// SyncTarget 是周期同步的目标账号视图：只含归属与账号标识，不含任何凭证。
type SyncTarget struct {
	// UserID 是账号所属的本地用户 ID，同步用例按它限定数据范围。
	UserID int64
	// CookieID 是闲鱼账号的稳定标识。
	CookieID string
}

// SyncSchedulerPort 是调度器所需的最小依赖：列出启用账号并执行一次全量同步。
// 由组合根用 db 仓储与 SyncService 装配；items 包因此不直接依赖存储层。
type SyncSchedulerPort interface {
	// ListSyncTargets 返回本轮需要同步的账号目标。
	ListSyncTargets(ctx context.Context) ([]SyncTarget, error)
	// SyncAll 对单个账号执行全量同步，返回同步结果摘要。
	SyncAll(ctx context.Context, query SyncQuery) (SyncAllResult, error)
}

// SyncScheduler 按固定周期对所有启用账号执行商品全量同步。
//
// 并发与生命周期（AGENTS 1.6）：
//   - 归属：由组合根登记为生命周期组件，StartFunc 启 goroutine、CloseFunc 等待退出。
//   - 取消：Run 持有共享生命周期 ctx，取消即停止循环并关闭 done。
//   - 等待：WaitContext 在 done 关闭前阻塞，关闭流程据此 Join。
//   - 失败语义：单账号失败只记日志并继续下一个；本轮不重试该账号，避免触发平台风控。
type SyncScheduler struct {
	// port 是同步目标与执行能力的注入依赖。
	port SyncSchedulerPort
	// logger 记录每轮同步结果，不含凭证内容。
	logger *slog.Logger
	// interval 是同步周期，构造期固化。
	interval time.Duration
	// runOnce 保证一个调度器只启动一个由 ctx 管理的循环。
	runOnce sync.Once
	// done 在循环退出后关闭，供关闭流程等待 goroutine 收束。
	done chan struct{}
}

// NewSyncScheduler 构造周期同步器；port 为 nil 或周期配置为 0 时返回 nil，表示显式关闭。
func NewSyncScheduler(port SyncSchedulerPort, logger *slog.Logger) *SyncScheduler {
	// hours 是本次生效的周期小时数，0 表示关闭。
	hours := resolveSyncIntervalHours()
	if port == nil || hours <= 0 {
		return nil
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &SyncScheduler{
		port:     port,
		logger:   logger,
		interval: time.Duration(hours) * time.Hour,
		done:     make(chan struct{}),
	}
}

// resolveSyncIntervalHours 读取周期配置：默认一天，0 保留为关闭，非法或负值回落默认。
func resolveSyncIntervalHours() int {
	// raw 是环境变量原文。
	raw := strings.TrimSpace(os.Getenv(syncIntervalEnv))
	if raw == "" {
		return defaultSyncIntervalHours
	}
	// hours 是解析后的小时数；parseErr 表示不是合法整数。
	hours, parseErr := strconv.Atoi(raw)
	if parseErr != nil || hours < 0 {
		return defaultSyncIntervalHours
	}
	return hours
}

// Run 阻塞执行周期同步，直到 ctx 取消。
// 先等满一个周期再同步：避免启动期与迁移、自检、商品首次加载叠加抢占平台配额。
func (s *SyncScheduler) Run(ctx context.Context) {
	s.runOnce.Do(func() {
		defer close(s.done)
		for {
			if !sleepUntilNextSync(ctx, s.interval) {
				return
			}
			s.syncOnce(ctx)
		}
	})
}

// syncOnce 执行一轮同步：逐账号全量拉取，单账号失败不影响后续账号。
func (s *SyncScheduler) syncOnce(ctx context.Context) {
	// targets 是本轮的同步目标。
	targets, err := s.port.ListSyncTargets(ctx)
	if err != nil {
		s.logger.Warn("列举商品同步目标失败，跳过本轮", "err", err)
		return
	}
	// synced 是本轮成功的账号数；failed 是失败账号数。
	synced, failed := 0, 0
	for _, target := range targets { // target 是当前需要同步的账号。
		// result、syncErr 是该账号的同步结果与失败原因。
		result, syncErr := s.port.SyncAll(ctx, SyncQuery{UserID: target.UserID, CookieID: target.CookieID})
		if syncErr != nil {
			failed++
			s.logger.Warn("商品同步失败，本轮不再重试该账号", "account", target.CookieID, "err", syncErr)
			continue
		}
		synced++
		s.logger.Info("商品同步完成", "account", target.CookieID,
			"total", result.TotalCount, "saved", result.SavedCount, "deleted", result.DeletedCount)
	}
	s.logger.Info("商品同步轮次结束", "targets", len(targets), "synced", synced, "failed", failed)
}

// WaitContext 在循环退出前阻塞，供生命周期关闭流程 Join；ctx 先到期时返回其错误。
func (s *SyncScheduler) WaitContext(ctx context.Context) error {
	select {
	case <-s.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// sleepUntilNextSync 等待一个同步周期；返回 false 表示 ctx 已取消、循环应退出。
func sleepUntilNextSync(ctx context.Context, interval time.Duration) bool {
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
