// threads.go 提供运营 Agent 后台对话的线程用例：按日线程、消息读写、通道状态与实时事件。
//
// 本文件不依赖 HTTP、数据库模型或模型 SDK；持久化与推送由消费方注入的窄端口完成。
package opschat

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	// ErrInvalidThreadContent 表示线程消息正文为空或超过上限。
	ErrInvalidThreadContent = errors.New("运营线程消息内容无效")
	// ErrThreadNotFound 表示线程不存在或不属于当前用户。
	ErrThreadNotFound = errors.New("运营线程不存在")
)

const (
	// maxThreadMessageRunes 是单条后台消息的字符上限。
	maxThreadMessageRunes = 4000
	// defaultThreadListLimit 是线程列表默认条数。
	defaultThreadListLimit = 30
)

// Thread 是运营后台对话的按日线程应用模型。
type Thread struct {
	// ID 是线程主键。
	ID int64
	// UserID 是线程所属用户。
	UserID int64
	// ThreadDate 是线程日期，格式 YYYY-MM-DD。
	ThreadDate string
	// Title 是线程标题。
	Title string
	// LastMessageAt 是最近消息的 Unix 毫秒时间。
	LastMessageAt int64
	// LastMessagePreview 是最近消息的截断预览。
	LastMessagePreview string
	// LastMessageActor 是最近消息的发言方；空串表示仓储未提供，按非 Agent 处理。
	LastMessageActor string
}

// ThreadMessage 是线程消息应用模型。
type ThreadMessage struct {
	// ID 是消息主键。
	ID int64
	// ThreadID 是所属线程主键。
	ThreadID int64
	// Actor 是发言方：admin、agent 或 system。
	Actor string
	// SourceChannel 是消息来源通道。
	SourceChannel string
	// Direction 是消息方向。
	Direction string
	// Content 是消息正文。
	Content string
	// Status 是消息状态。
	Status string
	// PendingActionID 是关联的待确认动作主键。
	PendingActionID int64
	// CreatedAt 是消息写入时间（Unix 毫秒）。
	CreatedAt int64
}

// ThreadMessagePage 是线程消息游标页。
type ThreadMessagePage struct {
	// Messages 是按时间正序排列的当前页消息。
	Messages []ThreadMessage
	// HasMore 表示是否还有更早消息。
	HasMore bool
}

// ChannelEndpoint 是用户配置的外部通道端点应用模型。
type ChannelEndpoint struct {
	// ID 是端点主键。
	ID int64
	// Channel 是通道标识。
	Channel string
	// Target 是通道目标。
	Target string
	// Label 是展示名称。
	Label string
	// Enabled 表示端点是否启用。
	Enabled bool
	// Status 是端点状态。
	Status string
}

// ChannelStatus 是通道选择器展示的可用状态。
type ChannelStatus struct {
	// Channel 是通道标识。
	Channel string
	// Label 是展示名称。
	Label string
	// Available 表示当前是否可用于投递。
	Available bool
	// Status 是 ready、unconfigured 或 error。
	Status string
}

// ToolStep 是一次工具调用的过程快照；参数与结果均为脱敏摘要。
type ToolStep struct {
	// Name 是工具名。
	Name string
	// CallID 是模型给出的调用标识，用于把开始与结束事件配对。
	CallID string
	// ArgsSummary 是脱敏后的参数摘要。
	ArgsSummary string
	// ResultSummary 是截断后的结果摘要。
	ResultSummary string
	// Status 取 running、succeeded 或 failed。
	Status string
	// DurationMS 是调用耗时毫秒数；running 状态为 0。
	DurationMS int64
}

// ThreadEvent 是线程实时事件。
type ThreadEvent struct {
	// Type 是事件类型，例如 ops.message。
	Type string
	// ThreadID 是关联线程主键。
	ThreadID int64
	// Message 是关联消息；非消息事件可为空。
	Message *ThreadMessage
	// PendingAction 是关联的待确认动作；仅 ops.pending_action 事件使用。
	PendingAction *PendingAction
	// Status 是运行状态：running、completed 或 failed；仅 ops.agent_status 事件使用。
	Status string
	// Delta 是累积回复正文；仅 ops.delta 事件使用，不落库。
	Delta string
	// Seq 是 ops.delta 的递增序号，前端据此丢弃过期帧。
	Seq int64
	// Tool 是工具过程快照；仅 ops.tool_call 与 ops.tool_result 事件使用。
	Tool *ToolStep
}

// ThreadRepository 定义线程用例需要的最小持久化能力。
type ThreadRepository interface {
	// GetOrCreateThread 按用户与日期取或建线程。
	GetOrCreateThread(ctx context.Context, userID int64, date string, at int64) (Thread, error)
	// AppendMessage 追加消息并推进线程摘要。
	AppendMessage(ctx context.Context, userID int64, message ThreadMessage, at int64) (ThreadMessage, Thread, error)
	// ListThreads 返回用户最近线程。
	ListThreads(ctx context.Context, userID int64, limit int) ([]Thread, error)
	// GetThread 按用户与主键读取线程。
	GetThread(ctx context.Context, userID, threadID int64) (Thread, error)
	// ListMessages 读取线程消息页。
	ListMessages(ctx context.Context, userID, threadID, beforeID int64, limit int) (ThreadMessagePage, error)
	// ListChannelEndpoints 返回外部通道端点。
	ListChannelEndpoints(ctx context.Context, userID int64) ([]ChannelEndpoint, error)
}

// ThreadPublisher 定义线程事件推送能力；nil 表示不推送。
type ThreadPublisher interface {
	// Publish 向指定用户投递线程事件。
	Publish(userID int64, event ThreadEvent)
}

// ThreadService 编排运营后台线程用例。
type ThreadService struct {
	// repository 是线程持久化端口。
	repository ThreadRepository
	// publisher 是实时事件端口；nil 时只落库不推送。
	publisher ThreadPublisher
	// clock 返回当前时刻；nil 时使用系统时间。
	clock func() time.Time
	// turns 是回合运行时；nil 表示当前服务不执行 Agent。
	turns *turnRuntime
	// actions 是待确认动作持久化端口；nil 表示不提供写动作。
	actions ActionRepository
	// executor 是写工具执行端口。
	executor ToolExecutor
	// policy 是写动作授权策略端口。
	policy ActionPolicy
	// autoApprove 读取用户免授权开关；nil 时视为关闭。
	autoApprove AutoApproveReader
	// actionsRuntime 是免授权后台执行的生命周期；nil 表示不执行后台动作。
	actionsRuntime *actionRuntime
	// turnLogs 是回合埋点写入端口；nil 表示不记录。
	turnLogs TurnLogRepository
	// notifier 是外部通道推送端口；nil 表示不推送。
	notifier OpsNotifier
	// push 是推送协程的生命周期；nil 表示不启动推送。
	push *pushRuntime
}

// NewThreadService 构造线程应用服务。
func NewThreadService(repository ThreadRepository, publisher ThreadPublisher) *ThreadService {
	return &ThreadService{repository: repository, publisher: publisher}
}

// SetClock 注入测试用时间源。
func (s *ThreadService) SetClock(clock func() time.Time) {
	if s != nil {
		s.clock = clock
	}
}

// now 返回服务当前时间。
func (s *ThreadService) now() time.Time {
	if s != nil && s.clock != nil {
		return s.clock()
	}
	return time.Now()
}

// Threads 返回当前用户的最近线程。
func (s *ThreadService) Threads(ctx context.Context, userID int64, limit int) ([]Thread, error) {
	if s == nil || s.repository == nil || userID <= 0 {
		return nil, ErrThreadNotFound
	}
	if limit <= 0 {
		limit = defaultThreadListLimit
	}
	// threads、err 是用户线程列表与读取错误。
	threads, err := s.repository.ListThreads(ctx, userID, limit)
	if err != nil {
		return nil, err
	}
	// 预览是历史行原始正文的截断，只有 Agent 回复可能带模型工具标记；
	// 管理员与系统消息可能是人工粘贴的日志原文，必须保持不动。
	for index := range threads {
		if threads[index].LastMessageActor == "agent" {
			threads[index].LastMessagePreview = SanitizeContent(threads[index].LastMessagePreview)
		}
	}
	return threads, nil
}

// Messages 读取指定线程的消息页；线程不属于当前用户时返回 ErrThreadNotFound。
func (s *ThreadService) Messages(ctx context.Context, userID, threadID, beforeID int64, limit int) (ThreadMessagePage, error) {
	if s == nil || s.repository == nil || userID <= 0 || threadID <= 0 {
		return ThreadMessagePage{}, ErrThreadNotFound
	}
	// 线程归属校验：读取失败统一按不存在处理，避免泄露他人线程。
	if _, err := s.repository.GetThread(ctx, userID, threadID); err != nil {
		return ThreadMessagePage{}, ErrThreadNotFound
	}
	// page、err 是本页消息与读取错误。
	page, err := s.repository.ListMessages(ctx, userID, threadID, beforeID, limit)
	if err != nil {
		return ThreadMessagePage{}, err
	}
	// 历史行可能存着未清洗的模型工具标记，读取侧只净化 Agent 回复：
	// 既覆盖写入侧修复前落库的脏数据，也不会改写管理员粘贴的含标记日志，
	// 保证界面与数据库原文一致。
	for index := range page.Messages {
		if page.Messages[index].Actor == "agent" {
			page.Messages[index].Content = SanitizeContent(page.Messages[index].Content)
		}
	}
	return page, nil
}

// SendAdminMessage 向今日线程追加一条管理员消息并启动异步回合。
func (s *ThreadService) SendAdminMessage(ctx context.Context, userID int64, content string) (ThreadMessage, Thread, error) {
	// message、thread 是落库后的管理员消息与线程快照；reply 由异步回合产生，此处丢弃。
	message, thread, _, err := s.sendMessage(ctx, userID, "web", content, false)
	return message, thread, err
}

// SendRemoteMessage 把外部通道的消息写入今日线程并同步执行回合，返回应回给该通道的文本。
// channel 是来源通道标识；回合失败或被占用时返回可读提示而不是底层错误。
func (s *ThreadService) SendRemoteMessage(ctx context.Context, userID int64, channel, content string) (string, error) {
	if s == nil || s.repository == nil || userID <= 0 {
		return "", ErrThreadNotFound
	}
	// message 是落库后的管理员消息；reply 是本回合返回给远程通道的文本。
	message, _, reply, err := s.sendMessage(ctx, userID, channel, content, true)
	if err != nil {
		if errors.Is(err, ErrTurnInProgress) {
			return "上一条消息还在处理中，请稍后再发。", nil
		}
		return "", err
	}
	_ = message
	if strings.TrimSpace(reply) == "" {
		return "已收到，但没有产生回复内容。", nil
	}
	return reply, nil
}

// sendMessage 是 Web 与远程通道共用的编排：校验正文、取建今日线程、文本确认指令、落库与回合。
// synchronous 为真时在调用方协程内执行回合并返回 Agent 回复文本；为假时启动异步回合并返回空串。
func (s *ThreadService) sendMessage(ctx context.Context, userID int64, channel, content string, synchronous bool) (ThreadMessage, Thread, string, error) {
	if s == nil || s.repository == nil || userID <= 0 {
		return ThreadMessage{}, Thread{}, "", ErrThreadNotFound
	}
	// text 是去除首尾空白后的正文。
	text := strings.TrimSpace(content)
	if text == "" || utf8.RuneCountInString(text) > maxThreadMessageRunes {
		return ThreadMessage{}, Thread{}, "", ErrInvalidThreadContent
	}
	// source 是归一后的来源通道；缺省按 Web 处理。
	source := strings.TrimSpace(channel)
	if source == "" {
		source = "web"
	}
	// now 是本次写入时刻；线程日期使用服务器本地日期。
	now := s.now()
	// at 是本次写入使用的 Unix 毫秒时间。
	at := now.UnixMilli()
	// thread、err 是今日线程快照及取建错误。
	thread, err := s.repository.GetOrCreateThread(ctx, userID, now.Format("2006-01-02"), at)
	if err != nil {
		return ThreadMessage{}, Thread{}, "", err
	}
	// message、updated 是落库后的消息与线程快照；appendErr 是写入错误。
	message, updated, appendErr := s.repository.AppendMessage(ctx, userID, ThreadMessage{
		ThreadID: thread.ID, Actor: "admin", SourceChannel: source, Direction: "inbound", Content: text, Status: "sent",
	}, at)
	if appendErr != nil {
		return ThreadMessage{}, Thread{}, "", appendErr
	}
	if s.publisher != nil {
		s.publisher.Publish(userID, ThreadEvent{Type: "ops.message", ThreadID: thread.ID, Message: &message})
	}
	// 文本确认指令不触发模型回合：直接执行或取消对应待确认动作。
	if command, isCommand := parseActionCommand(text); isCommand {
		// reply、commandErr 是文本指令的执行结果与错误。
		reply, commandErr := s.runActionCommand(ctx, userID, thread.ID, source, command)
		return message, updated, reply, commandErr
	}
	if s.turns == nil {
		return message, updated, "", nil
	}
	// parent 是回合上下文父节点：同步调用继承调用方预算，异步调用沿用进程生命周期。
	var parent context.Context
	if synchronous {
		parent = ctx
	}
	// turnCtx 是本次回合上下文；started 表示是否成功占用线程单飞槽。
	turnCtx, started := s.startTurn(parent, thread.ID)
	if !started {
		return ThreadMessage{}, Thread{}, "", ErrTurnInProgress
	}
	if s.publisher != nil {
		s.publisher.Publish(userID, ThreadEvent{Type: "ops.agent_status", ThreadID: thread.ID, Status: "running"})
	}
	// 启动前先登记等待计数，避免 Close 与协程启动竞态漏等。
	s.turns.wg.Add(1)
	if synchronous {
		return message, updated, s.runTurn(turnCtx, thread.ID, userID, source), nil
	}
	go s.runTurn(turnCtx, thread.ID, userID, source)
	return message, updated, "", nil
}

// runActionCommand 执行文本确认指令并返回回给调用方的文本。
// 失败原因会作为系统消息写入线程，保证 Web 端能看到同一次指令的结果。
func (s *ThreadService) runActionCommand(ctx context.Context, userID, threadID int64, channel string, command actionCommand) (string, error) {
	// action 是执行或取消后的动作快照。
	var action PendingAction
	// actErr 是确认或取消返回的错误。
	var actErr error
	if command.Cancel {
		action, actErr = s.CancelPendingAction(ctx, userID, command.ActionID)
	} else {
		action, actErr = s.ConfirmPendingAction(ctx, userID, command.ActionID)
	}
	if actErr != nil {
		// text 是可读的失败原因。
		text := actionCommandFailure(command, actErr)
		s.appendSystemMessage(ctx, threadID, userID, channel, text, "failed")
		return text, nil
	}
	return actionCommandReply(action, command), nil
}

// Channels 返回通道选择器状态；Web 始终可用，外部通道按端点状态展示。
func (s *ThreadService) Channels(ctx context.Context, userID int64) ([]ChannelStatus, error) {
	if s == nil || s.repository == nil || userID <= 0 {
		return nil, ErrThreadNotFound
	}
	// statuses 是通道状态列表，首个为始终可用的 Web 通道。
	statuses := []ChannelStatus{{Channel: "web", Label: "Web（内置）", Available: true, Status: "ready"}}
	// endpoints、err 是外部通道端点及读取错误。
	endpoints, err := s.repository.ListChannelEndpoints(ctx, userID)
	if err != nil {
		return nil, err
	}
	// endpoint 是待转换为通道状态的外部端点。
	for _, endpoint := range endpoints {
		statuses = append(statuses, ChannelStatus{
			Channel: endpoint.Channel, Label: endpoint.Label, Available: endpoint.Enabled && endpoint.Status == "ready", Status: endpoint.Status,
		})
	}
	return statuses, nil
}
