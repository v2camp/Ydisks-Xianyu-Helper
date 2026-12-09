// chat_echo_merge.go 把平台回显的出站消息与本地临时行并轨，避免同一条消息在库中留下两行。
package db

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// echoMergeWindowMS 是本地临时行与平台回显允许的时间偏差，与已读回执继承保持同一口径。
const echoMergeWindowMS = 10_000

// platformMessageKeySuffix 是平台消息键的后缀；本地生成的出站键（sent- 与 local-）永不以它结尾。
const platformMessageKeySuffix = ".PNM"

// adoptOutgoingEchoRow 把本地临时出站消息改键为平台消息键，返回命中的行 id。
// 只处理出站平台消息（键以 .PNM 结尾）且存在同内容、同会话、时间偏差在窗口内的本地行；
// 本地键有两类前缀：引擎/自动化发送的 sent- 与人工发送的 local-，按「非平台键」统一识别。
// 命中时保留该行的 source/status/read_status，仅改写键与时间，因此「谁生成的」不会丢。
// 平台行已存在、或找不到内容一致的临时行时返回 0，由调用方走既有幂等插入路径。
// 同一内容在窗口内有多条临时行时按时间就近配对：可能互换配对，但既不丢行也不多行。
func adoptOutgoingEchoRow(ctx context.Context, tx *sql.Tx, message ChatMessage) (int64, error) {
	if message.Direction != "outgoing" || !strings.HasSuffix(message.MessageKey, platformMessageKeySuffix) {
		return 0, nil
	}
	// existing 表示平台键是否已经有行；有则保持既有幂等语义，不再改键。
	var existing int64
	// err 是平台键存在性查询的失败原因。
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM chat_messages WHERE cookie_id=? AND message_key=?`,
		message.CookieID, message.MessageKey).Scan(&existing); err != nil {
		return 0, err
	}
	if existing > 0 {
		return 0, nil
	}
	// localID 是同内容临时行的主键；内容或时间不匹配时视为不同消息。
	var localID int64
	// err 是同内容临时行的查询结果；没有命中时由 ErrNoRows 分支返回 0。
	err := tx.QueryRowContext(ctx, `SELECT id FROM chat_messages
		WHERE cookie_id=? AND chat_id=? AND direction='outgoing' AND message_key NOT LIKE ?
		  AND content=? AND ABS(sent_at-?)<=?
		ORDER BY ABS(sent_at-?) LIMIT 1`,
		message.CookieID, message.ChatID, "%"+platformMessageKeySuffix, message.Content, message.SentAt, echoMergeWindowMS, message.SentAt).Scan(&localID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	// updateErr 是改键语句的失败原因；失败即回滚，避免半并轨。
	if _, updateErr := tx.ExecContext(ctx, `UPDATE chat_messages SET message_key=?,sent_at=? WHERE id=?`,
		message.MessageKey, message.SentAt, localID); updateErr != nil {
		return 0, updateErr
	}
	return localID, nil
}
