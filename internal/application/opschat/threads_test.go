package opschat

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

// fakeThreadRepository 是线程用例测试使用的内存仓储；回合协程会并发写入，因此用锁保护。
type fakeThreadRepository struct {
	// mu 保护 threads、messages 与 nextID。
	mu       sync.Mutex
	threads  []Thread
	messages []ThreadMessage
	nextID   int64
}

// snapshotMessages 返回消息切片的并发安全副本。
func (r *fakeThreadRepository) snapshotMessages() []ThreadMessage {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]ThreadMessage(nil), r.messages...)
}

// fakeThreadPublisher 记录线程实时事件。
type fakeThreadPublisher struct {
	// events 是已发布的事件列表。
	events []ThreadEvent
}

// Publish 记录一次线程事件。
func (p *fakeThreadPublisher) Publish(_ int64, event ThreadEvent) {
	p.events = append(p.events, event)
}

// GetOrCreateThread 按日期复用或新建线程。
func (r *fakeThreadRepository) GetOrCreateThread(_ context.Context, userID int64, date string, at int64) (Thread, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	// thread 是同用户同日期已存在的线程。
	for _, thread := range r.threads {
		if thread.UserID == userID && thread.ThreadDate == date {
			return thread, nil
		}
	}
	r.nextID++
	// thread 是本次新建的当日线程。
	thread := Thread{ID: r.nextID, UserID: userID, ThreadDate: date, LastMessageAt: at}
	r.threads = append(r.threads, thread)
	return thread, nil
}

// AppendMessage 追加消息并推进线程摘要。
func (r *fakeThreadRepository) AppendMessage(_ context.Context, userID int64, message ThreadMessage, at int64) (ThreadMessage, Thread, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.nextID++
	message.ID = r.nextID
	message.CreatedAt = at
	r.messages = append(r.messages, message)
	// index 是线程切片下标，用于定位并原地推进摘要。
	for index := range r.threads {
		if r.threads[index].ID == message.ThreadID {
			r.threads[index].LastMessageAt = at
			r.threads[index].LastMessagePreview = preview(message.Content)
			return message, r.threads[index], nil
		}
	}
	return ThreadMessage{}, Thread{}, ErrThreadNotFound
}

// ListThreads 返回用户线程。
func (r *fakeThreadRepository) ListThreads(_ context.Context, userID int64, _ int) ([]Thread, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	// result 是过滤后的用户线程列表。
	result := make([]Thread, 0)
	// thread 是待判断归属的线程。
	for _, thread := range r.threads {
		if thread.UserID == userID {
			result = append(result, thread)
		}
	}
	return result, nil
}

// GetThread 按用户与主键读取线程。
func (r *fakeThreadRepository) GetThread(_ context.Context, userID, threadID int64) (Thread, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	// thread 是待匹配用户与主键的线程。
	for _, thread := range r.threads {
		if thread.UserID == userID && thread.ID == threadID {
			return thread, nil
		}
	}
	return Thread{}, ErrThreadNotFound
}

// ListMessages 返回线程消息页。
func (r *fakeThreadRepository) ListMessages(_ context.Context, userID, threadID, _ int64, _ int) (ThreadMessagePage, error) {
	// 先校验线程归属，跨用户读取按不存在处理；GetThread 自行加锁。
	if _, err := r.GetThread(context.Background(), userID, threadID); err != nil {
		return ThreadMessagePage{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	// result 是归属于目标线程的消息列表。
	result := make([]ThreadMessage, 0)
	// message 是待判断线程归属的消息。
	for _, message := range r.messages {
		if message.ThreadID == threadID {
			result = append(result, message)
		}
	}
	return ThreadMessagePage{Messages: result}, nil
}

// ListChannelEndpoints 返回空外部端点，Web 由应用层合成。
func (r *fakeThreadRepository) ListChannelEndpoints(context.Context, int64) ([]ChannelEndpoint, error) {
	return nil, nil
}

// TestThreadServiceSendAndPublish 验证发送校验、按日线程与事件发布。
func TestThreadServiceSendAndPublish(t *testing.T) {
	// repository 是内存线程仓储。
	repository := &fakeThreadRepository{}
	// hub 是记录事件的测试发布器。
	hub := &fakeThreadPublisher{}
	// service 是被测线程应用服务。
	service := NewThreadService(repository, hub)
	service.SetClock(func() time.Time { return time.Date(2026, 12, 6, 10, 0, 0, 0, time.Local) })
	// message、thread、err 是发送结果与错误。
	message, thread, err := service.SendAdminMessage(context.Background(), 7, "  你好  ")
	if err != nil {
		t.Fatalf("发送失败: %v", err)
	}
	if message.Content != "你好" || message.Actor != "admin" || thread.ThreadDate != "2026-12-06" {
		t.Fatalf("消息或线程错误: message=%+v thread=%+v", message, thread)
	}
	if len(hub.events) != 1 || hub.events[0].Type != "ops.message" {
		t.Fatalf("未发布实时事件: %+v", hub.events)
	}
	// 空白正文应返回内容无效错误。
	if _, _, err := service.SendAdminMessage(context.Background(), 7, "   "); !errors.Is(err, ErrInvalidThreadContent) {
		t.Fatalf("空白内容应拒绝，实际=%v", err)
	}
}

// TestThreadServiceChannelsIncludeWeb 验证 Web 通道始终可用。
func TestThreadServiceChannelsIncludeWeb(t *testing.T) {
	// service 是装配空仓储的线程应用服务。
	service := NewThreadService(&fakeThreadRepository{}, &fakeThreadPublisher{})
	// channels、err 是通道状态列表与错误。
	channels, err := service.Channels(context.Background(), 7)
	if err != nil || len(channels) == 0 || channels[0].Channel != "web" || !channels[0].Available {
		t.Fatalf("Web 通道应始终可用: %+v err=%v", channels, err)
	}
}
