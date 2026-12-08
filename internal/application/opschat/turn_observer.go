// turn_observer.go 把 Agent 过程事件投影为运营线程实时事件。
//
// 这一层负责三件 agent 包不该知道的事：敏感参数脱敏、增量节流、非阻塞投递。
// 慢消费者（卡住的浏览器标签）不得拖慢回合，因此 delta 在队列满时直接丢弃；
// 累积正文保证丢帧后仍能由后续帧或最终落库消息覆盖。

package opschat

import (
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	// deltaPushInterval 是增量事件的最小推送间隔；更密的帧对观感没有增益。
	deltaPushInterval = 80 * time.Millisecond
	// observerQueueSize 是过程事件的投递队列容量；满时 delta 丢弃、工具事件等待。
	observerQueueSize = 8
	// argValueLimit 是单个参数值的字符上限。
	argValueLimit = 60
	// argSummaryLimit 是参数摘要的总字符上限。
	argSummaryLimit = 200
	// resultSummaryLimit 是工具结果摘要的字符上限。
	resultSummaryLimit = 200
)

// sensitiveArgKeys 是禁止出现在参数摘要中的键名片段，小写比较。
var sensitiveArgKeys = []string{"cookie", "token", "api_key", "apikey", "password", "secret", "authorization"}

// TurnObserver 接收回合过程事件；nil 表示不观察。
type TurnObserver interface {
	// OnRound 接收回合序号，从 0 开始；用于埋点统计实际轮次。
	OnRound(round int)
	// OnDelta 接收累积回复正文。
	OnDelta(accumulated string)
	// OnToolStart 接收工具调用开始；args 是模型原始入参，由实现负责脱敏。
	OnToolStart(toolName, callID string, args map[string]any)
	// OnToolEnd 接收工具调用结束。
	OnToolEnd(callID, status string, durationMS int64, resultSummary string)
}

// publisherTurnObserver 把过程事件投影为线程事件并异步投递。
// 事件由单个投递协程串行发布，保证同一回合的事件顺序与 seq 一致。
type publisherTurnObserver struct {
	// publisher 是线程事件发布端口；nil 时只累计统计。
	publisher ThreadPublisher
	// userID 是事件归属管理员。
	userID int64
	// threadID 是事件归属线程。
	threadID int64
	// clock 返回当前时刻；测试可注入。
	clock func() time.Time
	// minInterval 是增量推送的最小间隔；测试可置 0 关闭节流。
	minInterval time.Duration

	// mu 保护 seq、lastPush、rounds、tools 与 closed。
	mu sync.Mutex
	// seq 是增量事件序号，单调递增。
	seq int64
	// lastPush 是上次推送时刻，用于节流。
	lastPush time.Time
	// rounds 是已观察到的最大回合数。
	rounds int
	// tools 是已开始的工具调用次数。
	tools int
	// closed 表示已关闭，不再接受事件。
	closed bool

	// queue 是待投递事件队列。
	queue chan ThreadEvent
	// done 在关闭时关闭，用于中断阻塞中的投递。
	done chan struct{}
	// wg 等待投递协程退出。
	wg sync.WaitGroup
}

// newPublisherTurnObserver 构造观察者并启动投递协程。
// publisher 为 nil 时只累计统计，不发布事件。
func newPublisherTurnObserver(publisher ThreadPublisher, userID, threadID int64, clock func() time.Time) *publisherTurnObserver {
	if clock == nil {
		clock = time.Now
	}
	// observer 是本次回合的过程观察者。
	observer := &publisherTurnObserver{
		publisher: publisher, userID: userID, threadID: threadID, clock: clock,
		minInterval: deltaPushInterval,
		queue:       make(chan ThreadEvent, observerQueueSize),
		done:        make(chan struct{}),
	}
	observer.wg.Add(1)
	go observer.deliver()
	return observer
}

// deliver 串行消费队列并发布事件；关闭后先排空队列再退出。
func (o *publisherTurnObserver) deliver() {
	defer o.wg.Done()
	for {
		select {
		case <-o.done:
			// 关闭后把已入队的事件发完，避免丢失工具结果。
			for {
				select {
				// event 是当前遍历的事件。
				case event := <-o.queue:
					o.publish(event)
				default:
					return
				}
			}
		// event 是当前遍历的事件。
		case event := <-o.queue:
			o.publish(event)
		}
	}
}

// publish 发布单个事件；发布端口为空时忽略。
func (o *publisherTurnObserver) publish(event ThreadEvent) {
	if o.publisher != nil {
		o.publisher.Publish(o.userID, event)
	}
}

// OnRound 记录回合序号；序号从 0 开始，统计时换算成已发生的回合数。
func (o *publisherTurnObserver) OnRound(round int) {
	o.mu.Lock()
	if round+1 > o.rounds {
		o.rounds = round + 1
	}
	o.mu.Unlock()
}

// OnDelta 按节流间隔投递累积正文；队列满时丢弃本帧。
func (o *publisherTurnObserver) OnDelta(accumulated string) {
	if accumulated == "" {
		return
	}
	o.mu.Lock()
	if o.closed {
		o.mu.Unlock()
		return
	}
	// now 是本次推送的判定时刻。
	now := o.clock()
	if o.minInterval > 0 && now.Sub(o.lastPush) < o.minInterval {
		o.mu.Unlock()
		return
	}
	o.lastPush = now
	o.seq++
	// seq 是本次增量的序号快照。
	seq := o.seq
	o.mu.Unlock()
	// 非阻塞投递：队列满说明消费端已卡住，丢帧比拖停回合安全。
	select {
	case o.queue <- ThreadEvent{Type: "ops.delta", ThreadID: o.threadID, Delta: accumulated, Seq: seq}:
	default:
	}
}

// OnToolStart 投递工具开始事件并累计次数。
// 工具事件不允许丢弃，因此走阻塞投递；阻塞由队列容量与关闭信号共同兜底。
func (o *publisherTurnObserver) OnToolStart(toolName, callID string, args map[string]any) {
	o.mu.Lock()
	if o.closed {
		o.mu.Unlock()
		return
	}
	o.tools++
	o.lastPush = o.clock()
	o.mu.Unlock()
	o.push(ThreadEvent{Type: "ops.tool_call", ThreadID: o.threadID, Tool: &ToolStep{
		Name: toolName, CallID: callID, ArgsSummary: summarizeArgs(args), Status: "running",
	}})
}

// OnToolEnd 投递工具结束事件。
func (o *publisherTurnObserver) OnToolEnd(callID, status string, durationMS int64, resultSummary string) {
	o.mu.Lock()
	if o.closed {
		o.mu.Unlock()
		return
	}
	o.lastPush = o.clock()
	o.mu.Unlock()
	o.push(ThreadEvent{Type: "ops.tool_result", ThreadID: o.threadID, Tool: &ToolStep{
		CallID: callID, Status: status, DurationMS: durationMS,
		ResultSummary: truncateRunes(redactSensitiveText(resultSummary), resultSummaryLimit),
	}})
}

// sensitiveTextPattern 匹配「敏感键=值」或「敏感键: 值」形态的文本片段。
// 工具结果摘要无法按结构脱敏，只能按常见凭证形态做替换。
var sensitiveTextPattern = regexp.MustCompile(`(?i)\b(cookie|token|api_key|apikey|password|secret|authorization)\b\s*[=:]\s*\S+`)

// redactSensitiveText 把文本中的敏感键值对替换为「键=***」。
// 这不是完备的脱敏，只覆盖凭证以键值对形态出现在结果里的常见情形。
func redactSensitiveText(text string) string {
	if text == "" {
		return ""
	}
	return sensitiveTextPattern.ReplaceAllString(text, "${1}=***")
}

// push 阻塞投递事件；关闭后立即放弃，不向已关闭通道发送。
func (o *publisherTurnObserver) push(event ThreadEvent) {
	select {
	case o.queue <- event:
	case <-o.done:
	}
}

// Stats 返回累计的回合数与工具调用次数，供埋点写入。
func (o *publisherTurnObserver) Stats() (rounds, tools int) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.rounds, o.tools
}

// Close 停止接受事件、排空队列并等待投递协程退出；可重复调用。
func (o *publisherTurnObserver) Close() {
	if o == nil {
		return
	}
	o.mu.Lock()
	if o.closed {
		o.mu.Unlock()
		return
	}
	o.closed = true
	o.mu.Unlock()
	close(o.done)
	o.wg.Wait()
}

// summarizeArgs 生成脱敏参数摘要：过滤敏感键，单值截断 60 字符，整体截断 200 字符。
func summarizeArgs(args map[string]any) string {
	if len(args) == 0 {
		return ""
	}
	// keys 是过滤后的参数名，排序保证摘要稳定可比。
	keys := make([]string, 0, len(args))
	// key 是当前遍历的参数名。
	for key := range args {
		if isSensitiveArgKey(key) {
			continue
		}
		keys = append(keys, key)
	}
	sort.Strings(keys)
	// parts 是「键=值」片段。
	parts := make([]string, 0, len(keys))
	// key 是当前遍历的参数名。
	for _, key := range keys {
		parts = append(parts, key+"="+truncateRunes(formatArgValue(args[key]), argValueLimit))
	}
	return truncateRunes(strings.Join(parts, ", "), argSummaryLimit)
}

// isSensitiveArgKey 判断参数名是否命中敏感键集合。
func isSensitiveArgKey(key string) bool {
	// lower 是统一小写后的参数名。
	lower := strings.ToLower(key)
	// sensitive 是当前遍历的敏感键片段。
	for _, sensitive := range sensitiveArgKeys {
		if strings.Contains(lower, sensitive) {
			return true
		}
	}
	return false
}

// formatArgValue 把参数值格式化为单行文本。
func formatArgValue(value any) string {
	// typed 是断言后的具体类型值。
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	default:
		// encoded、err 是序列化结果与失败原因；失败时回落占位符。
		encoded, err := json.Marshal(typed)
		if err != nil {
			return "…"
		}
		return string(encoded)
	}
}

// truncateRunes 按字符截断文本并追加省略号；limit 非正时原样返回。
func truncateRunes(text string, limit int) string {
	if limit <= 0 {
		return text
	}
	// runes 是按字符切分的文本。
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit]) + "…"
}
