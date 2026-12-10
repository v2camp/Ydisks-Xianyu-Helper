package items

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"
)

// fakeSyncPort 是调度器的测试替身，记录每次同步的账号并可按需失败。
type fakeSyncPort struct {
	// mu 保护下面的记录字段，避免调度循环与断言并发访问。
	mu sync.Mutex
	// targets 是本轮返回的同步目标。
	targets []SyncTarget
	// listErr 是列举目标时的固定失败原因。
	listErr error
	// failFor 是需要模拟同步失败的账号标识。
	failFor string
	// called 记录实际被同步的账号标识，按调用顺序。
	called []string
}

// ListSyncTargets 返回预设目标或固定错误。
func (f *fakeSyncPort) ListSyncTargets(context.Context) ([]SyncTarget, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.targets, nil
}

// SyncAll 记录被同步的账号，并按 failFor 模拟失败。
func (f *fakeSyncPort) SyncAll(_ context.Context, query SyncQuery) (SyncAllResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.called = append(f.called, query.CookieID)
	if query.CookieID == f.failFor {
		return SyncAllResult{}, errors.New("platform rejected")
	}
	return SyncAllResult{TotalCount: 3, SavedCount: 3}, nil
}

// TestSyncOnceIteratesAllTargetsAndIsolatesFailures 验证逐账号同步，单账号失败不影响后续。
func TestSyncOnceIteratesAllTargetsAndIsolatesFailures(t *testing.T) {
	// port 是第一个账号失败、第二个账号成功的替身。
	port := &fakeSyncPort{
		targets: []SyncTarget{{UserID: 1, CookieID: "acc1"}, {UserID: 1, CookieID: "acc2"}},
		failFor: "acc1",
	}
	// scheduler 直接构造，跳过周期等待，只测单轮行为。
	scheduler := &SyncScheduler{port: port, logger: slog.New(slog.DiscardHandler), interval: time.Hour, done: make(chan struct{})}
	scheduler.syncOnce(context.Background())
	if len(port.called) != 2 {
		t.Fatalf("同步账号数=%d，期望 2（失败账号后仍继续）", len(port.called))
	}
	if port.called[0] != "acc1" || port.called[1] != "acc2" {
		t.Fatalf("同步顺序错误: %v", port.called)
	}
}

// TestSyncOnceSkipsRoundWhenTargetListFails 验证列举目标失败时跳过本轮而不是 panic。
func TestSyncOnceSkipsRoundWhenTargetListFails(t *testing.T) {
	// port 在列举阶段固定失败。
	port := &fakeSyncPort{listErr: errors.New("db down")}
	// scheduler 直接构造，只测列举失败分支。
	scheduler := &SyncScheduler{port: port, logger: slog.New(slog.DiscardHandler), interval: time.Hour, done: make(chan struct{})}
	scheduler.syncOnce(context.Background())
	if len(port.called) != 0 {
		t.Fatalf("列举失败时不应同步任何账号，实际 %v", port.called)
	}
}

// TestResolveSyncIntervalHours 覆盖周期配置的默认值、关闭与非法回落。
func TestResolveSyncIntervalHours(t *testing.T) {
	// cases 是环境变量原文到期望小时数的映射；0 表示关闭。
	cases := []struct {
		raw  string
		want int
	}{
		{raw: "", want: defaultSyncIntervalHours},
		{raw: "0", want: 0},
		{raw: "6", want: 6},
		{raw: "-2", want: defaultSyncIntervalHours},
		{raw: "abc", want: defaultSyncIntervalHours},
	}
	for _, tc := range cases { // tc 是当前用例的环境变量与期望周期。
		t.Setenv(syncIntervalEnv, tc.raw)
		// got 是当前配置解析出的周期小时数。
		if got := resolveSyncIntervalHours(); got != tc.want {
			t.Fatalf("raw=%q 得到 %d，期望 %d", tc.raw, got, tc.want)
		}
	}
}

// TestNewSyncSchedulerDisabled 验证周期为 0 或依赖缺失时返回 nil。
func TestNewSyncSchedulerDisabled(t *testing.T) {
	t.Setenv(syncIntervalEnv, "0")
	// got 是关闭态下构造出的调度器。
	if got := NewSyncScheduler(&fakeSyncPort{}, slog.New(slog.DiscardHandler)); got != nil {
		t.Fatal("周期为 0 时应返回 nil")
	}
	t.Setenv(syncIntervalEnv, "24")
	// missing 是依赖缺失时构造出的调度器。
	if missing := NewSyncScheduler(nil, slog.New(slog.DiscardHandler)); missing != nil {
		t.Fatal("依赖缺失时应返回 nil")
	}
}

// TestSyncSchedulerWaitContextReturnsOnCancel 验证取消后 WaitContext 立即返回而不是永久阻塞。
func TestSyncSchedulerWaitContextReturnsOnCancel(t *testing.T) {
	// scheduler 是本用例构造的调度器；done 在 Run 未调用时不会关闭。
	scheduler := &SyncScheduler{done: make(chan struct{})}
	// ctx、cancel 是等待用的上下文，构造后立即取消。
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	// err 是 WaitContext 在取消上下文后的返回值。
	if err := scheduler.WaitContext(ctx); err == nil {
		t.Fatal("取消后应返回 ctx 错误")
	}
}
