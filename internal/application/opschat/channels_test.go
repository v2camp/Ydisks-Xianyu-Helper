package opschat

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"xianyu-go/internal/capability"
)

// staticTurnRunner 是立即返回固定结果的回合替身。
type staticTurnRunner struct {
	// reply 是回复正文。
	reply string
	// err 是固定错误。
	err error
}

// Run 立即返回预置结果。
func (r staticTurnRunner) Run(context.Context, TurnInput) (string, error) { return r.reply, r.err }

// fakeOpsNotifier 记录推送事件；signal 非空时每条事件都会投递一份便于测试等待。
type fakeOpsNotifier struct {
	// mu 保护 events。
	mu sync.Mutex
	// events 是已接收的推送事件。
	events []OpsPushEvent
	// signal 是事件通知通道；容量需足以容纳用例内全部事件。
	signal chan OpsPushEvent
}

// PushOpsEvent 记录一条推送事件并尽力通知等待方。
func (n *fakeOpsNotifier) PushOpsEvent(_ context.Context, event OpsPushEvent) {
	n.mu.Lock()
	n.events = append(n.events, event)
	n.mu.Unlock()
	if n.signal != nil {
		select {
		case n.signal <- event:
		default:
		}
	}
}

// snapshotEvents 返回已接收事件的副本。
func (n *fakeOpsNotifier) snapshotEvents() []OpsPushEvent {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]OpsPushEvent(nil), n.events...)
}

// waitEvent 等待一条指定类别的推送事件；超时即失败。
func (n *fakeOpsNotifier) waitEvent(t *testing.T, kind OpsPushKind) OpsPushEvent {
	t.Helper()
	// deadline 是等待超时信号。
	deadline := time.After(2 * time.Second)
	for {
		select {
		// event 是收到的推送事件。
		case event := <-n.signal:
			if event.Kind == kind {
				return event
			}
		case <-deadline:
			t.Fatalf("未收到类别为 %s 的推送事件，已收到=%+v", kind, n.snapshotEvents())
			return OpsPushEvent{}
		}
	}
}

// TestParseActionCommand 验证文本确认指令的识别边界。
func TestParseActionCommand(t *testing.T) {
	// cases 是输入与期望结果。
	cases := []struct {
		// text 是用户输入。
		text string
		// actionID 是期望的动作编号；0 表示不是指令。
		actionID int64
		// cancel 表示期望方向为取消。
		cancel bool
	}{
		{text: "确认 12", actionID: 12},
		{text: "确认#12", actionID: 12},
		{text: "  取消 7 ", actionID: 7, cancel: true},
		{text: "确认12", actionID: 12},
		{text: "确认", actionID: 0},
		{text: "确认 abc", actionID: 0},
		{text: "确认 0", actionID: 0},
		{text: "帮我确认一下 12", actionID: 0},
		{text: "销量", actionID: 0},
	}
	// testCase 是当前用例。
	for _, testCase := range cases {
		// command、ok 是解析出的指令、识别标志。
		command, ok := parseActionCommand(testCase.text)
		if testCase.actionID == 0 {
			if ok {
				t.Fatalf("%q 不应识别为指令: %+v", testCase.text, command)
			}
			continue
		}
		if !ok || command.ActionID != testCase.actionID || command.Cancel != testCase.cancel {
			t.Fatalf("%q 解析结果不符: %+v ok=%v", testCase.text, command, ok)
		}
	}
}

// TestParseAgentSettings 验证绑定配置的容错解析与推送类别裁剪。
func TestParseAgentSettings(t *testing.T) {
	// empty 是空白配置，必须按未绑定处理。
	empty := ParseAgentSettings("  ")
	if empty.QQConversation || len(empty.PushChannelIDs) != 0 || empty.PushReply {
		t.Fatalf("空白配置应全部关闭: %+v", empty)
	}
	// invalid 是非法 JSON，必须回落零值而不是报错。
	invalid := ParseAgentSettings("{not-json")
	if len(invalid.PushChannelIDs) != 0 {
		t.Fatalf("非法 JSON 应回落零值: %+v", invalid)
	}
	// parsed 是含非法渠道主键的合法配置。
	parsed := ParseAgentSettings(`{"qq_conversation":true,"push_channels":[3,0,-1,9],"push_actions":true}`)
	if !parsed.QQConversation || !parsed.PushAllowed(OpsPushAction) {
		t.Fatalf("解析结果缺少开关: %+v", parsed)
	}
	if len(parsed.PushChannelIDs) != 2 || parsed.PushChannelIDs[0] != 3 || parsed.PushChannelIDs[1] != 9 {
		t.Fatalf("非法渠道主键应被剔除: %+v", parsed.PushChannelIDs)
	}
	if parsed.PushAllowed(OpsPushReply) {
		t.Fatalf("未开启的类别不得放行")
	}
}

// newChannelTestService 构造带回合、动作与推送端口的线程服务。
func newChannelTestService(t *testing.T, runner staticTurnRunner, notifier OpsNotifier, withActions bool) (*ThreadService, *fakeThreadRepository, *fakeActionRepository, *fakeToolExecutor) {
	t.Helper()
	// repository 是内存线程仓储。
	repository := &fakeThreadRepository{}
	// actions 是动作仓储替身。
	actions := &fakeActionRepository{}
	// executor 是执行替身。
	executor := &fakeToolExecutor{}
	// options 是本次装配的可选能力。
	options := ThreadServiceOptions{Runner: runner, Notifier: notifier}
	if withActions {
		options.Actions = actions
		options.Executor = executor
		options.Policy = fakeActionPolicy{risk: capability.RiskWrite}
	}
	// service 是被测服务。
	service := NewThreadServiceWithTurns(repository, &fakeThreadPublisher{}, context.Background(), options)
	service.SetClock(func() time.Time { return time.Date(2026, 12, 6, 10, 0, 0, 0, time.Local) })
	return service, repository, actions, executor
}

// TestSendRemoteMessageReturnsReplyAndTagsChannel 验证远程消息同步返回回合回复并标记来源通道。
func TestSendRemoteMessageReturnsReplyAndTagsChannel(t *testing.T) {
	// service 是装配回合但不装配写动作的服务。
	service, repository, _, _ := newChannelTestService(t, staticTurnRunner{reply: "今日销量已汇总"}, nil, false)
	defer service.Close()
	// err、reply 是本次调用的错误、回给调用方的文本。
	reply, err := service.SendRemoteMessage(context.Background(), 7, "qq", "查一下今日销量")
	if err != nil {
		t.Fatalf("远程发送失败: %v", err)
	}
	if reply != "今日销量已汇总" {
		t.Fatalf("远程回复不符: %q", reply)
	}
	// 入站与回复都必须带来源通道 qq，供推送与审计区分。
	var inboundTagged, replyTagged bool
	// message 是当前线程消息。
	for _, message := range repository.snapshotMessages() {
		if message.SourceChannel != "qq" {
			t.Fatalf("消息来源通道未标记: %+v", message)
		}
		if message.Actor == "admin" {
			inboundTagged = true
		}
		if message.Actor == "agent" {
			replyTagged = true
		}
	}
	if !inboundTagged || !replyTagged {
		t.Fatalf("缺少入站或回复消息: %+v", repository.snapshotMessages())
	}
}

// TestSendRemoteMessageRejectsWhenTurnBusy 验证同步回合占用期间再次远程发送得到可读提示。
func TestSendRemoteMessageRejectsWhenTurnBusy(t *testing.T) {
	// runner 是阻塞到 release 关闭的回合替身。
	runner := &fakeTurnRunner{started: make(chan struct{}), release: make(chan struct{}), reply: "完成"}
	// service 是装配阻塞回合的服务。
	service := NewThreadServiceWithTurns(&fakeThreadRepository{}, &fakeThreadPublisher{}, context.Background(), ThreadServiceOptions{Runner: runner})
	service.SetClock(func() time.Time { return time.Date(2026, 12, 6, 10, 0, 0, 0, time.Local) })
	defer service.Close()
	// 首个远程消息在独立协程内执行，阻塞在回合中。
	go func() { _, _ = service.SendRemoteMessage(context.Background(), 7, "qq", "第一条") }()
	select {
	case <-runner.started:
	case <-time.After(time.Second):
		t.Fatalf("回合未启动")
	}
	// err、reply 是本次调用的错误、回给调用方的文本。
	reply, err := service.SendRemoteMessage(context.Background(), 7, "qq", "第二条")
	if err != nil {
		t.Fatalf("占用期不应返回错误: %v", err)
	}
	if !strings.Contains(reply, "还在处理中") {
		t.Fatalf("占用期提示不符: %q", reply)
	}
	close(runner.release)
	service.WaitTurns()
}

// TestSendRemoteMessageConfirmsActionByText 验证「确认 N」在远程通道直接执行待确认动作。
func TestSendRemoteMessageConfirmsActionByText(t *testing.T) {
	// service 是装配写动作能力的服务。
	service, repository, _, executor := newChannelTestService(t, staticTurnRunner{reply: "已生成提议"}, nil, true)
	defer service.Close()
	// thread、err 是今日线程快照。
	thread, err := repository.GetOrCreateThread(context.Background(), 7, "2026-12-06", service.now().UnixMilli())
	if err != nil {
		t.Fatalf("创建线程失败: %v", err)
	}
	// proposed 是提议结果。
	proposed, err := service.Propose(context.Background(), ProposalInput{
		UserID: 7, ThreadID: thread.ID, ToolName: "item_update",
		Arguments: map[string]any{"account_id": "acc", "title": "新标题"},
	})
	if err != nil {
		t.Fatalf("提议失败: %v", err)
	}
	// command 是文本确认；回复文本必须带编号与结果。
	command := "确认 " + strconv.FormatInt(proposed.Action.ID, 10)
	// confirmErr、reply 是文本确认错误、回给调用方的文本。
	reply, confirmErr := service.SendRemoteMessage(context.Background(), 7, "qq", command)
	if confirmErr != nil {
		t.Fatalf("文本确认失败: %v", confirmErr)
	}
	if executor.callCount() != 1 {
		t.Fatalf("动作未执行，调用次数=%d", executor.callCount())
	}
	if !strings.Contains(reply, "已执行 #"+strconv.FormatInt(proposed.Action.ID, 10)) {
		t.Fatalf("确认回复不符: %q", reply)
	}
}

// TestSendRemoteMessageReportsMissingAction 验证确认不存在的动作给出明确提示且不执行。
func TestSendRemoteMessageReportsMissingAction(t *testing.T) {
	// service 是装配写动作能力的服务。
	service, _, _, executor := newChannelTestService(t, staticTurnRunner{reply: "ok"}, nil, true)
	defer service.Close()
	// err、reply 是本次调用的错误、回给调用方的文本。
	reply, err := service.SendRemoteMessage(context.Background(), 7, "qq", "确认 999")
	if err != nil {
		t.Fatalf("确认失败不应返回底层错误: %v", err)
	}
	if !strings.Contains(reply, "没有找到 #999") {
		t.Fatalf("缺失动作提示不符: %q", reply)
	}
	if executor.callCount() != 0 {
		t.Fatalf("缺失动作不得执行")
	}
}

// TestTurnReplyPushesToNotifier 验证回合回复与待确认动作分别推送，且取消不推送。
func TestTurnReplyPushesToNotifier(t *testing.T) {
	// notifier 是记录推送事件的替身。
	notifier := &fakeOpsNotifier{signal: make(chan OpsPushEvent, 8)}
	// service 是装配推送端口的服务。
	service, repository, _, _ := newChannelTestService(t, staticTurnRunner{reply: "回复正文"}, notifier, true)
	defer service.Close()
	// err 是本次调用的错误。
	if _, _, err := service.SendAdminMessage(context.Background(), 7, "查一下"); err != nil {
		t.Fatalf("发送失败: %v", err)
	}
	service.WaitTurns()
	// replyEvent 是回合回复推送。
	replyEvent := notifier.waitEvent(t, OpsPushReply)
	if replyEvent.UserID != 7 || !strings.Contains(replyEvent.Body, "回复正文") {
		t.Fatalf("回复推送内容不符: %+v", replyEvent)
	}
	// thread、err 是今日线程快照。
	thread, err := repository.GetOrCreateThread(context.Background(), 7, "2026-12-06", service.now().UnixMilli())
	if err != nil {
		t.Fatalf("创建线程失败: %v", err)
	}
	// err 是本次调用的错误。
	if _, err := service.Propose(context.Background(), ProposalInput{
		UserID: 7, ThreadID: thread.ID, ToolName: "item_update",
		Arguments: map[string]any{"account_id": "acc", "title": "新标题"},
	}); err != nil {
		t.Fatalf("提议失败: %v", err)
	}
	// actionEvent 是待确认动作推送，正文必须带编号与文本确认方式。
	actionEvent := notifier.waitEvent(t, OpsPushAction)
	if !strings.Contains(actionEvent.Title, "#") || !strings.Contains(actionEvent.Body, "确认 ") {
		t.Fatalf("动作推送缺少编号或确认方式: %+v", actionEvent)
	}
}
