-- +goose Up
-- 会话级 AI 暂停：0=未暂停，-1=一直暂停，正数=暂停到该 Unix 秒。只停自动回复，不停消息落库。
ALTER TABLE chat_sessions ADD COLUMN ai_paused_until INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE chat_sessions DROP COLUMN ai_paused_until;
