package automation

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"xianyu-go/internal/db"
	"xianyu-go/internal/xianyu/mtop"
)

// TestReviewQuietAtWindow 验证静默窗口的三种形态：同日窗口、跨零点窗口、关闭窗口。
func TestReviewQuietAtWindow(t *testing.T) {
	// at 按业务时区构造指定小时的时刻，用于稳定验证窗口判定。
	at := func(hour, minute int) time.Time {
		return time.Date(2026, 12, 11, hour, minute, 0, 0, reviewQuietLocation)
	}
	// dayWindow 是默认的 01:00-08:00 同日窗口。
	dayWindow := reviewRuleConfig{QuietStartHour: 1, QuietEndHour: 8}
	// 窗口内（含起点）不发送。
	for /* hour 表示待验证的小时数。 */ _, hour := range []int{1, 3, 7} {
		if !reviewQuietAt(dayWindow, at(hour, 0)) {
			t.Fatalf("默认窗口内的 %02d:00 应视为静默", hour)
		}
	}
	// 窗口外（含终点）允许发送。
	for /* hour 表示待验证的小时数。 */ _, hour := range []int{0, 8, 12, 23} {
		if reviewQuietAt(dayWindow, at(hour, 0)) {
			t.Fatalf("默认窗口外的 %02d:00 不应静默", hour)
		}
	}
	// 跨零点窗口 22:00-08:00：晚间与凌晨都静默，白天放行。
	nightWindow := reviewRuleConfig{QuietStartHour: 22, QuietEndHour: 8}
	if !reviewQuietAt(nightWindow, at(23, 30)) || !reviewQuietAt(nightWindow, at(7, 0)) {
		t.Fatal("跨零点窗口应覆盖 23:30 与 07:00")
	}
	if reviewQuietAt(nightWindow, at(12, 0)) || reviewQuietAt(nightWindow, at(21, 59)) {
		t.Fatal("跨零点窗口不应覆盖 12:00 与 21:59")
	}
	// 起止相等表示关闭静默，凌晨也允许发送。
	disabled := reviewRuleConfig{QuietStartHour: 0, QuietEndHour: 0}
	if reviewQuietAt(disabled, at(3, 0)) {
		t.Fatal("起止相等应视为关闭静默窗口")
	}
}

// TestParseReviewRuleConfigQuietHours 验证静默配置的默认值、显式覆盖与非法值兜底。
func TestParseReviewRuleConfigQuietHours(t *testing.T) {
	// 未配置时使用 01:00-08:00 默认窗口。
	cfg := parseReviewRuleConfig(`{"after_shipped_hours":24,"max_attempts":1}`)
	if cfg.QuietStartHour != defaultReviewQuietStartHour || cfg.QuietEndHour != defaultReviewQuietEndHour {
		t.Fatalf("默认静默窗口错误: %+v", cfg)
	}
	// 显式配置覆盖默认窗口。
	cfg = parseReviewRuleConfig(`{"quiet_start_hour":22,"quiet_end_hour":7}`)
	if cfg.QuietStartHour != 22 || cfg.QuietEndHour != 7 {
		t.Fatalf("显式窗口未生效: %+v", cfg)
	}
	// 0 点是合法值，不能被当作未配置。
	cfg = parseReviewRuleConfig(`{"quiet_start_hour":0,"quiet_end_hour":6}`)
	if cfg.QuietStartHour != 0 || cfg.QuietEndHour != 6 {
		t.Fatalf("显式 0 点起始未生效: %+v", cfg)
	}
	// 越界小时应被忽略并保留默认值。
	cfg = parseReviewRuleConfig(`{"quiet_start_hour":24,"quiet_end_hour":-1}`)
	if cfg.QuietStartHour != defaultReviewQuietStartHour || cfg.QuietEndHour != defaultReviewQuietEndHour {
		t.Fatalf("越界小时应回落默认: %+v", cfg)
	}
}

// TestReviewRequestRuleDueHonorsQuietWindow 验证到期判定在静默窗口内一律拒绝发送。
func TestReviewRequestRuleDueHonorsQuietWindow(t *testing.T) {
	// rule 使用 1 小时首催与默认 01:00-08:00 静默窗口。
	rule := db.AutomationRule{ConfigJSON: `{"after_shipped_hours":1,"max_attempts":1}`}
	// base 是构造订单发货时间的基期，取前一日保证各测试时刻都晚于发货时间。
	base := time.Date(2026, 12, 10, 9, 0, 0, 0, reviewQuietLocation)
	// order 已发货 3 小时且从未催评，时间条件本身满足。
	order := db.Order{
		OrderID:            "quiet-order",
		SystemShipped:      true,
		ShippedAt:          base.UTC().Add(-3 * time.Hour).Format("2006-01-02 15:04:05"),
		ReviewRequestCount: 0,
	}
	// 凌晨 1-8 点内不发送。
	for /* hour 表示待验证的小时数。 */ _, hour := range []int{1, 3, 7} {
		// now 是窗口内的业务时刻。
		now := time.Date(2026, 12, 11, hour, 30, 0, 0, reviewQuietLocation)
		if reviewRequestRuleDueAt(order, rule, now) {
			t.Fatalf("%02d:30 落在静默窗口内，不应判定到期", hour)
		}
	}
	// 窗口结束的 08:00 与白天的 00:30 允许发送。
	for /* hour 表示待验证的小时数。 */ _, hour := range []int{8, 12, 0} {
		// now 是窗口外的业务时刻。
		now := time.Date(2026, 12, 11, hour, 0, 0, 0, reviewQuietLocation)
		if !reviewRequestRuleDueAt(order, rule, now) {
			t.Fatalf("%02d:00 在静默窗口外，应判定到期", hour)
		}
	}
}

// TestReviewScanMaxTasksValueFallsBackToDefault 验证单轮发送上限的默认值与显式配置。
func TestReviewScanMaxTasksValueFallsBackToDefault(t *testing.T) {
	// 零值实例应回落到生产默认值。
	if got := (&Scheduler{}).reviewScanMaxTasksValue(); got != defaultReviewScanMaxTasks {
		t.Fatalf("零值应回落默认上限，得到 %d", got)
	}
	// nil 实例同样回落默认值，避免空指针。
	if got := (*Scheduler)(nil).reviewScanMaxTasksValue(); got != defaultReviewScanMaxTasks {
		t.Fatalf("nil 实例应回落默认上限，得到 %d", got)
	}
	// 显式配置优先。
	if got := (&Scheduler{reviewScanMaxTasks: 3}).reviewScanMaxTasksValue(); got != 3 {
		t.Fatalf("显式上限未生效，得到 %d", got)
	}
}

// TestSchedulerReviewScanHonorsPerScanCap 验证单轮扫描达到上限后立即停止，剩余订单留给下一轮。
// 规则启用瞬间所有历史未评价订单会同时到期，这条上限是防止批量打扰买家的第二道闸。
func TestSchedulerReviewScanHonorsPerScanCap(t *testing.T) {
	// store、cleanup 是隔离的自动化测试库与其清理函数。
	store, cleanup := newAutomationTestStore(t)
	defer cleanup()
	// ctx 控制测试用数据库操作的生命周期。
	ctx := context.Background()
	// admin 是测试库内置的管理员账号。
	admin, _ := store.Users.GetByUsername(ctx, "admin")
	// 规则显式关闭静默窗口，只验证单轮上限本身。
	if _, err := store.Automation.Create(ctx, db.AutomationRuleInput{
		UserID: admin.ID, CookieID: "cid", Name: "review-cap", TriggerType: TriggerReviewMissingTimeout, Enabled: true,
		ConfigJSON: `{"after_shipped_hours":1,"max_attempts":1,"quiet_start_hour":0,"quiet_end_hour":0}`,
		Actions:    []db.AutomationActionInput{{ActionType: ActionSendText, MessageTemplate: "review", Enabled: true}},
	}); err != nil {
		t.Fatal(err)
	}
	// shipped 是 25 条到期订单统一的发货时间。
	shipped := time.Now().UTC().Add(-2 * time.Hour).Format("2006-01-02 15:04:05")
	for // i 是待插入订单序号。
	i := 0; i < 25; i++ {
		// err 是插入到期订单的错误。
		if _, err := store.DB.ExecContext(ctx, `INSERT INTO orders
			(order_id,cookie_id,buyer_id,chat_id,system_shipped,shipped_at,review_request_count,updated_at)
			VALUES (?,?,?,?,1,?,0,?)`, fmt.Sprintf("cap-%03d", i), "cid", "buyer", fmt.Sprintf("cap-chat-%03d", i), shipped, shipped); err != nil {
			t.Fatal(err)
		}
	}
	// sender 记录本轮真正发出的文本。
	sender := &testSender{}
	// sched 是本用例调度器，上限压到 5 便于断言。
	sched := NewScheduler(New(store, testSenderProvider{sender: sender}, nil))
	sched.reviewScanMaxTasks = 5
	sched.scan(ctx)
	if len(sender.texts) != 5 {
		t.Fatalf("单轮应只发送 5 条，got %d", len(sender.texts))
	}
	// pending 是仍未催评的订单数，应保留 20 条给下一轮。
	var pending int
	// err 是统计剩余待催订单的查询错误。
	if err := store.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM orders WHERE review_request_count=0`).Scan(&pending); err != nil {
		t.Fatal(err)
	}
	if pending != 20 {
		t.Fatalf("剩余待催订单应为 20，got %d", pending)
	}
}

// TestParseReviewRuleConfigMaxAgeDays 验证账龄上限的默认值、显式覆盖与「0 表示不限制」。
func TestParseReviewRuleConfigMaxAgeDays(t *testing.T) {
	// 未配置时使用 7 天默认上限。
	cfg := parseReviewRuleConfig(`{"after_shipped_hours":24,"max_attempts":1}`)
	if cfg.MaxAgeDays != defaultReviewMaxAgeDays {
		t.Fatalf("默认账龄上限应为 %d，got %d", defaultReviewMaxAgeDays, cfg.MaxAgeDays)
	}
	// 显式配置覆盖默认值。
	if cfg = parseReviewRuleConfig(`{"max_age_days":3}`); cfg.MaxAgeDays != 3 {
		t.Fatalf("显式账龄上限未生效: %+v", cfg)
	}
	// 显式 0 表示不限制，不能被当成未配置而回落默认值。
	if cfg = parseReviewRuleConfig(`{"max_age_days":0}`); cfg.MaxAgeDays != 0 {
		t.Fatalf("显式 0 应表示不限制: %+v", cfg)
	}
}

// TestReviewRequestRuleDueHonorsMaxAge 验证超过账龄上限的订单不再催评。
func TestReviewRequestRuleDueHonorsMaxAge(t *testing.T) {
	// now 是固定的白天业务时刻，排除静默窗口干扰。
	now := time.Date(2026, 12, 11, 15, 0, 0, 0, reviewQuietLocation)
	// rule 使用 1 小时首催与默认 7 天账龄上限。
	rule := db.AutomationRule{ConfigJSON: `{"after_shipped_hours":1,"max_attempts":1}`}
	// 发货 6 天：仍在账龄内，应到期。
	order := db.Order{
		OrderID:            "age-ok",
		SystemShipped:      true,
		ShippedAt:          now.UTC().Add(-6 * 24 * time.Hour).Format("2006-01-02 15:04:05"),
		ReviewRequestCount: 0,
	}
	if !reviewRequestRuleDueAt(order, rule, now) {
		t.Fatal("发货 6 天应判定到期")
	}
	// 发货 8 天：超过默认上限，不应到期。
	order.ShippedAt = now.UTC().Add(-8 * 24 * time.Hour).Format("2006-01-02 15:04:05")
	if reviewRequestRuleDueAt(order, rule, now) {
		t.Fatal("发货 8 天超过默认账龄上限，不应催评")
	}
	// 显式关闭上限后，30 天老单恢复可催。
	unlimited := db.AutomationRule{ConfigJSON: `{"after_shipped_hours":1,"max_attempts":1,"max_age_days":0}`}
	order.ShippedAt = now.UTC().Add(-30 * 24 * time.Hour).Format("2006-01-02 15:04:05")
	if !reviewRequestRuleDueAt(order, unlimited, now) {
		t.Fatal("max_age_days=0 时老单应可催")
	}
}

// TestSchedulerReviewSyncDispatchesGift 验证补采发现的买家评价会触发评价赠品，且重放不会重复赠送。
func TestSchedulerReviewSyncDispatchesGift(t *testing.T) {
	// store、cleanup 是隔离的自动化测试库及其清理责任。
	store, cleanup := newAutomationTestStore(t)
	defer cleanup()
	// ctx 控制测试生命周期。
	ctx := context.Background()
	// admin 是测试库内置管理员。
	admin, _ := store.Users.GetByUsername(ctx, "admin")
	// 只配置评价赠品规则，确认补采不再依赖求评价规则存在。
	// err 是创建评价赠品规则的错误。
	if _, err := store.Automation.Create(ctx, db.AutomationRuleInput{
		UserID: admin.ID, CookieID: "cid", Name: "评价赠品", TriggerType: TriggerBuyerReviewed, Enabled: true,
		Actions: []db.AutomationActionInput{{ActionType: ActionSendText, MessageTemplate: "谢谢评价", Enabled: true}},
	}); err != nil {
		t.Fatal(err)
	}
	// 本地订单提供赠品发送所需的会话与买家身份。
	// err 是写入测试订单的错误。
	if err := store.Orders.Upsert(ctx, "sync-gift-order", db.OrderUpsertOpts{
		CookieID: "cid", ItemID: "item", BuyerID: "buyer", ChatID: "chat", OrderStatus: "completed",
	}); err != nil {
		t.Fatal(err)
	}
	// client 返回一条刚发生的买家评价。
	client := &fakeAccountTaskClient{pending: []mtop.PendingRateOrder{{
		TradeID: "sync-gift-order", BuyerReviewedAt: beijingNow().Format("2006-01-02 15:04:05"),
	}}}
	// sender 记录实际发送的赠品文本。
	sender := &testSender{}
	// center 使用真实存储与假平台客户端。
	center := NewWithDependencies(store, testSenderProvider{sender: sender}, nil, CenterDependencies{AccountTaskClient: client})
	// sched 是本用例调度器。
	sched := NewScheduler(center)
	sched.syncReviewedOrders(ctx)
	if len(sender.texts) != 1 || sender.texts[0] != "谢谢评价" {
		t.Fatalf("补采评价应触发赠品，实际发送 %v", sender.texts)
	}
	// 清除节流后重放补采，已标记订单不得重复赠送。
	sched.lastReviewSync = time.Time{}
	sched.syncReviewedOrders(ctx)
	if len(sender.texts) != 1 {
		t.Fatalf("重复补采不应重复赠送，实际发送 %v", sender.texts)
	}
}

// TestSchedulerSyncsReviewsBeforeReviewScan 验证补采先于求评价扫描执行，已评价订单不再被催评。
func TestSchedulerSyncsReviewsBeforeReviewScan(t *testing.T) {
	// store、cleanup 是隔离的自动化测试库及其清理责任。
	store, cleanup := newAutomationTestStore(t)
	defer cleanup()
	// ctx 控制测试生命周期。
	ctx := context.Background()
	// admin 是测试库内置管理员。
	admin, _ := store.Users.GetByUsername(ctx, "admin")
	// 求评价规则：发货满 1 小时即到期。
	// err 是创建求评价规则的错误。
	if _, err := store.Automation.Create(ctx, db.AutomationRuleInput{
		UserID: admin.ID, CookieID: "cid", Name: "求评价", TriggerType: TriggerReviewMissingTimeout, Enabled: true,
		ConfigJSON: `{"after_shipped_hours":1,"max_attempts":1,"quiet_start_hour":0,"quiet_end_hour":0}`,
		Actions:    []db.AutomationActionInput{{ActionType: ActionSendText, MessageTemplate: "求评价", Enabled: true}},
	}); err != nil {
		t.Fatal(err)
	}
	// 已发货 2 小时的订单，平台侧显示买家已评价。
	shipped := time.Now().UTC().Add(-2 * time.Hour).Format("2006-01-02 15:04:05")
	// err 是写入测试订单的错误。
	if _, err := store.DB.ExecContext(ctx, `INSERT INTO orders
		(order_id,cookie_id,buyer_id,chat_id,system_shipped,shipped_at,review_request_count,updated_at)
		VALUES ('sync-order','cid','buyer','chat',1,?,0,?)`, shipped, shipped); err != nil {
		t.Fatal(err)
	}
	// client 返回该订单的买家评价事实。
	client := &fakeAccountTaskClient{pending: []mtop.PendingRateOrder{{
		TradeID: "sync-order", BuyerReviewedAt: time.Now().Format("2006-01-02 15:04:05"),
	}}}
	// sender 记录实际发出的催评文本。
	sender := &testSender{}
	// center 使用真实存储与假平台客户端。
	center := NewWithDependencies(store, testSenderProvider{sender: sender}, nil, CenterDependencies{AccountTaskClient: client})
	// sched 是本用例调度器。
	sched := NewScheduler(center)
	sched.scan(ctx)
	// order 是扫描后重新读取的订单事实。
	order, _ := store.Orders.Get(ctx, "sync-order")
	if order.BuyerReviewedAt == "" {
		t.Fatal("补采未回写买家评价时间")
	}
	if len(sender.texts) != 0 {
		t.Fatalf("已评价订单不应被催评，实际发送 %v", sender.texts)
	}
}

// TestSchedulerReviewSyncThrottledAndFailureDoesNotBlockScan 验证补采节流且失败不阻断求评价扫描。
func TestSchedulerReviewSyncThrottledAndFailureDoesNotBlockScan(t *testing.T) {
	// store、cleanup 是隔离的自动化测试库及其清理责任。
	store, cleanup := newAutomationTestStore(t)
	defer cleanup()
	// ctx 控制测试生命周期。
	ctx := context.Background()
	// 补采只对启用求评价规则的账号执行，先建一条规则。
	admin, _ := store.Users.GetByUsername(ctx, "admin")
	// err 是创建求评价规则的错误。
	if _, err := store.Automation.Create(ctx, db.AutomationRuleInput{
		UserID: admin.ID, CookieID: "cid", Name: "求评价", TriggerType: TriggerReviewMissingTimeout, Enabled: true,
		ConfigJSON: `{"after_shipped_hours":1,"max_attempts":1}`,
		Actions:    []db.AutomationActionInput{{ActionType: ActionSendText, MessageTemplate: "求评价", Enabled: true}},
	}); err != nil {
		t.Fatal(err)
	}
	// client 返回错误，模拟平台不可用。
	client := &fakeAccountTaskClient{pendingErr: errors.New("platform down")}
	// sender 记录文本发送。
	sender := &testSender{}
	// center 使用真实存储与失败客户端。
	center := NewWithDependencies(store, testSenderProvider{sender: sender}, nil, CenterDependencies{AccountTaskClient: client})
	// sched 是本用例调度器。
	sched := NewScheduler(center)
	// 连续两次扫描：首次调用平台，第二次应被 5 分钟节流跳过。
	sched.scan(ctx)
	sched.scan(ctx)
	if client.pendingCalls != 1 {
		t.Fatalf("补采应被节流为每 5 分钟一次，实际调用 %d 次", client.pendingCalls)
	}
}
