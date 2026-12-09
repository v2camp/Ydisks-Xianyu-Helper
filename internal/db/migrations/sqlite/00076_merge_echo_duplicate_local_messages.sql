-- +goose Up
-- 00075 只清理了 sent- 前缀的临时行；人工发送落库使用 local- 前缀，同样会在平台回显后留下孪生行。
-- 这里按「非平台键（不以 .PNM 结尾）」统一识别本地行，补做同样的来源继承与孪生删除。
UPDATE chat_messages SET source = (
  SELECT local.source FROM chat_messages local
  WHERE local.cookie_id=chat_messages.cookie_id AND local.chat_id=chat_messages.chat_id
    AND local.message_key NOT LIKE '%.PNM' AND local.direction='outgoing' AND local.content=chat_messages.content
    AND local.source<>'unknown' AND ABS(local.sent_at-chat_messages.sent_at)<=10000
  ORDER BY ABS(local.sent_at-chat_messages.sent_at) LIMIT 1)
WHERE direction='outgoing' AND source='unknown' AND EXISTS (
  SELECT 1 FROM chat_messages local
  WHERE local.cookie_id=chat_messages.cookie_id AND local.chat_id=chat_messages.chat_id
    AND local.message_key NOT LIKE '%.PNM' AND local.direction='outgoing' AND local.content=chat_messages.content
    AND local.source<>'unknown' AND ABS(local.sent_at-chat_messages.sent_at)<=10000);

DELETE FROM chat_messages WHERE message_key NOT LIKE '%.PNM' AND direction='outgoing' AND EXISTS (
  SELECT 1 FROM chat_messages p
  WHERE p.cookie_id=chat_messages.cookie_id AND p.chat_id=chat_messages.chat_id
    AND p.message_key<>chat_messages.message_key AND p.direction='outgoing' AND p.content=chat_messages.content
    AND ABS(p.sent_at-chat_messages.sent_at)<=10000);

-- +goose Down
-- 合并不可逆；降级不重建临时行，恢复历史记录须使用升级前数据库备份。
SELECT 1;
