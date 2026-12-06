// chat_message_source.go 把引擎侧回复来源映射为 chat_messages.source 的持久化取值。
package adapter

import "strings"

// engineReplySourceToPersisted 映射引擎回复来源；空串与未知取值一律 unknown。
// 不能回落成 manual：猜错会让 AI 回复伪装成人工回复，比不标注更糟。
func engineReplySourceToPersisted(source string) string {
	switch strings.TrimSpace(source) {
	case "API":
		return "api"
	case "关键词":
		return "keyword"
	case "PLUGIN":
		return "plugin"
	case "AI":
		return "ai"
	case "默认":
		return "default"
	default:
		return "unknown"
	}
}
