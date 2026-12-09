-- +goose Up
-- 历史存量：本地临时出站行（sent-*）与平台回显行（平台 messageId）各存一份，同一条消息两行。
-- 先让平台行继承临时行的来源，再删除已有平台孪生的临时行；改键并轨由代码在写入时保证，此处只清存量。
UPDATE chat_messages SET source = (
  SELECT local.source FROM chat_messages local
  WHERE local.cookie_id=chat_messages.cookie_id AND local.chat_id=chat_messages.chat_id
    AND local.message_key LIKE 'sent-%' AND local.direction='outgoing' AND local.content=chat_messages.content
    AND local.source<>'unknown' AND ABS(local.sent_at-chat_messages.sent_at)<=10000
  ORDER BY ABS(local.sent_at-chat_messages.sent_at) LIMIT 1)
WHERE direction='outgoing' AND source='unknown' AND EXISTS (
  SELECT 1 FROM chat_messages local
  WHERE local.cookie_id=chat_messages.cookie_id AND local.chat_id=chat_messages.chat_id
    AND local.message_key LIKE 'sent-%' AND local.direction='outgoing' AND local.content=chat_messages.content
    AND local.source<>'unknown' AND ABS(local.sent_at-chat_messages.sent_at)<=10000);

DELETE FROM chat_messages WHERE message_key LIKE 'sent-%' AND direction='outgoing' AND EXISTS (
  SELECT 1 FROM chat_messages p
  WHERE p.cookie_id=chat_messages.cookie_id AND p.chat_id=chat_messages.chat_id
    AND p.message_key<>chat_messages.message_key AND p.direction='outgoing' AND p.content=chat_messages.content
    AND ABS(p.sent_at-chat_messages.sent_at)<=10000);

-- +goose Down
-- 合并不可逆；降级不重建临时行，恢复历史记录须使用升级前数据库备份。
SELECT 1;
