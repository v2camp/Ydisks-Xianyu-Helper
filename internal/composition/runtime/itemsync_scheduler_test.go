package runtime

import (
	"log/slog"
	"testing"
)

// TestItemSyncSchedulerDisabledWhenDepsMissing 验证存储或同步服务缺失时不构造组件，
// 组合根据此跳过登记，避免出现「已启动但什么都不做」的假组件。
func TestItemSyncSchedulerDisabledWhenDepsMissing(t *testing.T) {
	t.Setenv("XIANYU_ITEM_SYNC_INTERVAL_HOURS", "24")
	// got 是依赖缺失时构造出的调度器。
	if got := newItemSyncScheduler(nil, nil, slog.New(slog.DiscardHandler)); got != nil {
		t.Fatal("依赖缺失时应返回 nil")
	}
}
