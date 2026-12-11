package engine

import (
	"os"
	"strconv"
	"strings"
)

// conversationBudgetEnv 是对话历史字符预算的环境变量名。
const conversationBudgetEnv = "XIANYU_CONVERSATION_HISTORY_RUNES"

// defaultConversationBudgetRunes 是未配置时的历史字符预算。
// 取值保守：10 轮中文对话通常不超过数千字符，4000 只裁剪异常长的会话，
// 首版不改变既有评测样本的行为。
const defaultConversationBudgetRunes = 4000

// resolveHistoryRuneBudget 读取历史字符预算：默认 4000，0 表示不裁剪，非法与负值回落默认。
func resolveHistoryRuneBudget() int {
	// raw 是环境变量原文。
	raw := strings.TrimSpace(os.Getenv(conversationBudgetEnv))
	if raw == "" {
		return defaultConversationBudgetRunes
	}
	// budget 是解析后的字符预算；parseErr 表示不是合法整数。
	budget, parseErr := strconv.Atoi(raw)
	if parseErr != nil || budget < 0 {
		return defaultConversationBudgetRunes
	}
	return budget
}

// trimConversationHistory 按字符预算从最旧一轮开始丢弃历史，至少保留最新一轮。
// turns 保持时间正序；runeBudget 非正表示不裁剪，原样返回。
// 用 rune 数近似 token 数：中文约 1~1.5 字/token，英文单词差异更大，
// 但作为「防止超长会话无限增长」的上界足够，且不引入分词依赖。
func trimConversationHistory(turns []ConversationTurn, runeBudget int) []ConversationTurn {
	if runeBudget <= 0 || len(turns) == 0 {
		return turns
	}
	// used 是已保留轮次的字符总数。
	used := 0
	// start 是保留区间的起始下标，初始值越界表示尚未保留任何轮次。
	start := len(turns)
	for index := len(turns) - 1; index >= 0; index-- { // index 是从最新一轮向最旧遍历的下标。
		// next 是加上当前轮后的字符总数。
		next := used + len([]rune(turns[index].Content))
		// 已经至少保留一轮后仍超预算时停止；最新一轮即使单条超预算也必须保留。
		if next > runeBudget && start < len(turns) {
			break
		}
		used = next
		start = index
	}
	return turns[start:]
}
