// ops_actions.go 保存运营待确认动作与动作审计的 SQL 与方言差异。
package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

var (
	// ErrPendingActionNotPending 表示待确认动作已被处理，不能再次抢占或取消。
	ErrPendingActionNotPending = errors.New("待确认动作已处理")
	// ErrPendingActionExpired 表示待确认动作已过期。
	ErrPendingActionExpired = errors.New("待确认动作已过期")
)

// OpsPendingAction 是一条待确认动作。
type OpsPendingAction struct {
	// ID 是动作主键。
	ID int64
	// UserID 是动作所属管理员。
	UserID int64
	// ThreadID 是动作所属线程。
	ThreadID int64
	// ToolName 是待执行工具名。
	ToolName string
	// ArgumentsJSON 是严格校验后的参数 JSON。
	ArgumentsJSON string
	// Summary 是可展示的参数摘要。
	Summary string
	// Risk 是动作危险等级。
	Risk string
	// Status 是 pending、confirmed、cancelled、expired、succeeded 或 failed。
	Status string
	// ResultSummary 是执行结果摘要。
	ResultSummary string
	// CreatedAt 是创建时间（Unix 毫秒）。
	CreatedAt int64
	// ExpiresAt 是过期时间（Unix 毫秒）。
	ExpiresAt int64
	// ResolvedAt 是处理时间（Unix 毫秒）。
	ResolvedAt int64
}

// OpsActionAudit 是一条动作审计记录。
type OpsActionAudit struct {
	// ID 是审计主键。
	ID int64
	// UserID 是动作所属管理员。
	UserID int64
	// ThreadID 是动作所属线程。
	ThreadID int64
	// PendingActionID 是关联动作主键；0 表示无。
	PendingActionID int64
	// ToolName 是工具名。
	ToolName string
	// ArgumentsJSON 是脱敏后的参数 JSON。
	ArgumentsJSON string
	// Risk 是危险等级。
	Risk string
	// Decision 是 allow、auto_approved、confirmed 或 denied。
	Decision string
	// Result 是 succeeded 或 failed。
	Result string
	// ErrorKind 是稳定错误标签。
	ErrorKind string
	// CreatedAt 是审计时间（Unix 毫秒）。
	CreatedAt int64
}

// CreatePendingAction 插入一条待确认动作并回读主键。
func (s *OpsThreadStore) CreatePendingAction(ctx context.Context, action OpsPendingAction, at int64) (OpsPendingAction, error) {
	if s == nil || s.DB == nil {
		return OpsPendingAction{}, errors.New("运营线程存储未初始化")
	}
	if action.UserID <= 0 || action.ThreadID <= 0 || action.ToolName == "" {
		return OpsPendingAction{}, errors.New("待确认动作缺少用户、线程或工具")
	}
	// at 是写入时刻；未显式指定时回落到动作自带的 CreatedAt。
	if at <= 0 {
		at = action.CreatedAt
	}
	// insertSQL 是跨方言插入语句。
	insertSQL := `INSERT INTO ops_pending_actions
		(user_id,thread_id,tool_name,arguments_json,summary,risk,status,result_summary,created_at,expires_at,resolved_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?)`
	// id 是插入后回读的动作主键。
	var id int64
	if s.Dialect == DialectPostgres {
		// scanErr 是 RETURNING 回读主键错误。
		if scanErr := s.DB.QueryRowContext(ctx, insertSQL+" RETURNING id",
			action.UserID, action.ThreadID, action.ToolName, action.ArgumentsJSON, action.Summary,
			action.Risk, action.Status, action.ResultSummary, at, action.ExpiresAt, action.ResolvedAt,
		).Scan(&id); scanErr != nil {
			return OpsPendingAction{}, fmt.Errorf("创建待确认动作失败: %w", scanErr)
		}
	} else {
		// result、execErr 是 SQLite 插入结果与错误。
		result, execErr := s.DB.ExecContext(ctx, insertSQL,
			action.UserID, action.ThreadID, action.ToolName, action.ArgumentsJSON, action.Summary,
			action.Risk, action.Status, action.ResultSummary, at, action.ExpiresAt, action.ResolvedAt,
		)
		if execErr != nil {
			return OpsPendingAction{}, fmt.Errorf("创建待确认动作失败: %w", execErr)
		}
		// idErr 是读取 SQLite 自增主键错误。
		var idErr error
		id, idErr = result.LastInsertId()
		if idErr != nil {
			return OpsPendingAction{}, idErr
		}
	}
	action.ID = id
	// 返回值必须与落库值一致：调用方可能只传 at 而不填 CreatedAt。
	action.CreatedAt = at
	return action, nil
}

// GetPendingAction 按用户与主键读取动作；跨用户返回 ErrNotFound。
func (s *OpsThreadStore) GetPendingAction(ctx context.Context, userID, id int64) (OpsPendingAction, error) {
	if s == nil || s.DB == nil {
		return OpsPendingAction{}, errors.New("运营线程存储未初始化")
	}
	return scanOpsPendingAction(s.DB.QueryRowContext(ctx, `SELECT id,user_id,thread_id,tool_name,arguments_json,summary,risk,status,result_summary,created_at,expires_at,resolved_at
		FROM ops_pending_actions WHERE user_id=? AND id=?`, userID, id))
}

// ListPendingActions 返回线程最近的动作，按主键倒序。
func (s *OpsThreadStore) ListPendingActions(ctx context.Context, userID, threadID int64, limit int) ([]OpsPendingAction, error) {
	if s == nil || s.DB == nil {
		return nil, errors.New("运营线程存储未初始化")
	}
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	// rows、err 是动作列表查询结果与错误。
	rows, err := s.DB.QueryContext(ctx, `SELECT id,user_id,thread_id,tool_name,arguments_json,summary,risk,status,result_summary,created_at,expires_at,resolved_at
		FROM ops_pending_actions WHERE user_id=? AND thread_id=? ORDER BY id DESC LIMIT ?`, userID, threadID, limit)
	if err != nil {
		return nil, fmt.Errorf("查询待确认动作失败: %w", err)
	}
	defer rows.Close()
	// actions 是已读取的动作列表。
	actions := make([]OpsPendingAction, 0, limit)
	for rows.Next() {
		// action 是当前行的动作快照。
		var action OpsPendingAction
		// scanErr 是当前行扫描错误。
		if scanErr := rows.Scan(&action.ID, &action.UserID, &action.ThreadID, &action.ToolName,
			&action.ArgumentsJSON, &action.Summary, &action.Risk, &action.Status, &action.ResultSummary,
			&action.CreatedAt, &action.ExpiresAt, &action.ResolvedAt); scanErr != nil {
			return nil, scanErr
		}
		actions = append(actions, action)
	}
	return actions, rows.Err()
}

// ClaimPendingAction 原子抢占待确认动作；过期动作被标记为 expired。
func (s *OpsThreadStore) ClaimPendingAction(ctx context.Context, userID, id, at int64) (OpsPendingAction, error) {
	if s == nil || s.DB == nil {
		return OpsPendingAction{}, errors.New("运营线程存储未初始化")
	}
	// tx 保证抢占与状态读取一致。
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return OpsPendingAction{}, err
	}
	defer tx.Rollback()
	// result 是抢占更新结果。
	result, execErr := tx.ExecContext(ctx, `UPDATE ops_pending_actions SET status='confirmed',resolved_at=?
		WHERE id=? AND user_id=? AND status='pending' AND expires_at>?`, at, id, userID, at)
	if execErr != nil {
		return OpsPendingAction{}, fmt.Errorf("抢占待确认动作失败: %w", execErr)
	}
	// affected 是本次抢占影响的行数。
	affected, rowsErr := result.RowsAffected()
	if rowsErr != nil {
		return OpsPendingAction{}, rowsErr
	}
	if affected == 0 {
		// current、readErr 是当前动作快照与读取错误。
		current, readErr := scanOpsPendingActionTx(ctx, tx, userID, id)
		if readErr != nil {
			return OpsPendingAction{}, readErr
		}
		if current.Status == "pending" && current.ExpiresAt <= at {
			// expireErr 是过期状态更新失败的原因；只应影响本次待确认动作。
			if _, expireErr := tx.ExecContext(ctx, `UPDATE ops_pending_actions SET status='expired',resolved_at=? WHERE id=? AND status='pending'`, at, id); expireErr != nil {
				return OpsPendingAction{}, expireErr
			}
			// commitErr 是过期标记提交失败的原因。
			if commitErr := tx.Commit(); commitErr != nil {
				return OpsPendingAction{}, commitErr
			}
			return OpsPendingAction{}, ErrPendingActionExpired
		}
		return OpsPendingAction{}, ErrPendingActionNotPending
	}
	// claimed 是抢占后的动作快照。
	claimed, readErr := scanOpsPendingActionTx(ctx, tx, userID, id)
	if readErr != nil {
		return OpsPendingAction{}, readErr
	}
	// commitErr 是抢占提交失败的原因。
	if commitErr := tx.Commit(); commitErr != nil {
		return OpsPendingAction{}, commitErr
	}
	return claimed, nil
}

// FinishPendingAction 写入动作终态与结果摘要。
func (s *OpsThreadStore) FinishPendingAction(ctx context.Context, id int64, status, resultSummary string, at int64) error {
	if s == nil || s.DB == nil {
		return errors.New("运营线程存储未初始化")
	}
	// _、err 是终态更新结果与失败原因。
	_, err := s.DB.ExecContext(ctx, `UPDATE ops_pending_actions SET status=?,result_summary=?,resolved_at=? WHERE id=?`,
		status, resultSummary, at, id)
	return err
}

// CancelPendingAction 原子取消待确认动作；已处理或过期返回对应错误。
func (s *OpsThreadStore) CancelPendingAction(ctx context.Context, userID, id, at int64) (OpsPendingAction, error) {
	if s == nil || s.DB == nil {
		return OpsPendingAction{}, errors.New("运营线程存储未初始化")
	}
	// tx 保证取消与状态读取一致。
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return OpsPendingAction{}, err
	}
	defer tx.Rollback()
	// result 是取消更新结果。
	result, execErr := tx.ExecContext(ctx, `UPDATE ops_pending_actions SET status='cancelled',resolved_at=?
		WHERE id=? AND user_id=? AND status='pending'`, at, id, userID)
	if execErr != nil {
		return OpsPendingAction{}, fmt.Errorf("取消待确认动作失败: %w", execErr)
	}
	// affected 是本次取消影响的行数。
	affected, rowsErr := result.RowsAffected()
	if rowsErr != nil {
		return OpsPendingAction{}, rowsErr
	}
	if affected == 0 {
		// current、readErr 是当前动作快照与读取错误。
		current, readErr := scanOpsPendingActionTx(ctx, tx, userID, id)
		if readErr != nil {
			return OpsPendingAction{}, readErr
		}
		if current.Status == "pending" && current.ExpiresAt <= at {
			// expireErr 是过期状态更新失败的原因；只应影响本次待确认动作。
			if _, expireErr := tx.ExecContext(ctx, `UPDATE ops_pending_actions SET status='expired',resolved_at=? WHERE id=? AND status='pending'`, at, id); expireErr != nil {
				return OpsPendingAction{}, expireErr
			}
			// commitErr 是过期标记提交失败的原因。
			if commitErr := tx.Commit(); commitErr != nil {
				return OpsPendingAction{}, commitErr
			}
			return OpsPendingAction{}, ErrPendingActionExpired
		}
		return OpsPendingAction{}, ErrPendingActionNotPending
	}
	// cancelled 是取消后的动作快照。
	cancelled, readErr := scanOpsPendingActionTx(ctx, tx, userID, id)
	if readErr != nil {
		return OpsPendingAction{}, readErr
	}
	// commitErr 是取消提交失败的原因。
	if commitErr := tx.Commit(); commitErr != nil {
		return OpsPendingAction{}, commitErr
	}
	return cancelled, nil
}

// AppendActionAudit 写入一条动作审计。
func (s *OpsThreadStore) AppendActionAudit(ctx context.Context, audit OpsActionAudit, at int64) error {
	if s == nil || s.DB == nil {
		return errors.New("运营线程存储未初始化")
	}
	if at <= 0 {
		at = audit.CreatedAt
	}
	// _、err 是审计插入结果与失败原因。
	_, err := s.DB.ExecContext(ctx, `INSERT INTO ops_action_audit
		(user_id,thread_id,pending_action_id,tool_name,arguments_json,risk,decision,result,error_kind,created_at)
		VALUES(?,?,?,?,?,?,?,?,?,?)`,
		audit.UserID, audit.ThreadID, audit.PendingActionID, audit.ToolName, audit.ArgumentsJSON,
		audit.Risk, audit.Decision, audit.Result, audit.ErrorKind, at)
	return err
}

// scanOpsPendingAction 扫描动作查询行；无行时转换为 ErrNotFound。
func scanOpsPendingAction(row *sql.Row) (OpsPendingAction, error) {
	// action 是当前行的动作快照。
	var action OpsPendingAction
	// err 是当前行扫描结果；ErrNoRows 在下方转换为 ErrNotFound。
	err := row.Scan(&action.ID, &action.UserID, &action.ThreadID, &action.ToolName,
		&action.ArgumentsJSON, &action.Summary, &action.Risk, &action.Status, &action.ResultSummary,
		&action.CreatedAt, &action.ExpiresAt, &action.ResolvedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return OpsPendingAction{}, ErrNotFound
	}
	if err != nil {
		return OpsPendingAction{}, err
	}
	return action, nil
}

// scanOpsPendingActionTx 在事务内扫描动作查询行。
func scanOpsPendingActionTx(ctx context.Context, tx *sql.Tx, userID, id int64) (OpsPendingAction, error) {
	return scanOpsPendingAction(tx.QueryRowContext(ctx, `SELECT id,user_id,thread_id,tool_name,arguments_json,summary,risk,status,result_summary,created_at,expires_at,resolved_at
		FROM ops_pending_actions WHERE user_id=? AND id=?`, userID, id))
}
