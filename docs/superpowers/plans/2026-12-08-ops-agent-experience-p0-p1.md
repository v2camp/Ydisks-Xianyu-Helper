# 运营 Agent 交互体验 P0/P1 实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [x]`) syntax for tracking.

**Goal:** 把运营 Agent 的「黑盒等待」改成「可看见的流式过程 + 可中断 + 可诊断」，不改 Agent 引擎。

**Architecture:** 在 `internal/agent` 的 `ModelClient` 端口上增加可选的流式补全与过程观察者两个接口，默认实现保持非流式行为不变（客服 Agent 零改动）；`opschat` 把观察者投影成 `ops.delta` / `ops.tool_call` / `ops.tool_result` 三类 WS 事件；前端用「临时流式气泡 + 工具步骤折叠」渲染，收到落库消息即替换。

**Tech Stack:** Go 1.26、go-openai v1.41.2（`CreateChatCompletionStream`）、React 19 + Vite、SQLite/PostgreSQL 双方言。

**Spec:** `docs/superpowers/specs/2026-12-06-ops-agent-chat-design.md`。本计划修订其 §3 非目标（移除「不做流式逐字输出」）与 §6.2 回合链路，实施时同批更新该文档。

## Global Constraints

- 新增或修改的声明必须有中文语义注释，覆盖参数、字段与返回值；禁止占位注释。
- 改 HTTP 接口三步：改 `api/openapi.yaml` → `npm run api:generate --prefix frontend` → `make api-check`。
- 每次迁移保持 SQLite 与 PostgreSQL 编号与最终 schema 一致；布尔列写 `INTEGER`，比较用 `0`/`1`。
- 前端语义色只在 `frontend/shared/ui/tokens.ts` 定义；禁止 blue/sky/emerald/amber/red/purple 等调色板类名。
- feature 之间禁止引用内部文件；组件禁止直接 fetch，只能经本 feature 的 `api.ts`。
- 一个任务一条提交，首行中文类型加简述；测试与改动同批提交。
- 改前端源码后必须 `npm --prefix frontend run build`，并单独一条 `build(webui): 重建前端嵌入产物` 提交。
- 本机禁止并发跑多个 go 命令；产物输出到 `/tmp`。
- `internal/agent` 与 `internal/application/opschat` 当前不在核心链路 5 包清单内，但仍须为每个新增分支补聚焦测试。

## Review Focus

1. **tool_calls 分片累积**：部分 OpenAI 兼容实现（DeepSeek、豆包、vLLM）不保证 `Index` 连续，且 `Function.Name` 可能分片下发。按 Index 累积且对 name 用字符串拼接，否则工具名被截断成半个单词。
2. **流式中途断连**：SSE 在已收到部分正文后断开。已收到正文非空时按成功返回该正文，否则报错——不能因为尾帧缺失把一段有效回复判成失败。
3. **WS 慢消费者丢帧**：Hub 缓冲写满时转发协程会阻塞。delta 推送必须非阻塞丢弃，否则一个卡住的浏览器标签会拖停整个回合。
4. **取消与落库竞态**：用户点取消的同时回合恰好产出最终回复。落库与取消标记互斥，两者只能生效一个，不能既写「已取消」又追加回复。
5. **工具参数含敏感键**：模型可能把 `cookie`、`api_key` 塞进工具参数。过程摘要必须按键名过滤敏感值，只保留截断后的非敏感字段。

---

### Task 1: 预算自洽与失败分类

**Files:**
- Modify: `internal/agent/budget.go`
- Modify: `internal/agent/ports.go:83-97`
- Modify: `internal/agent/loop.go:55-101`
- Modify: `internal/agent/model_default.go:21-78`
- Create: `internal/application/opschat/turn_errors.go`
- Modify: `internal/application/opschat/turns.go:208-247`
- Modify: `internal/composition/runtime/ops_agent_runner.go:99`
- Test: `internal/agent/budget_test.go`、`internal/agent/loop_test.go`、`internal/application/opschat/turn_errors_test.go`、`internal/application/opschat/turns_test.go`

**Interfaces:**
- Produces: `agent.Budget.StepTimeout time.Duration`；`agent.StepRequest.Timeout time.Duration`；`opschat.TurnErrorKind` 及其 6 个常量；`opschat.ClassifyTurnError(err error) TurnErrorKind`；`opschat.TurnErrorText(kind TurnErrorKind) string`；哨兵错误 `opschat.ErrTurnBudgetExhausted`、`ErrTurnModelTimeout`、`ErrTurnModelUnavailable`、`ErrTurnToolFailed`、`ErrTurnCancelled`。

- [x] **Step 1: 写失败测试，钉住预算默认值与剩余预算提前终止**

```go
func TestBudgetStepTimeoutDefault(t *testing.T) {
	got := Budget{}.normalized()
	if got.StepTimeout != 20*time.Second {
		t.Fatalf("StepTimeout = %v, want 20s", got.StepTimeout)
	}
}

func TestLoopStopsWhenRemainingBudgetTooShort(t *testing.T) {
	loop := NewLoop(stubModel{}, nil, Budget{StepTimeout: 20 * time.Second, TotalTimeout: 5 * time.Second}, nil)
	_, err := loop.Run(context.Background(), Session{}, engine.GenerateRequest{Current: "hi"})
	if !errors.Is(err, ErrBudgetExhausted) {
		t.Fatalf("err = %v, want ErrBudgetExhausted", err)
	}
}
```

- [x] **Step 2: 运行测试确认失败**

Run: `go test ./internal/agent -run 'TestBudgetStepTimeoutDefault|TestLoopStopsWhenRemainingBudgetTooShort' -v -count=1`
Expected: FAIL，`StepTimeout` 字段不存在。

- [x] **Step 3: 加字段与提前终止**

`budget.go` 加 `defaultStepTimeout = 20 * time.Second` 与 `StepTimeout` 字段（`normalized` 里回落）。`ports.go` 的 `StepRequest` 加 `Timeout time.Duration`（0 表示用默认）。`loop.go` 每轮 `l.model.Step` 前插入：

```go
if deadline, ok := loopCtx.Deadline(); ok && time.Until(deadline) < l.budget.StepTimeout/2 {
	return "", fmt.Errorf("%w：剩余预算不足以完成下一次模型调用", ErrBudgetExhausted)
}
```

`model_default.go` 的 `Step` 用 `req.Timeout` 覆盖 `modelStepTimeout`，0 时回落默认。

- [x] **Step 4: 写失败测试，钉住六类失败的分类与文案**

```go
func TestClassifyTurnError(t *testing.T) {
	cases := []struct {
		err  error
		want TurnErrorKind
	}{
		{ErrTurnBudgetExhausted, TurnErrorBudgetExhausted},
		{ErrTurnModelTimeout, TurnErrorModelTimeout},
		{ErrTurnModelUnavailable, TurnErrorModelUnavailable},
		{context.Canceled, TurnErrorCancelled},
		{context.DeadlineExceeded, TurnErrorModelTimeout},
		{errors.New("随机错误"), TurnErrorUnknown},
	}
	for _, c := range cases {
		if got := ClassifyTurnError(c.err); got != c.want {
			t.Errorf("ClassifyTurnError(%v) = %v, want %v", c.err, got, c.want)
		}
	}
}

func TestTurnErrorTextDistinguishesBudgetFromTimeout(t *testing.T) {
	if TurnErrorText(TurnErrorBudgetExhausted) == TurnErrorText(TurnErrorModelTimeout) {
		t.Fatal("预算耗尽与模型超时必须给出不同文案")
	}
}
```

- [x] **Step 5: 实现 turn_errors.go**

```go
type TurnErrorKind string

const (
	TurnErrorBudgetExhausted TurnErrorKind = "budget_exhausted"
	TurnErrorModelTimeout    TurnErrorKind = "model_timeout"
	TurnErrorModelUnavailable TurnErrorKind = "model_unavailable"
	TurnErrorToolFailed      TurnErrorKind = "tool_failed"
	TurnErrorCancelled       TurnErrorKind = "cancelled"
	TurnErrorUnknown         TurnErrorKind = "unknown"
)
```

文案固定为：预算耗尽 →「任务超出单次处理上限（最多 4 轮工具调用），请拆分后重试。」；模型超时 →「模型响应超时，请稍后重试或更换更快的模型。」；模型不可用 →「AI 模型未配置或密钥无效，请前往 AI 设置检查。」；已取消 →「已取消本次处理。」；其他 →「运营 Agent 处理失败，请稍后重试。」

`turns.go` 的 `runTurn` 把 `appendSystemMessage` 的固定文案换成 `opschatapp.TurnErrorText(ClassifyTurnError(runErr))`。

- [x] **Step 6: 转换 agent 错误为 opschat 哨兵错误**

`ops_agent_runner.go` 的 `Run` 末尾包一层：`agent.ErrBudgetExhausted` → `opschat.ErrTurnBudgetExhausted`，`context.DeadlineExceeded` → `ErrTurnModelTimeout`，`modelConfig` 的配置错误 → `ErrTurnModelUnavailable`。

- [x] **Step 7: 修正运营预算数值**

`ops_agent_runner.go:99` 改为：

```go
agent.Budget{TotalTimeout: 120 * time.Second, MaxRounds: 4, MaxCallsPerRound: 4, ToolTimeout: 15 * time.Second, StepTimeout: 20 * time.Second}
```

校验：5 次补全 × 20s = 100s < 120s，余 20s 给工具。

- [x] **Step 8: 跑测试并提交**

Run: `go test ./internal/agent ./internal/application/opschat ./internal/composition/runtime -count=1`
Expected: PASS

```bash
git add internal/agent internal/application/opschat internal/composition/runtime
git commit -m "fix(ops-agent): 修正回合预算自洽并区分六类失败文案"
```

---

### Task 2: 流式补全端口

**Files:**
- Modify: `internal/agent/ports.go`
- Modify: `internal/agent/model_default.go`
- Modify: `internal/agent/loop.go`
- Test: `internal/agent/model_stream_test.go`

**Interfaces:**
- Consumes: Task 1 的 `StepRequest.Timeout`。
- Produces: `agent.StreamingModelClient` 接口，方法 `StepStream(ctx context.Context, req StepRequest, onProgress func(accumulated string)) (StepResult, error)`；`DefaultModelClient` 实现该方法。

- [x] **Step 1: 写失败测试，用 httptest 返回 SSE 帧**

```go
func TestStepStreamAccumulatesTextAndToolCalls(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		frames := []string{
			`{"choices":[{"delta":{"content":"查"}}]}`,
			`{"choices":[{"delta":{"content":"询中"}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c1","function":{"name":"order_","arguments":"{\"ac"}}]}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"name":"list","arguments":"count\":3}"}}]}}]}`,
		}
		for _, f := range frames {
			fmt.Fprintf(w, "data: %s\n\n", f)
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	client := DefaultModelClient{}
	var lastProgress string
	result, err := client.StepStream(context.Background(), StepRequest{
		APIKey: "k", BaseURL: srv.URL, Model: "m", Timeout: 5 * time.Second,
	}, func(accumulated string) { lastProgress = accumulated })
	if err != nil {
		t.Fatalf("StepStream: %v", err)
	}
	if result.Content != "查询中" || lastProgress != "查询中" {
		t.Fatalf("content = %q, progress = %q", result.Content, lastProgress)
	}
	if len(result.ToolCalls) != 1 || result.ToolCalls[0].Name != "order_list" {
		t.Fatalf("tool calls = %+v", result.ToolCalls)
	}
	if result.ToolCalls[0].Args["account"] != "3" {
		t.Fatalf("args = %+v", result.ToolCalls[0].Args)
	}
}
```

- [x] **Step 2: 写失败测试，钉住断连时保留已收到正文**

```go
func TestStepStreamKeepsPartialContentOnDisconnect(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, `data: {"choices":[{"delta":{"content":"部分"}}]}`+"\n\n")
		// 刻意不写 [DONE]，连接随即断开。
	}))
	defer srv.Close()
	result, err := DefaultModelClient{}.StepStream(context.Background(), StepRequest{
		APIKey: "k", BaseURL: srv.URL, Model: "m", Timeout: 5 * time.Second,
	}, func(string) {})
	if err != nil {
		t.Fatalf("已收到正文时不应报错: %v", err)
	}
	if result.Content != "部分" {
		t.Fatalf("content = %q, want 部分", result.Content)
	}
}
```

- [x] **Step 3: 运行确认失败**

Run: `go test ./internal/agent -run 'TestStepStream' -v -count=1`
Expected: FAIL，`StepStream` 未定义。

- [x] **Step 4: 实现 StepStream**

用 `client.CreateChatCompletionStream`，`defer stream.Close()`，循环 `stream.Recv()`。按 Index 累积工具调用：

```go
// accumulator 按 Index 累积单个工具调用的分片字段。
type accumulator struct {
	id   string
	name strings.Builder
	args strings.Builder
}
```

`name` 必须用 `+=` 而非赋值，`Index` 为 nil 时按 0 处理。正文累积后回调 `onProgress(accumulated)`。`io.EOF` 正常结束；其他错误在已收到正文非空时返回该正文并丢弃错误（对应 Review Focus 第 2 条）。

- [x] **Step 5: Loop 优先走流式**

```go
if l.observer != nil {
	if streaming, ok := l.model.(StreamingModelClient); ok {
		result, err = streaming.StepStream(loopCtx, stepReq, l.observer.OnProgress)
	} else {
		result, err = l.model.Step(loopCtx, stepReq)
	}
} else {
	result, err = l.model.Step(loopCtx, stepReq)
}
```

`observer` 字段在 Task 3 落地，本任务先加字段并保持 `NewLoop` 传 nil。

- [x] **Step 6: 跑测试并提交**

Run: `go test ./internal/agent -count=1`
Expected: PASS，且既有 `loop_test.go`、`replier_test.go` 全绿（客服链路非流式路径未变）。

```bash
git add internal/agent
git commit -m "feat(agent): 增加可选流式补全端口并累积分片工具调用"
```

---

### Task 3: 回合过程事件外发

**Files:**
- Modify: `internal/agent/ports.go`（Observer 接口）
- Modify: `internal/agent/loop.go`（`NewLoopWithObserver`）
- Create: `internal/application/opschat/turn_observer.go`
- Modify: `internal/application/opschat/threads.go:104-116`（ThreadEvent 扩展）
- Modify: `internal/application/opschat/turns.go`
- Modify: `internal/composition/runtime/ops_agent_runner.go`
- Modify: `internal/server/ops_thread_events.go:77-92`
- Test: `internal/application/opschat/turn_observer_test.go`、`internal/server/ops_thread_events_test.go`

**Interfaces:**
- Consumes: Task 2 的 `StreamingModelClient`。
- Produces: `agent.Observer` 接口（`OnRound(round int)`、`OnProgress(accumulated string)`、`OnToolStart(call ToolCall)`、`OnToolEnd(call ToolCall, result string, err error, elapsed time.Duration)`）；`agent.NewLoopWithObserver(model ModelClient, tools ToolSource, budget Budget, observer Observer, logger *slog.Logger) *Loop`；`opschat.TurnObserver` 接口（`OnDelta(accumulated string)`、`OnToolStart(toolName, callID string, args map[string]any)`、`OnToolEnd(callID, status string, durationMS int64, resultSummary string)`）；`opschat.ToolStep` 结构；`ThreadEvent.Delta`、`ThreadEvent.Seq`、`ThreadEvent.Tool` 字段；`opschat.TurnInput.Observer TurnObserver`。

两个 Observer 是刻意的双层：`agent.Observer` 只搬运原始调用，`opschat.TurnObserver` 负责脱敏、节流与事件投影。适配在 `ops_agent_runner.go` 内完成，`agent` 包不引入摘要规则。

- [x] **Step 1: 写失败测试，钉住事件投影与敏感参数过滤**

```go
func TestPublisherObserverFiltersSensitiveArgs(t *testing.T) {
	hub := &recordingPublisher{}
	obs := newPublisherTurnObserver(hub, 7, 42, time.Now)
	obs.OnToolStart("item_update", "c1", map[string]any{
		"item_id": "abc", "cookie": "secret-cookie", "api_key": "sk-xxx",
	})
	if len(hub.events) != 1 || hub.events[0].Type != "ops.tool_call" {
		t.Fatalf("events = %+v", hub.events)
	}
	summary := hub.events[0].Tool.ArgsSummary
	if strings.Contains(summary, "secret-cookie") || strings.Contains(summary, "sk-xxx") {
		t.Fatalf("敏感值进入摘要: %s", summary)
	}
	if !strings.Contains(summary, "abc") {
		t.Fatalf("非敏感参数丢失: %s", summary)
	}
}

func TestPublisherObserverThrottlesDelta(t *testing.T) {
	hub := &recordingPublisher{}
	now := time.Unix(0, 0)
	obs := newPublisherTurnObserver(hub, 7, 42, func() time.Time { return now })
	obs.OnDelta("a")
	now = now.Add(10 * time.Millisecond)
	obs.OnDelta("ab")
	if got := countType(hub.events, "ops.delta"); got != 1 {
		t.Fatalf("delta 帧数 = %d, want 1（80ms 内应节流）", got)
	}
}

func TestPublisherObserverDropsDeltaWhenQueueFull(t *testing.T) {
	// blocked 是永不消费的发布者，模拟卡住的浏览器连接。
	blocked := &blockingPublisher{release: make(chan struct{})}
	defer close(blocked.release)
	obs := newPublisherTurnObserver(blocked, 7, 42, time.Now)
	obs.minInterval = 0 // 关闭节流，专测队列满时的丢弃
	done := make(chan struct{})
	go func() {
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
}
```

- [x] **Step 2: 运行确认失败**

Run: `go test ./internal/application/opschat -run 'TestPublisherObserver' -v -count=1`
Expected: FAIL，`newPublisherTurnObserver` 未定义。

- [x] **Step 3: 定义 Observer 与 ThreadEvent 扩展**

`agent.Observer` 四方法（`OnRound` 供埋点统计轮次）。`opschat`：

```go
// ToolStep 是一次工具调用的过程快照；参数与结果均为脱敏摘要。
type ToolStep struct {
	Name          string
	CallID        string
	ArgsSummary   string
	ResultSummary string
	Status        string
	DurationMS    int64
}

// TurnObserver 接收回合过程事件；nil 表示不观察。
// args 是模型原始入参，由实现负责脱敏，调用方不得直接外发。
type TurnObserver interface {
	OnDelta(accumulated string)
	OnToolStart(toolName, callID string, args map[string]any)
	OnToolEnd(callID, status string, durationMS int64, resultSummary string)
}
```

`ThreadEvent` 加 `Delta string`、`Seq int64`、`Tool *ToolStep`。`TurnInput` 加 `Observer TurnObserver`。

- [x] **Step 4: 实现 publisherTurnObserver（含非阻塞投递）**

节流常量 `deltaPushInterval = 80 * time.Millisecond`，实例字段 `minInterval time.Duration` 默认取该常量（测试可置 0 关闭节流）。字段含 `mu sync.Mutex`、`seq int64`、`lastPush time.Time`、`rounds int`、`tools int`、`queue chan ThreadEvent`（容量 8）、`done chan struct{}`、`wg sync.WaitGroup`。

**关键**：`realtime.Hub.Publish` 在缓冲写满时会阻塞。observer 构造时启动一个 worker goroutine 消费 `queue`（容量 8）并调 `publisher.Publish`；`OnDelta` 用非阻塞 `select` 投递，队满即丢弃（累积全文保证丢帧安全）；`OnToolStart`/`OnToolEnd` 阻塞投递（过程事件不能丢）。`Close()` 关闭 `queue` 并 `wg.Wait()`，由 `runTurn` 在 defer 中调用。

参数摘要函数：

```go
// summarizeArgs 生成脱敏参数摘要：过滤敏感键，单值截断 60 字符，整体截断 200 字符。
func summarizeArgs(args map[string]any) string
```

敏感键集合：`cookie`、`token`、`api_key`、`apikey`、`password`、`secret`、`authorization`（不区分大小写，子串命中即过滤）。

- [x] **Step 5: runTurn 注入观察者并记录计数**

`runTurn` 在调用 `runner.Run` 前构造 observer（仅 `s.publisher != nil` 时构造，否则传 nil 保持纯落库行为），放进 `TurnInput`，并用 `defer observer.Close()` 收口 worker goroutine。回合结束读 `observer.Stats()`（Task 6 消费）。

适配在 `ops_agent_runner.go`：实现一个 `agent.Observer`，把 `OnToolStart(call ToolCall)` 转成 `TurnObserver.OnToolStart(call.Name, call.ID, call.Args)`，`OnToolEnd` 的 `err` 转 `status`（`succeeded` / `failed`），`result` 截断 200 字符后作为 `resultSummary`。`agent` 包不感知摘要规则。

- [x] **Step 6: 扩展 WS 帧并写测试**

`newOpsThreadEventFrame` 增加：

```go
if event.Delta != "" {
	frame["delta"] = event.Delta
	frame["seq"] = event.Seq
}
if event.Tool != nil {
	frame["tool"] = map[string]any{
		"name": event.Tool.Name, "call_id": event.Tool.CallID,
		"args_summary": event.Tool.ArgsSummary, "result_summary": event.Tool.ResultSummary,
		"status": event.Tool.Status, "duration_ms": event.Tool.DurationMS,
	}
}
```

测试断言三类帧的 JSON 键存在且 `ops.message` 帧不受影响。

- [x] **Step 7: 跑测试并提交**

Run: `go test ./internal/agent ./internal/application/opschat ./internal/server -count=1`
Expected: PASS

```bash
git add internal/agent internal/application/opschat internal/composition/runtime internal/server
git commit -m "feat(ops-agent): 外发流式增量与工具调用过程事件"
```

---

### Task 4: 前端流式气泡与过程折叠

**Files:**
- Modify: `frontend/app/features/ops-agent/state.ts:45-82`
- Modify: `frontend/app/features/ops-agent/models.ts`
- Modify: `frontend/app/features/ops-agent/hooks.ts:337-353`
- Create: `frontend/app/features/ops-agent/components/OpsTurnTrace.tsx`
- Modify: `frontend/app/features/ops-agent/components/OpsMessageList.tsx`
- Modify: `frontend/app/features/ops-agent/pages/OpsAgent.tsx`
- Test: `frontend/app/features/ops-agent/state.test.ts`、`frontend/app/features/ops-agent/components/OpsTurnTrace.test.tsx`、`frontend/app/features/ops-agent/hooks.test.tsx`

**Interfaces:**
- Consumes: Task 3 的 `ops.delta`、`ops.tool_call`、`ops.tool_result` 帧。
- Produces: `OpsEventFrameType` 增加 `'ops.delta' | 'ops.tool_call' | 'ops.tool_result'`；`OpsEventFrame` 增加 `delta?: string`、`seq?: number`、`tool?: OpsToolStepView`；`useOpsThreads()` 返回值增加 `streaming: { content: string; tools: OpsToolStepView[] }`。

- [x] **Step 1: 写失败测试，钉住帧解析与丢弃过期帧**

```tsx
test('parseOpsEventFrame 解析增量与工具过程帧', () => {
  expect(parseOpsEventFrame({ type: 'ops.delta', thread_id: 5, delta: '查询', seq: 3 }))
    .toMatchObject({ type: 'ops.delta', threadId: 5, delta: '查询', seq: 3 });
  expect(parseOpsEventFrame({ type: 'ops.tool_call', thread_id: 5, tool: { name: 'order_list', call_id: 'c1', status: 'running' } }))
    .toMatchObject({ type: 'ops.tool_call', tool: { name: 'order_list', status: 'running' } });
});

test('seq 小于已应用序号的增量被丢弃', () => {
  const next = applyDelta({ content: '查询', seq: 5 }, '查询订单', 4);
  expect(next).toEqual({ content: '查询', seq: 5 });
});
```

- [x] **Step 2: 运行确认失败**

Run: `npm --prefix frontend run test -- ops-agent/state.test.ts`
Expected: FAIL，`applyDelta` 未定义。

- [x] **Step 3: 实现帧解析与状态归并**

`state.ts` 加 `applyDelta(current: { content: string; seq: number }, delta: string, seq: number)`，`seq <= current.seq` 时原样返回。`ops.tool_call` 按 `call_id` upsert 到工具列表；`ops.tool_result` 更新同 `call_id` 的 `status`/`resultSummary`/`durationMs`。

新增视图转换，把后端的 snake_case 帧载荷转成前端 camelCase 模型。`models.ts` 定义两个类型：`OpsToolStepDTO`（`name`、`call_id`、`args_summary?`、`result_summary?`、`status`、`duration_ms?`）与 `OpsToolStepView`（`name`、`callId`、`argsSummary`、`resultSummary`、`status`、`durationMs`）。`state.ts` 定义 `EMPTY_STREAMING: OpsStreamingState = { content: '', seq: 0, tools: [] }`。

```ts
/** toOpsToolStepView 把工具过程帧载荷转换为视图模型；缺失字段按空串与 0 回落。 */
export const toOpsToolStepView = (raw: OpsToolStepDTO): OpsToolStepView => ({
  name: raw.name, callId: raw.call_id, argsSummary: raw.args_summary ?? '',
  resultSummary: raw.result_summary ?? '', status: raw.status, durationMs: raw.duration_ms ?? 0,
});
```

- [x] **Step 4: hooks 接入 streaming 状态**

新增 `const [streaming, setStreaming] = useState<OpsStreamingState>(EMPTY_STREAMING)`。事件回调里：

- `ops.delta` → `setStreaming(cur => ({ ...cur, ...applyDelta(cur, delta, seq) }))`
- `ops.tool_call` / `ops.tool_result` → 更新 `cur.tools`
- `ops.message` 且 `actor === 'agent'` → `setStreaming(EMPTY_STREAMING)`
- `ops.agent_status` 终态 → `setStreaming(EMPTY_STREAMING)`
- `selectThread` 切换时 → `setStreaming(EMPTY_STREAMING)`

- [x] **Step 5: 写 OpsTurnTrace 组件测试并实现**

```tsx
test('工具步骤折叠展示并区分成功与失败', () => {
  render(<OpsTurnTrace steps={[
    { name: 'order_list', callId: 'c1', status: 'succeeded', durationMs: 320, resultSummary: '3 条订单' },
    { name: 'item_get', callId: 'c2', status: 'failed', durationMs: 80, resultSummary: '账号离线' },
  ]} />);
  expect(screen.getByText(/2 个步骤/)).toBeInTheDocument();
  fireEvent.click(screen.getByRole('button', { name: /执行过程/ }));
  expect(screen.getByText('order_list')).toBeInTheDocument();
  expect(screen.getByText(/320ms/)).toBeInTheDocument();
});
```

组件用 `<details>` 折叠，标题「执行过程（N 个步骤）」，每行显示工具名、耗时、状态徽标。状态色只用 `text-success-700` / `text-danger-700`（tokens 已定义）。

- [x] **Step 6: 页面渲染流式气泡**

`OpsAgent.tsx` 把 `threadsState.streaming` 传给 `OpsMessageList`。列表在消息之后追加：工具折叠区 + 流式气泡（`testId="ops-message-streaming"`），仅 `content` 非空时渲染。原「Agent 正在处理」横幅改为「Agent 正在处理（可取消）」并在 Task 5 接取消按钮。

- [x] **Step 7: 跑测试并提交**

Run: `npm --prefix frontend run test -- ops-agent`
Expected: PASS

```bash
git add frontend/app/features/ops-agent
git commit -m "feat(ops-agent): 前端渲染流式回复与工具执行过程"
```

---

### Task 5: 取消在途回合

**Files:**
- Modify: `internal/application/opschat/turns.go`
- Modify: `internal/application/opschat/service.go`（`ErrTurnNotRunning`）
- Modify: `internal/server/ops_thread_handlers.go:99-113`
- Modify: `api/openapi.yaml`（`/api/v1/agent/ops/threads/{id}/cancel`）
- Modify: `frontend/app/features/ops-agent/api.ts`
- Modify: `frontend/app/features/ops-agent/hooks.ts`
- Modify: `frontend/app/features/ops-agent/pages/OpsAgent.tsx`
- Test: `internal/application/opschat/turns_test.go`、`internal/server/ops_agent_contract_test.go`、`frontend/app/features/ops-agent/hooks.test.tsx`

**Interfaces:**
- Consumes: Task 1 的 `TurnErrorCancelled`、Task 4 的 `streaming` 状态。
- Produces: `ThreadService.CancelTurn(ctx context.Context, userID, threadID int64) error`；`opschat.ErrTurnNotRunning`；`POST /api/v1/agent/ops/threads/{id}/cancel` 返回 204；前端 `cancelTurn(): Promise<boolean>`。

- [x] **Step 1: 写失败测试，钉住归属校验与幂等**

```go
func TestCancelTurnRejectsOtherUserThread(t *testing.T) {
	svc := newTestService(t)
	err := svc.CancelTurn(context.Background(), 999, 42)
	if !errors.Is(err, ErrThreadNotFound) {
		t.Fatalf("err = %v, want ErrThreadNotFound", err)
	}
}

func TestCancelTurnWithoutRunningTurnReturnsNotRunning(t *testing.T) {
	svc := newTestService(t)
	if err := svc.CancelTurn(context.Background(), 7, 42); !errors.Is(err, ErrTurnNotRunning) {
		t.Fatalf("err = %v, want ErrTurnNotRunning", err)
	}
}

func TestCancelWinsOverLateReply(t *testing.T) {
	// release 控制替身 runner 何时返回，用来制造「取消与落库同时发生」。
	release := make(chan struct{})
	svc := newTestServiceWithBlockingRunner(t, release)
	if _, _, err := svc.SendAdminMessage(context.Background(), 7, "查销量"); err != nil {
		t.Fatalf("SendAdminMessage: %v", err)
	}
	if err := svc.CancelTurn(context.Background(), 7, 42); err != nil {
		t.Fatalf("CancelTurn: %v", err)
	}
	close(release) // 让 runner 在取消后返回一段正文
	svc.WaitTurns()
	// 断言：只写了一条「已取消」系统消息，没有 agent 回复消息。
	page, _ := svc.Messages(context.Background(), 7, 42, 0, 50)
	for _, m := range page.Messages {
		if m.Actor == "agent" {
			t.Fatalf("取消后仍落库了 agent 回复: %q", m.Content)
		}
	}
	if !hasSystemMessage(page.Messages, TurnErrorText(TurnErrorCancelled)) {
		t.Fatal("缺少已取消系统消息")
	}
}
```

- [x] **Step 2: 运行确认失败**

Run: `go test ./internal/application/opschat -run TestCancelTurn -v -count=1`
Expected: FAIL，`CancelTurn` 未定义。

- [x] **Step 3: 实现 CancelTurn**

先 `repository.GetThread` 校验归属（失败按 `ErrThreadNotFound`），再在 `s.turns.mu` 下查 `running[threadID]`，命中则 `state.cancel()` 并返回 nil，未命中返回 `ErrTurnNotRunning`。不删除 map 项——由 `finishTurn` 统一清理。

**竞态收口**：`runTurn` 在 `runner.Run` 返回后必须检查 `ctx.Err() != nil`，是则写「已取消」系统消息并直接返回，不落库回复正文。这是 Review Focus 第 4 条的唯一出口，顺序必须是「先判 ctx 再判 reply」。

- [x] **Step 4: 加路由与契约**

`ops_thread_handlers.go` 加 `r.Post("/api/v1/agent/ops/threads/{id}/cancel", s.cancelOpsTurn)`，handler 调 `CancelTurn` 后写 204。`writeOpsThreadError` 增加 `ErrTurnNotRunning` → 409「当前线程没有在途回合」。`api/openapi.yaml` 登记该路径与 204/404/409 响应，然后：

Run: `npm run api:generate --prefix frontend && make api-check`
Expected: 类型生成成功，契约检查通过。

- [x] **Step 5: 前端接取消按钮**

`api.ts` 加 `cancelOpsTurn(threadId, options)` 走 `openapi-fetch`。`hooks.ts` 加 `cancelTurn`，成功后 `setAgentStatus('cancelled')` 并清空 `streaming`。`OpsAgent.tsx` 在「Agent 正在处理」横幅右侧加「取消」按钮，`disabled={!agentRunning}`。

- [x] **Step 6: 跑测试并提交**

Run: `go test ./internal/application/opschat ./internal/server -count=1 && npm --prefix frontend run test -- ops-agent`
Expected: PASS

```bash
git add internal/application/opschat internal/server api/openapi.yaml frontend/app/features/ops-agent frontend/shared/api-contract
git commit -m "feat(ops-agent): 支持管理员取消在途回合"
```

---

### Task 6: 回合埋点表

**Files:**
- Create: `internal/db/migrations/sqlite/00074_ops_turn_log.sql`
- Create: `internal/db/migrations/postgres/00074_ops_turn_log.sql`
- Create: `internal/db/ops_turn_log.go`
- Modify: `internal/application/opschat/turns.go`
- Modify: `internal/application/opschat/threads.go`（`TurnLogRepository` 端口）
- Modify: `internal/composition/ops_runtime.go`
- Test: `internal/db/ops_turn_log_test.go`、`internal/application/opschat/turns_test.go`

**Interfaces:**
- Consumes: Task 1 的 `TurnErrorKind`、Task 3 的 observer 计数。
- Produces: `db.OpsTurnLogRepository`；`opschat.TurnLogRepository` 接口，方法 `AppendTurnLog(ctx context.Context, entry TurnLogEntry) error`；`opschat.TurnLogEntry` 结构（`UserID`、`ThreadID`、`Status`、`ErrorKind`、`RoundsUsed`、`ToolCalls`、`DurationMS`、`CreatedAt`）。

- [x] **Step 1: 写迁移（双方言，schema 一致）**

SQLite：

```sql
CREATE TABLE IF NOT EXISTS ops_turn_log (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id INTEGER NOT NULL,
  thread_id INTEGER NOT NULL,
  status TEXT NOT NULL,
  error_kind TEXT NOT NULL DEFAULT '',
  rounds_used INTEGER NOT NULL DEFAULT 0,
  tool_calls INTEGER NOT NULL DEFAULT 0,
  duration_ms INTEGER NOT NULL DEFAULT 0,
  created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_ops_turn_log_user_created ON ops_turn_log(user_id, created_at DESC);
```

PostgreSQL：`BIGSERIAL PRIMARY KEY`、`BIGINT`，索引语句同名。

- [x] **Step 2: 写失败测试，钉住写入与读取**

```go
func TestOpsTurnLogAppendAndList(t *testing.T) {
	store := newTestStore(t)
	repo := db.NewOpsTurnLogRepository(store)
	err := repo.AppendTurnLog(context.Background(), opschat.TurnLogEntry{
		UserID: 7, ThreadID: 42, Status: "failed",
		ErrorKind: opschat.TurnErrorBudgetExhausted, RoundsUsed: 4, ToolCalls: 6,
		DurationMS: 61000, CreatedAt: 1700000000000,
	})
	if err != nil {
		t.Fatalf("AppendTurnLog: %v", err)
	}
	rows, err := repo.ListTurnLogs(context.Background(), 7, 10)
	if err != nil || len(rows) != 1 {
		t.Fatalf("rows = %v, err = %v", rows, err)
	}
	if rows[0].ErrorKind != opschat.TurnErrorBudgetExhausted || rows[0].DurationMS != 61000 {
		t.Fatalf("row = %+v", rows[0])
	}
}
```

- [x] **Step 3: 运行确认失败**

Run: `go test ./internal/db -run TestOpsTurnLogAppendAndList -v -count=1`
Expected: FAIL，表与仓储不存在。

- [x] **Step 4: 实现仓储与端口装配**

`internal/db/ops_turn_log.go` 提供 `NewOpsTurnLogRepository(store *Store)`，`AppendTurnLog` 用参数化 INSERT，`ListTurnLogs` 按 `user_id` 过滤、`created_at DESC` 排序。`opschat.ThreadServiceOptions` 加 `TurnLogs TurnLogRepository`。

计数来源：Task 3 的 observer 增加方法 `Stats() (rounds, tools int)`，`rounds` 取 `OnRound` 回调的最大轮次、`tools` 取 `OnToolStart` 调用次数。`runTurn` 在写终态后读 `Stats()` 并调 `AppendTurnLog`，写入失败只记日志，不覆盖业务结果。`duration_ms` 取 `runTurn` 入口到终态的 `time.Since` 毫秒值。

- [x] **Step 5: 跑测试并提交**

Run: `go test ./internal/db ./internal/application/opschat -count=1`
Expected: PASS，且 SQLite 与 PostgreSQL 迁移编号一致。

```bash
git add internal/db internal/application/opschat internal/composition
git commit -m "feat(ops-agent): 记录回合耗时与失败归因"
```

---

### Task 7: 回复 Markdown 渲染

**Files:**
- Create: `frontend/shared/chat/renderMarkdown.tsx`
- Modify: `frontend/app/features/ops-agent/components/OpsMessageList.tsx`
- Test: `frontend/shared/chat/renderMarkdown.test.tsx`

**Interfaces:**
- Consumes: Task 4 的流式气泡与消息气泡渲染点。
- Produces: `renderMarkdown(text: string): React.ReactNode`。

- [x] **Step 1: 写失败测试**

```tsx
test('渲染列表、粗体与行内代码，且不注入 HTML', () => {
  const { container } = render(<div>{renderMarkdown('- **A** 项\n- `b` 项')}</div>);
  expect(container.querySelectorAll('li')).toHaveLength(2);
  expect(container.querySelector('strong')?.textContent).toBe('A');
  expect(container.querySelector('code')?.textContent).toBe('b');
});

test('HTML 标签按纯文本输出', () => {
  const { container } = render(<div>{renderMarkdown('<img src=x onerror=alert(1)>')}</div>);
  expect(container.querySelector('img')).toBeNull();
  expect(container.textContent).toContain('<img');
});
```

- [x] **Step 2: 运行确认失败**

Run: `npm --prefix frontend run test -- shared/chat/renderMarkdown`
Expected: FAIL，模块不存在。

- [x] **Step 3: 实现极简渲染器**

支持：段落（空行分隔）、无序列表（`- ` / `* `）、有序列表（`1. `）、标题 `#`–`###`、粗体 `**x**`、行内代码 `` `x` ``、围栏代码块。全部用 React 元素构造，禁止 `dangerouslySetInnerHTML`。不引第三方依赖——`react-markdown` 加 `remark-gfm` 约 40KB，会挤压页面分片预算（入口上限 100KiB）。

- [x] **Step 4: 替换消息气泡渲染**

`OpsMessageList.tsx` 的 `{message.content}` 改为 `{renderMarkdown(message.content)}`；流式气泡同样走 `renderMarkdown`。管理员消息保持纯文本（输入什么显示什么）。

- [x] **Step 5: 跑测试并提交**

Run: `npm --prefix frontend run test -- shared/chat ops-agent`
Expected: PASS

```bash
git add frontend/shared/chat frontend/app/features/ops-agent
git commit -m "feat(ops-agent): 回复正文按 Markdown 渲染"
```

---

### Task 8: 收口验证与设计文档同步

**Files:**
- Modify: `docs/superpowers/specs/2026-12-06-ops-agent-chat-design.md`（§3 非目标、§6.2 回合链路、§6.5 帧类型）
- Modify: `docs/superpowers/plans/2026-12-08-ops-agent-experience-p0-p1.md`（勾选完成项）

- [x] **Step 1: 同步设计文档**

删除 §3「不做 LLM 流式逐字输出；v1 推送完整回复与运行状态」一条；§6.5 帧类型补 `ops.delta`、`ops.tool_call`、`ops.tool_result`；§6.2 补「过程事件经观察者投影，落库消息为唯一真相」。

- [x] **Step 2: 跑全量门禁**

Run: `make check`
Expected: fmt、架构、契约、vet、lint、单测、注释全通过。

- [x] **Step 3: 跑前端覆盖率与构建**

Run: `npm --prefix frontend run test:coverage && npm --prefix frontend run build`
Expected: 覆盖率不低于改动前；构建成功。

- [x] **Step 4: 提交产物与文档**

```bash
git add internal/webui/static
git commit -m "build(webui): 重建前端嵌入产物"

git add docs/superpowers
git commit -m "docs(ops-agent): 同步流式与过程事件设计"
```

---

## 执行顺序与依赖

```
Task 1（预算/错误分类）── 独立
Task 2（流式端口）─────── 独立
Task 3（过程事件）─────── 依赖 Task 2
Task 4（前端渲染）─────── 依赖 Task 3
Task 5（取消）─────────── 依赖 Task 1、Task 4（同文件串行）
Task 6（埋点）─────────── 依赖 Task 1、Task 3
Task 7（Markdown）─────── 依赖 Task 4
Task 8（收口）─────────── 依赖全部
```

Task 4 与 Task 5 都改 `hooks.ts` 与 `OpsAgent.tsx`，必须串行；其余可并行，但本机禁止并发跑多个 go 命令，测试需排队。
