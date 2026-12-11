-- +goose Up
-- 知识库条目：与 SQLite 00080 对齐；布尔列用 INTEGER 0/1。
CREATE TABLE IF NOT EXISTS knowledge_entries (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id),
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
