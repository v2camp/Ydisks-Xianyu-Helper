package db

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// ErrMarketListingNotFound 表示请求的市场商品不存在或不属于当前用户。
var ErrMarketListingNotFound = errors.New("市场商品不存在")

// MarketListing 是市场商品的持久化模型：一行对应一个用户采集到的一个平台商品。
// 金额单位为分，时间单位为 Unix 毫秒；detail_json 只保存裁剪后的公开字段。
type MarketListing struct {
	// ID 是本地主键。
	ID int64
	// UserID 是商品归属用户，所有查询都按它隔离。
	UserID int64
	// SourceCookieID 是采集该商品时使用的账号标识。
	SourceCookieID string
	// ItemID 是平台商品标识。
	ItemID string
	// Title 是商品标题原文。
	Title string
	// PriceCents 是商品标价，单位分。
	PriceCents int64
	// CategoryID 是平台类目标识，用于聚类分组。
	CategoryID string
	// Region 是商品所在地区文本。
	Region string
	// SellerID 是平台卖家标识。
	SellerID string
	// SellerNick 是卖家昵称。
	SellerNick string
	// SellerKind 是卖家类型：personal、shop 或 unknown。
	SellerKind string
	// WantCount 是平台的想要数，仅作热度代理，不等于成交量。
	WantCount int
	// PublishedAt 是平台上架时间，Unix 毫秒；未知时为 0。
	PublishedAt int64
	// FirstSeenAt 是本地首次发现时间，Unix 毫秒，后续更新不覆盖。
	FirstSeenAt int64
	// LastSeenAt 是最近一次观测时间，Unix 毫秒。
	LastSeenAt int64
	// Status 是商品状态：active、gone 或 unknown。
	Status string
	// Fingerprint 是归一化标题的指纹，用于同款聚类。
	Fingerprint string
	// RiskFlagsJSON 是风险标记的 JSON 数组文本。
	RiskFlagsJSON string
	// DetailJSON 是裁剪后的商品公开详情 JSON 文本。
	DetailJSON string
}

// MarketListingStore 持有市场商品的 SQL 操作与数据库方言。
type MarketListingStore struct {
	// DB 是市场商品所在数据库连接。
	DB *sql.DB
	// Dialect 决定方言相关的 upsert 与占位符写法。
	Dialect Dialect
}

// NewMarketListingStore 创建市场商品仓储。
func NewMarketListingStore(db *sql.DB, dialect Dialect) *MarketListingStore {
	return &MarketListingStore{DB: db, Dialect: dialect}
}

// marketListingColumns 是商品表读取列的顺序，供 Get 与 List 共用。
const marketListingColumns = `id, user_id, source_cookie_id, item_id, title, price_cents, category_id,
region, seller_id, seller_nick, seller_kind, want_count, published_at, first_seen_at, last_seen_at,
status, fingerprint, risk_flags_json, detail_json`

// scanMarketListing 把当前行扫描为商品模型；row 是 QueryRow 或 Rows 的扫描入口。
func scanMarketListing(row interface{ Scan(...any) error }) (MarketListing, error) {
	// listing 是当前行的扫描结果。
	var listing MarketListing
	// err 是当前行扫描失败的原因。
	err := row.Scan(
		&listing.ID, &listing.UserID, &listing.SourceCookieID, &listing.ItemID, &listing.Title,
		&listing.PriceCents, &listing.CategoryID, &listing.Region, &listing.SellerID, &listing.SellerNick,
		&listing.SellerKind, &listing.WantCount, &listing.PublishedAt, &listing.FirstSeenAt, &listing.LastSeenAt,
		&listing.Status, &listing.Fingerprint, &listing.RiskFlagsJSON, &listing.DetailJSON,
	)
	return listing, err
}

// Upsert 写入或更新一条市场商品；created 表示本次是否新建。
// 更新时保留 first_seen_at，只刷新观测字段与 last_seen_at。
func (s *MarketListingStore) Upsert(ctx context.Context, listing MarketListing) (int64, bool, error) {
	// now 是本次写入使用的 Unix 毫秒时间戳。
	now := time.Now().UnixMilli()
	// firstSeen、lastSeen 是写入使用的首次与最近观测时间。
	firstSeen := listing.FirstSeenAt
	if firstSeen <= 0 {
		firstSeen = now
	}
	// lastSeen 是写入使用的最近观测时间，缺失时回落到首次观测时间。
	lastSeen := listing.LastSeenAt
	if lastSeen <= 0 {
		lastSeen = firstSeen
	}
	// status、sellerKind、riskFlags 是列默认值的应用层兜底。
	status := listing.Status
	if status == "" {
		status = "active"
	}
	// sellerKind 是卖家类型，空值按未知处理。
	sellerKind := listing.SellerKind
	if sellerKind == "" {
		sellerKind = "unknown"
	}
	// riskFlags 是风险标记 JSON，空值落库为空数组。
	riskFlags := listing.RiskFlagsJSON
	if riskFlags == "" {
		riskFlags = "[]"
	}
	// insertQuery 是冲突即忽略的插入；冲突说明同键商品已存在。
	insertQuery := `INSERT INTO market_listings
(user_id, source_cookie_id, item_id, title, price_cents, category_id, region, seller_id, seller_nick,
seller_kind, want_count, published_at, first_seen_at, last_seen_at, status, fingerprint, risk_flags_json, detail_json)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)` +
		dialectInsertIgnore(s.Dialect, []string{"user_id", "source_cookie_id", "item_id"})
	// res、err 是插入结果与执行失败原因。
	res, err := s.DB.ExecContext(ctx, insertQuery,
		listing.UserID, listing.SourceCookieID, listing.ItemID, listing.Title, listing.PriceCents,
		listing.CategoryID, listing.Region, listing.SellerID, listing.SellerNick, sellerKind,
		listing.WantCount, listing.PublishedAt, firstSeen, lastSeen, status, listing.Fingerprint,
		riskFlags, listing.DetailJSON,
	)
	if err != nil {
		return 0, false, err
	}
	// affected 是插入命中行数；0 表示同键已存在，需要走更新分支。
	affected, err := res.RowsAffected()
	if err != nil {
		return 0, false, err
	}
	// created 表示本次是否新建商品。
	created := affected > 0
	if !created {
		// updateQuery 只刷新可变字段，first_seen_at 保持首次值。
		updateQuery := `UPDATE market_listings SET title = ?, price_cents = ?, category_id = ?, region = ?,
seller_id = ?, seller_nick = ?, seller_kind = ?, want_count = ?, published_at = ?, last_seen_at = ?,
status = ?, fingerprint = ?, risk_flags_json = ?, detail_json = ?
WHERE user_id = ? AND source_cookie_id = ? AND item_id = ?`
		if // _, updateErr 是更新结果与失败原因。
		_, updateErr := s.DB.ExecContext(ctx, updateQuery,
			listing.Title, listing.PriceCents, listing.CategoryID, listing.Region, listing.SellerID,
			listing.SellerNick, sellerKind, listing.WantCount, listing.PublishedAt, lastSeen, status,
			listing.Fingerprint, riskFlags, listing.DetailJSON,
			listing.UserID, listing.SourceCookieID, listing.ItemID,
		); updateErr != nil {
			return 0, false, updateErr
		}
	}
	// id 是该商品的主键。
	var id int64
	if // scanErr 是读取主键的错误。
	scanErr := s.DB.QueryRowContext(ctx,
		`SELECT id FROM market_listings WHERE user_id = ? AND source_cookie_id = ? AND item_id = ?`,
		listing.UserID, listing.SourceCookieID, listing.ItemID).Scan(&id); scanErr != nil {
		return 0, false, scanErr
	}
	return id, created, nil
}

// GetByItem 按用户、采集账号与平台商品读取商品；不存在时 found 为 false。
func (s *MarketListingStore) GetByItem(ctx context.Context, userID int64, sourceCookieID, itemID string) (MarketListing, bool, error) {
	// query 是按唯一键读取商品的参数化语句。
	query := `SELECT ` + marketListingColumns + ` FROM market_listings
WHERE user_id = ? AND source_cookie_id = ? AND item_id = ?`
	// listing、err 是扫描出的商品与扫描失败原因。
	listing, err := scanMarketListing(s.DB.QueryRowContext(ctx, query, userID, sourceCookieID, itemID))
	if errors.Is(err, sql.ErrNoRows) {
		return MarketListing{}, false, nil
	}
	if err != nil {
		return MarketListing{}, false, err
	}
	return listing, true, nil
}

// GetByID 按用户与主键读取商品；不存在或跨用户时 found 为 false。
func (s *MarketListingStore) GetByID(ctx context.Context, userID, id int64) (MarketListing, bool, error) {
	// query 是按主键读取商品的参数化语句。
	query := `SELECT ` + marketListingColumns + ` FROM market_listings WHERE id = ? AND user_id = ?`
	// listing、err 是扫描出的商品与扫描失败原因。
	listing, err := scanMarketListing(s.DB.QueryRowContext(ctx, query, id, userID))
	if errors.Is(err, sql.ErrNoRows) {
		return MarketListing{}, false, nil
	}
	if err != nil {
		return MarketListing{}, false, err
	}
	return listing, true, nil
}

// ListActive 按用户读取最近观测的在售商品，供聚类与重算使用。
func (s *MarketListingStore) ListActive(ctx context.Context, userID int64, limit int) ([]MarketListing, error) {
	if limit <= 0 || limit > 500 {
		limit = 500
	}
	// query 按最近观测时间倒序取在售商品。
	query := `SELECT ` + marketListingColumns + ` FROM market_listings
WHERE user_id = ? AND status = 'active' ORDER BY last_seen_at DESC, id DESC LIMIT ?`
	// rows、err 是在售商品结果集与查询失败原因。
	rows, err := s.DB.QueryContext(ctx, query, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	// listings 是累积结果。
	listings := make([]MarketListing, 0, 16)
	for rows.Next() {
		// listing 是当前行扫描结果。
		listing, scanErr := scanMarketListing(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		listings = append(listings, listing)
	}
	return listings, rows.Err()
}

// InsertSnapshot 追加一条商品观测快照，不覆盖历史记录。
func (s *MarketListingStore) InsertSnapshot(ctx context.Context, listingID, observedAt, priceCents int64, wantCount int, status string) error {
	if status == "" {
		status = "active"
	}
	// query 是快照插入语句。
	query := `INSERT INTO market_listing_snapshots (listing_id, observed_at, price_cents, want_count, status)
VALUES (?, ?, ?, ?, ?)`
	// err 是快照插入失败的原因。
	_, err := s.DB.ExecContext(ctx, query, listingID, observedAt, priceCents, wantCount, status)
	return err
}
