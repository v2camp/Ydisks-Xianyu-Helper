package opschat

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

// fakeTurnRunner 是可控的 Agent 回合替身。
type fakeTurnRunner struct {
	// started 在 Run 开始时关闭，便于测试等待回合启动。
	started chan struct{}
	// release 关闭后 Run 才返回。
	release chan struct{}
	// reply 是 Run 的回复正文。
	reply string
	// err 是 Run 的错误。
	err error
	// once 保证 started 只关闭一次。
	once sync.Once
}

// Run 阻塞到 release 关闭后返回预置结果。
func (r *fakeTurnRunner) Run(context.Context, TurnInput) (string, error) {
	r.once.Do(func() { close(r.started) })
	<-r.release
	return r.reply, r.err
}

// TestThreadServiceTurnSingleFlight 验证回合运行期间的第二次发送被拒绝，完成后写入 Agent 回复。
func TestThreadServiceTurnSingleFlight(t *testing.T) {
	// repository 是内存线程仓储。
	repository := &fakeThreadRepository{}
	// publisher 是记录事件的测试发布器。
	publisher := &fakeThreadPublisher{}
	// runner 是受控的 Agent 回合替身。
	runner := &fakeTurnRunner{started: make(chan struct{}), release: make(chan struct{}), reply: "完成"}
	// service 是装配回合运行时的线程服务。
	service := NewThreadServiceWithTurns(repository, publisher, context.Background(), ThreadServiceOptions{Runner: runner})
	service.SetClock(func() time.Time { return time.Date(2026, 12, 6, 10, 0, 0, 0, time.Local) })
	defer service.Close()
	// 首次发送应成功并启动回合。
	if _, _, err := service.SendAdminMessage(context.Background(), 7, "查一下销量"); err != nil {
		t.Fatalf("首次发送失败: %v", err)
	}
	select {
	case <-runner.started:
	case <-time.After(time.Second):
		t.Fatalf("回合未启动")
	}
	// 运行中发送应返回单飞冲突。
	if _, _, err := service.SendAdminMessage(context.Background(), 7, "第二条"); !errors.Is(err, ErrTurnInProgress) {
		t.Fatalf("运行中发送应 409 语义，实际=%v", err)
	}
	close(runner.release)
	// 等待 Agent 回复落库与状态事件。
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		// message 是待检查发言方与正文的线程消息。
		for _, message := range repository.snapshotMessages() {
			if message.Actor == "agent" && message.Content == "完成" {
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("未写入 Agent 回复: %+v", repository.snapshotMessages())
}

// TestRunTurnWritesClassifiedFailureMessage 验证回合失败按分类写入对应系统消息。
// 预算耗尽必须与模型超时给出不同文案，否则管理员无法判断该拆分任务还是该换模型。
func TestRunTurnWritesClassifiedFailureMessage(t *testing.T) {
	// repository 是内存线程仓储。
	repository := &fakeThreadRepository{}
	// publisher 是记录事件的测试发布器。
	publisher := &fakeThreadPublisher{}
	// runner 是固定返回预算耗尽的回合替身。
	runner := &fakeTurnRunner{
		started: make(chan struct{}), release: make(chan struct{}),
		err: ErrTurnBudgetExhausted,
	}
	// service 是装配回合运行时的线程服务。
	service := NewThreadServiceWithTurns(repository, publisher, context.Background(), ThreadServiceOptions{Runner: runner})
	service.SetClock(func() time.Time { return time.Date(2026, 12, 8, 10, 0, 0, 0, time.Local) })
	defer service.Close()
	// err 是本次调用的失败原因。
	if _, _, err := service.SendAdminMessage(context.Background(), 7, "跑一个复杂任务"); err != nil {
		t.Fatalf("发送失败: %v", err)
	}
	<-runner.started
	close(runner.release)
	// want 是该分类应写入的系统消息正文。
	want := TurnErrorText(TurnErrorBudgetExhausted)
	// deadline 是等待落库的截止时刻。
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		// message 是当前遍历的消息。
		for _, message := range repository.snapshotMessages() {
			if message.Actor != "system" {
				continue
			}
			if message.Content != want {
				t.Fatalf("系统消息 = %q, want %q", message.Content, want)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("未写入失败系统消息: %+v", repository.snapshotMessages())
}

// observerCapturingRunner 记录收到的回合输入并立即返回。
type observerCapturingRunner struct {
	// captured 是最近一次 Run 的输入。
	captured TurnInput
}

// Run 保存输入并返回固定回复。
func (r *observerCapturingRunner) Run(_ context.Context, input TurnInput) (string, error) {
	r.captured = input
	return "完成", nil
}

// TestRunTurnInjectsObserver 验证回合运行时向 Runner 注入过程观察者。
// 观察者为空时 Runner 不会外发任何过程事件，管理员看不到工具调用。
func TestRunTurnInjectsObserver(t *testing.T) {
	// repository 是内存线程仓储。
	repository := &fakeThreadRepository{}
	// publisher 是记录事件的测试发布器。
	publisher := &fakeThreadPublisher{}
	// runner 是记录输入的回合替身。
	runner := &observerCapturingRunner{}
	// service 是装配回合运行时的线程服务。
	service := NewThreadServiceWithTurns(repository, publisher, context.Background(), ThreadServiceOptions{Runner: runner})
	defer service.Close()
	// err 是本次调用的失败原因。
	if _, _, err := service.SendAdminMessage(context.Background(), 7, "查销量"); err != nil {
		t.Fatalf("发送失败: %v", err)
	}
	service.WaitTurns()
	if runner.captured.Observer == nil {
		t.Fatal("Runner 未收到观察者")
	}
}

// TestCancelTurnRejectsOtherUserThread 验证跨用户取消按线程不存在处理，不泄露存在性。
func TestCancelTurnRejectsOtherUserThread(t *testing.T) {
	// repository 是内存线程仓储。
	repository := &fakeThreadRepository{}
	// service 是装配回合运行时的线程服务。
	service := NewThreadServiceWithTurns(repository, &fakeThreadPublisher{}, context.Background(), ThreadServiceOptions{
		Runner: &fakeTurnRunner{started: make(chan struct{}), release: make(chan struct{})},
	})
	defer service.Close()
	// thread 是用户 7 的线程。
	thread, err := repository.GetOrCreateThread(context.Background(), 7, "2026-12-08", 1000)
	if err != nil {
		t.Fatalf("建线程失败: %v", err)
	}
	// err 是本次调用的失败原因。
	if err := service.CancelTurn(context.Background(), 999, thread.ID); !errors.Is(err, ErrThreadNotFound) {
		t.Fatalf("err = %v, want ErrThreadNotFound", err)
	}
}

// TestCancelTurnWithoutRunningTurnReturnsNotRunning 验证没有在途回合时返回明确冲突。
func TestCancelTurnWithoutRunningTurnReturnsNotRunning(t *testing.T) {
	// repository 是内存线程仓储。
	repository := &fakeThreadRepository{}
	// service 是装配回合运行时的线程服务。
	service := NewThreadServiceWithTurns(repository, &fakeThreadPublisher{}, context.Background(), ThreadServiceOptions{
		Runner: &fakeTurnRunner{started: make(chan struct{}), release: make(chan struct{})},
	})
	defer service.Close()
	// thread 是用户 7 的线程。
	thread, err := repository.GetOrCreateThread(context.Background(), 7, "2026-12-08", 1000)
	if err != nil {
		t.Fatalf("建线程失败: %v", err)
	}
	// err 是本次调用的失败原因。
	if err := service.CancelTurn(context.Background(), 7, thread.ID); !errors.Is(err, ErrTurnNotRunning) {
		t.Fatalf("err = %v, want ErrTurnNotRunning", err)
	}
}

// TestCancelWinsOverLateReply 验证取消后迟到的回复不落库，只写已取消系统消息。
// 这是「取消与落库竞态」的唯一出口：先判 ctx 再判 reply。
func TestCancelWinsOverLateReply(t *testing.T) {
	// repository 是内存线程仓储。
	repository := &fakeThreadRepository{}
	// publisher 是记录事件的测试发布器。
	publisher := &fakeThreadPublisher{}
	// runner 在取消后仍会返回一段正文，用于制造竞态。
	runner := &fakeTurnRunner{started: make(chan struct{}), release: make(chan struct{}), reply: "迟到的回复"}
	// service 是装配回合运行时的线程服务。
	service := NewThreadServiceWithTurns(repository, publisher, context.Background(), ThreadServiceOptions{Runner: runner})
	service.SetClock(func() time.Time { return time.Date(2026, 12, 8, 10, 0, 0, 0, time.Local) })
	defer service.Close()
	// err 是本次调用的失败原因。
	if _, _, err := service.SendAdminMessage(context.Background(), 7, "查销量"); err != nil {
		t.Fatalf("发送失败: %v", err)
	}
	<-runner.started
	// threads 是当前用户的线程列表。
	threads, err := service.Threads(context.Background(), 7, 10)
	if err != nil || len(threads) == 0 {
		t.Fatalf("读取线程失败: %v", err)
	}
	// err 是本次调用的失败原因。
	if err := service.CancelTurn(context.Background(), 7, threads[0].ID); err != nil {
		t.Fatalf("取消失败: %v", err)
	}
	close(runner.release)
	service.WaitTurns()
	// message 是当前遍历的消息。
	for _, message := range repository.snapshotMessages() {
		if message.Actor == "agent" {
			t.Fatalf("取消后仍落库了 agent 回复: %q", message.Content)
		}
	}
	// found 表示是否写入了已取消系统消息。
	found := false
	// message 是当前遍历的消息。
	for _, message := range repository.snapshotMessages() {
		if message.Actor == "system" && message.Content == TurnErrorText(TurnErrorCancelled) {
			found = true
		}
	}
	if !found {
		t.Fatalf("缺少已取消系统消息: %+v", repository.snapshotMessages())
	}
}

// fakeTurnLogRepository 记录写入的回合埋点。
type fakeTurnLogRepository struct {
	// entries 是按顺序收到的埋点。
	entries []TurnLogEntry
	// err 是恒定返回的写入失败原因。
	err error
}

// AppendTurnLog 记录一条埋点。
func (r *fakeTurnLogRepository) AppendTurnLog(_ context.Context, entry TurnLogEntry) error {
	r.entries = append(r.entries, entry)
	return r.err
}

// TestRunTurnWritesTurnLog 验证回合结束写入埋点，含终态、分类与耗时。
func TestRunTurnWritesTurnLog(t *testing.T) {
	// repository 是内存线程仓储。
	repository := &fakeThreadRepository{}
	// runner 是固定返回预算耗尽的回合替身。
	runner := &fakeTurnRunner{started: make(chan struct{}), release: make(chan struct{}), err: ErrTurnBudgetExhausted}
	// logs 是记录埋点的替身。
	logs := &fakeTurnLogRepository{}
	// service 是装配回合运行时与埋点的线程服务。
	service := NewThreadServiceWithTurns(repository, &fakeThreadPublisher{}, context.Background(), ThreadServiceOptions{
		Runner: runner, TurnLogs: logs,
	})
	service.SetClock(func() time.Time { return time.Date(2026, 12, 8, 10, 0, 0, 0, time.Local) })
	defer service.Close()
	// err 是本次调用的失败原因。
	if _, _, err := service.SendAdminMessage(context.Background(), 7, "跑一个复杂任务"); err != nil {
		t.Fatalf("发送失败: %v", err)
	}
	<-runner.started
	close(runner.release)
	service.WaitTurns()
	if len(logs.entries) != 1 {
		t.Fatalf("埋点条数 = %d, want 1", len(logs.entries))
	}
	// entry 是本次回合的埋点。
	entry := logs.entries[0]
	if entry.Status != "failed" || entry.ErrorKind != TurnErrorBudgetExhausted {
		t.Fatalf("entry = %+v", entry)
	}
	if entry.UserID != 7 || entry.ThreadID <= 0 {
		t.Fatalf("归属字段错误: %+v", entry)
	}
}

// TestRunTurnWritesTurnLogOnSuccess 验证成功回合也写埋点且分类为空。
func TestRunTurnWritesTurnLogOnSuccess(t *testing.T) {
	// repository 是内存线程仓储。
	repository := &fakeThreadRepository{}
	// runner 是返回固定回复的回合替身。
	runner := &fakeTurnRunner{started: make(chan struct{}), release: make(chan struct{}), reply: "完成"}
	// logs 是记录埋点的替身。
	logs := &fakeTurnLogRepository{}
	// service 是装配回合运行时与埋点的线程服务。
	service := NewThreadServiceWithTurns(repository, &fakeThreadPublisher{}, context.Background(), ThreadServiceOptions{
		Runner: runner, TurnLogs: logs,
	})
	service.SetClock(func() time.Time { return time.Date(2026, 12, 8, 10, 0, 0, 0, time.Local) })
	defer service.Close()
	// err 是本次调用的失败原因。
	if _, _, err := service.SendAdminMessage(context.Background(), 7, "查销量"); err != nil {
		t.Fatalf("发送失败: %v", err)
	}
	<-runner.started
	close(runner.release)
	service.WaitTurns()
	if len(logs.entries) != 1 || logs.entries[0].Status != "completed" || logs.entries[0].ErrorKind != "" {
		t.Fatalf("entries = %+v", logs.entries)
	}
}
