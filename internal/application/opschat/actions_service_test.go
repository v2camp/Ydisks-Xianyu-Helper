package opschat

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"xianyu-go/internal/capability"
)

// fakeActionRepository 是动作持久化替身；后台动作会并发访问，因此用互斥锁保护共享切片。
type fakeActionRepository struct {
	// mu 保护 actions、audits 与 nextID。
	mu sync.Mutex
	// actions 是按创建顺序保存的动作。
	actions []PendingAction
	// audits 是已写入的审计。
	audits []ActionAudit
	// nextID 是动作自增主键。
	nextID int64
}

// CreatePendingAction 分配主键并保存动作快照。
func (r *fakeActionRepository) CreatePendingAction(_ context.Context, action PendingAction, _ int64) (PendingAction, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.nextID++
	action.ID = r.nextID
	r.actions = append(r.actions, action)
	return action, nil
}

// GetPendingAction 按用户与主键读取动作；不存在时返回 ErrPendingActionNotFound。
func (r *fakeActionRepository) GetPendingAction(_ context.Context, userID, id int64) (PendingAction, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	// index 是目标动作下标；-1 表示不存在或不属于该用户。
	index := r.indexOf(userID, id)
	if index < 0 {
		return PendingAction{}, ErrPendingActionNotFound
	}
	return r.actions[index], nil
}

// ListPendingActions 返回线程内动作，按主键倒序。
func (r *fakeActionRepository) ListPendingActions(_ context.Context, userID, threadID int64, _ int) ([]PendingAction, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	// result 是归属目标线程的动作列表。
	result := make([]PendingAction, 0, len(r.actions))
	// index 是倒序遍历下标，保证与仓储一致的主键倒序。
	for index := len(r.actions) - 1; index >= 0; index-- {
		// action 是当前待判断归属的动作。
		action := r.actions[index]
		if action.UserID == userID && action.ThreadID == threadID {
			result = append(result, action)
		}
	}
	return result, nil
}

// ClaimPendingAction 原子抢占动作；已处理返回 ErrPendingActionResolved，过期返回 ErrPendingActionExpired。
func (r *fakeActionRepository) ClaimPendingAction(_ context.Context, userID, id, at int64) (PendingAction, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	// index 是目标动作下标；-1 表示不存在或不属于该用户。
	index := r.indexOf(userID, id)
	if index < 0 {
		return PendingAction{}, ErrPendingActionNotFound
	}
	// action 是当前动作快照指针，用于原地推进状态。
	action := &r.actions[index]
	if action.Status != PendingActionPending {
		return PendingAction{}, ErrPendingActionResolved
	}
	if action.ExpiresAt <= at {
		action.Status = PendingActionExpired
		action.ResolvedAt = at
		return PendingAction{}, ErrPendingActionExpired
	}
	action.Status = PendingActionConfirmed
	action.ResolvedAt = at
	return *action, nil
}

// FinishPendingAction 写入动作终态与结果摘要。
func (r *fakeActionRepository) FinishPendingAction(_ context.Context, id int64, status, resultSummary string, at int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	// index 是当前待匹配的动作下标。
	for index := range r.actions {
		if r.actions[index].ID == id {
			r.actions[index].Status = status
			r.actions[index].ResultSummary = resultSummary
			r.actions[index].ResolvedAt = at
			return nil
		}
	}
	return ErrPendingActionNotFound
}

// CancelPendingAction 原子取消动作；已处理或过期返回对应错误。
func (r *fakeActionRepository) CancelPendingAction(_ context.Context, userID, id, at int64) (PendingAction, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	// index 是目标动作下标；-1 表示不存在或不属于该用户。
	index := r.indexOf(userID, id)
	if index < 0 {
		return PendingAction{}, ErrPendingActionNotFound
	}
	// action 是当前动作快照指针，用于原地推进状态。
	action := &r.actions[index]
	if action.Status != PendingActionPending {
		return PendingAction{}, ErrPendingActionResolved
	}
	if action.ExpiresAt <= at {
		action.Status = PendingActionExpired
		action.ResolvedAt = at
		return PendingAction{}, ErrPendingActionExpired
	}
	action.Status = PendingActionCancelled
	action.ResolvedAt = at
	return *action, nil
}

// AppendActionAudit 记录一条动作审计。
func (r *fakeActionRepository) AppendActionAudit(_ context.Context, audit ActionAudit, _ int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.audits = append(r.audits, audit)
	return nil
}

// indexOf 返回用户在切片中匹配主键的动作下标；不存在时返回 -1，调用方必须持有锁。
func (r *fakeActionRepository) indexOf(userID, id int64) int {
	// index 是当前遍历的动作下标。
	for index := range r.actions {
		if r.actions[index].ID == id && r.actions[index].UserID == userID {
			return index
		}
	}
	return -1
}

// snapshotActions 返回动作切片的并发安全副本。
func (r *fakeActionRepository) snapshotActions() []PendingAction {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]PendingAction(nil), r.actions...)
}

// snapshotAction 返回指定动作的并发安全副本；不存在时返回零值与 false。
func (r *fakeActionRepository) snapshotAction(id int64) (PendingAction, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	// index 是当前待匹配的动作下标。
	for index := range r.actions {
		if r.actions[index].ID == id {
			return r.actions[index], true
		}
	}
	return PendingAction{}, false
}

// snapshotAudits 返回审计切片的并发安全副本。
func (r *fakeActionRepository) snapshotAudits() []ActionAudit {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]ActionAudit(nil), r.audits...)
}

// expireAction 把目标动作的过期时间改到过去，用于过期确认用例。
func (r *fakeActionRepository) expireAction(id, expiresAt int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	// index 是当前待匹配的动作下标。
	for index := range r.actions {
		if r.actions[index].ID == id {
			r.actions[index].ExpiresAt = expiresAt
			return
		}
	}
}

// fakeActionPolicy 是固定决策的动作策略替身。
type fakeActionPolicy struct {
	// risk 是返回的危险等级。
	risk capability.Risk
}

// Evaluate 未确认返回 require_confirm，已确认返回 allow。
func (p fakeActionPolicy) Evaluate(_ context.Context, _ int64, _ string, confirmed bool) (capability.Decision, capability.Risk, error) {
	if confirmed {
		return capability.DecisionAllow, p.risk, nil
	}
	return capability.DecisionRequireConfirm, p.risk, nil
}

// fakeToolExecutor 记录执行调用并可返回固定错误。
type fakeToolExecutor struct {
	// mu 保护 calls，后台动作会并发写入。
	mu sync.Mutex
	// calls 是已执行的工具名。
	calls []string
	// err 是执行返回的固定错误。
	err error
}

// ExecuteTool 记录一次执行并返回固定结果。
func (e *fakeToolExecutor) ExecuteTool(_ context.Context, _ int64, toolName string, _ map[string]any) (any, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.calls = append(e.calls, toolName)
	if e.err != nil {
		return nil, e.err
	}
	return map[string]any{"ok": true}, nil
}

// callCount 返回已执行次数。
func (e *fakeToolExecutor) callCount() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.calls)
}

// fakeAutoApproveReader 是固定开关的免授权读取替身。
type fakeAutoApproveReader struct {
	// enabled 是返回的开关状态。
	enabled bool
}

// AutoApprove 返回预置开关状态。
func (r fakeAutoApproveReader) AutoApprove(context.Context, int64) (bool, error) {
	return r.enabled, nil
}

// actionTestHarness 汇总写动作用例共享的替身与预建线程。
type actionTestHarness struct {
	// repository 是内存线程仓储。
	repository *fakeThreadRepository
	// publisher 是记录事件的测试发布器。
	publisher *fakeThreadPublisher
	// actions 是动作仓储替身。
	actions *fakeActionRepository
	// executor 是工具执行替身。
	executor *fakeToolExecutor
	// service 是被测线程服务。
	service *ThreadService
	// threadID 是预建的今日线程主键。
	threadID int64
}

// newActionTestHarness 预建今日线程并装配写动作能力；autoApprove 非空时启用免授权。
func newActionTestHarness(t *testing.T, autoApprove AutoApproveReader) *actionTestHarness {
	t.Helper()
	// repository 是共享的内存线程仓储。
	repository := &fakeThreadRepository{}
	// publisher 是记录事件的测试发布器。
	publisher := &fakeThreadPublisher{}
	// actions 是动作仓储替身。
	actions := &fakeActionRepository{}
	// executor 是工具执行替身。
	executor := &fakeToolExecutor{}
	// options 是本次装配的可选运行时能力。
	options := ThreadServiceOptions{
		Actions: actions, Executor: executor, Policy: fakeActionPolicy{risk: capability.RiskWrite}, AutoApprove: autoApprove,
	}
	// service 是被测线程服务。
	service := NewThreadServiceWithTurns(repository, publisher, context.Background(), options)
	// clock 是固定为 2026-12-06 10:00 的测试时钟。
	clock := func() time.Time { return time.Date(2026, 12, 6, 10, 0, 0, 0, time.Local) }
	service.SetClock(clock)
	// thread、err 是预建的今日线程与创建错误。
	thread, err := repository.GetOrCreateThread(context.Background(), 7, "2026-12-06", service.now().UnixMilli())
	if err != nil {
		t.Fatalf("创建线程失败: %v", err)
	}
	return &actionTestHarness{
		repository: repository, publisher: publisher, actions: actions, executor: executor, service: service, threadID: thread.ID,
	}
}

// TestProposeCreatesPendingAction 验证提议创建待确认动作、关联消息、事件、列表与参数上限。
func TestProposeCreatesPendingAction(t *testing.T) {
	// harness 是启用写动作能力的测试装配。
	harness := newActionTestHarness(t, nil)
	defer harness.service.Close()
	// result、err 是提议结果与错误。
	result, err := harness.service.Propose(context.Background(), ProposalInput{
		UserID: 7, ThreadID: harness.threadID, ToolName: "item_update",
		Arguments: map[string]any{"account_id": "acc", "title": "新标题"},
	})
	if err != nil {
		t.Fatalf("提议失败: %v", err)
	}
	// action 是创建后的动作快照。
	action := result.Action
	if action.Status != PendingActionPending || action.ExpiresAt <= action.CreatedAt {
		t.Fatalf("动作状态或有效期不符: %+v", action)
	}
	if result.AutoApproved {
		t.Fatalf("未开启免授权时不应自动批准")
	}
	if !strings.Contains(action.Summary, "item_update") || !strings.Contains(action.Summary, "新标题") {
		t.Fatalf("摘要缺少工具名或参数: %q", action.Summary)
	}
	// found 表示是否找到关联动作的系统消息。
	found := false
	// message 是当前待检查的线程消息。
	for _, message := range harness.repository.snapshotMessages() {
		if message.PendingActionID == action.ID && message.Actor == "system" {
			found = true
		}
	}
	if !found {
		t.Fatalf("缺少关联动作的系统消息: %+v", harness.repository.snapshotMessages())
	}
	// messageEvent、actionEvent 表示两类实时事件是否都已发布。
	var messageEvent, actionEvent bool
	// event 是当前待检查的实时事件。
	for _, event := range harness.publisher.events {
		switch event.Type {
		case "ops.message":
			messageEvent = true
		case "ops.pending_action":
			actionEvent = true
		}
	}
	if !messageEvent || !actionEvent {
		t.Fatalf("事件缺失: %+v", harness.publisher.events)
	}
	// actions、listErr 是动作列表与读取错误。
	actions, listErr := harness.service.PendingActions(context.Background(), 7, harness.threadID, 10)
	if listErr != nil || len(actions) != 1 || actions[0].ID != action.ID {
		t.Fatalf("动作列表不符: %+v err=%v", actions, listErr)
	}
	// tooLarge 是超过参数上限的标题文本。
	tooLarge := strings.Repeat("x", maxActionArgumentsBytes)
	// bigErr 是超大参数提议的错误。
	if _, bigErr := harness.service.Propose(context.Background(), ProposalInput{
		UserID: 7, ThreadID: harness.threadID, ToolName: "item_update",
		Arguments: map[string]any{"title": tooLarge},
	}); !errors.Is(bigErr, ErrInvalidActionArguments) {
		t.Fatalf("超大参数应返回 ErrInvalidActionArguments，实际=%v", bigErr)
	}
}

// TestConfirmPendingActionExecutesOnce 验证确认只执行一次，重复确认返回已处理且不再执行。
func TestConfirmPendingActionExecutesOnce(t *testing.T) {
	// harness 是启用写动作能力的测试装配。
	harness := newActionTestHarness(t, nil)
	defer harness.service.Close()
	// proposed 是创建后的动作。
	proposed, err := harness.service.Propose(context.Background(), ProposalInput{
		UserID: 7, ThreadID: harness.threadID, ToolName: "item_update",
		Arguments: map[string]any{"account_id": "acc"},
	})
	if err != nil {
		t.Fatalf("提议失败: %v", err)
	}
	// confirmed、confirmErr 是确认后的动作与错误。
	confirmed, confirmErr := harness.service.ConfirmPendingAction(context.Background(), 7, proposed.Action.ID)
	if confirmErr != nil {
		t.Fatalf("确认失败: %v", confirmErr)
	}
	if confirmed.Status != PendingActionSucceeded {
		t.Fatalf("确认后动作应为成功: %+v", confirmed)
	}
	if harness.executor.callCount() != 1 {
		t.Fatalf("执行器应只调用一次，实际=%d", harness.executor.callCount())
	}
	// audits 是已写入的动作审计。
	audits := harness.actions.snapshotAudits()
	if len(audits) != 1 || audits[0].Decision != ActionDecisionConfirmed || audits[0].Result != "succeeded" {
		t.Fatalf("审计不符: %+v", audits)
	}
	// resultMessage 表示是否写入结果消息。
	resultMessage := false
	// message 是当前待检查的线程消息。
	for _, message := range harness.repository.snapshotMessages() {
		if message.PendingActionID == proposed.Action.ID && strings.Contains(message.Content, "动作执行成功") {
			resultMessage = true
		}
	}
	if !resultMessage {
		t.Fatalf("缺少动作结果消息: %+v", harness.repository.snapshotMessages())
	}
	// finalPublished 表示是否发布了带成功状态的最终动作帧。
	finalPublished := false
	// event 是当前待检查的实时事件。
	for _, event := range harness.publisher.events {
		if event.Type == "ops.pending_action" && event.PendingAction != nil && event.PendingAction.Status == PendingActionSucceeded {
			finalPublished = true
		}
	}
	if !finalPublished {
		t.Fatalf("缺少成功动作帧: %+v", harness.publisher.events)
	}
	// 再次确认必须返回已处理，且不增加执行次数。
	if _, againErr := harness.service.ConfirmPendingAction(context.Background(), 7, proposed.Action.ID); !errors.Is(againErr, ErrPendingActionResolved) {
		t.Fatalf("重复确认应返回已处理，实际=%v", againErr)
	}
	if harness.executor.callCount() != 1 {
		t.Fatalf("重复确认不得再次执行，实际=%d", harness.executor.callCount())
	}
}

// TestConfirmPendingActionExpired 验证过期动作确认不执行并写入 expired 审计。
func TestConfirmPendingActionExpired(t *testing.T) {
	// harness 是启用写动作能力的测试装配。
	harness := newActionTestHarness(t, nil)
	defer harness.service.Close()
	// proposed 是创建后的动作。
	proposed, err := harness.service.Propose(context.Background(), ProposalInput{
		UserID: 7, ThreadID: harness.threadID, ToolName: "item_update",
		Arguments: map[string]any{"account_id": "acc"},
	})
	if err != nil {
		t.Fatalf("提议失败: %v", err)
	}
	harness.actions.expireAction(proposed.Action.ID, proposed.Action.CreatedAt-1)
	// confirmErr 是过期确认错误。
	if _, confirmErr := harness.service.ConfirmPendingAction(context.Background(), 7, proposed.Action.ID); !errors.Is(confirmErr, ErrPendingActionExpired) {
		t.Fatalf("过期确认应返回 ErrPendingActionExpired，实际=%v", confirmErr)
	}
	if harness.executor.callCount() != 0 {
		t.Fatalf("过期动作不得执行，实际=%d", harness.executor.callCount())
	}
	// action、ok 是库内动作快照与存在性。
	action, ok := harness.actions.snapshotAction(proposed.Action.ID)
	if !ok || action.Status != PendingActionExpired {
		t.Fatalf("动作应标记为 expired: %+v", action)
	}
	// audits 是已写入的动作审计。
	audits := harness.actions.snapshotAudits()
	if len(audits) != 1 || audits[0].Decision != ActionDecisionDenied || audits[0].ErrorKind != "expired" {
		t.Fatalf("过期审计不符: %+v", audits)
	}
}

// TestCancelPendingActionSkipsExecution 验证取消不执行任何工具并写入取消审计。
func TestCancelPendingActionSkipsExecution(t *testing.T) {
	// harness 是启用写动作能力的测试装配。
	harness := newActionTestHarness(t, nil)
	defer harness.service.Close()
	// proposed 是创建后的动作。
	proposed, err := harness.service.Propose(context.Background(), ProposalInput{
		UserID: 7, ThreadID: harness.threadID, ToolName: "item_delete",
		Arguments: map[string]any{"item_id": "i1"},
	})
	if err != nil {
		t.Fatalf("提议失败: %v", err)
	}
	// cancelled、cancelErr 是取消后的动作与错误。
	cancelled, cancelErr := harness.service.CancelPendingAction(context.Background(), 7, proposed.Action.ID)
	if cancelErr != nil {
		t.Fatalf("取消失败: %v", cancelErr)
	}
	if cancelled.Status != PendingActionCancelled {
		t.Fatalf("取消后动作应为 cancelled: %+v", cancelled)
	}
	if harness.executor.callCount() != 0 {
		t.Fatalf("取消不得执行工具，实际=%d", harness.executor.callCount())
	}
	// audits 是已写入的动作审计。
	audits := harness.actions.snapshotAudits()
	if len(audits) != 1 || audits[0].Decision != ActionDecisionDenied || audits[0].ErrorKind != "cancelled" || audits[0].Result != "failed" {
		t.Fatalf("取消审计不符: %+v", audits)
	}
	// 再次取消必须返回已处理。
	if _, againErr := harness.service.CancelPendingAction(context.Background(), 7, proposed.Action.ID); !errors.Is(againErr, ErrPendingActionResolved) {
		t.Fatalf("重复取消应返回已处理，实际=%v", againErr)
	}
}

// TestAutoApproveExecutesInBackground 验证免授权自动批准、后台执行、审计与关闭等待。
func TestAutoApproveExecutesInBackground(t *testing.T) {
	// harness 是开启免授权的测试装配。
	harness := newActionTestHarness(t, fakeAutoApproveReader{enabled: true})
	// proposed 是免授权提议结果。
	proposed, err := harness.service.Propose(context.Background(), ProposalInput{
		UserID: 7, ThreadID: harness.threadID, ToolName: "account_set_pause",
		Arguments: map[string]any{"account_id": "acc", "pause_minutes": float64(30)},
	})
	if err != nil {
		t.Fatalf("提议失败: %v", err)
	}
	if !proposed.AutoApproved || proposed.Action.Status != PendingActionConfirmed {
		t.Fatalf("免授权提议应自动批准: %+v", proposed)
	}
	// deadline 是等待后台执行完成的截止时间。
	deadline := time.Now().Add(2 * time.Second)
	for {
		// action、ok 是当前动作快照与存在性。
		action, ok := harness.actions.snapshotAction(proposed.Action.ID)
		if ok && action.Status == PendingActionSucceeded {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("免授权动作未完成: %+v ok=%v", action, ok)
		}
		time.Sleep(10 * time.Millisecond)
	}
	harness.service.Close()
	// calls 是关闭瞬间的执行次数。
	calls := harness.executor.callCount()
	time.Sleep(50 * time.Millisecond)
	if calls != 1 || harness.executor.callCount() != calls {
		t.Fatalf("关闭后后台任务未退出: before=%d after=%d", calls, harness.executor.callCount())
	}
	// audits 是已写入的动作审计。
	audits := harness.actions.snapshotAudits()
	if len(audits) != 1 || audits[0].Decision != ActionDecisionAutoApproved || audits[0].Result != "succeeded" {
		t.Fatalf("免授权审计不符: %+v", audits)
	}
	// 关闭后读取事件是安全的，必须包含最终成功帧。
	// finalPublished 表示是否发布了带成功状态的最终动作帧。
	finalPublished := false
	// event 是当前待检查的实时事件。
	for _, event := range harness.publisher.events {
		if event.Type == "ops.pending_action" && event.PendingAction != nil && event.PendingAction.Status == PendingActionSucceeded {
			finalPublished = true
		}
	}
	if !finalPublished {
		t.Fatalf("缺少成功动作帧: %+v", harness.publisher.events)
	}
	// 重复关停必须幂等。
	harness.service.Close()
}

// TestProposeRejectsUnknownTool 验证白名单外的工具被拒绝且不创建动作。
func TestProposeRejectsUnknownTool(t *testing.T) {
	// harness 是启用写动作能力的测试装配。
	harness := newActionTestHarness(t, nil)
	defer harness.service.Close()
	// proposeErr 是未知工具的提议错误。
	if _, proposeErr := harness.service.Propose(context.Background(), ProposalInput{
		UserID: 7, ThreadID: harness.threadID, ToolName: "admin_user_delete",
		Arguments: map[string]any{"id": "1"},
	}); !errors.Is(proposeErr, ErrActionNotAllowed) {
		t.Fatalf("未知工具应返回 ErrActionNotAllowed，实际=%v", proposeErr)
	}
	if len(harness.actions.snapshotActions()) != 0 {
		t.Fatalf("未知工具不得创建动作")
	}
}
