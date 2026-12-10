package account

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// TestSuperviseAccountRebuildsUntilDisabled 验证退出后会重建实例并继续运行，账号禁用后停止。
func TestSuperviseAccountRebuildsUntilDisabled(t *testing.T) {
	// runs 统计守护循环实际调用的运行次数。
	var runs atomic.Int32
	// reloads 统计重建时读取凭证的次数。
	var reloads atomic.Int32
	// disabled 在第二次运行后切换为 true，模拟管理员中途停用账号。
	var disabled atomic.Bool
	// m 是被测管理器，注入凭证读取、启用状态与退避等待三个替身。
	m := &Manager{
		logger:           slog.New(slog.DiscardHandler),
		store:            nil,
		accounts:         map[string]*managedAccount{},
		stopping:         map[string]struct{}{},
		reloadCredential: func(context.Context, string) (string, error) { reloads.Add(1); return "cookie", nil },
		accountDisabled:  func(context.Context, string) bool { return disabled.Load() },
	}
	// ma 是本用例的账号条目，run 为可重复调用的假运行体。
	ma := &managedAccount{cookieID: "acc1", done: make(chan struct{}), run: func(context.Context) error {
		if runs.Add(1) >= 2 {
			disabled.Store(true)
		}
		return errors.New("boom")
	}}
	m.supervisionSleep = func(context.Context, time.Duration) bool { return true }
	go m.superviseAccount(context.Background(), "acc1", ma)
	// 等待 2 秒是给守护循环两轮回退留出余量；用例不依赖真实等待时长。
	select {
	case <-ma.done:
	case <-time.After(2 * time.Second):
		t.Fatal("守护循环未在账号禁用后退出")
	}
	// got 是实际运行次数。
	if got := runs.Load(); got != 2 {
		t.Fatalf("运行次数=%d，期望 2", got)
	}
	// 重建一次即说明第二次运行用的是重建后的实例。
	if got := reloads.Load(); got != 1 {
		t.Fatalf("重建次数=%d，期望 1", got)
	}
}

// TestSuperviseAccountStopsOnCancel 验证取消上下文后守护退出并关闭 done。
func TestSuperviseAccountStopsOnCancel(t *testing.T) {
	// ctx、cancel 是守护循环的生命周期上下文。
	ctx, cancel := context.WithCancel(context.Background())
	// m 是被测管理器，本用例不注入任何替身，靠上下文取消收束。
	m := &Manager{logger: slog.New(slog.DiscardHandler), accounts: map[string]*managedAccount{}, stopping: map[string]struct{}{}}
	// ma 是本用例的账号条目，run 在第一次调用时取消上下文。
	ma := &managedAccount{cookieID: "acc1", done: make(chan struct{}), run: func(runCtx context.Context) error {
		cancel()
		return runCtx.Err()
	}}
	go m.superviseAccount(ctx, "acc1", ma)
	select {
	case <-ma.done:
	case <-time.After(time.Second):
		t.Fatal("取消后守护循环未退出")
	}
}

// TestSuperviseAccountStopsWhenCredentialUnavailable 验证凭证读不到时停止守护，避免无终止重建。
func TestSuperviseAccountStopsWhenCredentialUnavailable(t *testing.T) {
	// m 是被测管理器，凭证读取替身固定返回错误。
	m := &Manager{
		logger: slog.New(slog.DiscardHandler), accounts: map[string]*managedAccount{}, stopping: map[string]struct{}{},
		reloadCredential: func(context.Context, string) (string, error) { return "", errors.New("no credential") },
		accountDisabled:  func(context.Context, string) bool { return false },
		supervisionSleep: func(context.Context, time.Duration) bool { return true },
	}
	// ma 是本用例的账号条目，run 固定失败以触发重建分支。
	ma := &managedAccount{cookieID: "acc1", done: make(chan struct{}), run: func(context.Context) error { return errors.New("boom") }}
	go m.superviseAccount(context.Background(), "acc1", ma)
	select {
	case <-ma.done:
	case <-time.After(time.Second):
		t.Fatal("凭证不可用时守护循环未退出")
	}
}

// TestSupervisionLogsRetryFields 验证重试日志带 retry_in 与 attempt，
// 且不写 Cookie 明文，使「自动恢复路径」可被日志取证。
func TestSupervisionLogsRetryFields(t *testing.T) {
	// buf 收集本次守护写出的结构化日志原文。
	var buf bytes.Buffer
	// m 是被测管理器，日志写入内存缓冲；凭证读取失败会让守护在第一轮后退出。
	m := &Manager{
		logger: slog.New(slog.NewJSONHandler(&buf, nil)), accounts: map[string]*managedAccount{}, stopping: map[string]struct{}{},
		reloadCredential: func(context.Context, string) (string, error) { return "", errors.New("no credential") },
		accountDisabled:  func(context.Context, string) bool { return false },
		supervisionSleep: func(context.Context, time.Duration) bool { return true },
	}
	// ma 是本用例的账号条目，run 固定失败。
	ma := &managedAccount{cookieID: "acc1", done: make(chan struct{}), run: func(context.Context) error { return errors.New("boom") }}
	m.superviseAccount(context.Background(), "acc1", ma)
	// out 是本次守护写出的全部日志文本。
	out := buf.String()
	if !strings.Contains(out, `"retry_in"`) {
		t.Fatalf("日志缺少 retry_in 字段: %s", out)
	}
	if !strings.Contains(out, `"attempt":1`) {
		t.Fatalf("日志缺少 attempt 计数: %s", out)
	}
	if strings.Contains(out, `"cookie":`) || strings.Contains(out, `"cookie_value":`) {
		t.Fatalf("日志不得包含 Cookie 明文: %s", out)
	}
}
