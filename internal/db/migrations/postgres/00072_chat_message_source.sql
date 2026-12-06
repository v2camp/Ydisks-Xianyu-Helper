-- +goose Up
-- 区分 AI 自动回复与人工回复：unknown 表示历史存量或无法判定来源。
ALTER TABLE chat_messages ADD COLUMN source TEXT NOT NULL DEFAULT 'unknown';

-- +goose Down
ALTER TABLE chat_messages DROP COLUMN source;
