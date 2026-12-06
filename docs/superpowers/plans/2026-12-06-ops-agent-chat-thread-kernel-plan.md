# 运营 Agent 后台对话 · Plan 2A：按日会话内核与 Web API

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 建立运营 Agent 的按日线程、消息、通道端点与 Web API；管理员可以在后台 Web 会话中收发纯文本消息，并通过统一 WS 收到实时推送。本计划不接 LLM。

**Architecture:** 新增 `ops_threads` / `ops_thread_messages` / `ops_channel_endpoints` / `ops_pending_actions` / `ops_action_audit` 五张表（后两张先建表，Plan 2B 使用）；`internal/application/opschat` 新增 `ThreadService` 与 `ThreadRepository`，由组合层注入 `realtime.Hub[ThreadEvent]`；`internal/server` 新增管理员线程接口与 ops WS provider；旧的 QQ 会话接口保持不变。

**Tech Stack:** Go 1.26、SQLite/PostgreSQL 双方言、`internal/realtime`、`internal/toolkit`（Plan 2B 使用）、OpenAPI 3、React（Plan 3）。

---

## 范围说明：Plan 2 拆成 2A / 2B

| 计划 | 内容 | 交付物 |
|---|---|---|
| **Plan 2A（本文件）** | 00071 迁移、按日线程/消息/通道端点、ThreadService、Web API、ops WS provider、保留清理 | 后台 Web 会话可收发纯文本并实时刷新；无 LLM 回合 |
| Plan 2B | Agent 回合、工具目录白名单、确认卡片、免授权、能力 principal、审计 | 管理员可用自然语言执行后台动作 |

## 文件结构

```text
internal/db/migrations/postgres/00071_ops_agent_threads.sql
internal/db/migrations/sqlite/00071_ops_agent_threads.sql
internal/db/ops_threads.go              线程、消息、通道端点仓储
internal/db/ops_threads_test.go         SQLite 聚焦测试
internal/db/store.go                    新增 OpsThreads 字段
internal/db/retention.go                新增线程/消息清理
internal/application/opschat/threads.go 线程应用模型、Repository、ThreadService、ThreadEvent
internal/application/opschat/threads_test.go
internal/composition/ops_thread_repository.go
internal/composition/application_services.go  新增 opsThreads 字段与装配
internal/composition/runtime/server_dependencies.go 注入 OpsThreads
internal/server/application_ports.go    新增 OpsThreadPort
internal/server/ops_thread_handlers.go  线程与通道 DTO/路由
internal/server/ops_thread_handlers_test.go
internal/server/user_event_stream.go    /api/v1/events 增加 ops provider
internal/server/ops_thread_events.go    ops WS provider
api/openapi.yaml                        新增线程与通道接口
frontend/shared/api-contract/generated/schema.ts 生成文件
```

---

### Task 1: 00071 迁移与数据库仓储

**Files:**
- Create: `internal/db/migrations/postgres/00071_ops_agent_threads.sql`
- Create: `internal/db/migrations/sqlite/00071_ops_agent_threads.sql`
- Create: `internal/db/ops_threads.go`
- Modify: `internal/db/store.go`
- Test: `internal/db/ops_threads_test.go`

- [ ] **Step 1: 写失败测试**

`internal/db/ops_threads_test.go`：

```go
package db

import (
	"context"
	"path/filepath"
	"testing"
)

// newOpsThreadTestStore 构造已完成迁移的 SQLite 测试仓储。
func newOpsThreadTestStore(t *testing.T) *OpsThreadStore {
	t.Helper()
	database, dialect, err := Open(context.Background(), filepath.Join(t.TempDir(), "ops-threads.db"))
	if err != nil {
		t.Fatalf("打开测试库失败: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	return &OpsThreadStore{DB: database, Dialect: dialect}
}

// TestOpsThreadGetOrCreateAndAppend 验证同日线程复用、跨日新建与消息摘要推进。
func TestOpsThreadGetOrCreateAndAppend(t *testing.T) {
	store := newOpsThreadTestStore(t)
	ctx := context.Background()
	first, err := store.GetOrCreateThread(ctx, 7, "2026-12-06", 1000)
	if err != nil {
		t.Fatalf("创建今日线程失败: %v", err)
	}
	again, err := store.GetOrCreateThread(ctx, 7, "2026-12-06", 2000)
	if err != nil || again.ID != first.ID {
		t.Fatalf("同日线程应复用: first=%d again=%d err=%v", first.ID, again.ID, err)
	}
	message, updated, err := store.AppendMessage(ctx, OpsThreadMessage{
		ThreadID: first.ID, Actor: "admin", SourceChannel: "web", Direction: "inbound", Content: "你好", Status: "sent",
	}, 3000)
	if err != nil {
		t.Fatalf("追加消息失败: %v", err)
	}
	if message.ID <= 0 || updated.LastMessageAt != 3000 || updated.LastMessagePreview != "你好" {
		t.Fatalf("消息或摘要未推进: message=%+v thread=%+v", message, updated)
	}
	nextDay, err := store.GetOrCreateThread(ctx, 7, "2026-12-07", 4000)
	if err != nil || nextDay.ID == first.ID {
		t.Fatalf("跨日应新建线程: first=%d next=%d err=%v", first.ID, nextDay.ID, err)
	}
}

// TestOpsThreadListMessagesEnforcesOwnership 验证跨用户读取线程时返回不存在。
func TestOpsThreadListMessagesEnforcesOwnership(t *testing.T) {
	store := newOpsThreadTestStore(t)
	ctx := context.Background()
	thread, err := store.GetOrCreateThread(ctx, 7, "2026-12-06", 1000)
	if err != nil {
		t.Fatalf("创建线程失败: %v", err)
	}
	if _, _, err := store.GetThread(ctx, 8, thread.ID); err == nil {
		t.Fatalf("跨用户读取线程应失败")
	}
	if _, err := store.ListMessages(ctx, 8, thread.ID, 0, 20); err == nil {
		t.Fatalf("跨用户读取消息应失败")
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/db -run 'TestOpsThread' -v`

Expected: FAIL，`undefined: OpsThreadStore`。

- [ ] **Step 3: 写迁移与仓储**

`internal/db/migrations/postgres/00071_ops_agent_threads.sql`：

```sql
-- +goose Up
-- 运营 Agent 后台对话：按日线程、线程消息、通道端点、待确认动作与动作审计。
-- 时间列统一 Unix 毫秒；旧 ops_conversations/ops_messages 保留服务 QQ 命令留痕。
CREATE TABLE IF NOT EXISTS ops_threads (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL,
    thread_date TEXT NOT NULL,
    title TEXT NOT NULL DEFAULT '',
    last_message_at BIGINT NOT NULL DEFAULT 0,
    last_message_preview TEXT NOT NULL DEFAULT '',
    created_at BIGINT NOT NULL DEFAULT 0,
    updated_at BIGINT NOT NULL DEFAULT 0,
    UNIQUE(user_id, thread_date)
);
CREATE INDEX IF NOT EXISTS idx_ops_threads_user_recent ON ops_threads(user_id, last_message_at DESC);

CREATE TABLE IF NOT EXISTS ops_thread_messages (
    id BIGSERIAL PRIMARY KEY,
    thread_id BIGINT NOT NULL,
    actor TEXT NOT NULL,
    source_channel TEXT NOT NULL DEFAULT 'web',
    direction TEXT NOT NULL,
    content TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'sent',
    pending_action_id BIGINT NOT NULL DEFAULT 0,
    created_at BIGINT NOT NULL DEFAULT 0,
    FOREIGN KEY(thread_id) REFERENCES ops_threads(id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS idx_ops_thread_messages_thread ON ops_thread_messages(thread_id, id DESC);

CREATE TABLE IF NOT EXISTS ops_channel_endpoints (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL,
    channel TEXT NOT NULL,
    target TEXT NOT NULL DEFAULT '',
    label TEXT NOT NULL DEFAULT '',
    enabled INTEGER NOT NULL DEFAULT 1,
    status TEXT NOT NULL DEFAULT 'unconfigured',
    created_at BIGINT NOT NULL DEFAULT 0,
    updated_at BIGINT NOT NULL DEFAULT 0,
    UNIQUE(user_id, channel, target)
);

CREATE TABLE IF NOT EXISTS ops_pending_actions (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL,
    thread_id BIGINT NOT NULL,
    tool_name TEXT NOT NULL,
    arguments_json TEXT NOT NULL DEFAULT '',
    summary TEXT NOT NULL DEFAULT '',
    risk TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'pending',
    result_summary TEXT NOT NULL DEFAULT '',
    created_at BIGINT NOT NULL DEFAULT 0,
    expires_at BIGINT NOT NULL DEFAULT 0,
    resolved_at BIGINT NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_ops_pending_actions_thread ON ops_pending_actions(user_id, thread_id, status);

CREATE TABLE IF NOT EXISTS ops_action_audit (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL,
    thread_id BIGINT NOT NULL,
    pending_action_id BIGINT NOT NULL DEFAULT 0,
    tool_name TEXT NOT NULL,
    arguments_json TEXT NOT NULL DEFAULT '',
    risk TEXT NOT NULL DEFAULT '',
    decision TEXT NOT NULL DEFAULT '',
    result TEXT NOT NULL DEFAULT '',
    error_kind TEXT NOT NULL DEFAULT '',
    created_at BIGINT NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_ops_action_audit_user ON ops_action_audit(user_id, created_at DESC);

-- +goose Down
DROP INDEX IF EXISTS idx_ops_action_audit_user;
DROP TABLE IF EXISTS ops_action_audit;
DROP INDEX IF EXISTS idx_ops_pending_actions_thread;
DROP TABLE IF EXISTS ops_pending_actions;
DROP TABLE IF EXISTS ops_channel_endpoints;
DROP INDEX IF EXISTS idx_ops_thread_messages_thread;
DROP TABLE IF EXISTS ops_thread_messages;
DROP INDEX IF EXISTS idx_ops_threads_user_recent;
DROP TABLE IF EXISTS ops_threads;
```

`internal/db/migrations/sqlite/00071_ops_agent_threads.sql`：与上面结构相同，只把每个 `BIGSERIAL PRIMARY KEY` 换成 `INTEGER PRIMARY KEY AUTOINCREMENT`，其余列与索引一致；Down 段相同。

`internal/db/ops_threads.go`：

```go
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
	// at 是本次写入使用的 Unix 毫秒时间。
	if at <= 0 {
		at = time.Now().UTC().UnixMilli()
	}
	// insertSQL 是跨方言的幂等插入。
	insertSQL := dialectInsertIgnorePrefix(s.Dialect) + ` INTO ops_threads
		(user_id,thread_date,title,last_message_at,last_message_preview,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?)` + dialectInsertIgnore(s.Dialect, []string{"user_id", "thread_date"})
	if _, err := s.DB.ExecContext(ctx, insertSQL, userID, date, "", 0, "", at, at); err != nil {
		return OpsThread{}, fmt.Errorf("建立运营线程失败: %w", err)
	}
	return s.GetThreadByDate(ctx, userID, date)
}

// GetThreadByDate 按用户与日期读取线程。
func (s *OpsThreadStore) GetThreadByDate(ctx context.Context, userID int64, threadDate string) (OpsThread, error) {
	if s == nil || s.DB == nil {
		return OpsThread{}, errors.New("运营线程存储未初始化")
	}
	// row 是线程查询结果。
	var thread OpsThread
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
	var thread OpsThread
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
	var messageID int64
	if s.Dialect == DialectPostgres {
		if scanErr := tx.QueryRowContext(ctx, insertSQL+" RETURNING id",
			message.ThreadID, message.Actor, message.SourceChannel, message.Direction,
			message.Content, message.Status, message.PendingActionID, at,
		).Scan(&messageID); scanErr != nil {
			return OpsThreadMessage{}, OpsThread{}, fmt.Errorf("写入运营消息失败: %w", scanErr)
		}
	} else {
		result, execErr := tx.ExecContext(ctx, insertSQL,
			message.ThreadID, message.Actor, message.SourceChannel, message.Direction,
			message.Content, message.Status, message.PendingActionID, at,
		)
		if execErr != nil {
			return OpsThreadMessage{}, OpsThread{}, fmt.Errorf("写入运营消息失败: %w", execErr)
		}
		messageID, execErr = result.LastInsertId()
		if execErr != nil {
			return OpsThreadMessage{}, OpsThread{}, execErr
		}
	}
	// preview 是会话摘要使用的截断预览。
	preview := opsPreviewFromContent(message.Content, 60)
	if _, updateErr := tx.ExecContext(ctx, `UPDATE ops_threads SET last_message_at=?,last_message_preview=?,updated_at=? WHERE id=?`,
		at, preview, at, message.ThreadID); updateErr != nil {
		return OpsThreadMessage{}, OpsThread{}, fmt.Errorf("更新运营线程摘要失败: %w", updateErr)
	}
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
	var thread OpsThread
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
	rows, err := s.DB.QueryContext(ctx, `SELECT id,user_id,thread_date,title,last_message_at,last_message_preview,created_at,updated_at
		FROM ops_threads WHERE user_id=? ORDER BY last_message_at DESC,id DESC LIMIT ?`, userID, limit)
	if err != nil {
		return nil, fmt.Errorf("查询运营线程失败: %w", err)
	}
	defer rows.Close()
	threads := make([]OpsThread, 0, limit)
	for rows.Next() {
		var thread OpsThread
		if scanErr := rows.Scan(&thread.ID, &thread.UserID, &thread.ThreadDate, &thread.Title, &thread.LastMessageAt,
			&thread.LastMessagePreview, &thread.CreatedAt, &thread.UpdatedAt); scanErr != nil {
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
	if _, err := s.GetThread(ctx, userID, threadID); err != nil {
		return OpsThreadMessagePage{}, err
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	query := `SELECT id,thread_id,actor,source_channel,direction,content,status,pending_action_id,created_at
		FROM ops_thread_messages WHERE thread_id=?`
	args := []any{threadID}
	if beforeID > 0 {
		query += ` AND id<?`
		args = append(args, beforeID)
	}
	query += ` ORDER BY id DESC LIMIT ?`
	args = append(args, limit+1)
	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return OpsThreadMessagePage{}, fmt.Errorf("查询运营消息失败: %w", err)
	}
	defer rows.Close()
	messages := make([]OpsThreadMessage, 0, limit+1)
	for rows.Next() {
		var message OpsThreadMessage
		if scanErr := rows.Scan(&message.ID, &message.ThreadID, &message.Actor, &message.SourceChannel,
			&message.Direction, &message.Content, &message.Status, &message.PendingActionID, &message.CreatedAt); scanErr != nil {
			return OpsThreadMessagePage{}, scanErr
		}
		messages = append(messages, message)
	}
	if err := rows.Err(); err != nil {
		return OpsThreadMessagePage{}, err
	}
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
	rows, err := s.DB.QueryContext(ctx, `SELECT id,user_id,channel,target,label,enabled,status
		FROM ops_channel_endpoints WHERE user_id=? ORDER BY id`, userID)
	if err != nil {
		return nil, fmt.Errorf("查询运营通道端点失败: %w", err)
	}
	defer rows.Close()
	endpoints := make([]OpsChannelEndpoint, 0)
	for rows.Next() {
		var endpoint OpsChannelEndpoint
		var enabled int
		if scanErr := rows.Scan(&endpoint.ID, &endpoint.UserID, &endpoint.Channel, &endpoint.Target,
			&endpoint.Label, &enabled, &endpoint.Status); scanErr != nil {
			return nil, scanErr
		}
		endpoint.Enabled = enabled != 0
		endpoints = append(endpoints, endpoint)
	}
	return endpoints, rows.Err()
}
```

`internal/db/store.go` 新增字段并在 `NewStore` 初始化：

```go
	// OpsThreads 保存运营 Agent 后台对话的按日线程、消息与通道端点仓储。
	OpsThreads *OpsThreadStore
```

```go
		OpsThreads:        &OpsThreadStore{DB: db, Dialect: dialect},
```

- [ ] **Step 4: 运行测试确认通过**

Run: `go test ./internal/db -run 'TestOpsThread' -count=1`

Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/db/migrations/postgres/00071_ops_agent_threads.sql internal/db/migrations/sqlite/00071_ops_agent_threads.sql internal/db/ops_threads.go internal/db/ops_threads_test.go internal/db/store.go
git commit -m "feat(db): 新增运营 Agent 按日线程与消息仓储"
```

---

### Task 2: 线程应用服务与实时事件

**Files:**
- Create: `internal/application/opschat/threads.go`
- Test: `internal/application/opschat/threads_test.go`

- [ ] **Step 1: 写失败测试**

`internal/application/opschat/threads_test.go`：

```go
package opschat

import (
	"context"
	"errors"
	"testing"
	"time"
)

// fakeThreadRepository 是线程用例测试使用的内存仓储。
type fakeThreadRepository struct {
	threads  []Thread
	messages []ThreadMessage
	nextID   int64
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
	for _, thread := range r.threads {
		if thread.UserID == userID && thread.ThreadDate == date {
			return thread, nil
		}
	}
	r.nextID++
	thread := Thread{ID: r.nextID, UserID: userID, ThreadDate: date, LastMessageAt: at}
	r.threads = append(r.threads, thread)
	return thread, nil
}

// AppendMessage 追加消息并推进线程摘要。
func (r *fakeThreadRepository) AppendMessage(_ context.Context, userID int64, message ThreadMessage, at int64) (ThreadMessage, Thread, error) {
	r.nextID++
	message.ID = r.nextID
	message.CreatedAt = at
	r.messages = append(r.messages, message)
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
	result := make([]Thread, 0)
	for _, thread := range r.threads {
		if thread.UserID == userID {
			result = append(result, thread)
		}
	}
	return result, nil
}

// GetThread 按用户与主键读取线程。
func (r *fakeThreadRepository) GetThread(_ context.Context, userID, threadID int64) (Thread, error) {
	for _, thread := range r.threads {
		if thread.UserID == userID && thread.ID == threadID {
			return thread, nil
		}
	}
	return Thread{}, ErrThreadNotFound
}

// ListMessages 返回线程消息页。
func (r *fakeThreadRepository) ListMessages(_ context.Context, userID, threadID, _ int64, _ int) (ThreadMessagePage, error) {
	if _, err := r.GetThread(context.Background(), userID, threadID); err != nil {
		return ThreadMessagePage{}, err
	}
	result := make([]ThreadMessage, 0)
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
	repository := &fakeThreadRepository{}
	hub := &fakeThreadPublisher{}
	service := NewThreadService(repository, hub)
	service.SetClock(func() time.Time { return time.Date(2026, 12, 6, 10, 0, 0, 0, time.Local) })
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
	if _, _, err := service.SendAdminMessage(context.Background(), 7, "   "); !errors.Is(err, ErrInvalidThreadContent) {
		t.Fatalf("空白内容应拒绝，实际=%v", err)
	}
}

// TestThreadServiceChannelsIncludeWeb 验证 Web 通道始终可用。
func TestThreadServiceChannelsIncludeWeb(t *testing.T) {
	service := NewThreadService(&fakeThreadRepository{}, &fakeThreadPublisher{})
	channels, err := service.Channels(context.Background(), 7)
	if err != nil || len(channels) == 0 || channels[0].Channel != "web" || !channels[0].Available {
		t.Fatalf("Web 通道应始终可用: %+v err=%v", channels, err)
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/application/opschat -run 'TestThreadService' -v`

Expected: FAIL，`undefined: ThreadService`。

- [ ] **Step 3: 写应用服务**

`internal/application/opschat/threads.go`：

```go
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
	// previewThreadRunes 是线程摘要保留的字符数。
	previewThreadRunes = 60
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

// ThreadEvent 是线程实时事件。
type ThreadEvent struct {
	// Type 是事件类型，例如 ops.message。
	Type string
	// ThreadID 是关联线程主键。
	ThreadID int64
	// Message 是关联消息；非消息事件可为空。
	Message *ThreadMessage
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
	return s.repository.ListThreads(ctx, userID, limit)
}

// Messages 读取指定线程的消息页；线程不属于当前用户时返回 ErrThreadNotFound。
func (s *ThreadService) Messages(ctx context.Context, userID, threadID, beforeID int64, limit int) (ThreadMessagePage, error) {
	if s == nil || s.repository == nil || userID <= 0 || threadID <= 0 {
		return ThreadMessagePage{}, ErrThreadNotFound
	}
	if _, err := s.repository.GetThread(ctx, userID, threadID); err != nil {
		return ThreadMessagePage{}, ErrThreadNotFound
	}
	return s.repository.ListMessages(ctx, userID, threadID, beforeID, limit)
}

// SendAdminMessage 向今日线程追加一条管理员消息并发布事件。
func (s *ThreadService) SendAdminMessage(ctx context.Context, userID int64, content string) (ThreadMessage, Thread, error) {
	if s == nil || s.repository == nil || userID <= 0 {
		return ThreadMessage{}, Thread{}, ErrThreadNotFound
	}
	// text 是去除首尾空白后的正文。
	text := strings.TrimSpace(content)
	if text == "" || utf8.RuneCountInString(text) > maxThreadMessageRunes {
		return ThreadMessage{}, Thread{}, ErrInvalidThreadContent
	}
	// now 是本次写入时刻；线程日期使用服务器本地日期。
	now := s.now()
	at := now.UnixMilli()
	thread, err := s.repository.GetOrCreateThread(ctx, userID, now.Format("2006-01-02"), at)
	if err != nil {
		return ThreadMessage{}, Thread{}, err
	}
	message, updated, err := s.repository.AppendMessage(ctx, userID, ThreadMessage{
		ThreadID: thread.ID, Actor: "admin", SourceChannel: "web", Direction: "inbound", Content: text, Status: "sent",
	}, at)
	if err != nil {
		return ThreadMessage{}, Thread{}, err
	}
	if s.publisher != nil {
		s.publisher.Publish(userID, ThreadEvent{Type: "ops.message", ThreadID: thread.ID, Message: &message})
	}
	return message, updated, nil
}

// Channels 返回通道选择器状态；Web 始终可用，外部通道按端点状态展示。
func (s *ThreadService) Channels(ctx context.Context, userID int64) ([]ChannelStatus, error) {
	if s == nil || s.repository == nil || userID <= 0 {
		return nil, ErrThreadNotFound
	}
	statuses := []ChannelStatus{{Channel: "web", Label: "Web（内置）", Available: true, Status: "ready"}}
	endpoints, err := s.repository.ListChannelEndpoints(ctx, userID)
	if err != nil {
		return nil, err
	}
	for _, endpoint := range endpoints {
		statuses = append(statuses, ChannelStatus{
			Channel: endpoint.Channel, Label: endpoint.Label, Available: endpoint.Enabled && endpoint.Status == "ready", Status: endpoint.Status,
		})
	}
	return statuses, nil
}
```

- [ ] **Step 4: 运行测试确认通过**

Run: `go test ./internal/application/opschat -run 'TestThreadService' -count=1`

Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/application/opschat/threads.go internal/application/opschat/threads_test.go
git commit -m "feat(opschat): 新增按日线程应用服务"
```

---

### Task 3: 组合层接线与实时 Hub

**Files:**
- Create: `internal/composition/ops_thread_repository.go`
- Modify: `internal/composition/application_services.go`
- Modify: `internal/composition/runtime/server_dependencies.go`
- Modify: `internal/server/application_ports.go`

- [ ] **Step 1: 写仓储适配器**

`internal/composition/ops_thread_repository.go`：

```go
// ops_thread_repository.go 把数据库线程仓储适配为运营线程应用端口。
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
	thread, err := r.store.GetOrCreateThread(ctx, userID, date, at)
	if err != nil {
		return opschatapp.Thread{}, threadRepositoryError(err)
	}
	return opsThreadFromDatabase(thread), nil
}

// AppendMessage 追加消息并返回更新后的线程。
func (r opsThreadRepository) AppendMessage(ctx context.Context, userID int64, message opschatapp.ThreadMessage, at int64) (opschatapp.ThreadMessage, opschatapp.Thread, error) {
	if _, err := r.store.GetThread(ctx, userID, message.ThreadID); err != nil {
		return opschatapp.ThreadMessage{}, opschatapp.Thread{}, threadRepositoryError(err)
	}
	stored, thread, err := r.store.AppendMessage(ctx, opsThreadMessageToDatabase(message), at)
	if err != nil {
		return opschatapp.ThreadMessage{}, opschatapp.Thread{}, threadRepositoryError(err)
	}
	return opsThreadMessageFromDatabase(stored), opsThreadFromDatabase(thread), nil
}

// ListThreads 返回用户线程列表。
func (r opsThreadRepository) ListThreads(ctx context.Context, userID int64, limit int) ([]opschatapp.Thread, error) {
	rows, err := r.store.ListThreads(ctx, userID, limit)
	if err != nil {
		return nil, threadRepositoryError(err)
	}
	result := make([]opschatapp.Thread, 0, len(rows))
	for _, row := range rows {
		result = append(result, opsThreadFromDatabase(row))
	}
	return result, nil
}

// GetThread 读取线程。
func (r opsThreadRepository) GetThread(ctx context.Context, userID, threadID int64) (opschatapp.Thread, error) {
	thread, err := r.store.GetThread(ctx, userID, threadID)
	if err != nil {
		return opschatapp.Thread{}, threadRepositoryError(err)
	}
	return opsThreadFromDatabase(thread), nil
}

// ListMessages 读取线程消息页。
func (r opsThreadRepository) ListMessages(ctx context.Context, userID, threadID, beforeID int64, limit int) (opschatapp.ThreadMessagePage, error) {
	page, err := r.store.ListMessages(ctx, userID, threadID, beforeID, limit)
	if err != nil {
		return opschatapp.ThreadMessagePage{}, threadRepositoryError(err)
	}
	result := opschatapp.ThreadMessagePage{HasMore: page.HasMore, Messages: make([]opschatapp.ThreadMessage, 0, len(page.Messages))}
	for _, message := range page.Messages {
		result.Messages = append(result.Messages, opsThreadMessageFromDatabase(message))
	}
	return result, nil
}

// ListChannelEndpoints 返回外部通道端点。
func (r opsThreadRepository) ListChannelEndpoints(ctx context.Context, userID int64) ([]opschatapp.ChannelEndpoint, error) {
	rows, err := r.store.ListChannelEndpoints(ctx, userID)
	if err != nil {
		return nil, err
	}
	result := make([]opschatapp.ChannelEndpoint, 0, len(rows))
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
```

- [ ] **Step 2: 扩展组合服务**

在 `internal/composition/application_services.go` 做以下修改：

```go
import "xianyu-go/internal/realtime"
```

在 `Services` 结构体加入：

```go
	// opsThreads 是运营后台按日线程应用服务。
	opsThreads *opschatapp.ThreadService
	// opsThreadEvents 是运营线程实时事件 Hub。
	opsThreadEvents *realtime.Hub[opschatapp.ThreadEvent]
```

在 `TransportPorts` 结构体加入：

```go
	// OpsThreads 是运营后台线程应用端口。
	OpsThreads *opschatapp.ThreadService
	// OpsThreadEvents 是运营线程实时事件 Hub。
	OpsThreadEvents *realtime.Hub[opschatapp.ThreadEvent]
```

在 `TransportPorts()` 返回值加入：

```go
		OpsThreads:      services.opsThreads,
		OpsThreadEvents: services.opsThreadEvents,
```

在 `Dependencies` 结构体加入：

```go
	// OpsThreads 是运营后台线程仓储；nil 表示该部署不提供后台对话。
	OpsThreads *db.OpsThreadStore
```

在 `New` 的 `services := &Services{...}` 之前加入：

```go
	// opsThreadEvents 是运营线程实时事件 Hub，供 WS provider 订阅。
	opsThreadEvents := realtime.NewHub[opschatapp.ThreadEvent]()
	// opsThreadsService 是运营后台线程应用服务；仓储缺失时保持 nil。
	opsThreadsService := buildOpsThreadService(dependencies, opsThreadEvents)
```

在 `services := &Services{...}` 中加入：

```go
		opsThreads:      opsThreadsService,
		opsThreadEvents: opsThreadEvents,
```

新增构造函数：

```go
// buildOpsThreadService 装配运营后台线程应用服务；仓储缺失时返回 nil。
func buildOpsThreadService(dependencies Dependencies, publisher opschatapp.ThreadPublisher) *opschatapp.ThreadService {
	repository := newOpsThreadRepository(dependencies.OpsThreads)
	if repository == nil {
		return nil
	}
	return opschatapp.NewThreadService(repository, publisher)
}
```

- [ ] **Step 3: 注入 Server**

在 `internal/composition/runtime/runtime.go` 构造 `composition.Dependencies` 的位置（与 `OpsChat:` 同一行附近）加入：

```go
		OpsThreads: infrastructure.Store.OpsThreads,
```

在 `internal/composition/runtime/server_dependencies.go` 的 `NewApplicationPorts` 调用中加入：

```go
			OpsThreads: ports.OpsThreads,
			OpsThreadEvents: ports.OpsThreadEvents,
```

在 `internal/server/application_ports.go` 加入端口：

```go
// OpsThreadPort 定义运营后台线程接口消费的最小用例能力。
type OpsThreadPort interface {
	// Threads 返回当前用户最近线程。
	Threads(ctx context.Context, userID int64, limit int) ([]opschatapp.Thread, error)
	// Messages 读取线程消息页。
	Messages(ctx context.Context, userID, threadID, beforeID int64, limit int) (opschatapp.ThreadMessagePage, error)
	// SendAdminMessage 向今日线程发送管理员消息。
	SendAdminMessage(ctx context.Context, userID int64, content string) (opschatapp.ThreadMessage, opschatapp.Thread, error)
	// Channels 返回通道选择器状态。
	Channels(ctx context.Context, userID int64) ([]opschatapp.ChannelStatus, error)
}
```

在 `ApplicationPortsInput` 与 `ApplicationPorts` 中加入字段，并在 `NewApplicationPorts` 中赋值：

```go
	// OpsThreads 是运营后台线程应用端口。
	OpsThreads OpsThreadPort
	// OpsThreadEvents 是运营线程实时事件 Hub。
	OpsThreadEvents *realtime.Hub[opschatapp.ThreadEvent]
```

```go
		opsThreads:      input.OpsThreads,
		opsThreadEvents: input.OpsThreadEvents,
```

同时在 `application_ports.go` 的 import 中增加：

```go
	"xianyu-go/internal/realtime"
```

在 `Server` 访问器加入：

```go
// opsThreadApplication 返回运营后台线程用例。
func (server *Server) opsThreadApplication() OpsThreadPort {
	return server.applicationServiceSet().opsThreads
}

// opsThreadEvents 返回运营线程实时事件 Hub；未装配时返回 nil。
func (server *Server) opsThreadEvents() *realtime.Hub[opschatapp.ThreadEvent] {
	return server.applicationServiceSet().opsThreadEvents
}
```

- [ ] **Step 4: 运行编译与相关测试**

Run:

```bash
go build ./...
go test ./internal/composition/... ./internal/server -run 'TestOps' -count=1
```

Expected: PASS；若 `server_dependencies.go` 的测试替身缺少字段，按编译错误补 `OpsThreads` 字段。

- [ ] **Step 5: 提交**

```bash
git add internal/composition/ops_thread_repository.go internal/composition/application_services.go internal/composition/runtime/server_dependencies.go internal/server/application_ports.go
git commit -m "feat(composition): 接线运营后台线程服务与实时 Hub"
```

---

### Task 4: 后台线程 HTTP 接口

**Files:**
- Create: `internal/server/ops_thread_handlers.go`
- Test: `internal/server/ops_thread_handlers_test.go`
- Modify: `internal/server/ops_agent_handlers.go`（挂载管理员子组）
- Modify: `internal/server/server_test.go`（测试组合补 `OpsThreads`）

- [ ] **Step 1: 写失败测试**

`internal/server/ops_thread_handlers_test.go` 使用现有 `newTestServerWithChat` 或最小 stub router。核心断言：

```go
package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	opschatapp "xianyu-go/internal/application/opschat"
)

// opsThreadPortStub 是线程接口测试替身。
type opsThreadPortStub struct {
	threads  []opschatapp.Thread
	messages opschatapp.ThreadMessagePage
	sent     opschatapp.ThreadMessage
	thread   opschatapp.Thread
	err      error
}

// Threads 返回预置线程。
func (s opsThreadPortStub) Threads(context.Context, int64, int) ([]opschatapp.Thread, error) {
	return s.threads, s.err
}

// Messages 返回预置消息页。
func (s opsThreadPortStub) Messages(context.Context, int64, int64, int64, int) (opschatapp.ThreadMessagePage, error) {
	return s.messages, s.err
}

// SendAdminMessage 返回预置发送结果。
func (s opsThreadPortStub) SendAdminMessage(context.Context, int64, string) (opschatapp.ThreadMessage, opschatapp.Thread, error) {
	return s.sent, s.thread, s.err
}

// Channels 返回预置通道。
func (s opsThreadPortStub) Channels(context.Context, int64) ([]opschatapp.ChannelStatus, error) {
	return []opschatapp.ChannelStatus{{Channel: "web", Label: "Web（内置）", Available: true, Status: "ready"}}, s.err
}

// TestOpsThreadRoutesRequireAdmin 验证线程接口对普通用户返回 403，管理员可读线程列表。
func TestOpsThreadRoutesRequireAdmin(t *testing.T) {
	srv, store, cleanup := newTestServer(t)
	defer cleanup()
	handler := srv.Router()
	if _, err := store.Users.Create(context.Background(), "opsuser", "ops@example.com", "pw"); err != nil {
		t.Fatalf("创建普通用户失败: %v", err)
	}
	nonAdminCookie := loginAsHelper(t, handler, "opsuser", "pw")
	nonAdmin := httptest.NewRequest(http.MethodGet, "/api/v1/agent/ops/threads", nil)
	nonAdmin.AddCookie(nonAdminCookie)
	nonAdminRecorder := httptest.NewRecorder()
	handler.ServeHTTP(nonAdminRecorder, nonAdmin)
	if nonAdminRecorder.Code != http.StatusForbidden {
		t.Fatalf("普通用户访问运营线程应 403，got %d body=%s", nonAdminRecorder.Code, nonAdminRecorder.Body.String())
	}
	adminCookie := loginHelper(t, handler)
	admin := httptest.NewRequest(http.MethodGet, "/api/v1/agent/ops/threads", nil)
	admin.AddCookie(adminCookie)
	adminRecorder := httptest.NewRecorder()
	handler.ServeHTTP(adminRecorder, admin)
	if adminRecorder.Code != http.StatusOK {
		t.Fatalf("管理员读取运营线程应 200，got %d body=%s", adminRecorder.Code, adminRecorder.Body.String())
	}
}
```

> 前置：`newTestServer` 的 `composition.Dependencies` 需要补 `OpsThreads: store.OpsThreads`，否则线程端口为 nil、管理员请求会 500。`opsThreadPortStub` 仅用于后续错误映射测试，可保留。

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/server -run 'TestOpsThread' -v`

Expected: FAIL，路由 404 或 `undefined`。

- [ ] **Step 3: 写处理器**

`internal/server/ops_thread_handlers.go`：

```go
// ops_thread_handlers.go 提供运营 Agent 后台线程的管理员 HTTP 接口。
//
// 处理器只做参数解析、应用用例调用与错误映射；线程归属、内容校验与实时推送在下层。
package server

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	opschatapp "xianyu-go/internal/application/opschat"
	"xianyu-go/internal/auth"
)

// opsThreadDTO 是运营线程响应 DTO。
type opsThreadDTO struct {
	// ID 是线程主键。
	ID int64 `json:"id"`
	// ThreadDate 是线程日期。
	ThreadDate string `json:"thread_date"`
	// Title 是线程标题。
	Title string `json:"title"`
	// LastMessageAt 是最近消息 Unix 毫秒时间。
	LastMessageAt int64 `json:"last_message_at"`
	// LastMessagePreview 是最近消息预览。
	LastMessagePreview string `json:"last_message_preview"`
}

// opsThreadMessageDTO 是线程消息响应 DTO。
type opsThreadMessageDTO struct {
	// ID 是消息主键。
	ID int64 `json:"id"`
	// ThreadID 是所属线程主键。
	ThreadID int64 `json:"thread_id"`
	// Actor 是发言方。
	Actor string `json:"actor"`
	// SourceChannel 是来源通道。
	SourceChannel string `json:"source_channel"`
	// Direction 是消息方向。
	Direction string `json:"direction"`
	// Content 是消息正文。
	Content string `json:"content"`
	// Status 是消息状态。
	Status string `json:"status"`
	// PendingActionID 是关联待确认动作主键。
	PendingActionID int64 `json:"pending_action_id"`
	// CreatedAt 是消息时间 Unix 毫秒。
	CreatedAt int64 `json:"created_at"`
}

// opsThreadListResponse 是线程列表响应。
type opsThreadListResponse struct {
	// Threads 是线程列表。
	Threads []opsThreadDTO `json:"threads"`
}

// opsThreadMessageListResponse 是线程消息分页响应。
type opsThreadMessageListResponse struct {
	// Messages 是按时间正序的消息。
	Messages []opsThreadMessageDTO `json:"messages"`
	// HasMore 表示是否还有更早消息。
	HasMore bool `json:"has_more"`
}

// opsThreadSendRequest 是发送请求。
type opsThreadSendRequest struct {
	// Content 是纯文本正文。
	Content string `json:"content"`
}

// opsThreadSendResponse 是发送成功响应。
type opsThreadSendResponse struct {
	// Message 是已落库消息。
	Message opsThreadMessageDTO `json:"message"`
	// Thread 是更新后的线程。
	Thread opsThreadDTO `json:"thread"`
}

// opsChannelDTO 是通道状态响应。
type opsChannelDTO struct {
	// Channel 是通道标识。
	Channel string `json:"channel"`
	// Label 是展示名称。
	Label string `json:"label"`
	// Available 表示是否可用。
	Available bool `json:"available"`
	// Status 是 ready、unconfigured 或 error。
	Status string `json:"status"`
}

// opsChannelListResponse 是通道列表响应。
type opsChannelListResponse struct {
	// Channels 是通道状态列表。
	Channels []opsChannelDTO `json:"channels"`
}

// mountVersionedOpsThreadRoutes 挂载管理员线程接口；与旧 QQ 会话接口分开，后者保持兼容。
func (s *Server) mountVersionedOpsThreadRoutes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(s.Auth.Middleware)
		r.Use(auth.RequireAuth)
		r.Use(auth.RequireAdmin)
		r.Get("/api/v1/agent/ops/threads", s.opsThreads)
		r.Get("/api/v1/agent/ops/threads/{id}/messages", s.opsThreadMessages)
		r.Post("/api/v1/agent/ops/threads/today/messages", s.sendOpsThreadMessage)
		r.Get("/api/v1/agent/ops/channels", s.opsChannels)
	})
}

// opsThreads 返回当前管理员最近线程。
func (s *Server) opsThreads(w http.ResponseWriter, r *http.Request) {
	sess := auth.SessionFromContext(r.Context())
	limit := parsePositiveInt(r.URL.Query().Get("limit"), 30)
	threads, err := s.opsThreadApplication().Threads(r.Context(), sess.UserID, limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取运营线程失败")
		return
	}
	response := opsThreadListResponse{Threads: make([]opsThreadDTO, 0, len(threads))}
	for _, thread := range threads {
		response.Threads = append(response.Threads, newOpsThreadDTO(thread))
	}
	writeJSON(w, http.StatusOK, response)
}

// opsThreadMessages 返回指定线程消息页。
func (s *Server) opsThreadMessages(w http.ResponseWriter, r *http.Request) {
	sess := auth.SessionFromContext(r.Context())
	threadID, parseErr := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if parseErr != nil || threadID <= 0 {
		writeErr(w, http.StatusBadRequest, "运营线程标识无效")
		return
	}
	beforeID, _ := strconv.ParseInt(r.URL.Query().Get("before_id"), 10, 64)
	limit := parsePositiveInt(r.URL.Query().Get("limit"), 50)
	page, err := s.opsThreadApplication().Messages(r.Context(), sess.UserID, threadID, beforeID, limit)
	if err != nil {
		writeOpsThreadError(w, err, "读取运营线程消息失败")
		return
	}
	response := opsThreadMessageListResponse{Messages: make([]opsThreadMessageDTO, 0, len(page.Messages)), HasMore: page.HasMore}
	for _, message := range page.Messages {
		response.Messages = append(response.Messages, newOpsThreadMessageDTO(message))
	}
	writeJSON(w, http.StatusOK, response)
}

// sendOpsThreadMessage 向今日线程发送一条管理员消息。
func (s *Server) sendOpsThreadMessage(w http.ResponseWriter, r *http.Request) {
	sess := auth.SessionFromContext(r.Context())
	var payload opsThreadSendRequest
	if err := decodeJSON(r, &payload); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	message, thread, err := s.opsThreadApplication().SendAdminMessage(r.Context(), sess.UserID, payload.Content)
	if err != nil {
		writeOpsThreadError(w, err, "运营消息发送失败")
		return
	}
	writeJSON(w, http.StatusCreated, opsThreadSendResponse{Message: newOpsThreadMessageDTO(message), Thread: newOpsThreadDTO(thread)})
}

// opsChannels 返回通道选择器状态。
func (s *Server) opsChannels(w http.ResponseWriter, r *http.Request) {
	sess := auth.SessionFromContext(r.Context())
	channels, err := s.opsThreadApplication().Channels(r.Context(), sess.UserID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取运营通道失败")
		return
	}
	response := opsChannelListResponse{Channels: make([]opsChannelDTO, 0, len(channels))}
	for _, channel := range channels {
		response.Channels = append(response.Channels, opsChannelDTO{
			Channel: channel.Channel, Label: channel.Label, Available: channel.Available, Status: channel.Status,
		})
	}
	writeJSON(w, http.StatusOK, response)
}

// writeOpsThreadError 把线程应用错误映射为统一 HTTP 响应。
func writeOpsThreadError(w http.ResponseWriter, err error, fallback string) {
	switch {
	case errors.Is(err, opschatapp.ErrInvalidThreadContent):
		writeErr(w, http.StatusBadRequest, "消息内容为空或超过 4000 字符")
	case errors.Is(err, opschatapp.ErrThreadNotFound):
		writeErr(w, http.StatusNotFound, "运营线程不存在")
	default:
		writeErr(w, http.StatusInternalServerError, fallback)
	}
}

// newOpsThreadDTO 把应用线程转换为 DTO。
func newOpsThreadDTO(thread opschatapp.Thread) opsThreadDTO {
	return opsThreadDTO{ID: thread.ID, ThreadDate: thread.ThreadDate, Title: thread.Title,
		LastMessageAt: thread.LastMessageAt, LastMessagePreview: thread.LastMessagePreview}
}

// newOpsThreadMessageDTO 把应用消息转换为 DTO。
func newOpsThreadMessageDTO(message opschatapp.ThreadMessage) opsThreadMessageDTO {
	return opsThreadMessageDTO{ID: message.ID, ThreadID: message.ThreadID, Actor: message.Actor,
		SourceChannel: message.SourceChannel, Direction: message.Direction, Content: message.Content,
		Status: message.Status, PendingActionID: message.PendingActionID, CreatedAt: message.CreatedAt}
}
```

在 `mountVersionedOpsAgentRoutes` 函数末尾、现有 `r.Group(...)` 闭包之外调用：

```go
	// 后台线程接口需要管理员身份，单独成组，避免改变旧 QQ 会话接口的登录用户语义。
	s.mountVersionedOpsThreadRoutes(r)
```

- [ ] **Step 4: 运行测试确认通过**

Run: `go test ./internal/server -run 'TestOpsThread|TestOpsAgent' -count=1`

Expected: PASS；旧运营接口测试不受影响。

- [ ] **Step 5: 提交**

```bash
git add internal/server/ops_thread_handlers.go internal/server/ops_thread_handlers_test.go internal/server/ops_agent_handlers.go
git commit -m "feat(api): 新增运营后台线程与通道接口"
```

---

### Task 5: ops 实时事件 provider

**Files:**
- Create: `internal/server/ops_thread_events.go`
- Modify: `internal/server/user_event_stream.go`（`userEventStream` 增加 ops provider）
- Test: `internal/server/ops_thread_events_test.go`

- [ ] **Step 1: 写失败测试**

```go
package server

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	opschatapp "xianyu-go/internal/application/opschat"
	"xianyu-go/internal/realtime"
)

// TestOpsThreadEventProviderEncodesMessages 验证线程事件被编码为 ops.message 帧。
func TestOpsThreadEventProviderEncodesMessages(t *testing.T) {
	hub := realtime.NewHub[opschatapp.ThreadEvent]()
	defer hub.Close()
	provider := opsThreadEventProvider{hub: hub}
	frames, stop, err := provider.Subscribe(context.Background(), 7)
	if err != nil {
		t.Fatalf("订阅失败: %v", err)
	}
	defer stop()
	message := opschatapp.ThreadMessage{ID: 9, ThreadID: 3, Actor: "admin", Content: "你好"}
	hub.Publish(7, opschatapp.ThreadEvent{Type: "ops.message", ThreadID: 3, Message: &message})
	select {
	case frame := <-frames:
		var decoded map[string]any
		if err := json.Unmarshal(frame, &decoded); err != nil || decoded["type"] != "ops.message" {
			t.Fatalf("帧编码错误: %s err=%v", frame, err)
		}
	case <-time.After(time.Second):
		t.Fatalf("未收到线程事件帧")
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/server -run TestOpsThreadEventProvider -v`

Expected: FAIL，`undefined: opsThreadEventProvider`。

- [ ] **Step 3: 写 provider 与接线**

`internal/server/ops_thread_events.go`：

```go
// ops_thread_events.go 把运营线程实时事件编码为统一 WS 帧。
package server

import (
	"context"
	"encoding/json"
	"errors"
	"sync"

	opschatapp "xianyu-go/internal/application/opschat"
	"xianyu-go/internal/realtime"
)

// opsThreadEventProvider 是运营线程事件到统一 WS 帧的适配器。
type opsThreadEventProvider struct {
	// hub 是运营线程实时事件 Hub；nil 表示该部署未启用。
	hub *realtime.Hub[opschatapp.ThreadEvent]
}

// 编译期断言：运营线程事件适配器满足统一 WS provider 契约。
var _ userEventProvider = opsThreadEventProvider{}

// Subscribe 订阅当前用户的线程事件并逐帧编码；取消函数等待转发协程退出。
func (p opsThreadEventProvider) Subscribe(ctx context.Context, userID int64) (<-chan json.RawMessage, func(), error) {
	if p.hub == nil {
		return nil, nil, errors.New("运营线程事件未启用")
	}
	events, unsubscribe, err := p.hub.Subscribe(userID)
	if err != nil {
		return nil, nil, err
	}
	forwardCtx, cancelForward := context.WithCancel(ctx)
	output := make(chan json.RawMessage, 128)
	done := make(chan struct{})
	var once sync.Once
	stop := func() {
		once.Do(func() {
			cancelForward()
			unsubscribe()
		})
		<-done
	}
	go func() {
		defer close(done)
		defer close(output)
		for {
			select {
			case <-forwardCtx.Done():
				return
			case event, ok := <-events:
				if !ok {
					return
				}
				encoded, marshalErr := json.Marshal(newOpsThreadEventFrame(event))
				if marshalErr != nil {
					continue
				}
				select {
				case output <- encoded:
				case <-forwardCtx.Done():
					return
				}
			}
		}
	}()
	return output, stop, nil
}

// newOpsThreadEventFrame 构造统一 WS 的运营事件帧。
func newOpsThreadEventFrame(event opschatapp.ThreadEvent) map[string]any {
	frame := map[string]any{"type": event.Type, "thread_id": event.ThreadID}
	if event.Message != nil {
		frame["message"] = newOpsThreadMessageDTO(*event.Message)
	}
	return frame
}
```

修改 `internal/server/user_event_stream.go` 中的 `userEventStream`：

```go
func (s *Server) userEventStream(w http.ResponseWriter, r *http.Request) {
	providers := []userEventProvider{s.chatEventProvider()}
	if hub := s.opsThreadEvents(); hub != nil {
		providers = append(providers, opsThreadEventProvider{hub: hub})
	}
	s.serveUserEventStream(w, r, providers...)
}
```

`opsThreadEvents()` 访问器已在 Task 3 加入；Hub 为 nil 时只保留聊天 provider，不能让统一端点整体失败。

- [ ] **Step 4: 运行测试确认通过**

Run:

```bash
go test ./internal/server -run 'TestOpsThreadEventProvider|TestUserEventStream' -count=1
```

Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/server/ops_thread_events.go internal/server/user_event_stream.go internal/server/ops_thread_events_test.go
git commit -m "feat(ws): 新增运营线程实时事件帧"
```

---

### Task 6: OpenAPI 与契约测试

**Files:**
- Modify: `api/openapi.yaml`
- Modify: `frontend/shared/api-contract/generated/schema.ts`（生成）
- Test: `internal/server/openapi_route_contract_test.go`（既有）

- [ ] **Step 1: 写 OpenAPI**

在 `api/openapi.yaml` 的 ops 旧接口附近新增：

```yaml
  "/api/v1/agent/ops/threads":
    get:
      operationId: getApiV1AgentOpsThreads
      summary: getApiV1AgentOpsThreads
      security: [{cookieAuth: []}]
      parameters:
        - name: limit
          in: query
          schema: {type: integer, minimum: 1, maximum: 100}
      responses:
        '200':
          description: 运营线程列表
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/OpsThreadListResponse'
        '401':
          description: 统一错误响应
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/ErrorResponse'
        '403':
          description: 统一错误响应
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/ErrorResponse'
  "/api/v1/agent/ops/threads/{id}/messages":
    get:
      operationId: getApiV1AgentOpsThreadMessages
      summary: getApiV1AgentOpsThreadMessages
      security: [{cookieAuth: []}]
      parameters:
        - name: id
          in: path
          required: true
          schema: {type: integer, format: int64}
        - name: before_id
          in: query
          schema: {type: integer, format: int64}
        - name: limit
          in: query
          schema: {type: integer, minimum: 1, maximum: 200}
      responses:
        '200':
          description: 线程消息页
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/OpsThreadMessageListResponse'
        '400':
          description: 统一错误响应
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/ErrorResponse'
        '401':
          description: 统一错误响应
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/ErrorResponse'
        '404':
          description: 统一错误响应
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/ErrorResponse'
  "/api/v1/agent/ops/threads/today/messages":
    post:
      operationId: postApiV1AgentOpsTodayMessages
      summary: postApiV1AgentOpsTodayMessages
      security: [{cookieAuth: []}]
      requestBody:
        required: true
        content:
          application/json:
            schema:
              $ref: '#/components/schemas/OpsThreadSendRequest'
      responses:
        '201':
          description: 已发送
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/OpsThreadSendResponse'
        '400':
          description: 统一错误响应
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/ErrorResponse'
        '401':
          description: 统一错误响应
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/ErrorResponse'
        '403':
          description: 统一错误响应
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/ErrorResponse'
  "/api/v1/agent/ops/channels":
    get:
      operationId: getApiV1AgentOpsChannels
      summary: getApiV1AgentOpsChannels
      security: [{cookieAuth: []}]
      responses:
        '200':
          description: 通道状态列表
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/OpsChannelListResponse'
        '401':
          description: 统一错误响应
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/ErrorResponse'
        '403':
          description: 统一错误响应
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/ErrorResponse'
```

在 `components.schemas` 增加：

```yaml
    OpsThread:
      type: object
      required: [id, thread_date, title, last_message_at, last_message_preview]
      properties:
        id: {type: integer, format: int64}
        thread_date: {type: string}
        title: {type: string}
        last_message_at: {type: integer, format: int64}
        last_message_preview: {type: string}
    OpsThreadListResponse:
      type: object
      required: [threads]
      properties:
        threads:
          type: array
          items: {$ref: '#/components/schemas/OpsThread'}
    OpsThreadMessage:
      type: object
      required: [id, thread_id, actor, source_channel, direction, content, status, pending_action_id, created_at]
      properties:
        id: {type: integer, format: int64}
        thread_id: {type: integer, format: int64}
        actor: {type: string}
        source_channel: {type: string}
        direction: {type: string}
        content: {type: string}
        status: {type: string}
        pending_action_id: {type: integer, format: int64}
        created_at: {type: integer, format: int64}
    OpsThreadMessageListResponse:
      type: object
      required: [messages, has_more]
      properties:
        messages:
          type: array
          items: {$ref: '#/components/schemas/OpsThreadMessage'}
        has_more: {type: boolean}
    OpsThreadSendRequest:
      type: object
      required: [content]
      properties:
        content: {type: string, minLength: 1, maxLength: 4000}
    OpsThreadSendResponse:
      type: object
      required: [message, thread]
      properties:
        message: {$ref: '#/components/schemas/OpsThreadMessage'}
        thread: {$ref: '#/components/schemas/OpsThread'}
    OpsChannel:
      type: object
      required: [channel, label, available, status]
      properties:
        channel: {type: string}
        label: {type: string}
        available: {type: boolean}
        status: {type: string}
    OpsChannelListResponse:
      type: object
      required: [channels]
      properties:
        channels:
          type: array
          items: {$ref: '#/components/schemas/OpsChannel'}
```

- [ ] **Step 2: 生成与契约检查**

Run:

```bash
npm --prefix frontend run api:generate
npm --prefix frontend run api:check
go test ./internal/server -run 'TestOpenAPIRoutesMatchRouter|TestOpenAPISuccessContractCoverage' -count=1
```

Expected: 生成文件更新、契约检查通过。若成功契约覆盖测试要求新增 operation 的响应断言，按现有 `TestOpsAgentRealServerFlow` 模式补一个 `TestOpsThreadRealServerFlow` 并登记到 `openapi_response_contract_test.go` 的测试列表。

- [ ] **Step 3: 提交**

```bash
git add api/openapi.yaml frontend/shared/api-contract/generated/schema.ts internal/server/openapi_response_contract_test.go
git commit -m "feat(api): 登记运营后台线程 OpenAPI 契约"
```

---

### Task 7: 保留清理、全量门禁与 SDD

**Files:**
- Modify: `internal/db/retention.go`
- Test: `internal/db/retention_test.go`（既有）
- Modify: `docs/SDD.md`

- [ ] **Step 1: 扩展保留清理**

在 `RetentionReport` 增加：

```go
	// OpsThreadMessages 是本次删除的超期运营线程消息行数。
	OpsThreadMessages int64
	// OpsThreads 是本次删除的无消息超期运营线程行数。
	OpsThreads int64
```

在 `Total()` 中加入两项。

在 `CleanupRetention` 的运营 QQ 清理之后加入：

```go
	// 运营后台线程消息按毫秒列删除；先删消息再删空线程。
	threadMessages, err := s.deleteBefore(ctx, `DELETE FROM ops_thread_messages WHERE created_at < ?`, cutoffMillis)
	if err != nil {
		return report, err
	}
	report.OpsThreadMessages = threadMessages
	threadsDeleted, err := s.deleteBefore(ctx, `DELETE FROM ops_threads
 WHERE last_message_at > 0 AND last_message_at < ?
   AND NOT EXISTS (SELECT 1 FROM ops_thread_messages m
                    WHERE m.thread_id = ops_threads.id)`, cutoffMillis)
	if err != nil {
		return report, err
	}
	report.OpsThreads = threadsDeleted
```

- [ ] **Step 2: 运行门禁**

```bash
bash scripts/guard-local-dev-env.sh
go vet ./...
go test ./... -count=1
go run ./tools/architecturecheck
go run ./tools/commentlint -mode check -root .
npm --prefix frontend run api:check
```

Expected: 全部通过。若失败，先判断是否由本计划引起；是则最小修复，否则记录既有失败。

- [ ] **Step 3: 更新 SDD**

在 `docs/SDD.md` 的「索引：方案与设计文档」表中追加本计划，并把原设计文档状态改为「方案态（Plan 2A 工作树执行中/完成）」。

- [ ] **Step 4: 提交**

```bash
git add internal/db/retention.go internal/db/retention_test.go docs/SDD.md
git commit -m "chore(db): 运营线程纳入保留清理"
```

---

## 自审清单

- [ ] 规格 5 节的数据模型五张表全部落地；旧 QQ 表未改。
- [ ] 规格 6.1/6.4/6.5 的按日线程、通道状态、实时事件有对应任务。
- [ ] 规格 6.2/6.3 的 Agent 回合、确认卡片、免授权**不在本计划**，明确留给 Plan 2B。
- [ ] 所有新接口在 OpenAPI 登记并有真实路由测试。
- [ ] 线程接口使用 `RequireAdmin`；旧 QQ 会话接口保持 `RequireAuth` 兼容。
- [ ] 无 TBD/TODO；每个代码步骤有可执行代码或明确机械替换规则。
- [ ] 类型一致性：`ThreadService`、`ThreadRepository`、`ThreadEvent`、`OpsThreadPort` 在 Task 2-6 中签名一致。

## 后续计划

- **Plan 2B**：Agent 回合、工具白名单、确认卡片、免授权、能力 principal、审计。
- **Plan 3**：`frontend/shared/chat`、`frontend/shared/realtime`、`features/ops-agent`、e2e。
