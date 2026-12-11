package evalexport

import (
	"context"
	"log/slog"
	"testing"
	"time"
)

// TestResolveIntervalHours 覆盖周期配置的默认值、关闭、正常值与非法回落。
func TestResolveIntervalHours(t *testing.T) {
	// cases 是环境变量原文到期望小时数的映射；0 表示关闭。
	cases := []struct {
		raw  string
		want int
	}{
		{raw: "", want: defaultIntervalHours},
		{raw: "0", want: 0},
		{raw: "24", want: 24},
		{raw: " -1 ", want: defaultIntervalHours},
		{raw: "abc", want: defaultIntervalHours},
	}
	for _, tc := range cases { // tc 是当前用例的环境变量与期望周期。
		t.Setenv(intervalEnv, tc.raw)
		// got 是本轮解析出的周期小时数。
		if got := resolveIntervalHours(); got != tc.want {
			t.Fatalf("raw=%q 得到 %d，期望 %d", tc.raw, got, tc.want)
		}
	}
}

// TestResolveOutDir 覆盖输出目录的默认值与显式覆盖。
func TestResolveOutDir(t *testing.T) {
	t.Setenv(outDirEnv, "")
	// got 是空配置下解析出的输出目录。
	if got := resolveOutDir(); got != defaultOutDir {
		t.Fatalf("空配置得到 %q，期望 %q", got, defaultOutDir)
	}
	t.Setenv(outDirEnv, "/tmp/custom-evalexport")
	// got 是显式配置下解析出的输出目录。
	if got := resolveOutDir(); got != "/tmp/custom-evalexport" {
		t.Fatalf("显式配置得到 %q", got)
	}
}

// TestNewSchedulerDisabled 验证周期为 0 或存储缺失时返回 nil。
func TestNewSchedulerDisabled(t *testing.T) {
	t.Setenv(intervalEnv, "0")
	// got 是关闭态下构造出的调度器。
	if got := NewScheduler(nil, slog.New(slog.DiscardHandler)); got != nil {
		t.Fatal("周期为 0 时应返回 nil")
	}
	t.Setenv(intervalEnv, "24")
	// got 是存储缺失时构造出的调度器。
	if got := NewScheduler(nil, slog.New(slog.DiscardHandler)); got != nil {
		t.Fatal("存储缺失时应返回 nil")
	}
}

// TestSchedulerWaitContextReturnsOnCancel 验证取消后 WaitContext 返回 ctx 错误而不是永久阻塞。
func TestSchedulerWaitContextReturnsOnCancel(t *testing.T) {
	t.Setenv(intervalEnv, "1")
	// scheduler 是本用例构造的调度器；done 在 Run 尚未调用时不会关闭。
	scheduler := &Scheduler{interval: time.Hour, outDir: defaultOutDir, limit: 1, done: make(chan struct{})}
	// ctx、cancel 是等待用的上下文。
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	// err 是 WaitContext 在取消上下文后的返回值。
	if err := scheduler.WaitContext(ctx); err == nil {
		t.Fatal("取消后应返回 ctx 错误")
	}
}
