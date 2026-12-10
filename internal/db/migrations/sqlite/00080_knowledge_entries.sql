-- +goose Up
-- 知识库条目：通用政策、个性化回答、沟通方法/SOP 的独立存储，供关键词与向量检索融合注入。
-- scope 决定归属：global 跨用户共享，account 按 cookie_id，product 按货品档案主键。
CREATE TABLE IF NOT EXISTS knowledge_entries (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER NOT NULL REFERENCES users(id),
    scope TEXT NOT NULL DEFAULT 'global',
    scope_id TEXT NOT NULL DEFAULT '',
    kind TEXT NOT NULL DEFAULT 'policy',
    title TEXT NOT NULL DEFAULT '',
    content TEXT NOT NULL DEFAULT '',
    enabled INTEGER NOT NULL DEFAULT 1,
    source TEXT NOT NULL DEFAULT 'human',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_knowledge_entries_user_scope ON knowledge_entries(user_id, scope, scope_id);
CREATE INDEX IF NOT EXISTS idx_knowledge_entries_kind ON knowledge_entries(kind);

-- +goose Down
DROP TABLE IF EXISTS knowledge_entries;
