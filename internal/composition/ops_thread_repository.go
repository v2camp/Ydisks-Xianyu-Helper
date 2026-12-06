// ops_thread_repository.go 把数据库线程仓储适配为运营线程应用端口。
//
// 应用层只看到自己的模型；数据库模型、方言与错误分类全部留在 internal/db。
package composition

import (
	"context"
	"errors"

	opschatapp "xianyu-go/internal/application/opschat"
	"xianyu-go/internal/db"
)

// opsThreadRepository 是 opschatapp.ThreadRepository 的数据库实现。
type opsThreadRepository struct {
	// store 是线程持久化仓储。
	store *db.OpsThreadStore
}

// 编译期断言：线程仓储适配器覆盖应用端口。
var _ opschatapp.ThreadRepository = opsThreadRepository{}

// newOpsThreadRepository 构造线程仓储适配器；store 为空时返回 nil。
func newOpsThreadRepository(store *db.OpsThreadStore) opschatapp.ThreadRepository {
	if store == nil {
		return nil
	}
	return opsThreadRepository{store: store}
}

// GetOrCreateThread 取或建线程并映射为应用模型。
func (r opsThreadRepository) GetOrCreateThread(ctx context.Context, userID int64, date string, at int64) (opschatapp.Thread, error) {
	// thread、err 分别是数据库返回的线程及其读取错误。
	thread, err := r.store.GetOrCreateThread(ctx, userID, date, at)
	if err != nil {
		return opschatapp.Thread{}, threadRepositoryError(err)
	}
	return opsThreadFromDatabase(thread), nil
}

// AppendMessage 先校验线程归属，再追加消息并返回更新后的线程。
func (r opsThreadRepository) AppendMessage(ctx context.Context, userID int64, message opschatapp.ThreadMessage, at int64) (opschatapp.ThreadMessage, opschatapp.Thread, error) {
	// err 是线程归属校验错误；跨用户时由仓储返回不存在。
	if _, err := r.store.GetThread(ctx, userID, message.ThreadID); err != nil {
		return opschatapp.ThreadMessage{}, opschatapp.Thread{}, threadRepositoryError(err)
	}
	// stored、thread、err 分别是已落库消息、更新后线程及其写入错误。
	stored, thread, err := r.store.AppendMessage(ctx, opsThreadMessageToDatabase(message), at)
	if err != nil {
		return opschatapp.ThreadMessage{}, opschatapp.Thread{}, threadRepositoryError(err)
	}
	return opsThreadMessageFromDatabase(stored), opsThreadFromDatabase(thread), nil
}

// ListThreads 返回用户线程列表。
func (r opsThreadRepository) ListThreads(ctx context.Context, userID int64, limit int) ([]opschatapp.Thread, error) {
	// rows、err 分别是数据库线程行及其查询错误。
	rows, err := r.store.ListThreads(ctx, userID, limit)
	if err != nil {
		return nil, threadRepositoryError(err)
	}
	// result 是转换后的应用线程列表。
	result := make([]opschatapp.Thread, 0, len(rows))
	// row 是当前数据库线程行。
	for _, row := range rows {
		result = append(result, opsThreadFromDatabase(row))
	}
	return result, nil
}

// GetThread 读取线程。
func (r opsThreadRepository) GetThread(ctx context.Context, userID, threadID int64) (opschatapp.Thread, error) {
	// thread、err 分别是数据库返回的线程及其读取错误。
	thread, err := r.store.GetThread(ctx, userID, threadID)
	if err != nil {
		return opschatapp.Thread{}, threadRepositoryError(err)
	}
	return opsThreadFromDatabase(thread), nil
}

// ListMessages 读取线程消息页并转换消息模型。
func (r opsThreadRepository) ListMessages(ctx context.Context, userID, threadID, beforeID int64, limit int) (opschatapp.ThreadMessagePage, error) {
	// page、err 分别是数据库消息页及其查询错误。
	page, err := r.store.ListMessages(ctx, userID, threadID, beforeID, limit)
	if err != nil {
		return opschatapp.ThreadMessagePage{}, threadRepositoryError(err)
	}
	// result 是转换后的应用消息页。
	result := opschatapp.ThreadMessagePage{HasMore: page.HasMore, Messages: make([]opschatapp.ThreadMessage, 0, len(page.Messages))}
	// message 是当前数据库消息行。
	for _, message := range page.Messages {
		result.Messages = append(result.Messages, opsThreadMessageFromDatabase(message))
	}
	return result, nil
}

// ListChannelEndpoints 返回外部通道端点。
func (r opsThreadRepository) ListChannelEndpoints(ctx context.Context, userID int64) ([]opschatapp.ChannelEndpoint, error) {
	// rows、err 分别是数据库端点行及其查询错误。
	rows, err := r.store.ListChannelEndpoints(ctx, userID)
	if err != nil {
		return nil, err
	}
	// result 是转换后的应用通道端点列表。
	result := make([]opschatapp.ChannelEndpoint, 0, len(rows))
	// row 是当前数据库端点行。
	for _, row := range rows {
		result = append(result, opschatapp.ChannelEndpoint{
			ID: row.ID, Channel: row.Channel, Target: row.Target, Label: row.Label, Enabled: row.Enabled, Status: row.Status,
		})
	}
	return result, nil
}

// threadRepositoryError 把数据库不存在错误映射为应用错误。
func threadRepositoryError(err error) error {
	if errors.Is(err, db.ErrNotFound) {
		return opschatapp.ErrThreadNotFound
	}
	return err
}

// opsThreadFromDatabase 把数据库线程转换为应用模型。
func opsThreadFromDatabase(row db.OpsThread) opschatapp.Thread {
	return opschatapp.Thread{
		ID: row.ID, UserID: row.UserID, ThreadDate: row.ThreadDate, Title: row.Title,
		LastMessageAt: row.LastMessageAt, LastMessagePreview: row.LastMessagePreview,
	}
}

// opsThreadMessageFromDatabase 把数据库消息转换为应用模型。
func opsThreadMessageFromDatabase(row db.OpsThreadMessage) opschatapp.ThreadMessage {
	return opschatapp.ThreadMessage{
		ID: row.ID, ThreadID: row.ThreadID, Actor: row.Actor, SourceChannel: row.SourceChannel,
		Direction: row.Direction, Content: row.Content, Status: row.Status,
		PendingActionID: row.PendingActionID, CreatedAt: row.CreatedAt,
	}
}

// opsThreadMessageToDatabase 把应用消息转换为数据库模型。
func opsThreadMessageToDatabase(message opschatapp.ThreadMessage) db.OpsThreadMessage {
	return db.OpsThreadMessage{
		ThreadID: message.ThreadID, Actor: message.Actor, SourceChannel: message.SourceChannel,
		Direction: message.Direction, Content: message.Content, Status: message.Status,
		PendingActionID: message.PendingActionID, CreatedAt: message.CreatedAt,
	}
}
