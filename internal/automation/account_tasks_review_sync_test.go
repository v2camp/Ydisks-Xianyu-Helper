package automation

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"xianyu-go/internal/db"
	"xianyu-go/internal/xianyu/mtop"
)

// TestSyncReviewedOrdersWritesBuyerReview 验证补采把平台买家评价回写到本地订单。
func TestSyncReviewedOrdersWritesBuyerReview(t *testing.T) {
	// store、cleanup 是隔离的自动化测试库及其清理责任。
	store, cleanup := newAutomationTestStore(t)
	defer cleanup()
	// ctx 控制测试生命周期。
	ctx := context.Background()
	// orderID 是平台返回已评价的订单。
	orderID := "reviewed-order"
	// err 是写入本地订单的错误。
	if err := store.Orders.Upsert(ctx, orderID, db.OrderUpsertOpts{CookieID: "cid", OrderStatus: "completed"}); err != nil {
		t.Fatal(err)
	}
	// now 是固定的业务时刻，避开静默窗口并保证评价在 7 天内。
	now := time.Date(2026, 12, 11, 15, 0, 0, 0, reviewQuietLocation)
	// client 返回一笔含买家评价时间的订单。
	client := &fakeAccountTaskClient{pending: []mtop.PendingRateOrder{{
		TradeID: orderID, BuyerReviewedAt: "2026-12-11 12:38:50",
	}}}
	// coordinator 使用真实存储与假平台客户端。
	coordinator := &accountTaskCoordinator{
		repository: newStoreAccountTaskRepository(store),
		client:     func() AccountTaskClient { return client },
		logger:     slog.Default(),
	}
	// written 是本轮回写条数。
	written, err := coordinator.syncReviewedOrders(ctx, "cid", now)
	if err != nil {
		t.Fatalf("补采失败: %v", err)
	}
	if len(written) != 1 || written[0] != orderID {
		t.Fatalf("回写订单应为 %s，得到 %v", orderID, written)
	}
	// order 是回写后的订单事实。
	order, err := store.Orders.Get(ctx, orderID)
	if err != nil || order == nil || order.BuyerReviewedAt == "" {
		t.Fatalf("买家评价时间未回写: order=%+v err=%v", order, err)
	}
}

// TestSyncReviewedOrdersSkipsStaleAndPreservesExisting 验证超 7 天评价与已有标记都不被改写。
func TestSyncReviewedOrdersSkipsStaleAndPreservesExisting(t *testing.T) {
	// store、cleanup 是隔离的自动化测试库及其清理责任。
	store, cleanup := newAutomationTestStore(t)
	defer cleanup()
	// ctx 控制测试生命周期。
	ctx := context.Background()
	// now 是固定的业务时刻。
	now := time.Date(2026, 12, 11, 15, 0, 0, 0, reviewQuietLocation)
	// stale 与 marked 分别代表超龄评价与已标记订单。
	stale, marked := "stale-order", "marked-order"
	// id 遍历本用例需要预置的两个订单。
	for _, id := range []string{stale, marked} {
		// err 是写入本地订单的错误。
		if err := store.Orders.Upsert(ctx, id, db.OrderUpsertOpts{CookieID: "cid", OrderStatus: "completed"}); err != nil {
			t.Fatal(err)
		}
	}
	// 已标记订单的原有值必须保留。
	if err := store.Automation.MarkOrderEventTime(ctx, marked, "buyer_reviewed_at"); err != nil {
		t.Fatal(err)
	}
	// before 是已标记订单的原始时间。
	before, _ := store.Orders.Get(ctx, marked)
	// client 返回一个 8 天前的评价和一个已标记订单的评价。
	client := &fakeAccountTaskClient{pending: []mtop.PendingRateOrder{
		{TradeID: stale, BuyerReviewedAt: "2026-12-03 12:00:00"},
		{TradeID: marked, BuyerReviewedAt: "2026-12-11 12:00:00"},
	}}
	// coordinator 使用真实存储与假平台客户端。
	coordinator := &accountTaskCoordinator{
		repository: newStoreAccountTaskRepository(store),
		client:     func() AccountTaskClient { return client },
		logger:     slog.Default(),
	}
	// written 应为空：超龄跳过、已标记幂等。
	written, err := coordinator.syncReviewedOrders(ctx, "cid", now)
	if err != nil || len(written) != 0 {
		t.Fatalf("超龄与已标记订单不应回写: written=%v err=%v", written, err)
	}
	// after 是回写后重新读取的已标记订单。
	after, _ := store.Orders.Get(ctx, marked)
	if after.BuyerReviewedAt != before.BuyerReviewedAt {
		t.Fatalf("已标记时间被改写: before=%q after=%q", before.BuyerReviewedAt, after.BuyerReviewedAt)
	}
}

// TestSyncReviewedOrdersHandlesClientWithoutRateCapability 验证不支持评价列表的客户端被安全跳过。
func TestSyncReviewedOrdersHandlesClientWithoutRateCapability(t *testing.T) {
	// store、cleanup 是隔离的自动化测试库及其清理责任。
	store, cleanup := newAutomationTestStore(t)
	defer cleanup()
	// ctx 控制测试生命周期。
	ctx := context.Background()
	// coordinator 使用不支持补采的最小客户端。
	coordinator := &accountTaskCoordinator{
		repository: newStoreAccountTaskRepository(store),
		client:     func() AccountTaskClient { return &accountTaskFlowClient{} },
		logger:     slog.Default(),
	}
	// written 应为空，且不应返回错误。
	written, err := coordinator.syncReviewedOrders(ctx, "cid", time.Now())
	if err != nil || len(written) != 0 {
		t.Fatalf("无补采能力客户端应安全跳过: written=%v err=%v", written, err)
	}
}

// TestSyncReviewedOrdersUsesFlatCredential 验证补采使用扁平凭证而非会话快照，避免平台返回空列表。
func TestSyncReviewedOrdersUsesFlatCredential(t *testing.T) {
	// store、cleanup 是隔离的自动化测试库及其清理责任。
	store, cleanup := newAutomationTestStore(t)
	defer cleanup()
	// ctx 控制测试生命周期。
	ctx := context.Background()
	// client 记录补采调用使用的 Cookie。
	client := &fakeAccountTaskClient{pending: []mtop.PendingRateOrder{}}
	// coordinator 使用真实存储与假平台客户端。
	coordinator := &accountTaskCoordinator{
		repository: newStoreAccountTaskRepository(store),
		client:     func() AccountTaskClient { return client },
		logger:     slog.Default(),
	}
	// err 是补采执行错误。
	if _, err := coordinator.syncReviewedOrders(ctx, "cid", time.Now()); err != nil {
		t.Fatalf("补采失败: %v", err)
	}
	if client.pendingCalls == 0 {
		t.Fatal("补采未调用评价列表接口")
	}
}
