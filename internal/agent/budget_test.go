// budget_test.go 覆盖 Agent 循环的预算默认值与剩余预算提前终止。

package agent

import (
	"context"
	"errors"
	"testing"
	"time"

	"xianyu-go/internal/engine"
)

// TestBudgetStepTimeoutDefault 验证零值预算会把单次补全预算补成 20 秒。
func TestBudgetStepTimeoutDefault(t *testing.T) {
	// got 是实际返回值。
	got := Budget{}.normalized()
	if got.StepTimeout != 20*time.Second {
		t.Fatalf("StepTimeout = %v, want 20s", got.StepTimeout)
	}
}

// TestLoopStopsWhenRemainingBudgetTooShort 验证剩余预算不足一次补全时提前返回预算耗尽。
// 3 秒总预算低于提前终止阈值，循环必须在调用模型前终止。
func TestLoopStopsWhenRemainingBudgetTooShort(t *testing.T) {
	// model 是记录调用次数的模型替身；提前终止时不应被调用。
	model := &scriptedModel{}
	// loop 是待测试的循环实例。
	loop := NewLoop(model, nil, Budget{StepTimeout: 20 * time.Second, TotalTimeout: 3 * time.Second}, nil)
	// err 是本次调用的失败原因。
	_, err := loop.Run(context.Background(), Session{}, engine.GenerateRequest{Current: "hi"})
	if !errors.Is(err, ErrBudgetExhausted) {
		t.Fatalf("err = %v, want ErrBudgetExhausted", err)
	}
	if len(model.requests) != 0 {
		t.Fatalf("提前终止前仍调用了模型 %d 次", len(model.requests))
	}
}

// TestLoopKeepsRunningWhenRemainingBudgetCoversShortCall 验证剩余预算足够一次短补全时不提前终止。
// 客服链路总预算 25s、单次 20s：剩 9s 时旧阈值（StepTimeout/2=10s）会误判预算耗尽，
// 但 9s 足以完成一次正常补全，不应放弃。
func TestLoopKeepsRunningWhenRemainingBudgetCoversShortCall(t *testing.T) {
	// model 是直接作答的模型替身。
	model := &scriptedModel{results: []StepResult{{Content: "ok"}}}
	// loop 是待测试的循环实例。
	loop := NewLoop(model, nil, Budget{TotalTimeout: 9 * time.Second, StepTimeout: 20 * time.Second}, nil)
	// reply、err 是循环输出与失败原因。
	reply, err := loop.Run(context.Background(), Session{}, engine.GenerateRequest{Current: "hi"})
	if err != nil || reply != "ok" {
		t.Fatalf("reply=%q err=%v，剩余 9s 足以完成一次补全，不应提前终止", reply, err)
	}
}
