package chat

import (
	"context"
	"errors"
	"testing"
	"time"
)

// aiControlFakeRepository 记录写入的暂停截止时间并可控命中结果。
type aiControlFakeRepository struct {
	Repository
	// matched 表示写入是否命中会话。
	matched bool
	// written 保存最近一次写入的截止时间。
	written int64
}

// SetChatAIPause 记录写入值并返回预置命中结果。
func (r *aiControlFakeRepository) SetChatAIPause(_ context.Context, _ int64, _, _ string, until int64) (bool, error) {
	r.written = until
	return r.matched, nil
}

// TestSetAIControl 覆盖恢复、默认时长、自定义时长、一直暂停与未命中五种分支。
func TestSetAIControl(t *testing.T) {
	// now 是时长断言的基准时间。
	now := time.Now().UTC().Unix()
	// cases 是五种控制请求分支。
	cases := []struct {
		name    string
		input   AIControlInput
		matched bool
		wantErr error
		check   func(t *testing.T, until int64)
	}{
		{"恢复", AIControlInput{Paused: false, DurationMinutes: 30}, true, nil,
			/* 恢复必须写 0。 */ func(t *testing.T, until int64) {
				if until != 0 {
					t.Fatalf("恢复写入 %d，期望 0", until)
				}
			}},
		{"默认两小时", AIControlInput{Paused: true}, true, nil,
			/* 缺省时长应落在 120 分钟附近。 */ func(t *testing.T, until int64) {
				if until < now+119*60 || until > now+121*60 {
					t.Fatalf("默认暂停写入 %d，偏离两小时", until)
				}
			}},
		{"自定义时长", AIControlInput{Paused: true, DurationMinutes: 15}, true, nil,
			/* 自定义时长应落在 15 分钟附近。 */ func(t *testing.T, until int64) {
				if until < now+14*60 || until > now+16*60 {
					t.Fatalf("自定义暂停写入 %d，偏离 15 分钟", until)
				}
			}},
		{"一直暂停", AIControlInput{Paused: true, DurationMinutes: -1}, true, nil,
			/* 负时长写入 -1。 */ func(t *testing.T, until int64) {
				if until != -1 {
					t.Fatalf("一直暂停写入 %d，期望 -1", until)
				}
			}},
		{"未命中", AIControlInput{Paused: true}, false, ErrChatSessionNotFound,
			/* 未命中不关心写入值。 */ func(*testing.T, int64) {}},
	}
	// c 是当前待校验的控制请求。
	for _, c := range cases {
		// c 是当前待校验的控制请求。
		t.Run(c.name, func(t *testing.T) {
			// repo 是记录写入值的替身。
			repo := &aiControlFakeRepository{matched: c.matched}
			// input 补齐账号与会话标识。
			input := c.input
			input.AccountID, input.ChatID = "acc", "chat"
			// until 和 err 保存用例结果。
			until, err := New(repo).SetAIControl(context.Background(), 1, input)
			if c.wantErr != nil {
				if !errors.Is(err, c.wantErr) {
					t.Fatalf("错误 %v，期望 %v", err, c.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("非预期错误: %v", err)
			}
			c.check(t, until)
		})
	}
}
