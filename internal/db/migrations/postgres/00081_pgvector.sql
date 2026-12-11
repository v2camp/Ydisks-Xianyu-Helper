-- +goose Up
-- 启用 pgvector 扩展，供知识条目向量检索使用。
-- 部署前提：postgres 镜像必须带 pgvector（在部署 .env 设 POSTGRES_IMAGE=pgvector/pgvector:pg17）。
-- 未安装扩展时本迁移会失败；这是刻意的 fail-fast，避免应用在缺少向量能力时静默降级到不可用状态。
CREATE EXTENSION IF NOT EXISTS vector;

-- 向量是派生缓存：条目正文仍是唯一事实源，换模型或维度时按 dimension 重建。
CREATE TABLE IF NOT EXISTS knowledge_embeddings_meta (
    id INTEGER PRIMARY KEY,
    dimension INTEGER NOT NULL DEFAULT 0
);

INSERT INTO knowledge_embeddings_meta (id, dimension)
SELECT 1, 0 WHERE NOT EXISTS (SELECT 1 FROM knowledge_embeddings_meta WHERE id = 1);

-- +goose Down
DROP TABLE IF EXISTS knowledge_embeddings_meta;
DROP EXTENSION IF EXISTS vector;
