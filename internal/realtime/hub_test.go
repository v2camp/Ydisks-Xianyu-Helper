package realtime

import (
	"testing"
	"time"
)

// TestHubFiltersByUser 验证只向目标用户投递事件。
func TestHubFiltersByUser(t *testing.T) {
	// hub 是本用例隔离的字符串事件 Hub。
	hub := NewHub[string]()
	defer hub.Close()
	// first、cancelFirst、err 是用户 7 的事件通道、取消函数与订阅错误。
	first, cancelFirst, err := hub.Subscribe(7)
	if err != nil {
		t.Fatalf("订阅失败: %v", err)
	}
	defer cancelFirst()
	// second、cancelSecond、err 是用户 8 的事件通道、取消函数与订阅错误。
	second, cancelSecond, err := hub.Subscribe(8)
	if err != nil {
		t.Fatalf("订阅失败: %v", err)
	}
	defer cancelSecond()
	hub.Publish(7, "hello")
	select {
	case event := <-first: // event 是用户 7 收到的事件内容。
		if event != "hello" {
			t.Fatalf("事件内容错误: %q", event)
		}
	case <-time.After(time.Second):
		t.Fatalf("目标用户未收到事件")
	}
	select {
	case event := <-second: // event 是用户 8 收到的事件内容，应为空。
		t.Fatalf("非目标用户不应收到事件: %q", event)
	case <-time.After(50 * time.Millisecond):
	}
}

// TestHubSlowSubscriberDropped 验证慢消费者被移除而不阻塞发布者。
func TestHubSlowSubscriberDropped(t *testing.T) {
	// hub 是本用例隔离的整数事件 Hub。
	hub := NewHub[int]()
	defer hub.Close()
	// events、cancel、err 是用户 1 的事件通道、取消函数与订阅错误。
	events, cancel, err := hub.Subscribe(1)
	if err != nil {
		t.Fatalf("订阅失败: %v", err)
	}
	defer cancel()
	for index := 0; index <= subscriberBuffer; index++ { // index 是本次发布的序号。
		hub.Publish(1, index)
	}
	select {
	case _, ok := <-events: // ok 表示事件通道是否仍处于打开状态。
		if ok {
			// 通道已被关闭前可能先读到缓冲事件，继续读到关闭为止。
			for range events {
			}
		}
	case <-time.After(time.Second):
		t.Fatalf("慢消费者未被移除")
	}
}

// TestHubCancelIdempotent 验证重复取消不 panic。
func TestHubCancelIdempotent(t *testing.T) {
	// hub 是本用例隔离的整数事件 Hub。
	hub := NewHub[int]()
	// cancel 是用户 1 的订阅取消函数；err 是订阅错误。
	_, cancel, err := hub.Subscribe(1)
	if err != nil {
		t.Fatalf("订阅失败: %v", err)
	}
	cancel()
	cancel()
}
