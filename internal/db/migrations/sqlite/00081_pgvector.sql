-- +goose Up
-- SQLite 没有 pgvector 对应物：知识条目向量在 SQLite 侧由纯 Go 内存索引承担（internal/knowledge）。
-- 本迁移是刻意的空操作，只为保持双方言迁移编号对齐；不创建任何表。
SELECT 1;

-- +goose Down
SELECT 1;
