-- +goose Up
-- 账号级折扣默认值由 10% 改为 20%（用户 2026-12-10 拍板「存量兜底也改 20%」）。
-- 只回填仍是出厂组合（10% + 100 分）的行；运营显式改过其他值的行一律不动，
-- 避免覆盖用户已保存的定价口径。
--
-- 回滚精确性：Up 先把被改行的 cookie_id 记进备份表，Down 只按备份表恢复，
-- 不会把运营本意就是 20% 的行误改回 10%。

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
