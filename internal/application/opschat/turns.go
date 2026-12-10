// turns.go 提供运营后台 Agent 回合编排：线程级单飞、运行状态事件与回复落库。
package opschat

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
)

// ErrTurnInProgress 表示当前线程已有 Agent 回合在运行。
var ErrTurnInProgress = errors.New("运营 Agent 回合正在运行")

// ErrTurnNotRunning 表示目标线程当前没有在途回合，无需取消。
var ErrTurnNotRunning = errors.New("运营 Agent 没有在途回合")

// TurnInput 是一次 Agent 回合的输入。
type TurnInput struct {
	// UserID 是线程所属管理员。
	UserID int64
	// ThreadID 是目标线程。
	ThreadID int64
	// History 是按时间正序的线程消息。
	History []ThreadMessage
	// Observer 接收回合过程事件；nil 表示不观察，Runner 不得因此失败。
	Observer TurnObserver
}

// TurnRunner 执行一次 Agent 回合并返回最终回复正文。
type TurnRunner interface {
	// Run 执行回合；错误由服务写入脱敏的系统消息。
	Run(ctx context.Context, input TurnInput) (string, error)
}

// turnState 是单线程回合运行状态。
type turnState struct {
	// cancel 取消当前回合。
	cancel context.CancelFunc
}

// turnRuntime 保存线程级单飞与生命周期。
type turnRuntime struct {
	// mu 保护 running 与 closed。
	mu sync.Mutex
	// running 是正在运行的线程。
	running map[int64]*turnState
	// closed 表示服务已关闭。
	closed bool
	// ctx 是回合协程的根 Context。
	ctx context.Context
	// cancel 取消全部回合。
	cancel context.CancelFunc
	// wg 等待全部回合退出。
	wg sync.WaitGroup
	// runner 是 Agent 回合执行端口。
	runner TurnRunner
}

// ThreadServiceOptions 是线程服务的可选运行时能力。
type ThreadServiceOptions struct {
	// Runner 是 Agent 回合执行端口；nil 表示不执行回合。
	Runner TurnRunner
	// Actions 是待确认动作持久化端口；nil 表示不提供写动作。
	Actions ActionRepository
	// Executor 是写工具执行端口；nil 表示不执行写动作。
	Executor ToolExecutor
	// Policy 是动作授权策略；nil 表示不执行写动作。
	Policy ActionPolicy
	// AutoApprove 是免授权开关读取端口；nil 视为关闭。
	AutoApprove AutoApproveReader
	// TurnLogs 是回合埋点写入端口；nil 表示不记录。
	TurnLogs TurnLogRepository
	// Notifier 是外部通道推送端口；nil 表示不推送。
	Notifier OpsNotifier
}

// NewThreadServiceWithTurns 构造带 Agent 回合与写动作能力的线程服务。
// lifecycle 必须是进程生命周期 Context；nil 时不启动任何后台运行时，退化为纯落库服务。
func NewThreadServiceWithTurns(repository ThreadRepository, publisher ThreadPublisher, lifecycle context.Context, options ThreadServiceOptions) *ThreadService {
	// service 是装配可选能力的线程服务。
	service := NewThreadService(repository, publisher)
	service.actions = options.Actions
	service.executor = options.Executor
	service.policy = options.Policy
	service.autoApprove = options.AutoApprove
	service.turnLogs = options.TurnLogs
	service.notifier = options.Notifier
	if lifecycle == nil {
		return service
	}
	if options.Runner != nil {
		// ctx、cancel 是回合运行时的根上下文与取消函数。
		ctx, cancel := context.WithCancel(lifecycle)
		service.turns = &turnRuntime{running: make(map[int64]*turnState), ctx: ctx, cancel: cancel, runner: options.Runner}
	}
	if options.Actions != nil && options.Executor != nil && options.Policy != nil {
		// actionCtx、actionCancel 是免授权后台执行的根上下文与取消函数。
		actionCtx, actionCancel := context.WithCancel(lifecycle)
		service.actionsRuntime = &actionRuntime{ctx: actionCtx, cancel: actionCancel}
	}
	if options.Notifier != nil {
		// pushCtx、pushCancel 是外部通道推送的根上下文与取消函数。
		pushCtx, pushCancel := context.WithCancel(lifecycle)
		service.push = &pushRuntime{ctx: pushCtx, cancel: pushCancel}
	}
	return service
}

// actionRuntime 保存免授权动作后台执行的生命周期。
type actionRuntime struct {
	// mu 保护 closed；加锁顺序为 actionRuntime.mu 先于任何仓储锁。
	mu sync.Mutex
	// ctx 是动作执行根上下文。
	ctx context.Context
	// cancel 取消全部动作。
	cancel context.CancelFunc
	// wg 等待全部动作退出；Add 只在 closed 为假时登记。
	wg sync.WaitGroup
	// closed 表示服务已关闭。
	closed bool
}

// startAction 尝试登记一次后台动作；服务关闭时返回 false。
func (s *ThreadService) startAction() (context.Context, bool) {
	if s == nil || s.actionsRuntime == nil {
		return nil, false
	}
	s.actionsRuntime.mu.Lock()
	defer s.actionsRuntime.mu.Unlock()
	if s.actionsRuntime.closed {
		return nil, false
	}
	s.actionsRuntime.wg.Add(1)
	return s.actionsRuntime.ctx, true
}

// finishAction 结束一次后台动作登记。
func (s *ThreadService) finishAction() {
	if s != nil && s.actionsRuntime != nil {
		s.actionsRuntime.wg.Done()
	}
}

// closeActions 取消并等待全部后台动作；可重复调用。
func (s *ThreadService) closeActions() {
	if s == nil || s.actionsRuntime == nil {
		return
	}
	s.actionsRuntime.mu.Lock()
	if !s.actionsRuntime.closed {
		s.actionsRuntime.closed = true
		s.actionsRuntime.cancel()
	}
	s.actionsRuntime.mu.Unlock()
	s.actionsRuntime.wg.Wait()
}

// startTurn 尝试启动一次回合；线程已有回合时返回 ErrTurnInProgress。
// parent 为 nil 时继承进程生命周期上下文；非空时用于让同步调用继承调用方预算。
func (s *ThreadService) startTurn(parent context.Context, threadID int64) (context.Context, bool) {
	if s == nil || s.turns == nil || s.turns.runner == nil {
		return nil, false
	}
	s.turns.mu.Lock()
	defer s.turns.mu.Unlock()
	if s.turns.closed {
		return nil, false
	}
	// exists 表示该线程是否已有在途回合。
	if _, exists := s.turns.running[threadID]; exists {
		return nil, false
	}
	// base 是回合上下文的父节点。
	base := s.turns.ctx
	if parent != nil {
		base = parent
	}
	// turnCtx、cancel 是本次回合的上下文与取消函数。
	turnCtx, cancel := context.WithCancel(base)
	s.turns.running[threadID] = &turnState{cancel: cancel}
	return turnCtx, true
}

// finishTurn 结束线程回合并发布终态。
func (s *ThreadService) finishTurn(ctx context.Context, threadID int64, userID int64, status string) {
	if s.turns != nil {
		s.turns.mu.Lock()
		// state、ok 是在途回合状态与是否存在。
		if state, ok := s.turns.running[threadID]; ok {
			state.cancel()
			delete(s.turns.running, threadID)
		}
		s.turns.mu.Unlock()
	}
	if s.publisher != nil {
		s.publisher.Publish(userID, ThreadEvent{Type: "ops.agent_status", ThreadID: threadID, Status: status})
	}
}

// Close 取消全部在途回合与后台动作并等待退出；可重复调用。
func (s *ThreadService) Close() {
	if s == nil {
		return
	}
	s.closeTurns()
	s.closeActions()
	s.closePush()
}

// CancelTurn 取消指定线程的在途回合。
// 线程不属于当前用户时按不存在处理，不泄露存在性；没有在途回合时返回 ErrTurnNotRunning。
// 只取消上下文，不删除运行槽——清理由 finishTurn 统一完成，避免与落库竞态。
func (s *ThreadService) CancelTurn(ctx context.Context, userID, threadID int64) error {
	if s == nil || s.repository == nil || s.turns == nil || userID <= 0 || threadID <= 0 {
		return ErrThreadNotFound
	}
	// 归属校验：读取失败统一按不存在处理，避免泄露他人线程。
	if _, err := s.repository.GetThread(ctx, userID, threadID); err != nil {
		return ErrThreadNotFound
	}
	s.turns.mu.Lock()
	defer s.turns.mu.Unlock()
	if s.turns.closed {
		return ErrTurnNotRunning
	}
	// state、ok 是该线程的在途回合状态与命中标志。
	state, ok := s.turns.running[threadID]
	if !ok {
		return ErrTurnNotRunning
	}
	state.cancel()
	return nil
}

// WaitTurns 等待全部在途回合退出。
// 仅用于测试与关停前的确定性同步：调用方必须保证不再有新的发送进来，
// 否则 WaitGroup 的 Add 与 Wait 并发会 panic。
func (s *ThreadService) WaitTurns() {
	if s == nil || s.turns == nil {
		return
	}
	s.turns.wg.Wait()
}

// closeTurns 取消并等待全部在途回合；可重复调用。
func (s *ThreadService) closeTurns() {
	if s == nil || s.turns == nil {
		return
	}
	s.turns.mu.Lock()
	if s.turns.closed {
		s.turns.mu.Unlock()
		return
	}
	s.turns.closed = true
	s.turns.cancel()
	// threadID、state 是在途线程主键与回合状态。
	for threadID, state := range s.turns.running {
		state.cancel()
		delete(s.turns.running, threadID)
	}
	s.turns.mu.Unlock()
	s.turns.wg.Wait()
}

// runTurn 执行一个回合、写入回复并发布终态。
// channel 是本次消息的来源通道，决定回复落库的来源标记与推送文案；返回值是应回给远程通道的文本。
// 调用方必须在启动协程前完成 wg.Add(1)，本函数只负责 Done。
func (s *ThreadService) runTurn(ctx context.Context, threadID, userID int64, channel string) (replyText string) {
	// startedAt 是回合开始时刻，用于埋点耗时。
	startedAt := s.now()
	if s.turns != nil {
		defer s.turns.wg.Done()
	}
	// source 是归一后的来源通道；缺省按 Web 处理。
	source := strings.TrimSpace(channel)
	if source == "" {
		source = "web"
	}
	// status 是本回合终态，默认 completed；失败路径改为 failed 或 cancelled。
	status := "completed"
	// kind 是本回合的失败分类；成功时为空串。
	kind := TurnErrorKind("")
	// observer 是本回合的过程观察者；无发布端口时为空，Runner 会退化为不观察。
	var observer *publisherTurnObserver
	// rounds、tools 是观察者累计的轮次与工具调用次数，供埋点读取。
	rounds, tools := 0, 0
	defer func() {
		if observer != nil {
			rounds, tools = observer.Stats()
		}
		s.appendTurnLog(ctx, threadID, userID, status, kind, rounds, tools, s.now().Sub(startedAt).Milliseconds())
		s.finishTurn(ctx, threadID, userID, status)
	}()
	// history 是回合输入的历史消息。
	page, err := s.repository.ListMessages(ctx, userID, threadID, 0, 30)
	if err != nil {
		status = "failed"
		kind = TurnErrorUnknown
		// text 是历史读取失败时回给远程通道的文案。
		text := "读取会话历史失败，请稍后重试。"
		s.appendSystemMessage(ctx, threadID, userID, source, text, "failed")
		s.pushFailure(ctx, userID, threadID, text)
		return text
	}
	if s.publisher != nil {
		observer = newPublisherTurnObserver(s.publisher, userID, threadID, s.now)
		defer observer.Close()
	}
	// turnInput 是本回合的完整输入，观察者为空时 Runner 不产生过程事件。
	turnInput := TurnInput{UserID: userID, ThreadID: threadID, History: page.Messages}
	if observer != nil {
		turnInput.Observer = observer
	}
	// reply 是 Agent 最终回复。
	reply, runErr := s.turns.runner.Run(ctx, turnInput)
	// 取消优先于结果：被取消的回合即便 Runner 返回了正文，也不得落库，
	// 否则界面会同时出现「已取消」与一条回复。
	if ctx.Err() != nil {
		status = "cancelled"
		kind = TurnErrorCancelled
		// cancelText 是取消提示；取消是用户主动行为，不再推送到外部通道。
		cancelText := TurnErrorText(TurnErrorCancelled)
		// 写入必须脱离已取消的上下文，否则仓储会因 ctx 取消而拒绝写入。
		s.appendSystemMessage(context.WithoutCancel(ctx), threadID, userID, source, cancelText, "cancelled")
		return cancelText
	}
	if runErr != nil {
		status = "failed"
		kind = ClassifyTurnError(runErr)
		// failText 是分类后的失败文案。
		failText := TurnErrorText(kind)
		s.appendSystemMessage(ctx, threadID, userID, source, failText, "failed")
		s.pushFailure(ctx, userID, threadID, failText)
		return failText
	}
	// cleanReply 是删掉模型工具标记后的回复正文。
	// 落库、实时事件、外部通道推送与远程通道回包共用这一份，避免标记从任一出口漏出。
	cleanReply := SanitizeContent(reply)
	if strings.TrimSpace(cleanReply) == "" {
		status = "failed"
		kind = TurnErrorUnknown
		// emptyText 是模型空回复时的兜底文案。
		emptyText := "运营 Agent 未返回内容。"
		s.appendSystemMessage(ctx, threadID, userID, source, emptyText, "failed")
		s.pushFailure(ctx, userID, threadID, emptyText)
		return emptyText
	}
	// 落库前复检：取消可能在 Runner 返回与写入之间到达。
	// 这一步只缩小窗口，无法彻底消除；彻底互斥需要与 CancelTurn 共用一把锁，
	// 代价是取消请求被落库 I/O 阻塞。此处以「取消优先」为准。
	if ctx.Err() != nil {
		status = "cancelled"
		kind = TurnErrorCancelled
		// lateCancelText 是迟到取消的提示文案。
		lateCancelText := TurnErrorText(TurnErrorCancelled)
		s.appendSystemMessage(context.WithoutCancel(ctx), threadID, userID, source, lateCancelText, "cancelled")
		return lateCancelText
	}
	// stored 是已落库的 Agent 回复。
	stored, _, appendErr := s.repository.AppendMessage(ctx, userID, ThreadMessage{
		ThreadID: threadID, Actor: "agent", SourceChannel: source, Direction: "outbound", Content: cleanReply, Status: "sent",
	}, s.now().UnixMilli())
	if appendErr != nil {
		status = "failed"
		kind = TurnErrorUnknown
		// storeFailText 是回复落库失败时的兜底文案。
		storeFailText := "Agent 回复写入失败，请稍后重试。"
		s.pushFailure(ctx, userID, threadID, storeFailText)
		return storeFailText
	}
	if s.publisher != nil {
		s.publisher.Publish(userID, ThreadEvent{Type: "ops.message", ThreadID: threadID, Message: &stored})
	}
	s.pushEvent(ctx, OpsPushEvent{
		UserID: userID, ThreadID: threadID, Kind: OpsPushReply, Title: "运营 Agent 回复", Body: cleanReply,
	})
	return cleanReply
}

// pushFailure 把回合失败推送到用户绑定的外部通道；取消不推送。
func (s *ThreadService) pushFailure(ctx context.Context, userID, threadID int64, text string) {
	s.pushEvent(ctx, OpsPushEvent{
		UserID: userID, ThreadID: threadID, Kind: OpsPushFailure, Title: "运营回合失败", Body: text,
	})
}

// appendTurnLog 写入回合埋点；未装配仓储或写入失败只记日志，不覆盖业务结果。
func (s *ThreadService) appendTurnLog(ctx context.Context, threadID, userID int64, status string, kind TurnErrorKind, rounds, tools int, durationMS int64) {
	if s == nil || s.turnLogs == nil {
		return
	}
	// entry 是本次回合的埋点记录。
	entry := TurnLogEntry{
		UserID: userID, ThreadID: threadID, Status: status, ErrorKind: kind,
		RoundsUsed: rounds, ToolCalls: tools, DurationMS: durationMS,
		CreatedAt: s.now().UnixMilli(),
	}
	// 埋点是尽力而为：回合已取消时仍要写入，因此脱离取消上下文。
	if err := s.turnLogs.AppendTurnLog(context.WithoutCancel(ctx), entry); err != nil {
		slog.Default().Warn("写入运营回合埋点失败", "thread_id", threadID, "err", err)
	}
}

// appendSystemMessage 写入一条系统消息并发布事件；channel 是来源通道，缺省按 Web 处理。
func (s *ThreadService) appendSystemMessage(ctx context.Context, threadID, userID int64, channel, content, status string) {
	// source 是归一后的来源通道。
	source := strings.TrimSpace(channel)
	if source == "" {
		source = "web"
	}
	// message、err 是落库后的系统消息与写入错误。
	message, _, err := s.repository.AppendMessage(ctx, userID, ThreadMessage{
		ThreadID: threadID, Actor: "system", SourceChannel: source, Direction: "outbound", Content: content, Status: status,
	}, s.now().UnixMilli())
	if err != nil {
		return
	}
	if s.publisher != nil {
		s.publisher.Publish(userID, ThreadEvent{Type: "ops.message", ThreadID: threadID, Message: &message})
	}
}
