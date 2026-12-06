// chat_ai_pause.go 判定会话级 AI 暂停是否生效。
package engine

import "time"

// chatAIPaused 判断会话级 AI 暂停是否仍在生效。
// until 取 0 表示未暂停、-1 表示一直暂停、正数表示暂停到该 Unix 秒；now 是判定基准时间。
func chatAIPaused(until int64, now time.Time) bool {
	if until == -1 {
		return true
	}
	return until > 0 && until > now.Unix()
}
