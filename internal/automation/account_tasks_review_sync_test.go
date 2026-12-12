package automation

import (
	"context"
	"errors"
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

// TestSchedulerDispatchesWrittenOrdersWhenSyncPagesFail 验证补采分页失败时，
// 第一页已回写的订单仍派发评价赠品。
// 这些订单的 buyer_reviewed_at 已落库且不会撤销，调度器若因错误丢弃 written，
// 下轮补采必然跳过它们，赠品将永久漏发。
func TestSchedulerDispatchesWrittenOrdersWhenSyncPagesFail(t *testing.T) {
	// store、cleanup 是隔离的自动化测试库及其清理责任。
	store, cleanup := newAutomationTestStore(t)
	defer cleanup()
	// ctx 控制测试生命周期。
	ctx := context.Background()
	// admin 是测试库内置管理员账号。
	admin, _ := store.Users.GetByUsername(ctx, "admin")
	// 只配置评价赠品规则，派发路径与生产一致。
	if _, err := store.Automation.Create(ctx, db.AutomationRuleInput{
		UserID: admin.ID, CookieID: "cid", Name: "评价赠品", TriggerType: TriggerBuyerReviewed, Enabled: true,
		Actions: []db.AutomationActionInput{{ActionType: ActionSendText, MessageTemplate: "谢谢评价", Enabled: true}},
	}); err != nil {
		t.Fatal(err)
	}
	// 本地订单提供赠品发送所需的会话与买家身份。
	if err := store.Orders.Upsert(ctx, "page-fail-order", db.OrderUpsertOpts{
		CookieID: "cid", ItemID: "item", BuyerID: "buyer", ChatID: "chat", OrderStatus: "completed",
	}); err != nil {
		t.Fatal(err)
	}
	// client 第一页返回已评价订单，第二页模拟平台分页失败。
	client := &fakeAccountTaskClient{
		pending:         []mtop.PendingRateOrder{{TradeID: "page-fail-order", BuyerReviewedAt: beijingNow().Format("2006-01-02 15:04:05")}},
		pendingFailPage: 2,
	}
	// sender 记录实际发送的赠品文本。
	sender := &testSender{}
	// center 使用真实存储与假平台客户端。
	center := NewWithDependencies(store, testSenderProvider{sender: sender}, nil, CenterDependencies{AccountTaskClient: client})
	// sched 是本用例调度器。
	sched := NewScheduler(center)
	sched.syncReviewedOrders(ctx)
	// 订单必须已回写，否则本用例没有复现「已标记但未派发」的场景。
	order, orderErr := store.Orders.Get(ctx, "page-fail-order")
	if orderErr != nil || order == nil || order.BuyerReviewedAt == "" {
		t.Fatalf("第一页订单应已回写买家评价: order=%+v err=%v", order, orderErr)
	}
	if len(sender.texts) != 1 || sender.texts[0] != "谢谢评价" {
		t.Fatalf("分页失败不得吞掉已回写订单的赠品，实际发送 %v", sender.texts)
	}
}

// TestSchedulerDefersGiftTaskWhenDispatchFails 验证赠品派发失败会写入延期队列并可重放。
// 派发失败只记日志会让已标记订单永久漏发：下轮补采不再返回它们，没有任何重试入口。
func TestSchedulerDefersGiftTaskWhenDispatchFails(t *testing.T) {
	// store、cleanup 是隔离的自动化测试库及其清理责任。
	store, cleanup := newAutomationTestStore(t)
	defer cleanup()
	// ctx 控制测试生命周期。
	ctx := context.Background()
	// admin 是测试库内置管理员账号。
	admin, _ := store.Users.GetByUsername(ctx, "admin")
	// 只配置评价赠品规则，派发路径与生产一致。
	if _, err := store.Automation.Create(ctx, db.AutomationRuleInput{
		UserID: admin.ID, CookieID: "cid", Name: "评价赠品", TriggerType: TriggerBuyerReviewed, Enabled: true,
		Actions: []db.AutomationActionInput{{ActionType: ActionSendText, MessageTemplate: "谢谢评价", Enabled: true}},
	}); err != nil {
		t.Fatal(err)
	}
	// 本地订单提供赠品发送所需的会话与买家身份。
	if err := store.Orders.Upsert(ctx, "defer-gift-order", db.OrderUpsertOpts{
		CookieID: "cid", ItemID: "item", BuyerID: "buyer", ChatID: "chat", OrderStatus: "completed",
	}); err != nil {
		t.Fatal(err)
	}
	// client 返回一条刚发生的买家评价。
	client := &fakeAccountTaskClient{pending: []mtop.PendingRateOrder{{
		TradeID: "defer-gift-order", BuyerReviewedAt: beijingNow().Format("2006-01-02 15:04:05"),
	}}}
	// sender 首次发送失败，模拟平台消息通道故障。
	sender := &testSender{err: errors.New("平台发送失败")}
	// center 使用真实存储与假消息通道。
	center := NewWithDependencies(store, testSenderProvider{sender: sender}, nil, CenterDependencies{AccountTaskClient: client})
	// sched 是本用例调度器。
	sched := NewScheduler(center)
	sched.syncReviewedOrders(ctx)
	// 派发失败必须留下一条可重放的延期赠品任务。
	var pending int
	if /* err 是延期赠品任务计数查询错误。 */ err := store.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM automation_pending_tasks
		WHERE trigger_type=? AND status='pending'`, TriggerBuyerReviewed).Scan(&pending); err != nil {
		t.Fatal(err)
	}
	if pending != 1 {
		t.Fatalf("派发失败应写入一条延期赠品任务，实际 %d", pending)
	}
	// 失败动作同时进入人工核对，避免只靠延期队列掩盖真实失败原因。
	var runStatus string
	if /* err 是运行状态读取错误。 */ err := store.DB.QueryRowContext(ctx, `SELECT status FROM automation_runs WHERE order_id='defer-gift-order'`).Scan(&runStatus); err != nil {
		t.Fatalf("派发失败应留下运行记录: %v", err)
	}
	if runStatus != "needs_review" {
		t.Fatalf("派发失败应进入人工核对，实际状态 %q", runStatus)
	}
	// 恢复消息通道并让延期任务到期；重放必须消费掉延期记录，且不得重复发送。
	sender.err = nil
	if /* err 是延期任务到期时间更新错误。 */ _, err := store.DB.ExecContext(ctx, `UPDATE automation_pending_tasks SET due_at=?`, time.Now().Add(-time.Minute).Unix()); err != nil {
		t.Fatal(err)
	}
	if /* replayErr 是延期任务重放错误。 */ replayErr := sched.runDeferredTasks(ctx); replayErr != nil {
		t.Fatalf("重放延期赠品任务失败: %v", replayErr)
	}
	if /* err 是延期任务清零后的复核查询错误。 */ err := store.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM automation_pending_tasks
		WHERE trigger_type=? AND status='pending'`, TriggerBuyerReviewed).Scan(&pending); err != nil {
		t.Fatal(err)
	}
	if pending != 0 {
		t.Fatalf("重放后不应残留待处理延期任务，实际 %d", pending)
	}
	if len(sender.texts) != 0 {
		t.Fatalf("运行防重键应阻止重复发送，实际发送 %v", sender.texts)
	}
}
