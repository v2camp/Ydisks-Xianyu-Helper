package runtime

import (
	"context"
	"fmt"
	"log/slog"

	itemapp "xianyu-go/internal/application/items"
	"xianyu-go/internal/application/lifecycle"
	composition "xianyu-go/internal/composition"
	"xianyu-go/internal/db"
)

// itemSyncPort 把 db 仓储与同步服务投影成调度器所需的窄接口。
// db.SyncTarget 到 itemapp.SyncTarget 的类型转换发生在本包，
// 使 application 层不必反向依赖存储层。
type itemSyncPort struct {
	// store 提供启用账号目标查询。
	store *db.Store
	// sync 是执行全量同步的应用服务。
	sync *itemapp.SyncService
}

// ListSyncTargets 返回所有启用账号的同步目标，只含归属与账号标识。
func (p itemSyncPort) ListSyncTargets(ctx context.Context) ([]itemapp.SyncTarget, error) {
	// targets 是存储层返回的启用账号目标。
	targets, err := p.store.Cookies.ListEnabledSyncTargets(ctx)
	if err != nil {
		return nil, err
	}
	// out 是转换为应用层类型后的目标列表。
	out := make([]itemapp.SyncTarget, 0, len(targets))
	for _, target := range targets { // target 是当前存储层目标。
		out = append(out, itemapp.SyncTarget{UserID: target.UserID, CookieID: target.CookieID})
	}
	return out, nil
}

// SyncAll 透传单账号全量同步。
func (p itemSyncPort) SyncAll(ctx context.Context, query itemapp.SyncQuery) (itemapp.SyncAllResult, error) {
	return p.sync.SyncAll(ctx, query)
}

// newItemSyncScheduler 是商品周期同步器的构造 seam。
// store 或同步服务缺失，或周期配置为 0 时返回 nil，组合根据此跳过组件登记。
func newItemSyncScheduler(store *db.Store, sync *itemapp.SyncService, logger *slog.Logger) *itemapp.SyncScheduler {
	if store == nil || sync == nil {
		return nil
	}
	return itemapp.NewSyncScheduler(itemSyncPort{store: store, sync: sync}, logger)
}

// registerApplicationWorkers 登记应用服务返回的 worker 与商品周期同步组件。
// 抽成独立函数是为了让 BuildRuntime 保持在架构门禁的行数与复杂度上限内。
func registerApplicationWorkers(coordinator *lifecycle.Coordinator, services *composition.Services, store *db.Store, logger *slog.Logger) error {
	// component 是应用服务返回的 worker 生命周期组件，由协调器而非 Server 登记。
	for _, component := range services.LifecycleComponents() {
		// addErr 是应用 worker 组件登记失败原因。
		if addErr := coordinator.Add(component); addErr != nil {
			return fmt.Errorf("登记应用 worker 生命周期组件 %q 失败: %w", component.Name, addErr)
		}
	}
	// scheduler 是商品周期同步器；依赖缺失或周期为 0 时返回 nil 表示显式关闭。
	scheduler := newItemSyncScheduler(store, services.TransportPorts().ItemSync, logger)
	if scheduler == nil {
		return nil
	}
	// addErr 是商品同步调度器登记失败原因。
	if addErr := coordinator.Add(lifecycle.NamedComponent{Name: "itemsync-scheduler", Component: lifecycle.FuncComponent{
		StartFunc: func(ctx context.Context) error { go scheduler.Run(ctx); return nil },
		CloseFunc: scheduler.WaitContext,
	}}); addErr != nil {
		return fmt.Errorf("登记商品同步调度器失败: %w", addErr)
	}
	return nil
}
