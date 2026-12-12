package db

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// KnowledgeEntry 是知识库条目的持久化模型。
type KnowledgeEntry struct {
	// ID 是条目主键。
	ID int64
	// UserID 是条目归属用户。
	UserID int64
	// Scope 是作用域：global / account / product。
	Scope string
	// ScopeID 是作用域标识：account 为 cookie_id，product 为档案主键，global 为空串。
	ScopeID string
	// Kind 是条目类型：policy / answer / sop / method。
	Kind string
	// Title 是条目标题。
	Title string
	// Content 是条目正文。
	Content string
	// Enabled 表示条目是否参与检索。
	Enabled bool
	// Source 是来源：human / agent_proposed。
	Source string
}

// KnowledgeEntries 持有知识库条目相关 SQL 操作与数据库方言。
type KnowledgeEntries struct {
	// DB 是知识库数据所在数据库连接。
	DB *sql.DB
	// Dialect 决定占位符风格与主键返回方式。
	Dialect Dialect
}

// Create 写入一条知识条目并回填主键。
func (k *KnowledgeEntries) Create(ctx context.Context, entry *KnowledgeEntry) error {
	// query 是参数化 INSERT。
	query := `INSERT INTO knowledge_entries (user_id, scope, scope_id, kind, title, content, enabled, source)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)`
	// id、err 是新条目主键与失败原因。
	id, err := insertReturningID(ctx, k.DB, k.Dialect, query,
		entry.UserID, normalizeKnowledgeScope(entry.Scope), entry.ScopeID, normalizeKnowledgeKind(entry.Kind),
		entry.Title, entry.Content, boolToInt(entry.Enabled), normalizeKnowledgeSource(entry.Source))
	if err != nil {
		return err
	}
	entry.ID = id
	return nil
}

// Get 按主键与归属读取条目。
func (k *KnowledgeEntries) Get(ctx context.Context, userID, entryID int64) (*KnowledgeEntry, error) {
	// query 按主键与用户过滤。
	query := `SELECT id, user_id, scope, scope_id, kind, title, content, enabled, source
FROM knowledge_entries WHERE id = ? AND user_id = ?`
	// entry 是扫描结果。
	var entry KnowledgeEntry
	// enabled 是库中的整数布尔列。
	var enabled int
	// err 是单行扫描失败原因；ErrNoRows 表示不存在或归属不符。
	err := k.DB.QueryRowContext(ctx, query, entryID, userID).Scan(
		&entry.ID, &entry.UserID, &entry.Scope, &entry.ScopeID, &entry.Kind,
		&entry.Title, &entry.Content, &enabled, &entry.Source,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	entry.Enabled = enabled != 0
	return &entry, nil
}

// List 列出某用户全部条目，按主键升序。
func (k *KnowledgeEntries) List(ctx context.Context, userID int64) ([]*KnowledgeEntry, error) {
	// query 按用户过滤并固定排序。
	query := `SELECT id, user_id, scope, scope_id, kind, title, content, enabled, source
FROM knowledge_entries WHERE user_id = ? ORDER BY id`
	// rows、err 是结果集与失败原因。
	rows, err := k.DB.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	// entries 是累积的条目列表。
	entries := make([]*KnowledgeEntry, 0, 8)
	for rows.Next() {
		// entry 是当前行扫描结果。
		var entry KnowledgeEntry
		// enabled 是库中的整数布尔列。
		var enabled int
		// scanErr 是当前行扫描失败原因。
		if scanErr := rows.Scan(&entry.ID, &entry.UserID, &entry.Scope, &entry.ScopeID, &entry.Kind,
			&entry.Title, &entry.Content, &enabled, &entry.Source); scanErr != nil {
			return nil, scanErr
		}
		entry.Enabled = enabled != 0
		entries = append(entries, &entry)
	}
	return entries, rows.Err()
}

// SearchByScope 按作用域与作用域标识查询启用条目。
func (k *KnowledgeEntries) SearchByScope(ctx context.Context, userID int64, scope, scopeID string) ([]*KnowledgeEntry, error) {
	return k.listByScope(ctx, userID, scope, scopeID, true)
}

// ListAllByScope 按作用域查询全部条目，包含已禁用条目，按主键升序。
//
// 供迁移与运维按内容判重：SearchByScope 会漏掉已禁用条目，
// 用它的结果做幂等比对会把管理员已关闭的同内容条目重新创建成启用副本。
func (k *KnowledgeEntries) ListAllByScope(ctx context.Context, userID int64, scope, scopeID string) ([]*KnowledgeEntry, error) {
	return k.listByScope(ctx, userID, scope, scopeID, false)
}

// listByScope 查询指定作用域的条目；onlyEnabled 为真时只返回启用条目。
func (k *KnowledgeEntries) listByScope(ctx context.Context, userID int64, scope, scopeID string, onlyEnabled bool) ([]*KnowledgeEntry, error) {
	// query 按作用域过滤，启用过滤与排序按调用方语义拼接。
	query := `SELECT id, user_id, scope, scope_id, kind, title, content, enabled, source
FROM knowledge_entries WHERE user_id = ? AND scope = ? AND scope_id = ?`
	if onlyEnabled {
		query += ` AND enabled = 1`
	}
	query += ` ORDER BY id`
	// rows、err 是结果集与失败原因。
	rows, err := k.DB.QueryContext(ctx, query, userID, scope, scopeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	// entries 是累积的条目列表。
	entries := make([]*KnowledgeEntry, 0, 8)
	for rows.Next() {
		// entry 是当前行扫描结果。
		var entry KnowledgeEntry
		// enabled 是库中的整数布尔列。
		var enabled int
		// scanErr 是当前行扫描失败原因。
		if scanErr := rows.Scan(&entry.ID, &entry.UserID, &entry.Scope, &entry.ScopeID, &entry.Kind,
			&entry.Title, &entry.Content, &enabled, &entry.Source); scanErr != nil {
			return nil, scanErr
		}
		entry.Enabled = enabled != 0
		entries = append(entries, &entry)
	}
	return entries, rows.Err()
}

// Update 覆盖写入条目的可变字段。
func (k *KnowledgeEntries) Update(ctx context.Context, entry *KnowledgeEntry) error {
	// query 按主键与用户更新。
	query := `UPDATE knowledge_entries SET scope = ?, scope_id = ?, kind = ?, title = ?, content = ?,
enabled = ?, source = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ? AND user_id = ?`
	// res、err 是更新结果与失败原因。
	res, err := k.DB.ExecContext(ctx, query,
		normalizeKnowledgeScope(entry.Scope), entry.ScopeID, normalizeKnowledgeKind(entry.Kind),
		entry.Title, entry.Content, boolToInt(entry.Enabled), normalizeKnowledgeSource(entry.Source),
		entry.ID, entry.UserID)
	if err != nil {
		return err
	}
	// affected 是受影响行数。
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// Delete 按主键与归属删除条目。
func (k *KnowledgeEntries) Delete(ctx context.Context, userID, entryID int64) error {
	// res、err 是删除结果与失败原因。
	res, err := k.DB.ExecContext(ctx, `DELETE FROM knowledge_entries WHERE id = ? AND user_id = ?`, entryID, userID)
	if err != nil {
		return err
	}
	// affected 是受影响行数。
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// normalizeKnowledgeScope 把非法作用域收敛为 global，避免写入未知分区。
func normalizeKnowledgeScope(scope string) string {
	switch strings.TrimSpace(scope) {
	case "account", "product":
		return strings.TrimSpace(scope)
	default:
		return "global"
	}
}

// normalizeKnowledgeKind 把非法类型收敛为 policy，避免写入未知分区。
func normalizeKnowledgeKind(kind string) string {
	switch strings.TrimSpace(kind) {
	case "answer", "sop", "method":
		return strings.TrimSpace(kind)
	default:
		return "policy"
	}
}

// normalizeKnowledgeSource 把非法来源收敛为 human，避免未知来源进入检索。
func normalizeKnowledgeSource(source string) string {
	if strings.TrimSpace(source) == "agent_proposed" {
		return "agent_proposed"
	}
	return "human"
}
