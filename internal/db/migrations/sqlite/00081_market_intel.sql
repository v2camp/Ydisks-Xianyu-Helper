-- +goose Up
-- 市场情报 M1：设置、关键词、标杆店铺、商品、快照、候选与扫描运行。
-- 时间统一 Unix 毫秒；金额统一整数分；market_settings 一行一用户，是采集账号与熔断状态的唯一存放点。
CREATE TABLE IF NOT EXISTS market_settings (
    user_id INTEGER PRIMARY KEY REFERENCES users(id),
    source_cookie_id TEXT NOT NULL DEFAULT '',
    source_seller_id TEXT NOT NULL DEFAULT '',
    enabled INTEGER NOT NULL DEFAULT 1,
    daily_request_date TEXT NOT NULL DEFAULT '',
    daily_request_count INTEGER NOT NULL DEFAULT 0,
    daily_request_budget INTEGER NOT NULL DEFAULT 200,
    blocked_until INTEGER NOT NULL DEFAULT 0,
    blocked_reason TEXT NOT NULL DEFAULT '',
    digest_time TEXT NOT NULL DEFAULT '09:00',
    fee_rate_bp INTEGER NOT NULL DEFAULT 160,
    refund_rate_bp INTEGER NOT NULL DEFAULT 500,
    bargain_rate_bp INTEGER NOT NULL DEFAULT 800,
    target_discount_bp INTEGER NOT NULL DEFAULT 9500,
    created_at INTEGER NOT NULL DEFAULT 0,
    updated_at INTEGER NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_market_settings_source_cookie
    ON market_settings(source_cookie_id) WHERE source_cookie_id <> '';

CREATE TABLE IF NOT EXISTS market_keywords (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER NOT NULL REFERENCES users(id),
    keyword TEXT NOT NULL,
    price_min_cents INTEGER NOT NULL DEFAULT 0,
    price_max_cents INTEGER NOT NULL DEFAULT 0,
    region TEXT NOT NULL DEFAULT '',
    category_id TEXT NOT NULL DEFAULT '',
    exclude_words TEXT NOT NULL DEFAULT '',
    scan_interval_minutes INTEGER NOT NULL DEFAULT 60,
    enabled INTEGER NOT NULL DEFAULT 1,
    last_scanned_at INTEGER NOT NULL DEFAULT 0,
    created_at INTEGER NOT NULL DEFAULT 0,
    updated_at INTEGER NOT NULL DEFAULT 0,
    UNIQUE(user_id, keyword)
);

CREATE TABLE IF NOT EXISTS market_watch_shops (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER NOT NULL REFERENCES users(id),
    seller_id TEXT NOT NULL,
    seller_nick TEXT NOT NULL DEFAULT '',
    label TEXT NOT NULL DEFAULT '',
    enabled INTEGER NOT NULL DEFAULT 1,
    last_scanned_at INTEGER NOT NULL DEFAULT 0,
    created_at INTEGER NOT NULL DEFAULT 0,
    updated_at INTEGER NOT NULL DEFAULT 0,
    UNIQUE(user_id, seller_id)
);

CREATE TABLE IF NOT EXISTS market_listings (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER NOT NULL REFERENCES users(id),
    source_cookie_id TEXT NOT NULL,
    item_id TEXT NOT NULL,
    title TEXT NOT NULL DEFAULT '',
    price_cents INTEGER NOT NULL DEFAULT 0,
    category_id TEXT NOT NULL DEFAULT '',
    region TEXT NOT NULL DEFAULT '',
    seller_id TEXT NOT NULL DEFAULT '',
    seller_nick TEXT NOT NULL DEFAULT '',
    seller_kind TEXT NOT NULL DEFAULT 'unknown',
    want_count INTEGER NOT NULL DEFAULT 0,
    published_at INTEGER NOT NULL DEFAULT 0,
    first_seen_at INTEGER NOT NULL DEFAULT 0,
    last_seen_at INTEGER NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'active',
    fingerprint TEXT NOT NULL DEFAULT '',
    risk_flags_json TEXT NOT NULL DEFAULT '[]',
    detail_json TEXT NOT NULL DEFAULT '',
    UNIQUE(user_id, source_cookie_id, item_id)
);
CREATE INDEX IF NOT EXISTS idx_market_listings_user_fingerprint ON market_listings(user_id, fingerprint);
CREATE INDEX IF NOT EXISTS idx_market_listings_user_category ON market_listings(user_id, category_id);

CREATE TABLE IF NOT EXISTS market_listing_snapshots (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    listing_id INTEGER NOT NULL REFERENCES market_listings(id) ON DELETE CASCADE,
    observed_at INTEGER NOT NULL,
    price_cents INTEGER NOT NULL DEFAULT 0,
    want_count INTEGER NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'active'
);
CREATE INDEX IF NOT EXISTS idx_market_listing_snapshots_listing ON market_listing_snapshots(listing_id, observed_at);

CREATE TABLE IF NOT EXISTS market_candidates (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER NOT NULL REFERENCES users(id),
    listing_id INTEGER NOT NULL REFERENCES market_listings(id) ON DELETE CASCADE,
    cluster_key TEXT NOT NULL DEFAULT '',
    cluster_median_cents INTEGER NOT NULL DEFAULT 0,
    cluster_size INTEGER NOT NULL DEFAULT 0,
    score INTEGER NOT NULL DEFAULT 0,
    score_breakdown_json TEXT NOT NULL DEFAULT '{}',
    est_revenue_cents INTEGER NOT NULL DEFAULT 0,
    est_cost_cents INTEGER NOT NULL DEFAULT 0,
    est_margin_cents INTEGER NOT NULL DEFAULT 0,
    est_roi_bp INTEGER NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'new',
    note TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL DEFAULT 0,
    updated_at INTEGER NOT NULL DEFAULT 0,
    UNIQUE(user_id, listing_id)
);
CREATE INDEX IF NOT EXISTS idx_market_candidates_user_score ON market_candidates(user_id, status, score DESC);

CREATE TABLE IF NOT EXISTS market_scan_runs (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER NOT NULL REFERENCES users(id),
    source_cookie_id TEXT NOT NULL DEFAULT '',
    kind TEXT NOT NULL,
    target TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL,
    scanned_count INTEGER NOT NULL DEFAULT 0,
    new_count INTEGER NOT NULL DEFAULT 0,
    candidate_count INTEGER NOT NULL DEFAULT 0,
    stop_reason TEXT NOT NULL DEFAULT '',
    error_kind TEXT NOT NULL DEFAULT '',
    started_at INTEGER NOT NULL DEFAULT 0,
    finished_at INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_market_scan_runs_user ON market_scan_runs(user_id, started_at DESC);

-- +goose Down
DROP TABLE IF EXISTS market_scan_runs;
DROP TABLE IF EXISTS market_candidates;
DROP TABLE IF EXISTS market_listing_snapshots;
DROP TABLE IF EXISTS market_listings;
DROP TABLE IF EXISTS market_watch_shops;
DROP TABLE IF EXISTS market_keywords;
DROP TABLE IF EXISTS market_settings;
