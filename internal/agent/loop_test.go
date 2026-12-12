// loop_test.go 覆盖客服 Agent 循环的编排与预算；适配器的选路与回落见 replier_test.go。

package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"xianyu-go/internal/capability"
	"xianyu-go/internal/engine"
)

// scriptedModel 是按调用顺序返回预设结果的模型端口替身。
type scriptedModel struct {
	// results 是第 N 次调用返回的结果；超出长度时返回空结果。
	results []StepResult
	// stepErr 是恒定返回的失败原因；非 nil 时每次都失败。
	stepErr error
	// requests 记录每次调用收到的请求。
	requests []StepRequest
}

// Step 记录请求并返回脚本中的对应结果。
func (m *scriptedModel) Step(_ context.Context, req StepRequest) (StepResult, error) {
	m.requests = append(m.requests, req)
	if m.stepErr != nil {
		return StepResult{}, m.stepErr
	}
	// index 是本次调用的序号。
	index := len(m.requests) - 1
	if index >= len(m.results) {
		return StepResult{}, nil
	}
	return m.results[index], nil
}

// fakeGenerator 是 engine.AIGenerator 替身，用于验证回落路径。
type fakeGenerator struct {
	// content 是回落时返回的正文。
	content string
	// genErr 是回落时返回的失败原因。
	genErr error
	// calls 是回落生成器被调用的次数。
	calls int
}

// Generate 记录调用次数并返回预设结果。
func (g *fakeGenerator) Generate(_ context.Context, _ engine.GenerateRequest) (string, error) {
	g.calls++
	return g.content, g.genErr
}

// request 构造一次最小生成请求。
func request() engine.GenerateRequest {
	return engine.GenerateRequest{
		APIKey: "sk-test", Model: "test-model", Temperature: 0.7,
		System: "系统提示", History: []engine.ConversationTurn{{Role: "user", Content: "历史"}},
		Current: "买家问题",
	}
}

// newTestLoop 构造带替身模型与工具集的循环。
func newTestLoop(t *testing.T, model ModelClient, budget Budget) (*Loop, *fakeOrderPorts) {
	t.Helper()
	// tools、orders、_ 分别是工具集与订单端口替身。
	tools, orders, _ := newTestTools(t)
	return NewLoop(model, tools, budget, nil), orders
}

// toolCallList 生成 count 个订单列表调用，用于验证单轮调用上限。
func toolCallList(count int) []ToolCall {
	// calls 是生成的工具调用列表。
	calls := make([]ToolCall, 0, count)
	// index 是当前生成的调用序号。
	for index := 0; index < count; index++ {
		calls = append(calls, ToolCall{ID: fmt.Sprintf("call-%d", index), Name: capability.CapOrderList})
	}
	return calls
}

// TestLoopAnswersDirectlyWhenModelRequestsNoTools 验证模型直接作答时循环只调用一次模型，
// 且把当前会话可见的工具声明下发给它。
func TestLoopAnswersDirectlyWhenModelRequestsNoTools(t *testing.T) {
	// model 是直接作答的模型替身。
	model := &scriptedModel{results: []StepResult{{Content: " 你好，在的 "}}}
	// loop、_ 分别是待测试循环与订单端口替身。
	loop, _ := newTestLoop(t, model, Budget{})

	// got、err 分别是循环输出与失败原因。
	got, err := loop.Run(context.Background(), sessionFor("cid-own", capability.PresetReadonly), request())
	if err != nil || got != "你好，在的" {
		t.Fatalf("循环应返回去空白后的正文: got=%q err=%v", got, err)
	}
	// 只读档下发四个只读能力加一个动线加载工具。
	if len(model.requests) != 1 || len(model.requests[0].Tools) != 5 {
		t.Fatalf("应只调用一次模型且下发五个只读工具: %+v", model.requests)
	}
}

// TestLoopExecutesToolCallThenAnswers 验证工具回合被真正执行，且回执消息按调用标识回灌给模型。
func TestLoopExecutesToolCallThenAnswers(t *testing.T) {
	// model 是先请求工具再作答的模型替身。
	model := &scriptedModel{results: []StepResult{
		{ToolCalls: []ToolCall{{ID: "t1", Name: capability.CapOrderList, Args: map[string]any{"status": "paid"}}}},
		{Content: "已为你查到订单"},
	}}
	// loop、orders 分别是待测试循环与订单端口替身。
	loop, orders := newTestLoop(t, model, Budget{})

	// got、err 分别是循环输出与失败原因。
	got, err := loop.Run(context.Background(), sessionFor("cid-own", capability.PresetReadonly), request())
	if err != nil || got != "已为你查到订单" {
		t.Fatalf("循环应在工具回合后作答: got=%q err=%v", got, err)
	}
	if len(orders.listQueries) != 1 || orders.listQueries[0].CookieID != "cid-own" {
		t.Fatalf("工具应被真正执行且锁定会话账号: %+v", orders.listQueries)
	}
	// second 是第二次模型调用收到的请求。
	second := model.requests[1]
	// receipt 是消息列表末尾的工具回执。
	receipt := second.Messages[len(second.Messages)-1]
	if receipt.Role != roleTool || receipt.ToolCallID != "t1" || strings.TrimSpace(receipt.Content) == "" {
		t.Fatalf("工具回执必须按调用标识回灌: %+v", receipt)
	}
}

// TestLoopExecutesParsedMarkupInsteadOfFinalAnswer 验证模型把工具调用写成正文标记时，
// 循环仍执行工具并继续下一回合，标记不会作为最终答复交给买家。
func TestLoopExecutesParsedMarkupInsteadOfFinalAnswer(t *testing.T) {
	// markup 是模型以正文形式返回的订单列表调用标记。
	markup := "<｜｜DSML｜｜ calls>\n<｜｜DSML｜｜ invoke name=\"" + capability.CapOrderList + "\">\n</｜｜DSML｜｜ invoke>\n</｜｜DSML｜｜ calls>"
	// model 是先返回标记、再返回纯文本的模型替身。
	model := &scriptedModel{results: []StepResult{{Content: markup}, {Content: "已为你查到订单"}}}
	// loop、orders 分别是待测试循环与订单端口替身。
	loop, orders := newTestLoop(t, model, Budget{})

	// got、err 分别是循环输出与失败原因。
	got, err := loop.Run(context.Background(), sessionFor("cid-own", capability.PresetReadonly), request())
	if err != nil || got != "已为你查到订单" {
		t.Fatalf("标记应被解析为工具回合而不是最终答复: got=%q err=%v", got, err)
	}
	if len(orders.listQueries) != 1 || orders.listQueries[0].CookieID != "cid-own" {
		t.Fatalf("标记里的调用应被真正执行: %+v", orders.listQueries)
	}
	if strings.Contains(got, "｜DSML｜") || strings.Contains(got, "invoke") {
		t.Fatalf("最终答复不得含标记: %q", got)
	}
	// second 是第二次模型调用收到的请求，必须带上被解析出的工具调用与回执。
	second := model.requests[1]
	// assistant 是消息列表中的模型回合消息。
	assistant := second.Messages[len(second.Messages)-2]
	if len(assistant.ToolCalls) != 1 || assistant.ToolCalls[0].Name != capability.CapOrderList {
		t.Fatalf("解析出的工具调用必须回灌给模型: %+v", assistant)
	}
	if second.Messages[len(second.Messages)-1].Role != roleTool {
		t.Fatalf("工具回执必须跟随工具调用: %+v", second.Messages)
	}
}

// TestLoopReportsUnparsedToolMarkup 验证半截标记以哨兵错误收束，交由上层回落，
// 而不是把半截标记当答复返回。
func TestLoopReportsUnparsedToolMarkup(t *testing.T) {
	// model 是返回未闭合标记的模型替身。
	model := &scriptedModel{results: []StepResult{{Content: "<｜｜DSML｜｜ calls>\n<｜｜DSML｜｜ invoke name=\"item_get\">"}}}
	// loop、_ 分别是待测试循环与订单端口替身。
	loop, _ := newTestLoop(t, model, Budget{})

	// got、err 分别是循环输出与失败原因。
	got, err := loop.Run(context.Background(), sessionFor("cid-own", capability.PresetReadonly), request())
	if !errors.Is(err, ErrToolMarkupUnparsed) {
		t.Fatalf("半截标记必须返回哨兵错误: got=%q err=%v", got, err)
	}
	if got != "" {
		t.Fatalf("半截标记不得作为答复返回: %q", got)
	}
}

// TestLoopStripsIsolatedMarkupToken 验证正文里被引用的孤立 token 不会进入答复：
// 循环用净化后的正文作答，且不因此报错回落。
func TestLoopStripsIsolatedMarkupToken(t *testing.T) {
	// model 是正文末尾带残留标记的模型替身。
	model := &scriptedModel{results: []StepResult{{Content: "已处理<｜｜DSML｜｜>"}}}
	// loop、_ 分别是待测试循环与订单端口替身。
	loop, _ := newTestLoop(t, model, Budget{})

	// got、err 分别是循环输出与失败原因。
	got, err := loop.Run(context.Background(), sessionFor("cid-own", capability.PresetReadonly), request())
	if err != nil {
		t.Fatalf("孤立 token 不应导致循环失败: %v", err)
	}
	if got != "已处理" {
		t.Fatalf("答复必须是净化后的正文: %q", got)
	}
}

// TestLoopReportsTruncatedMarkup 验证标签被截断（缺少 `>`）时循环报哨兵错误，
// 而不是把含截断标记的原文当成最终答复。
func TestLoopReportsTruncatedMarkup(t *testing.T) {
	// model 是返回被截断标记的模型替身。
	model := &scriptedModel{results: []StepResult{{Content: "好的，马上查<｜｜DSML｜｜ invoke name=\"item_get\""}}}
	// loop、_ 分别是待测试循环与订单端口替身。
	loop, _ := newTestLoop(t, model, Budget{})

	// got、err 分别是循环输出与失败原因。
	got, err := loop.Run(context.Background(), sessionFor("cid-own", capability.PresetReadonly), request())
	if !errors.Is(err, ErrToolMarkupUnparsed) {
		t.Fatalf("截断标记必须返回哨兵错误: got=%q err=%v", got, err)
	}
	if got != "" {
		t.Fatalf("截断标记不得作为答复返回: %q", got)
	}
}

// TestLoopCapsCallsPerRound 验证单轮工具调用数超限时只执行上限内的调用，其余只回执不执行。
func TestLoopCapsCallsPerRound(t *testing.T) {
	// model 是一次请求八个工具调用的模型替身。
	model := &scriptedModel{results: []StepResult{
		{ToolCalls: toolCallList(8)},
		{Content: "完成"},
	}}
	// loop、orders 分别是待测试循环与订单端口替身。
	loop, orders := newTestLoop(t, model, Budget{MaxRounds: 2, MaxCallsPerRound: 6})

	// got、err 分别是循环输出与失败原因。
	got, err := loop.Run(context.Background(), sessionFor("cid-own", capability.PresetReadonly), request())
	if err != nil || got != "完成" {
		t.Fatalf("循环应在超限后继续作答: got=%q err=%v", got, err)
	}
	if len(orders.listQueries) != 6 {
		t.Fatalf("单轮最多执行 6 次工具调用: got=%d", len(orders.listQueries))
	}
	// second 是第二次模型调用收到的请求，其工具回执数必须与请求的调用数一致。
	second := model.requests[1]
	// receipts 是本次回合产生的全部工具回执。
	receipts := 0
	// message 是当前遍历到的消息。
	for _, message := range second.Messages {
		if message.Role == roleTool {
			receipts++
		}
	}
	if receipts != 8 {
		t.Fatalf("每个工具调用都必须有回执: got=%d", receipts)
	}
	if !strings.Contains(second.Messages[len(second.Messages)-1].Content, "已超过上限") {
		t.Fatalf("超限调用应回执上限提示: %q", second.Messages[len(second.Messages)-1].Content)
	}
}

// TestLoopReportsBudgetExhausted 验证模型反复请求工具时循环以预算耗尽收束。
func TestLoopReportsBudgetExhausted(t *testing.T) {
	// model 是每轮都请求工具的模型替身。
	model := &scriptedModel{}
	// round 是填充脚本用的序号；脚本长度取回合数上限加二，保证模型每轮都会请求工具。
	for round := 0; round <= 2; round++ {
		model.results = append(model.results, StepResult{ToolCalls: toolCallList(1)})
	}
	// loop、_ 分别是待测试循环与订单端口替身。
	loop, _ := newTestLoop(t, model, Budget{MaxRounds: 1, MaxCallsPerRound: 1})

	// got、err 分别是循环输出与失败原因。
	got, err := loop.Run(context.Background(), sessionFor("cid-own", capability.PresetReadonly), request())
	if !errors.Is(err, ErrBudgetExhausted) {
		t.Fatalf("预算耗尽必须返回哨兵错误: got=%q err=%v", got, err)
	}
}

// TestLoopSurfacesModelFailure 验证模型失败时上抛错误交由上层回落。
func TestLoopSurfacesModelFailure(t *testing.T) {
	// model 是恒定失败的模型替身。
	model := &scriptedModel{stepErr: errors.New("模型不可用")}
	// loop、_ 分别是待测试循环与订单端口替身。
	loop, _ := newTestLoop(t, model, Budget{})

	if // err 是模型失败时上抛的失败原因。
	_, err := loop.Run(context.Background(), sessionFor("cid-own", capability.PresetReadonly), request()); err == nil {
		t.Fatal("模型失败必须上抛")
	}
}

// TestLoopOmitsToolsWhenToolSourceMissing 验证工具层缺失时循环退化为单次问答且不下发工具声明。
func TestLoopOmitsToolsWhenToolSourceMissing(t *testing.T) {
	// model 是直接作答的模型替身。
	model := &scriptedModel{results: []StepResult{{Content: "纯问答"}}}
	// loop 是无工具层的循环。
	loop := NewLoop(model, nil, Budget{}, nil)

	// got、err 分别是循环输出与失败原因。
	got, err := loop.Run(context.Background(), sessionFor("cid-own", capability.PresetReadonly), request())
	if err != nil || got != "纯问答" {
		t.Fatalf("无工具层时仍应可作答: got=%q err=%v", got, err)
	}
	if len(model.requests) != 1 || len(model.requests[0].Tools) != 0 {
		t.Fatalf("无工具层时不得下发工具声明: %+v", model.requests)
	}
}

// TestBudgetNormalizedAppliesDefaults 验证预算零值回落到内置默认值，显式值被原样保留。
func TestBudgetNormalizedAppliesDefaults(t *testing.T) {
	// defaults 是零值预算补齐后的结果。
	defaults := Budget{}.normalized()
	if defaults.MaxRounds != defaultMaxRounds || defaults.MaxCallsPerRound != defaultMaxCallsPerRound ||
		defaults.TotalTimeout != defaultTotalTimeout || defaults.ToolTimeout != defaultToolTimeout {
		t.Fatalf("零值预算应补齐默认值: %+v", defaults)
	}
	// explicit 是显式给定全部字段的预算。
	explicit := Budget{MaxRounds: 7, MaxCallsPerRound: 3, TotalTimeout: 1, ToolTimeout: 2}.normalized()
	if explicit.MaxRounds != 7 || explicit.MaxCallsPerRound != 3 || explicit.TotalTimeout != 1 || explicit.ToolTimeout != 2 {
		t.Fatalf("显式预算不应被覆盖: %+v", explicit)
	}
}

// TestLoopKeepsAssistantPreambleWhenBackfilling 验证工具回合回灌时保留模型前导叙述。
//
// 模型常在发起工具调用前先写一句「我先查一下订单」；丢弃这段正文会让模型在后续回合
// 失去自己的叙述上下文，答复显得突兀。回灌消息必须同时携带 ToolCalls 与剩余正文。
func TestLoopKeepsAssistantPreambleWhenBackfilling(t *testing.T) {
	// model 是第一回合带前导叙述调用工具、第二回合直接作答的模型替身。
	model := &scriptedModel{results: []StepResult{
		{Content: "我先查一下订单。", ToolCalls: []ToolCall{{ID: "call-0", Name: capability.CapOrderList}}},
		{Content: "已查到。"},
	}}
	// loop、_ 分别是待测试循环与订单端口替身。
	loop, _ := newTestLoop(t, model, Budget{})
	// got、err 分别是循环输出与失败原因。
	got, err := loop.Run(context.Background(), sessionFor("cid-own", capability.PresetReadonly), request())
	if err != nil || got != "已查到。" {
		t.Fatalf("循环应返回最终答复: got=%q err=%v", got, err)
	}
	if len(model.requests) != 2 {
		t.Fatalf("应调用模型两次: %d", len(model.requests))
	}
	// assistant 是第二次请求中回灌的 assistant 消息。
	var assistant *Message
	// message 是第二次请求的消息列表中的当前消息。
	for index := range model.requests[1].Messages {
		if model.requests[1].Messages[index].Role == roleAssistant {
			assistant = &model.requests[1].Messages[index]
			break
		}
	}
	if assistant == nil {
		t.Fatal("第二次请求缺少 assistant 回灌消息")
	}
	if assistant.Content != "我先查一下订单。" || len(assistant.ToolCalls) != 1 {
		t.Fatalf("回灌消息必须保留前导正文与工具调用: %+v", assistant)
	}
}
