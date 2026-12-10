package account

import (
	"context"
	"errors"
	"testing"
	"time"
)

// TestNextSupervision 覆盖守护决策的停止条件与退避曲线。
func TestNextSupervision(t *testing.T) {
	// cases 是表驱动用例：输入一次运行结束的事实，断言是否重试与等待时长。
	cases := []struct {
		name      string
		state     supervisionState
		in        supervisionInput
		wantRetry bool
		wantDelay time.Duration
	}{
		{name: "上下文取消不重试", in: supervisionInput{CtxErr: context.Canceled}, wantRetry: false},
		{name: "停止流程不重试", in: supervisionInput{RunErr: errors.New("boom"), Stopping: true}, wantRetry: false},
		{name: "账号禁用不重试", in: supervisionInput{RunErr: errors.New("boom"), AccountDisabled: true}, wantRetry: false},
		{name: "正常收束不重试", in: supervisionInput{RanFor: time.Second}, wantRetry: false},
		{name: "首次失败等待初始值", state: supervisionState{}, in: supervisionInput{RunErr: errors.New("boom")}, wantRetry: true, wantDelay: supervisionInitialDelay},
		{name: "连续失败翻倍", state: supervisionState{Delay: 10 * time.Second}, in: supervisionInput{RunErr: errors.New("boom")}, wantRetry: true, wantDelay: 20 * time.Second},
		{name: "退避收敛到上限", state: supervisionState{Delay: 4 * time.Minute}, in: supervisionInput{RunErr: errors.New("boom")}, wantRetry: true, wantDelay: supervisionMaxDelay},
		{name: "稳定运行后重置", state: supervisionState{Delay: 2 * time.Minute}, in: supervisionInput{RunErr: errors.New("boom"), RanFor: supervisionHealthyRun}, wantRetry: true, wantDelay: supervisionInitialDelay},
	}
	// tc 表示当前遍历到的一组「输入事实与期望结论」。
	for _, tc := range cases {
		// decision、next 是本次决策与下一次的状态。
		decision, next := nextSupervision(tc.state, tc.in)
		if decision.Retry != tc.wantRetry {
			t.Fatalf("%s: Retry=%v，期望 %v", tc.name, decision.Retry, tc.wantRetry)
		}
		if tc.wantRetry && decision.Delay != tc.wantDelay {
			t.Fatalf("%s: Delay=%v，期望 %v", tc.name, decision.Delay, tc.wantDelay)
		}
		if tc.wantRetry && next.Delay != tc.wantDelay {
			t.Fatalf("%s: 下一状态 Delay=%v，期望 %v", tc.name, next.Delay, tc.wantDelay)
		}
	}
}
