// ops_turn_log.go 提供运营 Agent 回合埋点的持久化。
//
// 埋点只用于统计与排查：失败率、耗时分布与工具调用次数。
// 写入失败不得影响回合结果，调用方只记日志。

package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	opschatapp "xianyu-go/internal/application/opschat"
)

// defaultTurnLogListLimit 是读取埋点时的默认条数上限。
const defaultTurnLogListLimit = 50

// OpsTurnLogStore 是运营回合埋点的 SQLite 与 PostgreSQL 双方言仓储。
type OpsTurnLogStore struct {
	// DB 是底层连接池。
	DB *sql.DB
	// Dialect 是当前方言。
	Dialect Dialect
}

// 编译期断言：仓储覆盖应用层埋点端口。
var _ opschatapp.TurnLogRepository = (*OpsTurnLogStore)(nil)

// AppendTurnLog 追加一条回合埋点；自增主键由数据库生成，不回读。
func (s *OpsTurnLogStore) AppendTurnLog(ctx context.Context, entry opschatapp.TurnLogEntry) error {
	if s == nil || s.DB == nil {
		return errors.New("回合埋点仓储未初始化")
	}
	// insertSQL 是跨方言插入语句，占位符与既有仓储保持一致。
	insertSQL := `INSERT INTO ops_turn_log
		(user_id,thread_id,status,error_kind,rounds_used,tool_calls,duration_ms,created_at)
		VALUES(?,?,?,?,?,?,?,?)`
	// err 是本次调用的失败原因。
	if _, err := s.DB.ExecContext(ctx, insertSQL,
		entry.UserID, entry.ThreadID, entry.Status, string(entry.ErrorKind),
		entry.RoundsUsed, entry.ToolCalls, entry.DurationMS, entry.CreatedAt,
	); err != nil {
		return fmt.Errorf("写入回合埋点失败: %w", err)
	}
	return nil
}

// ListTurnLogs 按用户读取最近埋点，按创建时间倒序返回。
func (s *OpsTurnLogStore) ListTurnLogs(ctx context.Context, userID int64, limit int) ([]opschatapp.TurnLogEntry, error) {
	if s == nil || s.DB == nil {
		return nil, errors.New("回合埋点仓储未初始化")
	}
	if limit <= 0 {
		limit = defaultTurnLogListLimit
	}
	// query 是按用户倒序读取的查询语句。
	query := `SELECT user_id,thread_id,status,error_kind,rounds_used,tool_calls,duration_ms,created_at
		FROM ops_turn_log WHERE user_id=? ORDER BY created_at DESC LIMIT ?`
	// rows、err 是查询结果集与失败原因。
	rows, err := s.DB.QueryContext(ctx, query, userID, limit)
	if err != nil {
		return nil, fmt.Errorf("读取回合埋点失败: %w", err)
	}
	defer func() { _ = rows.Close() }()
	// entries 是读回的埋点列表。
	entries := make([]opschatapp.TurnLogEntry, 0, limit)
	for rows.Next() {
		// entry 是当前扫描的埋点。
		var entry opschatapp.TurnLogEntry
		// kind 是扫描出的失败分类文本，落库为字符串。
		var kind string
		// scanErr 是扫描行时的失败原因。
		if scanErr := rows.Scan(&entry.UserID, &entry.ThreadID, &entry.Status, &kind,
			&entry.RoundsUsed, &entry.ToolCalls, &entry.DurationMS, &entry.CreatedAt); scanErr != nil {
			return nil, fmt.Errorf("扫描回合埋点失败: %w", scanErr)
		}
		entry.ErrorKind = opschatapp.TurnErrorKind(kind)
		entries = append(entries, entry)
	}
	// rowsErr 是遍历结果集时的失败原因。
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, fmt.Errorf("遍历回合埋点失败: %w", rowsErr)
	}
	return entries, nil
}
