// ops_threads.go 保存运营 Agent 后台对话的按日线程、线程消息与通道端点。
//
// 本文件只负责 SQL 与方言差异；线程日期、内容校验、预览裁剪与事件发布由应用层决定。
package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// OpsThread 是运营后台对话的按日线程。
type OpsThread struct {
	// ID 是线程主键。
	ID int64
	// UserID 是线程所属本地用户。
	UserID int64
	// ThreadDate 是线程日期，格式 YYYY-MM-DD。
	ThreadDate string
	// Title 是线程标题；当前留空由前端按日期展示。
	Title string
	// LastMessageAt 是最近消息的 Unix 毫秒时间。
	LastMessageAt int64
	// LastMessagePreview 是最近消息的截断预览。
	LastMessagePreview string
	// LastMessageActor 是最近消息的发言方；仅列表查询填充，其余读取为空串。
	LastMessageActor string
	// CreatedAt 是线程创建时间（Unix 毫秒）。
	CreatedAt int64
	// UpdatedAt 是线程最近更新时间（Unix 毫秒）。
	UpdatedAt int64
}

// OpsThreadMessage 是线程内的一条消息。
type OpsThreadMessage struct {
	// ID 是消息主键，也是分页游标。
	ID int64
	// ThreadID 是所属线程主键。
	ThreadID int64
	// Actor 是发言方：admin、agent 或 system。
	Actor string
	// SourceChannel 是消息来源通道：web、qq 或 wecom。
	SourceChannel string
	// Direction 是方向：inbound 或 outbound。
	Direction string
	// Content 是消息正文。
	Content string
	// Status 是消息状态：sent、pending 或 failed。
	Status string
	// PendingActionID 是关联的待确认动作主键；0 表示无。
	PendingActionID int64
	// CreatedAt 是消息写入时间（Unix 毫秒）。
	CreatedAt int64
}

// OpsThreadMessagePage 是线程消息游标页。
type OpsThreadMessagePage struct {
	// Messages 是按主键升序排列的当前页消息。
	Messages []OpsThreadMessage
	// HasMore 表示是否还有更早消息。
	HasMore bool
}

// OpsChannelEndpoint 是用户配置的外部通道端点。
type OpsChannelEndpoint struct {
	// ID 是端点主键。
	ID int64
	// UserID 是端点所属用户。
	UserID int64
	// Channel 是通道标识，例如 qq、wecom。
	Channel string
	// Target 是通道目标，例如 openid 或群标识。
	Target string
	// Label 是展示名称。
	Label string
	// Enabled 表示端点是否启用。
	Enabled bool
	// Status 是端点状态：ready、unconfigured 或 error。
	Status string
}

// OpsThreadStore 是运营后台线程、消息与通道端点的仓储。
type OpsThreadStore struct {
	// DB 是本仓储使用的数据库连接池。
	DB *sql.DB
	// Dialect 决定主键回读与冲突子句的写法。
	Dialect Dialect
}

// GetOrCreateThread 按用户与日期取或建线程；同日重复调用返回同一线程。
func (s *OpsThreadStore) GetOrCreateThread(ctx context.Context, userID int64, threadDate string, at int64) (OpsThread, error) {
	if s == nil || s.DB == nil {
		return OpsThread{}, errors.New("运营线程存储未初始化")
	}
	// date 是收敛后的线程日期文本。
	date := strings.TrimSpace(threadDate)
	if userID <= 0 || date == "" {
		return OpsThread{}, errors.New("运营线程缺少用户或日期")
	}
	// at 是本次写入使用的 Unix 毫秒时间；零值时回退本机时间。
	if at <= 0 {
		at = time.Now().UTC().UnixMilli()
	}
	// insertSQL 是跨方言的幂等插入。
	insertSQL := dialectInsertIgnorePrefix(s.Dialect) + ` INTO ops_threads
		(user_id,thread_date,title,last_message_at,last_message_preview,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?)` + dialectInsertIgnore(s.Dialect, []string{"user_id", "thread_date"})
	// execErr 是幂等插入线程语句的执行错误。
	if _, execErr := s.DB.ExecContext(ctx, insertSQL, userID, date, "", 0, "", at, at); execErr != nil {
		return OpsThread{}, fmt.Errorf("建立运营线程失败: %w", execErr)
	}
	return s.GetThreadByDate(ctx, userID, date)
}

// GetThreadByDate 按用户与日期读取线程。
func (s *OpsThreadStore) GetThreadByDate(ctx context.Context, userID int64, threadDate string) (OpsThread, error) {
	if s == nil || s.DB == nil {
		return OpsThread{}, errors.New("运营线程存储未初始化")
	}
	// thread 是线程查询结果。
	var thread OpsThread
	// err 是线程查询失败原因；sql.ErrNoRows 表示线程不存在。
	err := s.DB.QueryRowContext(ctx, `SELECT id,user_id,thread_date,title,last_message_at,last_message_preview,created_at,updated_at
		FROM ops_threads WHERE user_id=? AND thread_date=?`, userID, threadDate).Scan(
		&thread.ID, &thread.UserID, &thread.ThreadDate, &thread.Title, &thread.LastMessageAt,
		&thread.LastMessagePreview, &thread.CreatedAt, &thread.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return OpsThread{}, ErrNotFound
	}
	if err != nil {
		return OpsThread{}, fmt.Errorf("读取运营线程失败: %w", err)
	}
	return thread, nil
}

// GetThread 按用户与线程主键读取线程；跨用户返回 ErrNotFound。
func (s *OpsThreadStore) GetThread(ctx context.Context, userID, threadID int64) (OpsThread, error) {
	if s == nil || s.DB == nil {
		return OpsThread{}, errors.New("运营线程存储未初始化")
	}
	// thread 是线程查询结果。
	var thread OpsThread
	// err 是线程查询失败原因；sql.ErrNoRows 表示线程不存在或不属于该用户。
	err := s.DB.QueryRowContext(ctx, `SELECT id,user_id,thread_date,title,last_message_at,last_message_preview,created_at,updated_at
		FROM ops_threads WHERE user_id=? AND id=?`, userID, threadID).Scan(
		&thread.ID, &thread.UserID, &thread.ThreadDate, &thread.Title, &thread.LastMessageAt,
		&thread.LastMessagePreview, &thread.CreatedAt, &thread.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return OpsThread{}, ErrNotFound
	}
	if err != nil {
		return OpsThread{}, fmt.Errorf("读取运营线程失败: %w", err)
	}
	return thread, nil
}

// AppendMessage 在事务内追加一条消息并推进线程摘要。
func (s *OpsThreadStore) AppendMessage(ctx context.Context, message OpsThreadMessage, at int64) (OpsThreadMessage, OpsThread, error) {
	if s == nil || s.DB == nil {
		return OpsThreadMessage{}, OpsThread{}, errors.New("运营线程存储未初始化")
	}
	if message.ThreadID <= 0 || strings.TrimSpace(message.Content) == "" {
		return OpsThreadMessage{}, OpsThread{}, errors.New("运营消息缺少线程或正文")
	}
	// at 是本次写入使用的 Unix 毫秒时间；零值时回退本机时间。
	if at <= 0 {
		at = time.Now().UTC().UnixMilli()
	}
	// tx 保证消息写入与摘要推进同时成功或同时回滚。
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return OpsThreadMessage{}, OpsThread{}, err
	}
	defer tx.Rollback()
	// insertSQL 是消息插入语句。
	insertSQL := `INSERT INTO ops_thread_messages
		(thread_id,actor,source_channel,direction,content,status,pending_action_id,created_at)
		VALUES(?,?,?,?,?,?,?,?)`
	// messageID 是插入成功后回读的消息主键。
	var messageID int64
	if s.Dialect == DialectPostgres {
		// scanErr 是 RETURNING 回读消息主键时的扫描错误。
		if scanErr := tx.QueryRowContext(ctx, insertSQL+" RETURNING id",
			message.ThreadID, message.Actor, message.SourceChannel, message.Direction,
			message.Content, message.Status, message.PendingActionID, at,
		).Scan(&messageID); scanErr != nil {
			return OpsThreadMessage{}, OpsThread{}, fmt.Errorf("写入运营消息失败: %w", scanErr)
		}
	} else {
		// result、execErr 是 SQLite 插入结果及执行错误。
		result, execErr := tx.ExecContext(ctx, insertSQL,
			message.ThreadID, message.Actor, message.SourceChannel, message.Direction,
			message.Content, message.Status, message.PendingActionID, at,
		)
		if execErr != nil {
			return OpsThreadMessage{}, OpsThread{}, fmt.Errorf("写入运营消息失败: %w", execErr)
		}
		// idErr 是读取 SQLite 自增主键时的错误。
		var idErr error
		messageID, idErr = result.LastInsertId()
		if idErr != nil {
			return OpsThreadMessage{}, OpsThread{}, idErr
		}
	}
	// preview 是会话摘要使用的截断预览。
	preview := opsPreviewFromContent(message.Content, 60)
	// updateErr 是线程摘要更新失败原因。
	if _, updateErr := tx.ExecContext(ctx, `UPDATE ops_threads SET last_message_at=?,last_message_preview=?,updated_at=? WHERE id=?`,
		at, preview, at, message.ThreadID); updateErr != nil {
		return OpsThreadMessage{}, OpsThread{}, fmt.Errorf("更新运营线程摘要失败: %w", updateErr)
	}
	// commitErr 是消息写入事务的提交错误。
	if commitErr := tx.Commit(); commitErr != nil {
		return OpsThreadMessage{}, OpsThread{}, commitErr
	}
	message.ID = messageID
	message.CreatedAt = at
	// thread 是更新后的线程快照；仓储内部按主键回读，不做用户过滤。
	thread, threadErr := s.getThreadByID(ctx, message.ThreadID)
	if threadErr != nil {
		return OpsThreadMessage{}, OpsThread{}, threadErr
	}
	return message, thread, nil
}

// getThreadByID 读取线程快照，不做用户过滤；仅供仓储内部事务后回读使用。
func (s *OpsThreadStore) getThreadByID(ctx context.Context, threadID int64) (OpsThread, error) {
	// thread 是线程查询结果。
	var thread OpsThread
	// err 是线程查询失败原因。
	err := s.DB.QueryRowContext(ctx, `SELECT id,user_id,thread_date,title,last_message_at,last_message_preview,created_at,updated_at
		FROM ops_threads WHERE id=?`, threadID).Scan(
		&thread.ID, &thread.UserID, &thread.ThreadDate, &thread.Title, &thread.LastMessageAt,
		&thread.LastMessagePreview, &thread.CreatedAt, &thread.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return OpsThread{}, ErrNotFound
	}
	return thread, err
}

// ListThreads 返回用户最近的线程列表，按最近消息时间倒序。
func (s *OpsThreadStore) ListThreads(ctx context.Context, userID int64, limit int) ([]OpsThread, error) {
	if s == nil || s.DB == nil {
		return nil, errors.New("运营线程存储未初始化")
	}
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	// rows、err 是线程列表查询结果与失败原因。
	// 末条发言方用相关子查询随列表一起取出：应用层据此判断预览是否来自 Agent，
	// 从而只净化模型回复，不改写管理员粘贴的日志原文（不需要新增表结构）。
	rows, err := s.DB.QueryContext(ctx, `SELECT t.id,t.user_id,t.thread_date,t.title,t.last_message_at,t.last_message_preview,
		COALESCE((SELECT m.actor FROM ops_thread_messages m WHERE m.thread_id=t.id ORDER BY m.id DESC LIMIT 1),'') AS last_message_actor,
		t.created_at,t.updated_at
		FROM ops_threads t WHERE t.user_id=? ORDER BY t.last_message_at DESC,t.id DESC LIMIT ?`, userID, limit)
	if err != nil {
		return nil, fmt.Errorf("查询运营线程失败: %w", err)
	}
	defer rows.Close()
	// threads 是已读取的线程列表，容量按请求上限预分配。
	threads := make([]OpsThread, 0, limit)
	for rows.Next() {
		// thread 是当前行的线程快照。
		var thread OpsThread
		// scanErr 是当前行扫描错误。
		if scanErr := rows.Scan(&thread.ID, &thread.UserID, &thread.ThreadDate, &thread.Title, &thread.LastMessageAt,
			&thread.LastMessagePreview, &thread.LastMessageActor, &thread.CreatedAt, &thread.UpdatedAt); scanErr != nil {
			return nil, scanErr
		}
		threads = append(threads, thread)
	}
	return threads, rows.Err()
}

// ListMessages 按用户归属读取线程消息页；跨用户返回 ErrNotFound。
func (s *OpsThreadStore) ListMessages(ctx context.Context, userID, threadID, beforeID int64, limit int) (OpsThreadMessagePage, error) {
	if s == nil || s.DB == nil {
		return OpsThreadMessagePage{}, errors.New("运营线程存储未初始化")
	}
	// ownershipErr 是线程归属校验失败原因；跨用户读取在此被拒绝。
	if _, ownershipErr := s.GetThread(ctx, userID, threadID); ownershipErr != nil {
		return OpsThreadMessagePage{}, ownershipErr
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	// query 是按游标拼装的线程消息分页 SQL。
	query := `SELECT id,thread_id,actor,source_channel,direction,content,status,pending_action_id,created_at
		FROM ops_thread_messages WHERE thread_id=?`
	// args 是与 query 占位符顺序一致的查询参数。
	args := []any{threadID}
	if beforeID > 0 {
		query += ` AND id<?`
		args = append(args, beforeID)
	}
	query += ` ORDER BY id DESC LIMIT ?`
	args = append(args, limit+1)
	// rows、err 是消息查询结果与失败原因。
	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return OpsThreadMessagePage{}, fmt.Errorf("查询运营消息失败: %w", err)
	}
	defer rows.Close()
	// messages 是按主键倒序读取、随后反转为升序的消息列表。
	messages := make([]OpsThreadMessage, 0, limit+1)
	for rows.Next() {
		// message 是当前行的消息快照。
		var message OpsThreadMessage
		// scanErr 是当前行扫描错误。
		if scanErr := rows.Scan(&message.ID, &message.ThreadID, &message.Actor, &message.SourceChannel,
			&message.Direction, &message.Content, &message.Status, &message.PendingActionID, &message.CreatedAt); scanErr != nil {
			return OpsThreadMessagePage{}, scanErr
		}
		messages = append(messages, message)
	}
	// rowsErr 是遍历消息行时的错误。
	if rowsErr := rows.Err(); rowsErr != nil {
		return OpsThreadMessagePage{}, rowsErr
	}
	// page 是本次返回的消息页，超出 limit 时截断并标记还有更早消息。
	page := OpsThreadMessagePage{Messages: messages}
	if len(messages) > limit {
		page.HasMore = true
		page.Messages = messages[:limit]
	}
	// 反转为主键升序，前端按时间正序渲染。
	for left, right := 0, len(page.Messages)-1; left < right; left, right = left+1, right-1 {
		page.Messages[left], page.Messages[right] = page.Messages[right], page.Messages[left]
	}
	return page, nil
}

// ListChannelEndpoints 返回用户配置的外部通道端点；Web 端点由应用层合成，不落库。
func (s *OpsThreadStore) ListChannelEndpoints(ctx context.Context, userID int64) ([]OpsChannelEndpoint, error) {
	if s == nil || s.DB == nil {
		return nil, errors.New("运营线程存储未初始化")
	}
	// rows、err 是通道端点查询结果与失败原因。
	rows, err := s.DB.QueryContext(ctx, `SELECT id,user_id,channel,target,label,enabled,status
		FROM ops_channel_endpoints WHERE user_id=? ORDER BY id`, userID)
	if err != nil {
		return nil, fmt.Errorf("查询运营通道端点失败: %w", err)
	}
	defer rows.Close()
	// endpoints 是已读取的通道端点列表。
	endpoints := make([]OpsChannelEndpoint, 0)
	for rows.Next() {
		// endpoint 是当前行的通道端点快照。
		var endpoint OpsChannelEndpoint
		// enabled 是 SQLite 布尔列的整数表示；非零视为启用。
		var enabled int
		// scanErr 是当前行扫描错误。
		if scanErr := rows.Scan(&endpoint.ID, &endpoint.UserID, &endpoint.Channel, &endpoint.Target,
			&endpoint.Label, &enabled, &endpoint.Status); scanErr != nil {
			return nil, scanErr
		}
		endpoint.Enabled = enabled != 0
		endpoints = append(endpoints, endpoint)
	}
	return endpoints, rows.Err()
}
