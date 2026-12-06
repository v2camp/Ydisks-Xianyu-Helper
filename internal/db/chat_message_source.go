// chat_message_source.go 归一 chat_messages.source 的持久化取值。
package db

import "strings"

// normalizedMessageSource 把空串与未知取值归一到 unknown，阻止非法来源进入持久化层。
func normalizedMessageSource(source string) string {
	switch strings.TrimSpace(source) {
	case "manual", "ai", "keyword", "plugin", "api", "default":
		return strings.TrimSpace(source)
	default:
		return "unknown"
	}
}
