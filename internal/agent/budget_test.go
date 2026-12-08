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
// 5 秒总预算小于 20 秒单次预算的一半，循环必须在调用模型前终止。
func TestLoopStopsWhenRemainingBudgetTooShort(t *testing.T) {
	// model 是记录调用次数的模型替身；提前终止时不应被调用。
	model := &scriptedModel{}
	// loop 是待测试的循环实例。
	loop := NewLoop(model, nil, Budget{StepTimeout: 20 * time.Second, TotalTimeout: 5 * time.Second}, nil)
	// err 是本次调用的失败原因。
	_, err := loop.Run(context.Background(), Session{}, engine.GenerateRequest{Current: "hi"})
	if !errors.Is(err, ErrBudgetExhausted) {
		t.Fatalf("err = %v, want ErrBudgetExhausted", err)
	}
	if len(model.requests) != 0 {
		t.Fatalf("提前终止前仍调用了模型 %d 次", len(model.requests))
	}
}
