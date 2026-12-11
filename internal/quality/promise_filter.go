// promise_filter.go 过滤人工回复里的个案承诺，避免被抽成通用话术后对所有买家复述。
//
// 设计取舍：通用政策（发货时效、格式、能不能改）必须原样保留；个案让利、订单号、
// 具体人名必须剔除。人名识别依赖语义，这里只覆盖带称谓的人名与常见占位示例名，
// 其余仍需人工复核——过滤器的目标是降低风险，不是替代确认。
package quality

import (
	"regexp"
	"strings"
)

// promisePattern 是一条需要整句剔除的个案表述规则。
type promisePattern struct {
	// reason 是命中后写进说明的中文原因。
	reason string
	// re 是匹配规则。
	re *regexp.Regexp
}

// promisePatterns 是个案表述规则表；顺序决定说明的输出顺序。
var promisePatterns = []promisePattern{
	{reason: "订单号", re: regexp.MustCompile(`(订单|定单|单号)\s*[:：]?\s*[0-9]{4,}`)},
	{reason: "个案让利", re: regexp.MustCompile(`仅此一次|这次特殊|下不为例|只此一次|特批|特例|单独给你|给你留`)},
	{reason: "金额让利", re: regexp.MustCompile(`(便宜|少收|少要|抹零|优惠)\s*[0-9]+(\.[0-9]+)?\s*(元|块)`)},
	{reason: "带称谓的人名", re: regexp.MustCompile(`[\p{Han}]{1,3}(先生|女士|同学|老板|小姐姐|小哥哥)`)},
	{reason: "显式姓名", re: regexp.MustCompile(`(姓名|买家名|客户名)\s*[:：]\s*\S+`)},
}

// placeholderNames 是文档与测试中常见的占位示例名；出现即视为个案信息。
var placeholderNames = []string{"张三", "李四", "王五", "赵六", "小明", "小红", "老王", "小张"}

// clauseSeparators 是分句标点；剔除粒度是分句，避免整段政策被误删。
const clauseSeparators = "。；;！!？?\n"

// SanitizeProposal 过滤文本中的个案承诺，返回清洗后文本与被移除片段的说明。
// 说明按「原因：原文片段」组织，供运营在回写前复核删掉了什么。
func SanitizeProposal(text string) (string, []string) {
	// trimmed 是去首尾空白的原文。
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return "", nil
	}
	// removals 是被移除片段的原因说明。
	removals := make([]string, 0, 4)
	// kept 是保留的分句。
	kept := make([]string, 0, 8)
	// clause 是当前分句（含其后的分隔符）。
	for _, clause := range splitClauses(trimmed) {
		// body 是去空白后的分句正文。
		body := strings.TrimSpace(strings.TrimRight(clause, clauseSeparators))
		if body == "" {
			continue
		}
		// reason 是该分句被判为个案表述的原因；空串表示可保留。
		reason := matchReason(body)
		if reason == "" {
			kept = append(kept, body)
			continue
		}
		removals = append(removals, reason+"："+body)
	}
	// result 是重新拼接后的文本。
	result := strings.Join(kept, "。")
	if len(kept) > 0 {
		result += "。"
	}
	return result, removals
}

// splitClauses 按分句标点切分，保留分隔符以便判断原句边界。
func splitClauses(text string) []string {
	// clauses 是切分结果。
	clauses := make([]string, 0, 8)
	// current 是当前累积的分句。
	var current strings.Builder
	// char 是当前遍历到的字符。
	for _, char := range text {
		current.WriteRune(char)
		if strings.ContainsRune(clauseSeparators, char) {
			clauses = append(clauses, current.String())
			current.Reset()
		}
	}
	if current.Len() > 0 {
		clauses = append(clauses, current.String())
	}
	return clauses
}

// matchReason 返回该分句命中个案表述的原因；未命中返回空串。
func matchReason(clause string) string {
	// pattern 是当前待匹配规则。
	for _, pattern := range promisePatterns {
		if pattern.re.MatchString(clause) {
			return pattern.reason
		}
	}
	// name 是当前占位示例名。
	for _, name := range placeholderNames {
		if strings.Contains(clause, name) {
			return "人名"
		}
	}
	return ""
}
