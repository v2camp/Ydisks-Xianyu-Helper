// sanitize.go 净化运营线程消息中的模型工具标记。
//
// 部分模型会绕过 OpenAI 的 tool_calls 字段，把工具调用直接写成正文标记
// （<｜｜DSML｜｜ calls> / <｜｜DSML｜｜ invoke> / <｜｜DSML｜｜ parameter>）。运营后台既要把这类
// 回复写进线程，也会读取写入之前的历史脏数据，因此这里提供一处可复用的净化：
// 写入侧在落库前清洗，读取侧在映射时清洗，历史行无需回改数据库即可干净展示。
// 架构规则要求 opschat 不依赖 internal/agent，故本文件自持一套精简正则实现。

package opschat

import (
	"regexp"
	"strings"
)

const (
	// sanitizeMaxRounds 是删除标记的最大轮数。
	// 嵌套标记被删掉外层后，内层才会露出成对形态，因此需要反复扫描；
	// 设上限是为了让畸形输入也能在有限步内收敛，而不是死循环。
	sanitizeMaxRounds = 8
)

var (
	// sanitizeMarkupBlockPattern 匹配一对完整的工具标记块：开标签到其后第一个闭标签。
	// 区间整体删除，避免块内的参数原文（订单号、卡密等）漏进正文；
	// 标签体限定在同一行内，防止被截断的开标签把后续正文一起吞掉。
	sanitizeMarkupBlockPattern = regexp.MustCompile(`(?is)<\s*[｜|]+\s*｜DSML｜\s*[｜|]+[^>\n]*>.*?<\s*/\s*[｜|]+\s*｜DSML｜\s*[｜|]+[^>\n]*>`)

	// sanitizeMarkupTagPattern 匹配单个带 `>` 的标记标签，兼容全角与半角竖线、畸形多余竖线。
	sanitizeMarkupTagPattern = regexp.MustCompile(`(?i)<\s*/?\s*[｜|]+\s*｜DSML｜\s*[｜|]+[^>\n]*>`)

	// sanitizeMarkupResiduePattern 匹配被截断的标记开头：不要求存在 `>`，
	// 并吞掉紧随其后的标签名片段，避免留下「call」「inv」这类半截关键字。
	sanitizeMarkupResiduePattern = regexp.MustCompile(`(?i)<\s*/?\s*[｜|]+\s*｜DSML｜\s*[｜|]+[ \t]*[A-Za-z_]*`)

	// sanitizeSpecialTokenPattern 匹配 <|…|> 形态的特殊 token，例如 <|endoftext|>。
	// 名字必须是字母数字下划线且至少含一个字母：纯数字的 <|5|> 更像人工编号，
	// 保留它可以避免把订单编号与阈值比较符号误删。
	sanitizeSpecialTokenPattern = regexp.MustCompile(`<\s*[｜|]+\s*[A-Za-z0-9_]*[A-Za-z][A-Za-z0-9_]*\s*[｜|]+\s*>`)

	// sanitizeBlankLinePattern 匹配三个及以上连续换行，用于把多余空行压成一个空行。
	sanitizeBlankLinePattern = regexp.MustCompile(`(?:\r?\n){3,}`)
)

// SanitizeContent 清除正文中的模型工具标记块与残留 token，
// 把三个及以上连续换行压成一个空行，并去掉首尾空白。
// 对不含标记的纯文本只做空行与首尾空白归一，结果可安全重复调用（幂等）。
func SanitizeContent(content string) string {
	// text 是逐轮删除标记后的正文。
	text := content
	// round 是当前的删除轮次，用于给畸形嵌套标记设收敛上限。
	for round := 0; round < sanitizeMaxRounds; round++ {
		// cleaned 是本轮删掉块、标签、残留 token 与特殊 token 后的正文。
		cleaned := sanitizeMarkupBlockPattern.ReplaceAllString(text, "")
		cleaned = sanitizeMarkupTagPattern.ReplaceAllString(cleaned, "")
		cleaned = sanitizeMarkupResiduePattern.ReplaceAllString(cleaned, "")
		cleaned = sanitizeSpecialTokenPattern.ReplaceAllString(cleaned, "")
		// 本轮没有变化说明标记已删干净，后续轮次只会重复同样的替换。
		if cleaned == text {
			break
		}
		text = cleaned
	}
	return strings.TrimSpace(sanitizeBlankLinePattern.ReplaceAllString(text, "\n\n"))
}
