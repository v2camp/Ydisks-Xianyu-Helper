package engine

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"xianyu-go/internal/db"
)

// attributionProbeIntervalEnv 是归因断流探针的周期环境变量名（小时）。
const attributionProbeIntervalEnv = "XIANYU_ATTRIBUTION_PROBE_INTERVAL_HOURS"

// defaultAttributionProbeIntervalHours 是默认探测周期：一天一次。
// 归因表按 30 天保留，一天一次足够在断流一周内发现。
const defaultAttributionProbeIntervalHours = 24

// AttributionProbe 周期检查两张归因表是否仍有新行，把「埋点断了没人知道」变成告警。
//
// 并发与生命周期（AGENTS 1.6）：
//   - 归属：由组合根登记为生命周期组件，StartFunc 起 goroutine、CloseFunc 等待退出。
//   - 取消：Run 持有共享生命周期 ctx，取消即停止循环并关闭 done。
//   - 等待：WaitContext 在 done 关闭前阻塞，关闭流程据此 Join。
//   - 失败语义：查询失败只记告警，绝不阻塞业务循环。
type AttributionProbe struct {
	// store 是只读查询边界；为 nil 时探针视为未装配。
	store *db.Store
	// interval 是探测周期，构造期固化。
	interval time.Duration
	// logger 记录探测结论；不含任何消息原文。
	logger *slog.Logger
	// runOnce 保证只启动一个由 ctx 管理的循环。
	runOnce sync.Once
	// done 在循环退出后关闭，供关闭流程等待。
	done chan struct{}
}

// NewAttributionProbe 构造归因断流探针；store 为 nil 或周期为 0 时返回 nil。
// 周期从 XIANYU_ATTRIBUTION_PROBE_INTERVAL_HOURS 读取：0 表示关闭，负值与非法值回落默认。
func NewAttributionProbe(store *db.Store, logger *slog.Logger) *AttributionProbe {
	// hours 是本次生效的周期小时数，0 表示关闭。
	hours := resolveAttributionProbeIntervalHours()
	if store == nil || hours <= 0 {
		return nil
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &AttributionProbe{
		store:    store,
		interval: time.Duration(hours) * time.Hour,
		logger:   logger,
		done:     make(chan struct{}),
	}
}

// resolveAttributionProbeIntervalHours 读取探测周期：默认一天，0 保留为关闭，非法与负值回落默认。
func resolveAttributionProbeIntervalHours() int {
	// raw 是环境变量原文。
	raw := strings.TrimSpace(os.Getenv(attributionProbeIntervalEnv))
	if raw == "" {
		return defaultAttributionProbeIntervalHours
	}
	// hours 是解析后的小时数；parseErr 表示不是合法整数。
	hours, parseErr := strconv.Atoi(raw)
	if parseErr != nil || hours < 0 {
		return defaultAttributionProbeIntervalHours
	}
	return hours
}

// evaluateAttributionFreshness 按新鲜度快照判定是否断流。
// 两张表都无新行才算断流；单表为空只提示，避免把「某种回答来源暂时没流量」误报成故障。
func evaluateAttributionFreshness(in db.AttributionFreshness) (bool, string) {
	if in.DecisionRows7d == 0 && in.GenerationRows7d == 0 {
		return true, "两张归因表近 7 天都没有新行"
	}
	if in.DecisionRows7d == 0 {
		return false, "ai_decision_log 近 7 天没有新行"
	}
	if in.GenerationRows7d == 0 {
		return false, "ai_generation_log 近 7 天没有新行"
	}
	return false, ""
}

// Run 阻塞执行周期探测，直到 ctx 取消。
// 先等满一个周期再探测：避免启动期与迁移、自检叠加抢数据库。
func (p *AttributionProbe) Run(ctx context.Context) {
	p.runOnce.Do(func() {
		defer close(p.done)
		for {
			if !sleepUntilNextAttributionProbe(ctx, p.interval) {
				return
			}
			p.check(ctx)
		}
	})
}

// check 执行一次探测并记录结论。
func (p *AttributionProbe) check(ctx context.Context) {
	// snapshot、err 是本轮新鲜度快照与查询失败原因。
	snapshot, err := p.store.AIReply.AttributionFreshness(ctx, time.Now())
	if err != nil {
		p.logger.Warn("归因表新鲜度查询失败", "err", err)
		return
	}
	// stale、reason 是断流结论与说明。
	stale, reason := evaluateAttributionFreshness(snapshot)
	if stale {
		p.logger.Warn("归因表断流", "reason", reason,
			"decision_rows_7d", snapshot.DecisionRows7d,
			"generation_rows_7d", snapshot.GenerationRows7d,
			"decision_rows_total", snapshot.DecisionRowsTotal,
			"generation_rows_total", snapshot.GenerationRowsTotal)
		return
	}
	if reason != "" {
		p.logger.Info("归因表单表无新行", "reason", reason,
			"decision_rows_7d", snapshot.DecisionRows7d,
			"generation_rows_7d", snapshot.GenerationRows7d)
	}
}

// WaitContext 在循环退出前阻塞，供生命周期关闭流程 Join；探针未装配时立即返回。
func (p *AttributionProbe) WaitContext(ctx context.Context) error {
	if p == nil || p.done == nil {
		return nil
	}
	if ctx == nil {
		return errors.New("等待归因断流探针需要关闭 Context")
	}
	select {
	case <-p.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// sleepUntilNextAttributionProbe 等待一个探测周期；返回 false 表示 ctx 已取消。
func sleepUntilNextAttributionProbe(ctx context.Context, interval time.Duration) bool {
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
