# pgvector 部署说明

## 为什么需要

知识库的语义检索优先使用 PostgreSQL 的 `pgvector`（`internal/knowledge/vectorstore_pg.go`）。
SQLite 侧不依赖扩展，由纯 Go 余弦索引承担；PG 侧需要扩展才能真正启用。

## 部署改动（唯一一处）

生产 postgres 镜像由环境变量控制，`compose.yml` 无需修改：

```dotenv
# 部署根目录 .env
POSTGRES_IMAGE=pgvector/pgvector:pg17
```

改完后重建 postgres 容器。数据在命名卷 `postgres_data` 中，容器重建不丢数据，但**必须先备份**。

```bash
docker compose -p ydisks-xianyu-helper exec -T postgres pg_dump -U "$POSTGRES_USER" "$POSTGRES_DB" > backup.sql
docker compose -p ydisks-xianyu-helper up -d postgres
```

## 迁移行为

- `00081_pgvector.sql` 在 PG 侧执行 `CREATE EXTENSION IF NOT EXISTS vector` 并创建维度元表。
- 镜像未升级时该迁移会失败，应用启动即报错——这是刻意的 fail-fast，避免"以为启用了向量检索"。
- SQLite 侧 `00081_pgvector.sql` 是空格操作，只为保持双方言迁移编号对齐。

## 回滚

1. 把 `.env` 的 `POSTGRES_IMAGE` 改回 `postgres:17-trixie`。
2. 若已执行 00081 的 Down，扩展与元表会被删除；若未执行，直接回退镜像即可。

## 验证

```bash
docker exec -i ydisks-xianyu-helper-postgres-1 psql -U xianyu -d xianyu -c "SELECT extname FROM pg_extension WHERE extname='vector';"
```

有且仅有一行 `vector` 即成功。
