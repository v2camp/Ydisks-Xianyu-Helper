package db

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// MarketSettings 是市场情报的用户级持久化设置：采集账号、日预算、熔断状态与费率参数。
// 一行一用户；source_cookie_id 为空表示尚未绑定采集账号，此时禁止导入与扫描。
type MarketSettings struct {
	// UserID 是设置归属用户，也是主键。
	UserID int64
	// SourceCookieID 是显式绑定的采集账号标识，空值表示未绑定。
	SourceCookieID string
	// SourceSellerID 是采集账号对应的平台卖家标识，已知时用于防止跨用户重复绑定。
	SourceSellerID string
	// Enabled 表示该用户的市场采集总开关。
	Enabled bool
	// DailyRequestDate 是日请求计数所属本地日期，格式 YYYY-MM-DD。
	DailyRequestDate string
	// DailyRequestCount 是当日已消耗的采集请求数。
	DailyRequestCount int
	// DailyRequestBudget 是当日允许的采集请求上限。
	DailyRequestBudget int
	// BlockedUntil 是熔断冷却截止时间，Unix 毫秒；0 表示未熔断。
	BlockedUntil int64
	// BlockedReason 是最近一次熔断原因，供管理员排查。
	BlockedReason string
	// DigestTime 是每日摘要推送时间，格式 HH:mm。
	DigestTime string
	// FeeRateBP 是平台服务费率，单位基点（160 表示 1.6%）。
	FeeRateBP int64
	// RefundRateBP 是退款风险缓冲率，单位基点。
	RefundRateBP int64
	// BargainRateBP 是议价让利缓冲率，单位基点。
	BargainRateBP int64
	// TargetDiscountBP 是预估转售价相对市场中位价的折扣率，单位基点。
	TargetDiscountBP int64
	// CreatedAt 是首次写入时间，Unix 毫秒。
	CreatedAt int64
	// UpdatedAt 是最近写入时间，Unix 毫秒。
	UpdatedAt int64
}

// MarketSettingsStore 持有市场设置的 SQL 操作与数据库方言。
type MarketSettingsStore struct {
	// DB 是市场设置所在数据库连接。
	DB *sql.DB
	// Dialect 决定方言相关的布尔与 upsert 写法。
	Dialect Dialect
}

// NewMarketSettingsStore 创建市场设置仓储。
func NewMarketSettingsStore(db *sql.DB, dialect Dialect) *MarketSettingsStore {
	return &MarketSettingsStore{DB: db, Dialect: dialect}
}

// Get 按用户读取设置；无记录时 found 为 false 且不返回错误。
func (s *MarketSettingsStore) Get(ctx context.Context, userID int64) (MarketSettings, bool, error) {
	// query 是按主键读取全部设置列的参数化语句。
	query := `SELECT user_id, source_cookie_id, source_seller_id, enabled, daily_request_date,
daily_request_count, daily_request_budget, blocked_until, blocked_reason, digest_time,
fee_rate_bp, refund_rate_bp, bargain_rate_bp, target_discount_bp, created_at, updated_at
FROM market_settings WHERE user_id = ?`
	// settings 是扫描目标；enabled 先按整数列读取以兼容双方言。
	var settings MarketSettings
	// enabled 是启用标志的整数存储形式，用于兼容 SQLite 与 PostgreSQL。
	var enabled int
	// err 是设置读取失败的原因；无记录时按未找到处理。
	err := s.DB.QueryRowContext(ctx, query, userID).Scan(
		&settings.UserID, &settings.SourceCookieID, &settings.SourceSellerID, &enabled,
		&settings.DailyRequestDate, &settings.DailyRequestCount, &settings.DailyRequestBudget,
		&settings.BlockedUntil, &settings.BlockedReason, &settings.DigestTime,
		&settings.FeeRateBP, &settings.RefundRateBP, &settings.BargainRateBP, &settings.TargetDiscountBP,
		&settings.CreatedAt, &settings.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return MarketSettings{}, false, nil
	}
	if err != nil {
		return MarketSettings{}, false, err
	}
	settings.Enabled = enabled != 0
	return settings, true, nil
}

// Upsert 写入或覆盖用户设置；created_at 只在首次插入时赋值。
func (s *MarketSettingsStore) Upsert(ctx context.Context, settings MarketSettings) error {
	// now 是本次写入使用的 Unix 毫秒时间戳。
	now := time.Now().UnixMilli()
	// createdAt 是插入时使用的创建时间；二次写入由冲突子句忽略该列。
	createdAt := settings.CreatedAt
	if createdAt <= 0 {
		createdAt = now
	}
	// query 是参数化插入；冲突时只更新可变字段，保留 created_at。
	query := `INSERT INTO market_settings
(user_id, source_cookie_id, source_seller_id, enabled, daily_request_date, daily_request_count,
daily_request_budget, blocked_until, blocked_reason, digest_time, fee_rate_bp, refund_rate_bp,
bargain_rate_bp, target_discount_bp, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)` + dialectUpsert(s.Dialect, []string{"user_id"}, map[string]string{
		"source_cookie_id":     "EXCLUDED.source_cookie_id",
		"source_seller_id":     "EXCLUDED.source_seller_id",
		"enabled":              "EXCLUDED.enabled",
		"daily_request_date":   "EXCLUDED.daily_request_date",
		"daily_request_count":  "EXCLUDED.daily_request_count",
		"daily_request_budget": "EXCLUDED.daily_request_budget",
		"blocked_until":        "EXCLUDED.blocked_until",
		"blocked_reason":       "EXCLUDED.blocked_reason",
		"digest_time":          "EXCLUDED.digest_time",
		"fee_rate_bp":          "EXCLUDED.fee_rate_bp",
		"refund_rate_bp":       "EXCLUDED.refund_rate_bp",
		"bargain_rate_bp":      "EXCLUDED.bargain_rate_bp",
		"target_discount_bp":   "EXCLUDED.target_discount_bp",
		"updated_at":           "EXCLUDED.updated_at",
	})
	// err 是设置写入失败的原因。
	_, err := s.DB.ExecContext(ctx, query,
		settings.UserID, settings.SourceCookieID, settings.SourceSellerID, boolToInt(settings.Enabled),
		settings.DailyRequestDate, settings.DailyRequestCount, settings.DailyRequestBudget,
		settings.BlockedUntil, settings.BlockedReason, settings.DigestTime,
		settings.FeeRateBP, settings.RefundRateBP, settings.BargainRateBP, settings.TargetDiscountBP,
		createdAt, now,
	)
	return err
}

// IncrementDailyRequests 原子消耗当日采集请求额度。
// 日期不同时把计数重置为 delta；同日仅在 count+delta 不超过预算时自增。
// 返回消耗后的计数与是否成功；超预算或用户无设置行时 ok 为 false 且不返回底层错误。
func (s *MarketSettingsStore) IncrementDailyRequests(ctx context.Context, userID int64, today string, delta, budget int) (int, bool, error) {
	if delta < 0 {
		delta = 0
	}
	// query 用单条条件更新完成跨天重置与预算校验，避免读后写竞争。
	// 无论跨天还是同日，单次增量本身都不得超过预算，防止一次大批量导入绕过日上限。
	// 末尾比较显式转 BIGINT：PostgreSQL 无法从两个裸参数推断类型，pgx 会按 TEXT 编码导致整型参数报错。
	query := `UPDATE market_settings
SET daily_request_count = CASE WHEN daily_request_date = ? THEN daily_request_count + ? ELSE ? END,
    daily_request_date = ?,
    updated_at = ?
WHERE user_id = ? AND (daily_request_date <> ? OR daily_request_count + ? <= ?)
  AND CAST(? AS BIGINT) <= CAST(? AS BIGINT)`
	// res、err 是条件更新结果与执行失败原因。
	res, err := s.DB.ExecContext(ctx, query, today, delta, delta, today, time.Now().UnixMilli(), userID, today, delta, budget, delta, budget)
	if err != nil {
		return 0, false, err
	}
	// affected 是本次更新是否命中并消耗了额度。
	affected, err := res.RowsAffected()
	if err != nil {
		return 0, false, err
	}
	// used 是更新后的当日计数，用于调用方展示剩余额度。
	var used int
	// readErr 是回读当日计数的失败原因；无记录说明用户没有设置行。
	readErr := s.DB.QueryRowContext(ctx, `SELECT daily_request_count FROM market_settings WHERE user_id = ?`, userID).Scan(&used)
	if errors.Is(readErr, sql.ErrNoRows) {
		return 0, false, nil
	}
	if readErr != nil {
		return 0, false, readErr
	}
	return used, affected > 0, nil
}
