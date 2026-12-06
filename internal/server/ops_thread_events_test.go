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
