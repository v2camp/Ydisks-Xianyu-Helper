package db

import (
	"context"
	"database/sql"
	"time"
)

// MarketScanRun 是一次市场采集运行的持久化记录，用于审计与熔断排查。
type MarketScanRun struct {
	// ID 是运行主键。
	ID int64
	// UserID 是运行归属用户。
	UserID int64
	// SourceCookieID 是本次运行使用的采集账号标识。
	SourceCookieID string
	// Kind 是运行类型：keyword、shop 或 manual。
	Kind string
	// Target 是本次运行的目标描述，例如关键词或商品链接。
	Target string
	// Status 是运行状态：running、succeeded、failed 或 blocked。
	Status string
	// ScannedCount 是本次处理的商品条数。
	ScannedCount int
	// NewCount 是本次新增商品条数。
	NewCount int
	// CandidateCount 是本次写入或更新的候选条数。
	CandidateCount int
	// StopReason 是提前停止的原因。
	StopReason string
	// ErrorKind 是失败分类。
	ErrorKind string
	// StartedAt 是开始时间，Unix 毫秒。
	StartedAt int64
	// FinishedAt 是结束时间，Unix 毫秒；运行中为 0。
	FinishedAt int64
}

// MarketScanRunStore 持有扫描运行的 SQL 操作与数据库方言。
type MarketScanRunStore struct {
	// DB 是运行记录所在数据库连接。
	DB *sql.DB
	// Dialect 决定主键返回方式。
	Dialect Dialect
}

// NewMarketScanRunStore 创建扫描运行仓储。
func NewMarketScanRunStore(db *sql.DB, dialect Dialect) *MarketScanRunStore {
	return &MarketScanRunStore{DB: db, Dialect: dialect}
}

// Start 写入一条运行中的记录并返回主键。
func (s *MarketScanRunStore) Start(ctx context.Context, run MarketScanRun) (int64, error) {
	// startedAt 是运行开始时间，未显式提供时取当前时间。
	startedAt := run.StartedAt
	if startedAt <= 0 {
		startedAt = time.Now().UnixMilli()
	}
	// status 是运行状态兜底。
	status := run.Status
	if status == "" {
		status = "running"
	}
	// query 是运行记录插入语句。
	query := `INSERT INTO market_scan_runs
(user_id, source_cookie_id, kind, target, status, scanned_count, new_count, candidate_count,
stop_reason, error_kind, started_at, finished_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	return insertReturningID(ctx, s.DB, s.Dialect, query,
		run.UserID, run.SourceCookieID, run.Kind, run.Target, status, run.ScannedCount, run.NewCount,
		run.CandidateCount, run.StopReason, run.ErrorKind, startedAt, run.FinishedAt,
	)
}

// Finish 收口一条运行记录，写入状态、计数、停止原因与结束时间。
func (s *MarketScanRunStore) Finish(ctx context.Context, id int64, status, stopReason, errorKind string, scannedCount, newCount, candidateCount int) error {
	// query 是运行收口更新语句。
	query := `UPDATE market_scan_runs SET status = ?, stop_reason = ?, error_kind = ?,
scanned_count = ?, new_count = ?, candidate_count = ?, finished_at = ? WHERE id = ?`
	// err 是更新运行记录失败的原因。
	_, err := s.DB.ExecContext(ctx, query, status, stopReason, errorKind,
		scannedCount, newCount, candidateCount, time.Now().UnixMilli(), id)
	return err
}

// List 按用户读取最近的运行记录，按开始时间倒序。
func (s *MarketScanRunStore) List(ctx context.Context, userID int64, limit int) ([]MarketScanRun, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	// query 读取最近运行记录。
	query := `SELECT id, user_id, source_cookie_id, kind, target, status, scanned_count, new_count,
candidate_count, stop_reason, error_kind, started_at, finished_at
FROM market_scan_runs WHERE user_id = ? ORDER BY started_at DESC, id DESC LIMIT ?`
	// rows、err 是运行记录结果集与查询失败原因。
	rows, err := s.DB.QueryContext(ctx, query, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	// runs 是累积结果。
	runs := make([]MarketScanRun, 0, 16)
	for rows.Next() {
		// run 是当前行扫描结果。
		var run MarketScanRun
		if // scanErr 是当前行扫描失败原因。
		scanErr := rows.Scan(
			&run.ID, &run.UserID, &run.SourceCookieID, &run.Kind, &run.Target, &run.Status,
			&run.ScannedCount, &run.NewCount, &run.CandidateCount, &run.StopReason, &run.ErrorKind,
			&run.StartedAt, &run.FinishedAt,
		); scanErr != nil {
			return nil, scanErr
		}
		runs = append(runs, run)
	}
	return runs, rows.Err()
}
