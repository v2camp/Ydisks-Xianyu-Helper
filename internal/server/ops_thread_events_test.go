package server

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	opschatapp "xianyu-go/internal/application/opschat"
	"xianyu-go/internal/realtime"
)

// TestOpsThreadEventProviderEncodesMessages 验证线程事件被编码为 ops.message 帧。
func TestOpsThreadEventProviderEncodesMessages(t *testing.T) {
	// hub 是测试用运营线程事件 Hub，测试结束后统一关闭。
	hub := realtime.NewHub[opschatapp.ThreadEvent]()
	defer hub.Close()
	// provider 是待测的运营线程事件适配器。
	provider := opsThreadEventProvider{hub: hub}
	// frames、stop、err 是适配器返回的帧通道、幂等取消函数与订阅错误。
	frames, stop, err := provider.Subscribe(context.Background(), 7)
	if err != nil {
		t.Fatalf("订阅失败: %v", err)
	}
	defer stop()
	// message 是待投递的线程消息，用于验证消息类事件帧的编码。
	message := opschatapp.ThreadMessage{ID: 9, ThreadID: 3, Actor: "admin", Content: "你好"}
	hub.Publish(7, opschatapp.ThreadEvent{Type: "ops.message", ThreadID: 3, Message: &message})
	select {
	case frame := <-frames: // frame 是适配器编码后的原始 JSON 帧。
		// decoded 是解析后的帧字段，用于断言事件类型。
		var decoded map[string]any
		// err 是 JSON 解析结果，同时用于断言帧格式合法。
		if err := json.Unmarshal(frame, &decoded); err != nil || decoded["type"] != "ops.message" {
			t.Fatalf("帧编码错误: %s err=%v", frame, err)
		}
	case <-time.After(time.Second):
		t.Fatalf("未收到线程事件帧")
	}
}

// TestOpsThreadEventProviderEncodesAgentStatus 验证运行状态事件被编码为带 status 的 ops.agent_status 帧。
func TestOpsThreadEventProviderEncodesAgentStatus(t *testing.T) {
	// hub 是测试事件 Hub，测试结束后统一关闭。
	hub := realtime.NewHub[opschatapp.ThreadEvent]()
	defer hub.Close()
	// provider 是待测事件适配器。
	provider := opsThreadEventProvider{hub: hub}
	// frames、stop、err 是帧通道、停止函数与订阅错误。
	frames, stop, err := provider.Subscribe(context.Background(), 7)
	if err != nil {
		t.Fatalf("订阅失败: %v", err)
	}
	defer stop()
	hub.Publish(7, opschatapp.ThreadEvent{Type: "ops.agent_status", ThreadID: 3, Status: "completed"})
	select {
	case frame := <-frames: // frame 是适配器编码后的原始 JSON 帧。
		// decoded 是解析后的帧字段，用于断言事件类型、线程与运行状态。
		var decoded map[string]any
		// err 是 JSON 解析结果，同时用于断言帧格式合法。
		if err := json.Unmarshal(frame, &decoded); err != nil || decoded["type"] != "ops.agent_status" {
			t.Fatalf("状态帧编码错误: %s err=%v", frame, err)
		}
		if decoded["status"] != "completed" {
			t.Fatalf("状态帧缺少 status: %s", frame)
		}
		if decoded["thread_id"] != float64(3) {
			t.Fatalf("状态帧线程主键错误: %s", frame)
		}
	case <-time.After(time.Second):
		t.Fatal("未收到状态帧")
	}
}

// TestOpsThreadEventProviderEncodesPendingAction 验证动作事件被编码为 ops.pending_action 帧。
func TestOpsThreadEventProviderEncodesPendingAction(t *testing.T) {
	// hub 是测试事件 Hub，测试结束后统一关闭。
	hub := realtime.NewHub[opschatapp.ThreadEvent]()
	defer hub.Close()
	// provider 是待测事件适配器。
	provider := opsThreadEventProvider{hub: hub}
	// ctx、cancel 是订阅上下文与取消函数。
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// frames、stop、err 是帧通道、停止函数与订阅错误。
	frames, stop, err := provider.Subscribe(ctx, 7)
	if err != nil {
		t.Fatalf("订阅失败: %v", err)
	}
	defer stop()
	// action 是待推送的动作。
	action := opschatapp.PendingAction{ID: 9, ThreadID: 3, ToolName: "item_update", Status: opschatapp.PendingActionPending, Summary: "更新商品", Risk: "write"}
	hub.Publish(7, opschatapp.ThreadEvent{Type: "ops.pending_action", ThreadID: 3, PendingAction: &action})
	select {
	case frame := <-frames: // frame 是适配器编码后的原始 JSON 帧。
		// decoded 是解析后的帧字段，用于断言事件类型与动作载荷。
		var decoded map[string]any
		// err 是 JSON 解析结果，同时用于断言帧格式合法。
		if err := json.Unmarshal(frame, &decoded); err != nil || decoded["type"] != "ops.pending_action" {
			t.Fatalf("动作帧编码错误: %s err=%v", frame, err)
		}
		// ok 表示帧是否携带 pending_action 载荷。
		if _, ok := decoded["pending_action"]; !ok {
			t.Fatalf("动作帧缺少 pending_action 载荷: %s", frame)
		}
	case <-time.After(time.Second):
		t.Fatal("未收到动作帧")
	}
}

// TestOpsThreadEventProviderEncodesDelta 验证增量事件被编码为带 delta 与 seq 的帧。
func TestOpsThreadEventProviderEncodesDelta(t *testing.T) {
	// hub 是测试事件 Hub，测试结束后统一关闭。
	hub := realtime.NewHub[opschatapp.ThreadEvent]()
	defer hub.Close()
	// provider 是待测事件适配器。
	provider := opsThreadEventProvider{hub: hub}
	// frames、stop、err 是帧通道、停止函数与订阅错误。
	frames, stop, err := provider.Subscribe(context.Background(), 7)
	if err != nil {
		t.Fatalf("订阅失败: %v", err)
	}
	defer stop()
	hub.Publish(7, opschatapp.ThreadEvent{Type: "ops.delta", ThreadID: 3, Delta: "查询中", Seq: 5})
	select {
	case frame := <-frames: // frame 是适配器编码后的原始 JSON 帧。
		// decoded 是解析后的帧字段。
		var decoded map[string]any
		// err 是本次调用的失败原因。
		if err := json.Unmarshal(frame, &decoded); err != nil {
			t.Fatalf("增量帧编码错误: %s err=%v", frame, err)
		}
		if decoded["delta"] != "查询中" || decoded["seq"] != float64(5) {
			t.Fatalf("增量帧载荷错误: %s", frame)
		}
	case <-time.After(time.Second):
		t.Fatal("未收到增量帧")
	}
}

// TestOpsThreadEventProviderEncodesToolStep 验证工具事件被编码为带 tool 载荷的帧。
func TestOpsThreadEventProviderEncodesToolStep(t *testing.T) {
	// hub 是测试事件 Hub，测试结束后统一关闭。
	hub := realtime.NewHub[opschatapp.ThreadEvent]()
	defer hub.Close()
	// provider 是待测事件适配器。
	provider := opsThreadEventProvider{hub: hub}
	// frames、stop、err 是帧通道、停止函数与订阅错误。
	frames, stop, err := provider.Subscribe(context.Background(), 7)
	if err != nil {
		t.Fatalf("订阅失败: %v", err)
	}
	defer stop()
	hub.Publish(7, opschatapp.ThreadEvent{Type: "ops.tool_call", ThreadID: 3, Tool: &opschatapp.ToolStep{
		Name: "order_list", CallID: "c1", ArgsSummary: "status=paid", Status: "running",
	}})
	select {
	case frame := <-frames: // frame 是适配器编码后的原始 JSON 帧。
		// decoded 是解析后的帧字段。
		var decoded map[string]any
		// err 是本次调用的失败原因。
		if err := json.Unmarshal(frame, &decoded); err != nil {
			t.Fatalf("工具帧编码错误: %s err=%v", frame, err)
		}
		// tool 是帧内的工具过程载荷。
		tool, ok := decoded["tool"].(map[string]any)
		if !ok {
			t.Fatalf("工具帧缺少 tool 载荷: %s", frame)
		}
		if tool["name"] != "order_list" || tool["call_id"] != "c1" || tool["status"] != "running" {
			t.Fatalf("工具载荷错误: %s", frame)
		}
		if tool["args_summary"] != "status=paid" {
			t.Fatalf("工具参数摘要错误: %s", frame)
		}
	case <-time.After(time.Second):
		t.Fatal("未收到工具帧")
	}
}
