// ops_actions_test.go 锁定运营待确认动作与动作审计仓储的生命周期与归属边界：
// 原子抢占只能成功一次、过期动作在抢占/取消时标记 expired、跨用户读取返回 ErrNotFound。

package db

import (
	"context"
	"errors"
	"testing"
)

// TestOpsPendingActionLifecycle 验证创建、读取、抢占、完成与重复抢占。
func TestOpsPendingActionLifecycle(t *testing.T) {
	// s、cleanup 是隔离的 SQLite 测试库与关闭函数。
	s, cleanup := newTestDB(t)
	defer cleanup()
	// ctx 是测试上下文。
	ctx := context.Background()
	// thread 是动作所属的今日线程。
	thread, err := s.OpsThreads.GetOrCreateThread(ctx, 7, "2026-12-06", 1000)
	if err != nil {
		t.Fatalf("创建线程失败: %v", err)
	}
	// action、createErr 是新建的待确认动作与错误。
	action, createErr := s.OpsThreads.CreatePendingAction(ctx, OpsPendingAction{
		UserID: 7, ThreadID: thread.ID, ToolName: "item_update", ArgumentsJSON: `{"account_id":"acc"}`,
		Summary: "更新商品", Risk: "write", Status: "pending", CreatedAt: 1000, ExpiresAt: 61000,
	}, 1000)
	if createErr != nil || action.ID <= 0 {
		t.Fatalf("创建动作失败: %+v err=%v", action, createErr)
	}
	// claimed 是抢占后的动作。
	claimed, claimErr := s.OpsThreads.ClaimPendingAction(ctx, 7, action.ID, 2000)
	if claimErr != nil || claimed.Status != "confirmed" {
		t.Fatalf("抢占动作失败: %+v err=%v", claimed, claimErr)
	}
	// 重复抢占必须返回已处理错误。
	if _, againErr := s.OpsThreads.ClaimPendingAction(ctx, 7, action.ID, 3000); !errors.Is(againErr, ErrPendingActionNotPending) {
		t.Fatalf("重复抢占应返回已处理，实际=%v", againErr)
	}
	// finishErr 是写入动作终态失败的原因，必须为空。
	if finishErr := s.OpsThreads.FinishPendingAction(ctx, action.ID, "succeeded", "已完成", 4000); finishErr != nil {
		t.Fatalf("完成动作失败: %v", finishErr)
	}
	// auditErr 是审计写入错误；CreatedAt 留空，验证调用方时间被用于落库。
	if auditErr := s.OpsThreads.AppendActionAudit(ctx, OpsActionAudit{
		UserID: 7, ThreadID: thread.ID, PendingActionID: action.ID, ToolName: "item_update",
		ArgumentsJSON: `{"account_id":"acc"}`, Risk: "write", Decision: "confirmed",
		Result: "succeeded",
	}, 4000); auditErr != nil {
		t.Fatalf("写入审计失败: %v", auditErr)
	}
	// auditAt 是审计行的创建时间。
	var auditAt int64
	// scanErr 是审计时间查询错误。
	scanErr := s.DB.QueryRowContext(ctx, `SELECT created_at FROM ops_action_audit WHERE pending_action_id=?`, action.ID).Scan(&auditAt)
	if scanErr != nil {
		t.Fatalf("读取审计时间失败: %v", scanErr)
	}
	if auditAt != 4000 {
		t.Fatalf("审计时间应使用调用方时间 4000，实际=%d", auditAt)
	}
}

// TestOpsPendingActionExpiresOnClaim 验证过期动作在抢占时标记 expired 并返回过期错误。
func TestOpsPendingActionExpiresOnClaim(t *testing.T) {
	// s、cleanup 是隔离的 SQLite 测试库与关闭函数。
	s, cleanup := newTestDB(t)
	defer cleanup()
	// ctx 是测试上下文。
	ctx := context.Background()
	// thread 是动作所属线程。
	thread, err := s.OpsThreads.GetOrCreateThread(ctx, 7, "2026-12-06", 1000)
	if err != nil {
		t.Fatalf("创建线程失败: %v", err)
	}
	// action、createErr 是即将过期的待确认动作与创建错误。
	action, createErr := s.OpsThreads.CreatePendingAction(ctx, OpsPendingAction{
		UserID: 7, ThreadID: thread.ID, ToolName: "item_update", ArgumentsJSON: `{}`,
		Summary: "更新商品", Risk: "write", Status: "pending", CreatedAt: 1000, ExpiresAt: 1500,
	}, 1000)
	if createErr != nil || action.ID <= 0 {
		t.Fatalf("创建动作失败: %+v err=%v", action, createErr)
	}
	// 过期后抢占必须返回过期错误。
	if _, claimErr := s.OpsThreads.ClaimPendingAction(ctx, 7, action.ID, 2000); !errors.Is(claimErr, ErrPendingActionExpired) {
		t.Fatalf("过期抢占应返回过期，实际=%v", claimErr)
	}
	// current、getErr 是过期后的动作快照与读取错误。
	current, getErr := s.OpsThreads.GetPendingAction(ctx, 7, action.ID)
	if getErr != nil || current.Status != "expired" {
		t.Fatalf("过期动作状态应为 expired: %+v err=%v", current, getErr)
	}
}

// TestOpsPendingActionCrossUser 验证跨用户读取动作返回 ErrNotFound。
func TestOpsPendingActionCrossUser(t *testing.T) {
	// s、cleanup 是隔离的 SQLite 测试库与关闭函数。
	s, cleanup := newTestDB(t)
	defer cleanup()
	// ctx 是测试上下文。
	ctx := context.Background()
	// thread 是动作所属线程。
	thread, err := s.OpsThreads.GetOrCreateThread(ctx, 7, "2026-12-06", 1000)
	if err != nil {
		t.Fatalf("创建线程失败: %v", err)
	}
	// action、createErr 是用户 7 的待确认动作与创建错误。
	action, createErr := s.OpsThreads.CreatePendingAction(ctx, OpsPendingAction{
		UserID: 7, ThreadID: thread.ID, ToolName: "item_update", ArgumentsJSON: `{}`,
		Summary: "更新商品", Risk: "write", Status: "pending", CreatedAt: 1000, ExpiresAt: 61000,
	}, 1000)
	if createErr != nil || action.ID <= 0 {
		t.Fatalf("创建动作失败: %+v err=%v", action, createErr)
	}
	// 用户 8 读取用户 7 的动作必须返回 ErrNotFound。
	if _, getErr := s.OpsThreads.GetPendingAction(ctx, 8, action.ID); !errors.Is(getErr, ErrNotFound) {
		t.Fatalf("跨用户读取应返回 ErrNotFound，实际=%v", getErr)
	}
}

// TestOpsPendingActionCancel 验证取消后状态 cancelled，重复取消返回已处理错误。
func TestOpsPendingActionCancel(t *testing.T) {
	// s、cleanup 是隔离的 SQLite 测试库与关闭函数。
	s, cleanup := newTestDB(t)
	defer cleanup()
	// ctx 是测试上下文。
	ctx := context.Background()
	// thread 是动作所属线程。
	thread, err := s.OpsThreads.GetOrCreateThread(ctx, 7, "2026-12-06", 1000)
	if err != nil {
		t.Fatalf("创建线程失败: %v", err)
	}
	// action、createErr 是待取消的动作与创建错误。
	action, createErr := s.OpsThreads.CreatePendingAction(ctx, OpsPendingAction{
		UserID: 7, ThreadID: thread.ID, ToolName: "item_update", ArgumentsJSON: `{}`,
		Summary: "更新商品", Risk: "write", Status: "pending", CreatedAt: 1000, ExpiresAt: 61000,
	}, 1000)
	if createErr != nil || action.ID <= 0 {
		t.Fatalf("创建动作失败: %+v err=%v", action, createErr)
	}
	// cancelled 是取消后的动作。
	cancelled, cancelErr := s.OpsThreads.CancelPendingAction(ctx, 7, action.ID, 2000)
	if cancelErr != nil || cancelled.Status != "cancelled" {
		t.Fatalf("取消动作失败: %+v err=%v", cancelled, cancelErr)
	}
	// 重复取消必须返回已处理错误。
	if _, againErr := s.OpsThreads.CancelPendingAction(ctx, 7, action.ID, 3000); !errors.Is(againErr, ErrPendingActionNotPending) {
		t.Fatalf("重复取消应返回已处理，实际=%v", againErr)
	}
}

// TestCreatePendingActionUsesExplicitTimestamp 验证显式传入的 at 覆盖动作自带的 CreatedAt。
// 该参数存在即表示「写入时刻可由调用方指定」，忽略它会让两处时间来源静默分叉。
func TestCreatePendingActionUsesExplicitTimestamp(t *testing.T) {
	// s、cleanup 是隔离的 SQLite 测试库与关闭函数。
	s, cleanup := newTestDB(t)
	defer cleanup()
	// ctx 是测试上下文。
	ctx := context.Background()
	// thread 是动作所属的今日线程。
	thread, err := s.OpsThreads.GetOrCreateThread(ctx, 7, "2026-12-06", 1000)
	if err != nil {
		t.Fatalf("创建线程失败: %v", err)
	}
	// action 是带旧 CreatedAt 但显式指定写入时刻的动作。
	action, createErr := s.OpsThreads.CreatePendingAction(ctx, OpsPendingAction{
		UserID: 7, ThreadID: thread.ID, ToolName: "item_update", ArgumentsJSON: `{}`,
		Summary: "更新商品", Risk: "write", Status: "pending", CreatedAt: 1000, ExpiresAt: 61000,
	}, 2000)
	if createErr != nil {
		t.Fatalf("创建动作失败: %v", createErr)
	}
	if action.CreatedAt != 2000 {
		t.Fatalf("CreatedAt = %d, want 2000（显式 at 必须优先）", action.CreatedAt)
	}
}
