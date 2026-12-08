// channels.go 定义运营 Agent 的通道绑定约定：设置键、推送事件、推送运行时与文本确认指令。
//
// 边界：本文件不读数据库、不依赖通知实现；绑定配置由组合层的适配器解析，
// 推送只通过 OpsNotifier 端口转交，避免应用层感知具体渠道协议。
package opschat

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// SettingAgentChannels 是运营 Agent 通道绑定的用户设置键，值为 AgentSettings 的 JSON。
const SettingAgentChannels = "ops.agent_channels"

// opsPushTimeout 是单次推送的预算；推送失败不影响回合结果。
const opsPushTimeout = 15 * time.Second

// opsPushBodyRunes 是推送正文保留的最大字符数，避免超出各渠道长度限制。
const opsPushBodyRunes = 600

// AgentSettings 是运营 Agent 的通道绑定快照；零值表示未绑定任何外部通道。
type AgentSettings struct {
	// QQConversation 表示 QQ 消息是否进入运营 Agent 对话。
	QQConversation bool `json:"qq_conversation"`
	// PushChannelIDs 是接收运营事件的通知渠道主键列表。
	PushChannelIDs []int64 `json:"push_channels"`
	// PushReply 表示是否把 Agent 回复推送到绑定渠道。
	PushReply bool `json:"push_reply"`
	// PushActions 表示是否把待确认动作推送到绑定渠道。
	PushActions bool `json:"push_actions"`
	// PushFailures 表示是否把回合失败推送到绑定渠道。
	PushFailures bool `json:"push_failures"`
}

// ParseAgentSettings 把设置原文解析为通道绑定快照；空白或非法 JSON 按未绑定处理。
func ParseAgentSettings(raw string) AgentSettings {
	// settings 是解析结果；解析失败时保持零值。
	var settings AgentSettings
	// text 是去除首尾空白后的设置原文。
	text := strings.TrimSpace(raw)
	if text == "" {
		return settings
	}
	// err 是 JSON 解析错误；非法内容按未绑定处理。
	if err := json.Unmarshal([]byte(text), &settings); err != nil {
		return AgentSettings{}
	}
	// channels 是去除非法主键后的推送渠道列表。
	channels := make([]int64, 0, len(settings.PushChannelIDs))
	// id 是当前待校验的渠道主键。
	for _, id := range settings.PushChannelIDs {
		if id > 0 {
			channels = append(channels, id)
		}
	}
	settings.PushChannelIDs = channels
	return settings
}

// PushAllowed 判断指定事件类别是否允许推送到绑定渠道。
func (s AgentSettings) PushAllowed(kind OpsPushKind) bool {
	switch kind {
	case OpsPushReply:
		return s.PushReply
	case OpsPushAction:
		return s.PushActions
	case OpsPushFailure:
		return s.PushFailures
	default:
		return false
	}
}

// OpsPushKind 是运营推送事件的类别，接收方按用户设置裁剪。
type OpsPushKind string

const (
	// OpsPushReply 表示 Agent 回复落库后的推送。
	OpsPushReply OpsPushKind = "reply"
	// OpsPushAction 表示待确认动作创建后的推送。
	OpsPushAction OpsPushKind = "action"
	// OpsPushFailure 表示回合失败或取消后的推送。
	OpsPushFailure OpsPushKind = "failure"
)

// OpsPushEvent 是一条待推送到外部通道的运营事件。
type OpsPushEvent struct {
	// UserID 是事件归属的本地用户，接收方据此读取绑定配置。
	UserID int64
	// ThreadID 是关联线程主键。
	ThreadID int64
	// Kind 是事件类别，决定是否被推送设置裁剪。
	Kind OpsPushKind
	// Title 是推送标题，通常是一句固定业务说明。
	Title string
	// Body 是推送正文，已截断到通道可接受的长度。
	Body string
}

// OpsNotifier 把运营事件转交给通知渠道；实现方负责读绑定配置与按类别裁剪。
type OpsNotifier interface {
	// PushOpsEvent 推送一条运营事件；失败由实现方记录日志，不得回传业务错误。
	PushOpsEvent(ctx context.Context, event OpsPushEvent)
}

// pushRuntime 保存推送协程的生命周期；加锁顺序为 pushRuntime.mu 先于任何网络 I/O。
type pushRuntime struct {
	// mu 保护 closed 与 wg 的登记动作。
	mu sync.Mutex
	// ctx 是推送协程的根 Context，来自进程生命周期。
	ctx context.Context
	// cancel 取消全部在途推送。
	cancel context.CancelFunc
	// wg 等待全部推送退出；Add 只在 closed 为假时登记。
	wg sync.WaitGroup
	// closed 表示服务已关闭。
	closed bool
}

// startPush 尝试登记一次推送；服务关闭或未装配推送端口时返回 false。
func (s *ThreadService) startPush() (context.Context, bool) {
	if s == nil || s.push == nil || s.notifier == nil {
		return nil, false
	}
	s.push.mu.Lock()
	defer s.push.mu.Unlock()
	if s.push.closed {
		return nil, false
	}
	s.push.wg.Add(1)
	return s.push.ctx, true
}

// finishPush 结束一次推送登记。
func (s *ThreadService) finishPush() {
	if s != nil && s.push != nil {
		s.push.wg.Done()
	}
}

// closePush 取消并等待全部推送；可重复调用。
func (s *ThreadService) closePush() {
	if s == nil || s.push == nil {
		return
	}
	s.push.mu.Lock()
	if !s.push.closed {
		s.push.closed = true
		s.push.cancel()
	}
	s.push.mu.Unlock()
	s.push.wg.Wait()
}

// pushEvent 异步推送一条运营事件；未装配推送端口或服务已关闭时静默丢弃。
func (s *ThreadService) pushEvent(ctx context.Context, event OpsPushEvent) {
	// pushCtx、ok 是本次推送可用的根上下文与登记结果。
	pushCtx, ok := s.startPush()
	if !ok {
		return
	}
	// 事件正文按渠道长度上限截断，标题保持原样。
	event.Body = truncateActionText(event.Body, opsPushBodyRunes)
	go func() {
		defer s.finishPush()
		// sendCtx 是本次推送的预算上下文，避免单渠道阻塞长期占用协程。
		sendCtx, cancel := context.WithTimeout(pushCtx, opsPushTimeout)
		defer cancel()
		s.notifier.PushOpsEvent(sendCtx, event)
	}()
}

// actionCommand 是文本确认指令：确认或取消指定待确认动作。
type actionCommand struct {
	// ActionID 是待确认动作主键。
	ActionID int64
	// Cancel 为真表示取消，否则表示确认执行。
	Cancel bool
}

// parseActionCommand 解析「确认 12」「取消 #12」形式的文本指令；非指令返回 false。
func parseActionCommand(text string) (actionCommand, bool) {
	// trimmed 是去空白后的原文。
	trimmed := strings.TrimSpace(text)
	// cancel 记录指令方向；前缀不匹配时直接返回。
	cancel := false
	switch {
	case strings.HasPrefix(trimmed, "确认"):
		trimmed = strings.TrimPrefix(trimmed, "确认")
	case strings.HasPrefix(trimmed, "取消"):
		cancel = true
		trimmed = strings.TrimPrefix(trimmed, "取消")
	default:
		return actionCommand{}, false
	}
	// rest 是去掉方向前缀、空格与井号后的编号文本。
	rest := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(trimmed), "#"))
	if rest == "" || utf8.RuneCountInString(rest) > 18 {
		return actionCommand{}, false
	}
	// id 是解析出的动作主键；非纯数字视为普通对话文本。
	var id int64
	// char 是编号文本中的一个字符，非数字即判定为非指令。
	for _, char := range rest {
		if char < '0' || char > '9' {
			return actionCommand{}, false
		}
		id = id*10 + int64(char-'0')
	}
	if id <= 0 {
		return actionCommand{}, false
	}
	return actionCommand{ActionID: id, Cancel: cancel}, true
}

// actionCommandReply 把动作执行结果渲染为回给远程通道的一句话。
func actionCommandReply(action PendingAction, command actionCommand) string {
	// prefix 是指令方向对应的结果前缀。
	prefix := "已执行"
	if command.Cancel {
		prefix = "已取消"
	}
	// summary 是动作结果摘要；为空时只回编号。
	summary := strings.TrimSpace(action.ResultSummary)
	// id 是动作编号文本。
	id := strconv.FormatInt(action.ID, 10)
	if summary == "" {
		return prefix + " #" + id
	}
	return prefix + " #" + id + "：" + summary
}

// actionCommandFailure 把动作指令失败原因渲染为可读中文；未知错误回退通用提示。
func actionCommandFailure(command actionCommand, err error) string {
	// verb 是指令方向对应的动词。
	verb := "确认"
	if command.Cancel {
		verb = "取消"
	}
	// id 是动作编号文本。
	id := strconv.FormatInt(command.ActionID, 10)
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrPendingActionNotFound):
		return "没有找到 #" + id + " 对应的待确认动作，可能属于其他会话。"
	case errors.Is(err, ErrPendingActionExpired):
		return "动作 #" + id + " 已过期，请重新发起。"
	case errors.Is(err, ErrPendingActionResolved):
		return "动作 #" + id + " 已处理，无需再次" + verb + "。"
	default:
		return "动作 #" + id + " " + verb + "失败，请稍后重试。"
	}
}
