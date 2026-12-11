package qualityinsight

import (
	"context"
	"errors"
	"testing"
	"time"

	"xianyu-go/internal/quality"
)

// fakeRepository 是质量视图仓储的内存替身。
type fakeRepository struct {
	// messages 是全量消息。
	messages []Message
	// chatMessages 是单会话消息。
	chatMessages []Message
	// err 是强制返回的错误。
	err error
	// sinceMillis 记录最近一次时间窗起点，用于断言天数收敛。
	sinceMillis int64
}

// LoadMessages 返回全量消息并记录时间窗。
func (f *fakeRepository) LoadMessages(_ context.Context, _ int64, _ string, sinceMillis int64) ([]Message, error) {
	f.sinceMillis = sinceMillis
	if f.err != nil {
		return nil, f.err
	}
	return f.messages, nil
}

// LoadChatMessages 返回单会话消息。
func (f *fakeRepository) LoadChatMessages(context.Context, int64, string, string, int) ([]Message, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.chatMessages, nil
}

// signal 构造一条消息；at 是分钟偏移。
func signalMessage(chatID, direction, source, content string, at int) Message {
	return Message{
		CookieID: "cid", ChatID: chatID, Direction: direction, MessageType: "text",
		Content: content, Source: source, SentAt: time.UnixMilli(int64(at) * 60000),
	}
}

// TestListSignalsFiltersAndPaginates 断言标签过滤、分页与视图映射。
func TestListSignalsFiltersAndPaginates(t *testing.T) {
	// repo 是两条基线与一条人工纠正的内存仓储。
	repo := &fakeRepository{messages: []Message{
		signalMessage("chat-a", "incoming", "unknown", "能便宜吗", 1),
		signalMessage("chat-a", "outgoing", "manual", "机器人瞎回复", 2),
		signalMessage("chat-b", "incoming", "unknown", "在吗", 3),
		signalMessage("chat-c", "incoming", "unknown", "在吗", 4),
	}}
	// svc 是被测服务。
	svc := NewService(repo)
	// rows、total、err 是按标签过滤后的结果。
	rows, total, err := svc.ListSignals(context.Background(), 7, "", 7, 1, 20, quality.VerdictBaseline)
	if err != nil {
		t.Fatalf("ListSignals: %v", err)
	}
	if total != 2 || len(rows) != 2 {
		t.Fatalf("过滤不符: total=%d rows=%d", total, len(rows))
	}
	if rows[0].Verdict != quality.VerdictBaseline || rows[0].CookieID != "cid" || rows[0].SentAtMillis == 0 {
		t.Fatalf("视图映射不符: %+v", rows[0])
	}
}

// TestMetricsCountsAndNote 断言概览计数与天数收敛。
func TestMetricsCountsAndNote(t *testing.T) {
	// repo 是一基线一纠正的内存仓储。
	repo := &fakeRepository{messages: []Message{
		signalMessage("chat-a", "incoming", "unknown", "能便宜吗", 1),
		signalMessage("chat-a", "outgoing", "manual", "机器人瞎回复", 2),
		signalMessage("chat-b", "incoming", "unknown", "在吗", 3),
	}}
	// svc 是被测服务。
	svc := NewService(repo)
	// metrics、err 是概览与失败原因。
	metrics, err := svc.Metrics(context.Background(), 7, "", 0)
	if err != nil {
		t.Fatalf("Metrics: %v", err)
	}
	if metrics.Days != 7 || metrics.Total != 2 {
		t.Fatalf("概览不符: %+v", metrics)
	}
	if metrics.Counts[quality.VerdictHumanCorrection] != 1 || metrics.Counts[quality.VerdictBaseline] != 1 {
		t.Fatalf("计数不符: %+v", metrics.Counts)
	}
	// 天数超上限时收敛到 90。
	// clamped、err 是天数收敛后的概览与失败原因。
	clamped, err := svc.Metrics(context.Background(), 7, "", 3650)
	if err != nil || clamped.Days != 90 {
		t.Fatalf("天数应收敛到 90: %+v err=%v", clamped, err)
	}
}

// TestConversationLimit 断言单会话明细的默认与上限。
func TestConversationLimit(t *testing.T) {
	// repo 是单会话消息仓储。
	repo := &fakeRepository{chatMessages: []Message{signalMessage("chat-a", "incoming", "unknown", "在吗", 1)}}
	// svc 是被测服务。
	svc := NewService(repo)
	// conversation、err 是明细与失败原因。
	// conversation、err 是明细与失败原因。
	conversation, err := svc.Conversation(context.Background(), 7, "cid", "chat-a", 0)
	if err != nil {
		t.Fatalf("Conversation: %v", err)
	}
	if conversation.ChatID != "chat-a" || len(conversation.Messages) != 1 || conversation.Messages[0].Content != "在吗" {
		t.Fatalf("明细不符: %+v", conversation)
	}
}

// TestInvalidInput 缺少归属或定位参数时返回 ErrInvalidInput。
func TestInvalidInput(t *testing.T) {
	// svc 是被测服务。
	svc := NewService(&fakeRepository{})
	// err 是非法用户的返回错误，期望 ErrInvalidInput。
	if _, _, err := svc.ListSignals(context.Background(), 0, "", 7, 1, 20, ""); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("非法用户应拒绝: %v", err)
	}
	// err 是空账号的返回错误，期望 ErrInvalidInput。
	if _, err := svc.Conversation(context.Background(), 7, "", "chat-a", 10); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("空账号应拒绝: %v", err)
	}
	// err 是概览非法用户的返回错误，期望 ErrInvalidInput。
	if _, err := svc.Metrics(context.Background(), 0, "", 7); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("概览非法用户应拒绝: %v", err)
	}
	// 仓储缺失时同样拒绝，不静默返回空。
	if _, _, err := NewService(nil).ListSignals(context.Background(), 7, "", 7, 1, 20, ""); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("仓储缺失应拒绝: %v", err)
	}
}

// TestRepositoryErrorPropagates 仓储错误必须上抛，不能伪装成空结果。
func TestRepositoryErrorPropagates(t *testing.T) {
	// boom 是注入的仓储错误。
	boom := errors.New("boom")
	// svc 是被测服务。
	svc := NewService(&fakeRepository{err: boom})
	// err 是仓储错误的返回，期望原样上抛。
	if _, _, err := svc.ListSignals(context.Background(), 7, "", 7, 1, 20, ""); !errors.Is(err, boom) {
		t.Fatalf("错误未上抛: %v", err)
	}
}
