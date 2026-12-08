// observer_test.go 覆盖循环向过程观察者发出的回合、增量与工具事件。

package agent

import (
	"context"
	"testing"
	"time"

	"xianyu-go/internal/capability"
)

// observedToolEnd 是一次工具结束事件的可断言快照。
type observedToolEnd struct {
	// callID 是调用标识。
	callID string
	// result 是工具结果正文。
	result string
	// err 是调用失败原因。
	err error
	// elapsed 是调用耗时。
	elapsed time.Duration
}

// recordingObserver 记录收到的全部过程事件。
type recordingObserver struct {
	// rounds 是按顺序收到的回合序号。
	rounds []int
	// deltas 是按顺序收到的累积正文。
	deltas []string
	// starts 是按顺序收到的工具开始事件。
	starts []ToolCall
	// ends 是按顺序收到的工具结束事件。
	ends []observedToolEnd
}

// OnRound 记录回合序号。
func (o *recordingObserver) OnRound(round int) { o.rounds = append(o.rounds, round) }

// OnProgress 记录累积正文。
func (o *recordingObserver) OnProgress(accumulated string) { o.deltas = append(o.deltas, accumulated) }

// OnToolStart 记录工具开始事件。
func (o *recordingObserver) OnToolStart(call ToolCall) { o.starts = append(o.starts, call) }

// OnToolEnd 记录工具结束事件。
func (o *recordingObserver) OnToolEnd(call ToolCall, result string, err error, elapsed time.Duration) {
	o.ends = append(o.ends, observedToolEnd{callID: call.ID, result: result, err: err, elapsed: elapsed})
}

// TestLoopReportsToolEventsToObserver 验证工具调用向观察者发出开始与结束事件。
// 缺少这两类事件，管理员只能看到「Agent 正在处理」，无法判断它在查什么。
func TestLoopReportsToolEventsToObserver(t *testing.T) {
	// model 是先请求工具再作答的模型替身。
	model := &scriptedModel{results: []StepResult{
		{ToolCalls: []ToolCall{{ID: "t1", Name: capability.CapOrderList, Args: map[string]any{"status": "paid"}}}},
		{Content: "已为你查到订单"},
	}}
	// tools 是共享的工具集替身。
	tools, _, _ := newTestTools(t)
	// observer 是记录过程事件的观察者。
	observer := &recordingObserver{}
	// loop 是待测试的循环实例。
	loop := NewLoopWithObserver(model, tools, Budget{}, observer, nil)
	// err 是本次调用的失败原因。
	reply, err := loop.Run(context.Background(), sessionFor("cid-own", capability.PresetReadonly), request())
	if err != nil || reply != "已为你查到订单" {
		t.Fatalf("reply=%q err=%v", reply, err)
	}
	if len(observer.rounds) != 2 || observer.rounds[0] != 0 || observer.rounds[1] != 1 {
		t.Fatalf("rounds = %v, want [0 1]", observer.rounds)
	}
	if len(observer.starts) != 1 || observer.starts[0].Name != capability.CapOrderList {
		t.Fatalf("starts = %+v", observer.starts)
	}
	if len(observer.ends) != 1 {
		t.Fatalf("ends = %+v", observer.ends)
	}
	if observer.ends[0].callID != "t1" || observer.ends[0].err != nil {
		t.Fatalf("end = %+v", observer.ends[0])
	}
}

// TestLoopReportsToolFailureToObserver 验证工具失败也发出结束事件，且 err 非空。
func TestLoopReportsToolFailureToObserver(t *testing.T) {
	// model 请求一个未登记的工具，工具层会拒绝该调用。
	model := &scriptedModel{results: []StepResult{
		{ToolCalls: []ToolCall{{ID: "t9", Name: "not_registered"}}},
		{Content: "无法查询"},
	}}
	// tools 是共享的工具集替身。
	tools, _, _ := newTestTools(t)
	// observer 是记录过程事件的观察者。
	observer := &recordingObserver{}
	// loop 是待测试的循环实例。
	loop := NewLoopWithObserver(model, tools, Budget{}, observer, nil)
	// err 是本次调用的失败原因。
	if _, err := loop.Run(context.Background(), sessionFor("cid-own", capability.PresetReadonly), request()); err != nil {
		t.Fatalf("工具失败不应中断循环: %v", err)
	}
	if len(observer.ends) != 1 || observer.ends[0].err == nil {
		t.Fatalf("失败调用必须带 err: %+v", observer.ends)
	}
}

// TestLoopWithoutObserverSkipsStreaming 验证无观察者时即使模型支持流式也走一次性补全。
func TestLoopWithoutObserverSkipsStreaming(t *testing.T) {
	// model 是同时支持 Step 与 StepStream 的替身。
	model := &dualModeModel{}
	// loop 是待测试的循环实例。
	loop := NewLoop(model, nil, Budget{}, nil)
	// err 是本次调用的失败原因。
	if _, err := loop.Run(context.Background(), Session{}, request()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if model.streamCalls != 0 {
		t.Fatalf("无观察者时不应走流式，实际 %d 次", model.streamCalls)
	}
	if model.stepCalls != 1 {
		t.Fatalf("应走一次性补全，实际 %d 次", model.stepCalls)
	}
}

// dualModeModel 是同时实现 ModelClient 与 StreamingModelClient 的替身。
type dualModeModel struct {
	// stepCalls 记录一次性补全次数。
	stepCalls int
	// streamCalls 记录流式补全次数。
	streamCalls int
}

// Step 记录一次一次性补全。
func (m *dualModeModel) Step(context.Context, StepRequest) (StepResult, error) {
	m.stepCalls++
	return StepResult{Content: "ok"}, nil
}

// StepStream 记录一次流式补全。
func (m *dualModeModel) StepStream(_ context.Context, _ StepRequest, onProgress func(string)) (StepResult, error) {
	m.streamCalls++
	if onProgress != nil {
		onProgress("ok")
	}
	return StepResult{Content: "ok"}, nil
}
