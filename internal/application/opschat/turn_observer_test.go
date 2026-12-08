// turn_observer_test.go 覆盖运营回合过程事件的投影、脱敏、节流与非阻塞投递。

package opschat

import (
	"strings"
	"sync"
	"testing"
	"time"
)

// blockingPublisher 是首次发布即阻塞的发布器，模拟卡住的浏览器连接。
type blockingPublisher struct {
	// started 在首次发布时关闭，便于测试确认 worker 已卡住。
	started chan struct{}
	// release 关闭后发布才返回。
	release chan struct{}
	// once 保证 started 只关闭一次。
	once sync.Once
}

// Publish 阻塞到 release 关闭。
func (p *blockingPublisher) Publish(_ int64, _ ThreadEvent) {
	p.once.Do(func() { close(p.started) })
	<-p.release
}

// countType 统计指定类型的事件数量。
func countType(events []ThreadEvent, kind string) int {
	// total 是命中数量。
	total := 0
	// event 是当前遍历的事件。
	for _, event := range events {
		if event.Type == kind {
			total++
		}
	}
	return total
}

// TestPublisherObserverFiltersSensitiveArgs 验证工具参数摘要过滤敏感键且保留非敏感字段。
func TestPublisherObserverFiltersSensitiveArgs(t *testing.T) {
	// publisher 是记录事件的测试发布器。
	publisher := &fakeThreadPublisher{}
	// obs 是待测试的过程观察者。
	obs := newPublisherTurnObserver(publisher, 7, 42, time.Now)
	obs.OnToolStart("item_update", "c1", map[string]any{
		"item_id": "abc", "cookie": "secret-cookie", "api_key": "sk-xxx",
	})
	obs.Close()
	if len(publisher.events) != 1 || publisher.events[0].Type != "ops.tool_call" {
		t.Fatalf("events = %+v", publisher.events)
	}
	if publisher.events[0].ThreadID != 42 {
		t.Fatalf("ThreadID = %d, want 42", publisher.events[0].ThreadID)
	}
	// summary 是脱敏后的参数摘要。
	summary := publisher.events[0].Tool.ArgsSummary
	if strings.Contains(summary, "secret-cookie") || strings.Contains(summary, "sk-xxx") {
		t.Fatalf("敏感值进入摘要: %s", summary)
	}
	if !strings.Contains(summary, "abc") {
		t.Fatalf("非敏感参数丢失: %s", summary)
	}
}

// TestPublisherObserverThrottlesDelta 验证 80ms 内的重复增量被节流。
func TestPublisherObserverThrottlesDelta(t *testing.T) {
	// publisher 是记录事件的测试发布器。
	publisher := &fakeThreadPublisher{}
	// now 是可控时钟的当前值。
	now := time.Unix(0, 0)
	// obs 是待测试的过程观察者。
	obs := newPublisherTurnObserver(publisher, 7, 42, func() time.Time { return now })
	obs.OnDelta("a")
	now = now.Add(10 * time.Millisecond)
	obs.OnDelta("ab")
	obs.Close()
	// got 是实际返回值。
	if got := countType(publisher.events, "ops.delta"); got != 1 {
		t.Fatalf("delta 帧数 = %d, want 1（80ms 内应节流）", got)
	}
}

// TestPublisherObserverDropsDeltaWhenQueueFull 验证慢消费者不会阻塞回合。
func TestPublisherObserverDropsDeltaWhenQueueFull(t *testing.T) {
	// blocked 是永不消费的发布者。
	blocked := &blockingPublisher{started: make(chan struct{}), release: make(chan struct{})}
	// obs 是待测试的过程观察者。
	obs := newPublisherTurnObserver(blocked, 7, 42, time.Now)
	// 关闭节流，专测队列满时的丢弃。
	obs.minInterval = 0
	// 先让 worker 卡在第一次发布上，把队列留空。
	obs.OnDelta("warmup")
	<-blocked.started
	// done 在投递循环结束后关闭。
	done := make(chan struct{})
	go func() {
		// i 是本次调用的序号。
		for i := 0; i < 50; i++ {
			obs.OnDelta(strings.Repeat("x", i+1))
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(200 * time.Millisecond):
		t.Fatal("队列满时 OnDelta 阻塞了，慢消费者会拖停整个回合")
	}
	close(blocked.release)
	obs.Close()
}

// TestPublisherObserverStats 验证轮次与工具调用次数被累计供埋点读取。
func TestPublisherObserverStats(t *testing.T) {
	// publisher 是记录事件的测试发布器。
	publisher := &fakeThreadPublisher{}
	// obs 是待测试的过程观察者。
	obs := newPublisherTurnObserver(publisher, 7, 42, time.Now)
	obs.OnRound(0)
	obs.OnRound(1)
	obs.OnRound(2)
	obs.OnToolStart("order_list", "c1", nil)
	obs.OnToolEnd("c1", "succeeded", 320, "3 条订单")
	obs.OnToolStart("item_get", "c2", nil)
	obs.Close()
	// rounds、tools 是累计的轮次与工具次数。
	rounds, tools := obs.Stats()
	if rounds != 3 {
		t.Fatalf("rounds = %d, want 3", rounds)
	}
	if tools != 2 {
		t.Fatalf("tools = %d, want 2", tools)
	}
}

// TestPublisherObserverToolEndUpdatesStatus 验证工具结束事件携带状态与耗时。
func TestPublisherObserverToolEndUpdatesStatus(t *testing.T) {
	// publisher 是记录事件的测试发布器。
	publisher := &fakeThreadPublisher{}
	// obs 是待测试的过程观察者。
	obs := newPublisherTurnObserver(publisher, 7, 42, time.Now)
	obs.OnToolEnd("c1", "failed", 80, "账号离线")
	obs.Close()
	if len(publisher.events) != 1 || publisher.events[0].Type != "ops.tool_result" {
		t.Fatalf("events = %+v", publisher.events)
	}
	// step 是工具结束事件快照。
	step := publisher.events[0].Tool
	if step.CallID != "c1" || step.Status != "failed" || step.DurationMS != 80 || step.ResultSummary != "账号离线" {
		t.Fatalf("step = %+v", step)
	}
}

// TestSummarizeArgsTruncatesLongValues 验证超长参数值被截断，避免撑爆 WS 帧。
func TestSummarizeArgsTruncatesLongValues(t *testing.T) {
	// long 是远超单值上限的字符串。
	long := strings.Repeat("字", 200)
	// summary 是脱敏后的参数摘要。
	summary := summarizeArgs(map[string]any{"note": long})
	if len([]rune(summary)) > 240 {
		t.Fatalf("摘要长度 = %d，未被截断", len([]rune(summary)))
	}
}

// TestPublisherObserverRedactsSensitiveResultSummary 验证工具结果摘要里的凭证形态被脱敏。
// 当前白名单工具不返回凭证，但不变式必须有测试保护：将来加入返回凭证的工具即为泄露。
func TestPublisherObserverRedactsSensitiveResultSummary(t *testing.T) {
	// publisher 是记录事件的测试发布器。
	publisher := &fakeThreadPublisher{}
	// obs 是待测试的过程观察者。
	obs := newPublisherTurnObserver(publisher, 7, 42, time.Now)
	obs.OnToolEnd("c1", "failed", 80, "请求失败 cookie=abc123 token:xyz789 password = pw001")
	obs.Close()
	if len(publisher.events) != 1 {
		t.Fatalf("events = %+v", publisher.events)
	}
	// summary 是脱敏后的结果摘要。
	summary := publisher.events[0].Tool.ResultSummary
	// secret 是当前待检查的敏感值。
	for _, secret := range []string{"abc123", "xyz789", "pw001"} {
		if strings.Contains(summary, secret) {
			t.Fatalf("敏感值 %q 进入结果摘要: %s", secret, summary)
		}
	}
	if !strings.Contains(summary, "请求失败") {
		t.Fatalf("非敏感内容丢失: %s", summary)
	}
}
