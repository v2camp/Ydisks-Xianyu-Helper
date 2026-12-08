-- +goose Up
-- 运营 Agent 回合埋点：记录每次回合的终态、失败归因、轮次、工具调用数与耗时。
-- 只用于统计与排查，不参与业务判定；纳入 CleanupRetention 30 天清理。
CREATE TABLE IF NOT EXISTS ops_turn_log (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id INTEGER NOT NULL,
  thread_id INTEGER NOT NULL,
  status TEXT NOT NULL,
  error_kind TEXT NOT NULL DEFAULT '',
  rounds_used INTEGER NOT NULL DEFAULT 0,
  tool_calls INTEGER NOT NULL DEFAULT 0,
  duration_ms INTEGER NOT NULL DEFAULT 0,
  created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_ops_turn_log_user_created ON ops_turn_log(user_id, created_at DESC);

-- +goose Down
DROP INDEX IF EXISTS idx_ops_turn_log_user_created;
DROP TABLE IF EXISTS ops_turn_log;
