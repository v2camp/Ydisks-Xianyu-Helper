// Package qualityinsight 把会话质量信号投影成运营 Agent 可消费的只读视图。
//
// 分层：本包只做编排与过滤，语义判定在 internal/quality，数据加载在 internal/db；
// 不写任何业务表，也不接触凭证字段。
package qualityinsight

import (
	"context"
	"errors"
	"time"

	"xianyu-go/internal/quality"
)

// ErrInvalidInput 表示入参不满足最小约束。
var ErrInvalidInput = errors.New("质量视图参数非法")

// maxDays 是时间窗上限，避免一次拉取全量历史。
const maxDays = 90

// maxPageSize 是单页上限，与 MCP 工具面保持一致。
const maxPageSize = 200

// Message 是仓储返回的消息；字段与 quality.Message 对齐，由适配器填充。
type Message = quality.Message

// Repository 是质量视图需要的最小加载能力；由适配器实现，不得暴露数据库模型。
type Repository interface {
	// LoadMessages 按归属与时间窗返回已排序消息；cookieID 为空表示全部账号。
	LoadMessages(ctx context.Context, userID int64, cookieID string, sinceMillis int64) ([]Message, error)
	// LoadChatMessages 返回单会话最近 limit 条消息，按时间升序。
	LoadChatMessages(ctx context.Context, userID int64, cookieID, chatID string, limit int) ([]Message, error)
}

// Signal 是一条会话级质量信号的只读视图。
type Signal struct {
	// CookieID 是账号标识。
	CookieID string `json:"account_id"`
	// ChatID 是会话标识。
	ChatID string `json:"chat_id"`
	// Verdict 是主信号标签。
	Verdict string `json:"verdict"`
	// Verdicts 是命中的全部标签。
	Verdicts []string `json:"verdicts"`
	// BuyerText 是最近一条买家文本。
	BuyerText string `json:"buyer_text"`
	// SellerText 是最近一条卖家文本。
	SellerText string `json:"seller_text"`
	// SentAtMillis 是最近一条消息时间（Unix 毫秒）。
	SentAtMillis int64 `json:"sent_at"`
	// MessageCount 是会话消息条数。
	MessageCount int `json:"message_count"`
}

// Metrics 是信号数量概览。
type Metrics struct {
	// Days 是实际生效的时间窗天数。
	Days int `json:"days"`
	// Total 是会话总数。
	Total int `json:"total"`
	// Counts 是标签到数量的映射。
	Counts map[string]int `json:"counts"`
}

// ConversationMessage 是单条会话消息的只读视图。
type ConversationMessage struct {
	// Direction 是消息方向。
	Direction string `json:"direction"`
	// Source 是回复来源。
	Source string `json:"source"`
	// Content 是消息正文。
	Content string `json:"content"`
	// SentAtMillis 是消息时间（Unix 毫秒）。
	SentAtMillis int64 `json:"sent_at"`
}

// Conversation 是单会话的消息明细。
type Conversation struct {
	// CookieID 是账号标识。
	CookieID string `json:"account_id"`
	// ChatID 是会话标识。
	ChatID string `json:"chat_id"`
	// Messages 是按时间升序的消息。
	Messages []ConversationMessage `json:"messages"`
}

// Service 是质量视图的应用服务。
type Service struct {
	// repository 是消息加载仓储。
	repository Repository
	// now 是可注入时钟，便于测试固定时间窗。
	now func() time.Time
}

// NewService 构造质量视图服务；repository 为 nil 时全部方法返回 ErrInvalidInput。
func NewService(repository Repository) *Service {
	return &Service{repository: repository, now: time.Now}
}

// ListSignals 返回时间窗内的会话信号，按优先级排序并按标签过滤后分页。
// userID 是归属用户；cookieID 非空时只取该账号；days 默认 7、上限 90。
func (s *Service) ListSignals(ctx context.Context, userID int64, cookieID string, days, page, pageSize int, verdict string) ([]Signal, int, error) {
	if s.repository == nil || userID <= 0 {
		return nil, 0, ErrInvalidInput
	}
	// signals 是时间窗内的全部信号。
	signals, err := s.signals(ctx, userID, cookieID, days)
	if err != nil {
		return nil, 0, err
	}
	// pageSignals、total 是当前页信号与过滤后总数。
	pageSignals, total := quality.Paginate(signals, verdict, page, pageSize)
	// result 是只读视图切片。
	result := make([]Signal, 0, len(pageSignals))
	// signal 是当前页的领域信号。
	for _, signal := range pageSignals {
		result = append(result, toSignal(signal))
	}
	return result, total, nil
}

// Metrics 返回时间窗内各标签的信号数量。
func (s *Service) Metrics(ctx context.Context, userID int64, cookieID string, days int) (Metrics, error) {
	if s.repository == nil || userID <= 0 {
		return Metrics{}, ErrInvalidInput
	}
	// signals 是时间窗内的全部信号。
	signals, err := s.signals(ctx, userID, cookieID, days)
	if err != nil {
		return Metrics{}, err
	}
	// window 是实际生效的天数。
	window := normalizeDays(days)
	return Metrics{Days: window, Total: len(signals), Counts: quality.CountByVerdict(signals)}, nil
}

// Conversation 返回单会话最近消息；limit 默认 50、上限 200。
func (s *Service) Conversation(ctx context.Context, userID int64, cookieID, chatID string, limit int) (Conversation, error) {
	if s.repository == nil || userID <= 0 || cookieID == "" || chatID == "" {
		return Conversation{}, ErrInvalidInput
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > maxPageSize {
		limit = maxPageSize
	}
	// messages、err 是会话消息与加载失败原因。
	messages, err := s.repository.LoadChatMessages(ctx, userID, cookieID, chatID, limit)
	if err != nil {
		return Conversation{}, err
	}
	// result 是消息明细视图。
	result := make([]ConversationMessage, 0, len(messages))
	// message 是当前会话消息。
	for _, message := range messages {
		result = append(result, ConversationMessage{
			Direction: message.Direction, Source: message.Source,
			Content: message.Content, SentAtMillis: message.SentAt.UnixMilli(),
		})
	}
	return Conversation{CookieID: cookieID, ChatID: chatID, Messages: result}, nil
}

// signals 加载时间窗内消息并聚合为信号。
func (s *Service) signals(ctx context.Context, userID int64, cookieID string, days int) ([]quality.Signal, error) {
	// window 是实际生效的天数。
	window := normalizeDays(days)
	// since 是时间窗起点（Unix 毫秒）。
	since := s.now().AddDate(0, 0, -window).UnixMilli()
	// messages、err 是加载到的消息与失败原因。
	messages, err := s.repository.LoadMessages(ctx, userID, cookieID, since)
	if err != nil {
		return nil, err
	}
	return quality.BuildSignals(messages), nil
}

// normalizeDays 把天数收敛到 1..maxDays，未指定时取 7。
func normalizeDays(days int) int {
	if days <= 0 {
		return 7
	}
	if days > maxDays {
		return maxDays
	}
	return days
}

// toSignal 把领域信号转换为只读视图。
func toSignal(signal quality.Signal) Signal {
	return Signal{
		CookieID: signal.CookieID, ChatID: signal.ChatID, Verdict: signal.Verdict,
		Verdicts: signal.Verdicts, BuyerText: signal.BuyerText, SellerText: signal.SellerText,
		SentAtMillis: signal.SentAt.UnixMilli(), MessageCount: signal.MessageCount,
	}
}
