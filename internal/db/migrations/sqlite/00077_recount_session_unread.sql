-- +goose Up
-- 归一后的未读数只增不减，历史误判（只有系统卡片的会话回退平台红点）留下的存量值无法自行回落。
-- 对本地已有消息行的会话，按消息级真实未读重算一次；本地没有任何消息行的会话保持平台红点。
UPDATE chat_sessions SET unread_count = (
  SELECT COUNT(*) FROM chat_messages m
  WHERE m.cookie_id=chat_sessions.cookie_id AND m.chat_id=chat_sessions.chat_id
    AND m.direction='incoming' AND m.message_type<>'system' AND m.read_status<>2)
WHERE EXISTS (
  SELECT 1 FROM chat_messages m2
  WHERE m2.cookie_id=chat_sessions.cookie_id AND m2.chat_id=chat_sessions.chat_id);

-- +goose Down
-- 重算不可逆；降级不恢复被清零的红点，恢复历史记录须使用升级前数据库备份。
SELECT 1;
