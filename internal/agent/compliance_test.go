// compliance_test.go 锁定客服链路的合规约束：执行过程不外露。
//
// 合规要求客服 Agent 的工具调用、动线加载与报价计算只回灌模型，
// 不得经过程观察者流向任何面向买家的界面或通知。因此客服循环必须用
// NewLoop（Observer 为 nil），禁止改用 NewLoopWithObserver。
package agent

import (
	"context"
	"testing"
)

// TestSupportLoopHasNoObserver 结构化断言：NewLoop 构造的循环不带观察者。
func TestSupportLoopHasNoObserver(t *testing.T) {
	// loop 是客服侧使用的无观察者循环。
	loop := NewLoop(&scriptedModel{}, nil, Budget{}, nil)
	if loop.observer != nil {
		t.Fatalf("客服循环不得挂过程观察者")
	}
}

// TestSupportLoopNeverStreams 行为断言：无观察者时模型只走一次性补全，
// 不走流式回调，保证没有任何过程事件出口。
func TestSupportLoopNeverStreams(t *testing.T) {
	// model 是同时支持两种补全模式的替身。
	model := &dualModeModel{}
	// loop 是无观察者循环。
	loop := NewLoop(model, nil, Budget{}, nil)
	// err 是本次循环运行的失败原因。
	if _, err := loop.Run(context.Background(), Session{}, request()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if model.streamCalls != 0 {
		t.Fatalf("无观察者时不应走流式补全: %d", model.streamCalls)
	}
	if model.stepCalls == 0 {
		t.Fatalf("应走一次性补全")
	}
}
