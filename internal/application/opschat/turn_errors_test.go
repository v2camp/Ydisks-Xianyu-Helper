// turn_errors_test.go 覆盖运营回合失败分类与面向管理员的文案。

package opschat

import (
	"context"
	"errors"
	"testing"
)

// TestClassifyTurnError 验证六类失败各自归入正确的分类。
func TestClassifyTurnError(t *testing.T) {
	// cases 是待验证的用例列表。
	cases := []struct {
		err  error
		want TurnErrorKind
	}{
		{ErrTurnBudgetExhausted, TurnErrorBudgetExhausted},
		{ErrTurnModelTimeout, TurnErrorModelTimeout},
		{ErrTurnModelUnavailable, TurnErrorModelUnavailable},
		{ErrTurnToolFailed, TurnErrorToolFailed},
		{ErrTurnCancelled, TurnErrorCancelled},
		{context.Canceled, TurnErrorCancelled},
		{context.DeadlineExceeded, TurnErrorModelTimeout},
		{errors.New("随机错误"), TurnErrorUnknown},
	}
	// c 是当前遍历的用例。
	for _, c := range cases {
		// got 是实际返回值。
		if got := ClassifyTurnError(c.err); got != c.want {
			t.Errorf("ClassifyTurnError(%v) = %v, want %v", c.err, got, c.want)
		}
	}
}

// TestClassifyTurnErrorUnwrapsWrappedSentinels 验证被包装的哨兵错误仍能识别。
func TestClassifyTurnErrorUnwrapsWrappedSentinels(t *testing.T) {
	// wrapped 是被包装后的哨兵错误。
	wrapped := errors.Join(ErrTurnBudgetExhausted, errors.New("第 4 回合仍请求调用工具"))
	// got 是实际返回值。
	if got := ClassifyTurnError(wrapped); got != TurnErrorBudgetExhausted {
		t.Fatalf("ClassifyTurnError = %v, want %v", got, TurnErrorBudgetExhausted)
	}
}

// TestTurnErrorTextDistinguishesBudgetFromTimeout 验证预算耗尽与模型超时给出不同文案。
func TestTurnErrorTextDistinguishesBudgetFromTimeout(t *testing.T) {
	if TurnErrorText(TurnErrorBudgetExhausted) == TurnErrorText(TurnErrorModelTimeout) {
		t.Fatal("预算耗尽与模型超时必须给出不同文案")
	}
}

// TestTurnErrorTextNeverEmpty 验证每个分类都有可展示文案。
func TestTurnErrorTextNeverEmpty(t *testing.T) {
	// kinds 是待验证的分类列表。
	kinds := []TurnErrorKind{
		TurnErrorBudgetExhausted, TurnErrorModelTimeout, TurnErrorModelUnavailable,
		TurnErrorToolFailed, TurnErrorCancelled, TurnErrorUnknown,
	}
	// kind 是当前遍历的分类。
	for _, kind := range kinds {
		if TurnErrorText(kind) == "" {
			t.Errorf("分类 %s 没有文案", kind)
		}
	}
}
