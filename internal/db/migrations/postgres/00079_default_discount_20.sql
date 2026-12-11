-- +goose Up
-- 账号级折扣默认值由 10% 改为 20%（用户 2026-12-10 拍板「存量兜底也改 20%」）。
-- 先改列默认值，让新账号直接得到 20%；再回填仍是出厂组合（10% + 100 分）的存量行。
-- 运营显式改过其他值的行一律不动。

ALTER TABLE ai_reply_settings ALTER COLUMN max_discount_percent SET DEFAULT 20;

CREATE TABLE IF NOT EXISTS _migration_00079_backfill (
    cookie_id TEXT PRIMARY KEY
);

INSERT INTO _migration_00079_backfill (cookie_id)
SELECT cookie_id FROM ai_reply_settings
WHERE max_discount_percent = 10 AND max_discount_amount = 100;

UPDATE ai_reply_settings
SET max_discount_percent = 20
WHERE cookie_id IN (SELECT cookie_id FROM _migration_00079_backfill);

-- +goose Down
UPDATE ai_reply_settings
SET max_discount_percent = 10
WHERE cookie_id IN (SELECT cookie_id FROM _migration_00079_backfill);

DROP TABLE IF EXISTS _migration_00079_backfill;

ALTER TABLE ai_reply_settings ALTER COLUMN max_discount_percent SET DEFAULT 10;
