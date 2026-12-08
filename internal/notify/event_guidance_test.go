package notify

import (
	"context"
	"log/slog"
	"strings"
	"testing"

	"xianyu-go/internal/db"
)

// TestGuidanceCoversAllEventTypes 验证所有已定义事件都有通俗的原因与可执行的建议。
func TestGuidanceCoversAllEventTypes(t *testing.T) {
	// eventTypes 保存全部通知事件编码，新增编码必须同步补文案。
	eventTypes := []string{
		EventAccountOffline, EventAccountRecovered, EventAccountDisabled,
		EventSecurityVerification, EventTokenRenewal, EventDeliveryResult,
		EventAutomationOrderCreated, EventAutomationOrderPaid, EventAutomationBuyerReviewed,
		EventAutomationReviewMissingTimeout, EventManualDeliveryResult,
		EventManualInterventionRequired, EventSystemError, EventBusinessSilence,
		EventNotificationDeliveryBlocked,
	}
	// eventType 是当前待检查的事件编码。
	for _, eventType := range eventTypes {
		// guidance 是当前事件的引导文案。
		guidance := guidanceForEvent(eventType)
		if strings.TrimSpace(guidance.Reason) == "" || strings.TrimSpace(guidance.Advice) == "" {
			t.Errorf("事件 %s 缺少原因或建议: %+v", eventType, guidance)
		}
	}
	// unknown 是未知事件编码，应保持空文案以免误导读用户。
	unknown := guidanceForEvent("unknown-event-type")
	if unknown.Reason != "" || unknown.Advice != "" {
		t.Fatalf("未知事件不应产生引导文案: %+v", unknown)
	}
}

// TestAppendEventGuidance 验证引导文案的空值、重复注入与空正文分支。
func TestAppendEventGuidance(t *testing.T) {
	// guidance 是测试用原因与建议。
	guidance := EventGuidance{Reason: "测试原因", Advice: "测试建议"}
	// empty 是没有引导文案时的原始正文，应保持原样。
	empty := appendEventGuidance("原始正文", EventGuidance{})
	if empty != "原始正文" {
		t.Fatalf("空引导不应改写正文: %q", empty)
	}
	// appended 是补充引导后的正文，应同时包含原因、建议与原正文。
	appended := appendEventGuidance("  原始正文  ", guidance)
	if !strings.Contains(appended, "原始正文") || !strings.Contains(appended, "原因：测试原因") || !strings.Contains(appended, "建议：测试建议") {
		t.Fatalf("引导文案补充异常: %q", appended)
	}
	// repeated 是已含引导标记的正文，应原样返回避免重复注入。
	repeated := appendEventGuidance("已有原因：说明", guidance)
	if repeated != "已有原因：说明" {
		t.Fatalf("重复引导未被拦截: %q", repeated)
	}
	// blank 是空正文，应只输出原因与建议。
	blank := appendEventGuidance("   ", guidance)
	if strings.HasPrefix(blank, "\n") || !strings.Contains(blank, "原因：测试原因\n建议：测试建议") {
		t.Fatalf("空正文引导异常: %q", blank)
	}
	// onlyReason 是仅有原因的引导，不应产生悬空换行。
	onlyReason := appendEventGuidance("正文", EventGuidance{Reason: "仅原因"})
	if strings.HasSuffix(onlyReason, "\n") || !strings.Contains(onlyReason, "正文\n\n原因：仅原因") {
		t.Fatalf("仅原因引导异常: %q", onlyReason)
	}
}

// TestNotifyEventInjectsGuidanceIntoInboxAndOutbox 验证站内正文与外部投递共用同一份原因与建议。
func TestNotifyEventInjectsGuidanceIntoInboxAndOutbox(t *testing.T) {
	// fake 记录站内事件与 outbox 入队参数。
	fake := &scopeRepositoryFake{
		ownerUserID: 7,
		accountChannels: []db.NotificationChannel{
			{ID: 11, Type: "webhook", EventTypes: ""},
		},
	}
	// notifier 使用替身仓储构造，不启动 worker。
	notifier := NewWithRepository("cid-1", fake, slog.Default())
	// event 是带原始正文的掉线告警。
	event := NotificationEvent{AccountID: "cid-1", Type: EventAccountOffline, Level: "warn", Title: "掉线通知", Body: "原始正文"}
	// notifyEvent 传入稳定幂等键，确保走 outbox 入队而不走同步发送。
	notifier.notifyEvent(context.Background(), event, "test-inbox-guidance")
	if len(fake.recorded) != 1 {
		t.Fatalf("站内事件数量异常: %d", len(fake.recorded))
	}
	if len(fake.enqueued) != 1 {
		t.Fatalf("outbox 入队数量异常: %d", len(fake.enqueued))
	}
	// 两个出口都必须带原因与建议，且保留调用方原始正文。
	for _, body := range []string{fake.recorded[0].Body, fake.enqueued[0].Body} {
		if !strings.Contains(body, "原始正文") || !strings.Contains(body, "原因：") || !strings.Contains(body, "建议：") {
			t.Fatalf("出口正文缺少引导文案: %q", body)
		}
	}
}

// TestCriticalWithoutChannelsEscalatesToSystemInbox 验证严重告警无渠道时写入系统升级事件。
func TestCriticalWithoutChannelsEscalatesToSystemInbox(t *testing.T) {
	// fake 的账号渠道为空，模拟线上零渠道状态。
	fake := &scopeRepositoryFake{ownerUserID: 7}
	// notifier 使用替身仓储构造。
	notifier := NewWithRepository("cid-2", fake, slog.Default())
	// event 是 critical 级别的人工处理告警。
	event := NotificationEvent{AccountID: "cid-2", Type: EventManualInterventionRequired, Level: "critical", Title: "需要人工处理", Body: "订单异常"}
	notifier.NotifyEvent(context.Background(), event)
	if len(fake.recorded) != 2 {
		t.Fatalf("应写入租户事件与系统升级事件，实际: %d", len(fake.recorded))
	}
	// escalation 是第二条系统升级事件。
	escalation := fake.recorded[1]
	if escalation.Scope != db.NotificationScopeSystem || escalation.EventType != EventNotificationDeliveryBlocked || escalation.Level != "critical" {
		t.Fatalf("升级事件属性异常: %+v", escalation)
	}
	if escalation.DedupeKey == "" || !strings.Contains(escalation.Body, "原因：") || !strings.Contains(escalation.Body, "建议：") {
		t.Fatalf("升级事件缺少去重键或引导文案: %+v", escalation)
	}
	if len(fake.enqueued) != 0 {
		t.Fatalf("零渠道时不应入队任何外部投递: %d", len(fake.enqueued))
	}
}

// TestNonCriticalWithoutChannelsDoesNotEscalate 验证普通告警无渠道时不产生系统升级事件。
func TestNonCriticalWithoutChannelsDoesNotEscalate(t *testing.T) {
	// fake 的账号渠道为空。
	fake := &scopeRepositoryFake{ownerUserID: 7}
	// notifier 使用替身仓储构造。
	notifier := NewWithRepository("cid-3", fake, slog.Default())
	notifier.NotifyEvent(context.Background(), NotificationEvent{
		AccountID: "cid-3", Type: EventAutomationReviewMissingTimeout, Level: "info", Title: "求评价", Body: "超时",
	})
	if len(fake.recorded) != 1 || fake.recorded[0].Scope != db.NotificationScopeTenant {
		t.Fatalf("普通告警不应写入系统升级事件: %+v", fake.recorded)
	}
}
