package db

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// ErrMarketCandidateNotFound 表示候选不存在或不属于当前用户。
var ErrMarketCandidateNotFound = errors.New("市场候选不存在")

// MarketCandidate 是选品候选的持久化模型：一行对应一个商品的一次判断结果。
// 金额单位为分，时间为 Unix 毫秒；status 是人工可见状态，重算不得覆盖。
type MarketCandidate struct {
	// ID 是本地主键。
	ID int64
	// UserID 是候选归属用户。
	UserID int64
	// ListingID 是关联的市场商品主键。
	ListingID int64
	// ClusterKey 是聚类键，标识同款资源簇。
	ClusterKey string
	// ClusterMedianCents 是簇内价格中位数，单位分。
	ClusterMedianCents int64
	// ClusterSize 是簇内商品数量。
	ClusterSize int
	// Score 是机会分，0 到 100。
	Score int
	// ScoreBreakdownJSON 是各评分维度原始值与得分的 JSON 文本。
	ScoreBreakdownJSON string
	// EstRevenueCents 是预估转售收入，单位分。
	EstRevenueCents int64
	// EstCostCents 是预估采购与交付成本，单位分。
	EstCostCents int64
	// EstMarginCents 是预估毛利，单位分。
	EstMarginCents int64
	// EstROIBP 是预估投入产出比，单位基点。
	EstROIBP int64
	// Status 是人工状态：new、starred、ignored 或 purchased。
	Status string
	// Note 是人工备注。
	Note string
	// CreatedAt 是首次写入时间，Unix 毫秒。
	CreatedAt int64
	// UpdatedAt 是最近写入时间，Unix 毫秒。
	UpdatedAt int64
}

// MarketCandidateFilter 是候选列表的过滤与分页条件。
type MarketCandidateFilter struct {
	// Status 为空表示不按状态过滤。
	Status string
	// MinScore 为最低机会分，0 表示不过滤。
	MinScore int
	// Page 是页码，从 1 开始。
	Page int
	// PageSize 是每页条数。
	PageSize int
}

// MarketCandidatePage 是候选分页结果。
type MarketCandidatePage struct {
	// Total 是满足过滤条件的总条数。
	Total int
	// Page 是当前页码。
	Page int
	// PageSize 是当前页大小。
	PageSize int
	// Items 是当前页候选。
	Items []MarketCandidate
}

// MarketCandidateStore 持有候选的 SQL 操作与数据库方言。
type MarketCandidateStore struct {
	// DB 是候选所在数据库连接。
	DB *sql.DB
	// Dialect 决定方言相关的 upsert 写法。
	Dialect Dialect
}

// NewMarketCandidateStore 创建候选仓储。
func NewMarketCandidateStore(db *sql.DB, dialect Dialect) *MarketCandidateStore {
	return &MarketCandidateStore{DB: db, Dialect: dialect}
}

// marketCandidateColumns 是候选表读取列的顺序。
const marketCandidateColumns = `id, user_id, listing_id, cluster_key, cluster_median_cents, cluster_size,
score, score_breakdown_json, est_revenue_cents, est_cost_cents, est_margin_cents, est_roi_bp,
status, note, created_at, updated_at`

// scanMarketCandidate 把当前行扫描为候选模型。
func scanMarketCandidate(row interface{ Scan(...any) error }) (MarketCandidate, error) {
	// candidate 是当前行的扫描结果。
	var candidate MarketCandidate
	// err 是当前行扫描失败的原因。
	err := row.Scan(
		&candidate.ID, &candidate.UserID, &candidate.ListingID, &candidate.ClusterKey,
		&candidate.ClusterMedianCents, &candidate.ClusterSize, &candidate.Score,
		&candidate.ScoreBreakdownJSON, &candidate.EstRevenueCents, &candidate.EstCostCents,
		&candidate.EstMarginCents, &candidate.EstROIBP, &candidate.Status, &candidate.Note,
		&candidate.CreatedAt, &candidate.UpdatedAt,
	)
	return candidate, err
}

// Upsert 写入或重算一条候选；冲突时只更新分析字段，保留人工状态、备注与创建时间。
func (s *MarketCandidateStore) Upsert(ctx context.Context, candidate MarketCandidate) (int64, error) {
	// now 是本次写入使用的 Unix 毫秒时间戳。
	now := time.Now().UnixMilli()
	// createdAt 是插入时使用的创建时间。
	createdAt := candidate.CreatedAt
	if createdAt <= 0 {
		createdAt = now
	}
	// status 与 breakdown 是列默认值的应用层兜底。
	status := candidate.Status
	if status == "" {
		status = "new"
	}
	// breakdown 是评分拆解 JSON，空值时落库为 {}。
	breakdown := candidate.ScoreBreakdownJSON
	if breakdown == "" {
		breakdown = "{}"
	}
	// query 是参数化插入；冲突时只刷新分析字段。
	query := `INSERT INTO market_candidates
(user_id, listing_id, cluster_key, cluster_median_cents, cluster_size, score, score_breakdown_json,
est_revenue_cents, est_cost_cents, est_margin_cents, est_roi_bp, status, note, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)` + dialectUpsert(s.Dialect, []string{"user_id", "listing_id"}, map[string]string{
		"cluster_key":          "EXCLUDED.cluster_key",
		"cluster_median_cents": "EXCLUDED.cluster_median_cents",
		"cluster_size":         "EXCLUDED.cluster_size",
		"score":                "EXCLUDED.score",
		"score_breakdown_json": "EXCLUDED.score_breakdown_json",
		"est_revenue_cents":    "EXCLUDED.est_revenue_cents",
		"est_cost_cents":       "EXCLUDED.est_cost_cents",
		"est_margin_cents":     "EXCLUDED.est_margin_cents",
		"est_roi_bp":           "EXCLUDED.est_roi_bp",
		"updated_at":           "EXCLUDED.updated_at",
	})
	if // _, err 是写入结果与失败原因。
	_, err := s.DB.ExecContext(ctx, query,
		candidate.UserID, candidate.ListingID, candidate.ClusterKey, candidate.ClusterMedianCents,
		candidate.ClusterSize, candidate.Score, breakdown, candidate.EstRevenueCents,
		candidate.EstCostCents, candidate.EstMarginCents, candidate.EstROIBP, status, candidate.Note,
		createdAt, now,
	); err != nil {
		return 0, err
	}
	// id 是候选主键。
	var id int64
	if // scanErr 是读取主键的错误。
	scanErr := s.DB.QueryRowContext(ctx,
		`SELECT id FROM market_candidates WHERE user_id = ? AND listing_id = ?`,
		candidate.UserID, candidate.ListingID).Scan(&id); scanErr != nil {
		return 0, scanErr
	}
	return id, nil
}

// List 按用户分页查询候选，支持状态与最低分过滤，按机会分倒序。
func (s *MarketCandidateStore) List(ctx context.Context, userID int64, filter MarketCandidateFilter) (MarketCandidatePage, error) {
	// page、pageSize 是归一化后的分页参数。
	page := filter.Page
	if page < 1 {
		page = 1
	}
	// pageSize 是归一化后的每页条数，默认 20 且上限 200。
	pageSize := filter.PageSize
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 200 {
		pageSize = 200
	}
	// conditions 与 args 是动态过滤条件及其参数。
	conditions := []string{"user_id = ?"}
	// args 是与 conditions 一一对应的查询参数。
	args := []any{userID}
	if filter.Status != "" {
		conditions = append(conditions, "status = ?")
		args = append(args, filter.Status)
	}
	if filter.MinScore > 0 {
		conditions = append(conditions, "score >= ?")
		args = append(args, filter.MinScore)
	}
	// where 是拼装后的过滤子句，只包含固定 SQL 片段。
	where := strings.Join(conditions, " AND ")
	// total 是满足条件的总条数。
	var total int
	if // countErr 是统计失败原因。
	countErr := s.DB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM market_candidates WHERE `+where, args...).Scan(&total); countErr != nil {
		return MarketCandidatePage{}, countErr
	}
	// query 是当前页查询；按分数倒序后以主键稳定排序。
	query := `SELECT ` + marketCandidateColumns + ` FROM market_candidates WHERE ` + where +
		` ORDER BY score DESC, id ASC LIMIT ? OFFSET ?`
	// pageArgs 是过滤参数加上分页偏移后的完整参数列表。
	pageArgs := append(append([]any{}, args...), pageSize, (page-1)*pageSize)
	// rows、err 是当前页结果集与查询失败原因。
	rows, err := s.DB.QueryContext(ctx, query, pageArgs...)
	if err != nil {
		return MarketCandidatePage{}, err
	}
	defer rows.Close()
	// items 是当前页候选。
	items := make([]MarketCandidate, 0, pageSize)
	for rows.Next() {
		// candidate 是当前行扫描结果。
		candidate, scanErr := scanMarketCandidate(rows)
		if scanErr != nil {
			return MarketCandidatePage{}, scanErr
		}
		items = append(items, candidate)
	}
	// err 是结果集遍历结束后的累计错误。
	if err := rows.Err(); err != nil {
		return MarketCandidatePage{}, err
	}
	return MarketCandidatePage{Total: total, Page: page, PageSize: pageSize, Items: items}, nil
}

// Get 按用户与主键读取候选；不存在或跨用户时返回 ErrMarketCandidateNotFound。
func (s *MarketCandidateStore) Get(ctx context.Context, userID, id int64) (MarketCandidate, error) {
	// query 是按用户与主键读取候选的参数化语句。
	query := `SELECT ` + marketCandidateColumns + ` FROM market_candidates WHERE id = ? AND user_id = ?`
	// candidate、err 是扫描出的候选与扫描失败原因。
	candidate, err := scanMarketCandidate(s.DB.QueryRowContext(ctx, query, id, userID))
	if errors.Is(err, sql.ErrNoRows) {
		return MarketCandidate{}, ErrMarketCandidateNotFound
	}
	if err != nil {
		return MarketCandidate{}, err
	}
	return candidate, nil
}

// UpdateStatus 更新候选的人工状态与备注；跨用户时返回 ErrMarketCandidateNotFound。
func (s *MarketCandidateStore) UpdateStatus(ctx context.Context, userID, id int64, status, note string) error {
	// query 按用户与主键更新，避免越权修改他人候选。
	query := `UPDATE market_candidates SET status = ?, note = ?, updated_at = ? WHERE id = ? AND user_id = ?`
	// res、err 是更新结果与执行失败原因。
	res, err := s.DB.ExecContext(ctx, query, status, note, time.Now().UnixMilli(), id, userID)
	if err != nil {
		return err
	}
	// affected 是受影响行数；0 表示候选不存在或不属于该用户。
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrMarketCandidateNotFound
	}
	return nil
}

// ListByCluster 按用户与簇键读取同款候选，按分数倒序。
func (s *MarketCandidateStore) ListByCluster(ctx context.Context, userID int64, clusterKey string) ([]MarketCandidate, error) {
	// query 读取同簇候选。
	query := `SELECT ` + marketCandidateColumns + ` FROM market_candidates
WHERE user_id = ? AND cluster_key = ? ORDER BY score DESC, id ASC`
	// rows、err 是同簇候选结果集与查询失败原因。
	rows, err := s.DB.QueryContext(ctx, query, userID, clusterKey)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	// items 是同簇候选。
	items := make([]MarketCandidate, 0, 8)
	for rows.Next() {
		// candidate 是当前行扫描结果。
		candidate, scanErr := scanMarketCandidate(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		items = append(items, candidate)
	}
	return items, rows.Err()
}
