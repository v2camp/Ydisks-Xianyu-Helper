package runtime

import (
	"log/slog"
	"testing"
)

// TestEvalExportSchedulerDisabledWhenIntervalZero 验证周期为 0 时不构造组件，
// 组合根据此跳过登记，避免出现「已启动但什么都不做」的假组件。
func TestEvalExportSchedulerDisabledWhenIntervalZero(t *testing.T) {
	t.Setenv("XIANYU_EVALEXPORT_INTERVAL_HOURS", "0")
	// got 是关闭态下构造出的调度器。
	if got := newEvalExportScheduler(nil, slog.New(slog.DiscardHandler)); got != nil {
		t.Fatal("周期为 0 时应返回 nil")
	}
}

// TestEvalExportSchedulerDisabledWithoutStore 验证存储缺失时不构造组件。
func TestEvalExportSchedulerDisabledWithoutStore(t *testing.T) {
	t.Setenv("XIANYU_EVALEXPORT_INTERVAL_HOURS", "24")
	// got 是存储缺失时构造出的调度器。
	if got := newEvalExportScheduler(nil, slog.New(slog.DiscardHandler)); got != nil {
		t.Fatal("存储缺失时应返回 nil")
	}
}
