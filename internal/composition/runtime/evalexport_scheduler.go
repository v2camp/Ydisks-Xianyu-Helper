package runtime

import (
	"log/slog"

	"xianyu-go/internal/db"
	"xianyu-go/internal/evalexport"
)

// newEvalExportScheduler 是样本导出调度器的构造 seam。
// store 缺失或周期配置为 0 时返回 nil，组合根据此跳过组件登记。
func newEvalExportScheduler(store *db.Store, logger *slog.Logger) *evalexport.Scheduler {
	return evalexport.NewScheduler(store, logger)
}
