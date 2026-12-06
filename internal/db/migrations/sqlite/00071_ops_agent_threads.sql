-- +goose Up
-- 运营 Agent 后台对话：按日线程、线程消息、通道端点、待确认动作与动作审计。
-- 时间列统一 Unix 毫秒；旧 ops_conversations/ops_messages 保留服务 QQ 命令留痕。
CREATE TABLE IF NOT EXISTS ops_threads (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id BIGINT NOT NULL,
    thread_date TEXT NOT NULL,
    title TEXT NOT NULL DEFAULT '',
    last_message_at BIGINT NOT NULL DEFAULT 0,
    last_message_preview TEXT NOT NULL DEFAULT '',
    created_at BIGINT NOT NULL DEFAULT 0,
    updated_at BIGINT NOT NULL DEFAULT 0,
    UNIQUE(user_id, thread_date)
);
CREATE INDEX IF NOT EXISTS idx_ops_threads_user_recent ON ops_threads(user_id, last_message_at DESC);

CREATE TABLE IF NOT EXISTS ops_thread_messages (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    thread_id BIGINT NOT NULL,
    actor TEXT NOT NULL,
    source_channel TEXT NOT NULL DEFAULT 'web',
    direction TEXT NOT NULL,
    content TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'sent',
    pending_action_id BIGINT NOT NULL DEFAULT 0,
    created_at BIGINT NOT NULL DEFAULT 0,
    FOREIGN KEY(thread_id) REFERENCES ops_threads(id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS idx_ops_thread_messages_thread ON ops_thread_messages(thread_id, id DESC);

CREATE TABLE IF NOT EXISTS ops_channel_endpoints (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id BIGINT NOT NULL,
    channel TEXT NOT NULL,
    target TEXT NOT NULL DEFAULT '',
    label TEXT NOT NULL DEFAULT '',
    enabled INTEGER NOT NULL DEFAULT 1,
    status TEXT NOT NULL DEFAULT 'unconfigured',
    created_at BIGINT NOT NULL DEFAULT 0,
    updated_at BIGINT NOT NULL DEFAULT 0,
    UNIQUE(user_id, channel, target)
);

CREATE TABLE IF NOT EXISTS ops_pending_actions (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id BIGINT NOT NULL,
    thread_id BIGINT NOT NULL,
    tool_name TEXT NOT NULL,
    arguments_json TEXT NOT NULL DEFAULT '',
    summary TEXT NOT NULL DEFAULT '',
    risk TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'pending',
    result_summary TEXT NOT NULL DEFAULT '',
    created_at BIGINT NOT NULL DEFAULT 0,
    expires_at BIGINT NOT NULL DEFAULT 0,
    resolved_at BIGINT NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_ops_pending_actions_thread ON ops_pending_actions(user_id, thread_id, status);

CREATE TABLE IF NOT EXISTS ops_action_audit (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id BIGINT NOT NULL,
    thread_id BIGINT NOT NULL,
    pending_action_id BIGINT NOT NULL DEFAULT 0,
    tool_name TEXT NOT NULL,
    arguments_json TEXT NOT NULL DEFAULT '',
    risk TEXT NOT NULL DEFAULT '',
    decision TEXT NOT NULL DEFAULT '',
    result TEXT NOT NULL DEFAULT '',
    error_kind TEXT NOT NULL DEFAULT '',
    created_at BIGINT NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_ops_action_audit_user ON ops_action_audit(user_id, created_at DESC);

-- +goose Down
DROP INDEX IF EXISTS idx_ops_action_audit_user;
DROP TABLE IF EXISTS ops_action_audit;
DROP INDEX IF EXISTS idx_ops_pending_actions_thread;
DROP TABLE IF EXISTS ops_pending_actions;
DROP TABLE IF EXISTS ops_channel_endpoints;
DROP INDEX IF EXISTS idx_ops_thread_messages_thread;
DROP TABLE IF EXISTS ops_thread_messages;
DROP INDEX IF EXISTS idx_ops_threads_user_recent;
DROP TABLE IF EXISTS ops_threads;
