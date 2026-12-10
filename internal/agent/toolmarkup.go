// toolmarkup.go 解析并清除模型以正文形式返回的原生工具标记。
//
// 配置的模型并不总会走 OpenAI 的 tool_calls 字段：它会直接把工具调用写成
// 「<｜｜DSML｜｜ calls> / <｜｜DSML｜｜ invoke> / <｜｜DSML｜｜ parameter>」这样的正文标记。若不解析，
// 这些标记会原样进入买家可见的答复；若解析但不判错半截标记，半截参数会漏给买家。
// 因此本文件同时提供两条路径：解析为可执行的 ToolCall，以及清除标记后的正文。

package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// ErrToolMarkupUnparsed 是模型返回的工具调用标记不完整时的哨兵错误。
// 触发它说明模型已经表达了「我要调用工具」，但标记缺少闭合或缺少工具名，
// 调用方必须回落到单次问答，绝不能把半截标记当成答复透传给买家。
var ErrToolMarkupUnparsed = errors.New("模型返回的工具调用标记不完整")

const (
	// toolMarkupBlockCalls 是工具调用块的标签名。
	toolMarkupBlockCalls = "calls"
	// toolMarkupBlockToolCalls 是工具调用块的另一种标签名。
	toolMarkupBlockToolCalls = "tool_calls"
	// toolMarkupInvoke 是单次工具调用的标签名。
	toolMarkupInvoke = "invoke"
	// toolMarkupParameter 是单个工具入参的标签名。
	toolMarkupParameter = "parameter"
	// toolMarkupAttributeName 是承载标签名称的属性键。
	toolMarkupAttributeName = "name"
	// toolMarkupAttributeString 是声明「该入参按原文取字符串」的属性键。
	toolMarkupAttributeString = "string"
	// toolMarkupCallIDPrefix 是解析出的调用标识前缀。
	// 标记本身不带调用标识，但回执消息必须能一一对应，因此在这里补一个稳定前缀。
	toolMarkupCallIDPrefix = "markup-"
	// toolMarkupCloseSlash 是闭合标签的斜杠形态。
	toolMarkupCloseSlash = "/"
	// toolMarkupBooleanTrue 是 string 属性声明的真值。
	toolMarkupBooleanTrue = "true"
)

// toolMarkupTagPattern 匹配一个完整的工具标记标签。
// 全角与半角竖线都接受：线上两种写法都出现过，只认全角会把半角标记及其参数漏给买家。
// 竖线的个数按一个以上匹配，因为线上出现过「</｜｜｜DSML｜｜」这种多写一条竖线的畸形闭合。
var toolMarkupTagPattern = regexp.MustCompile(`<(/?)\s*[｜|]+｜DSML｜[｜|]+\s*([A-Za-z_]*)([^>]*)>`)

// toolMarkupAttrPattern 匹配标签上的 键="值" 形态属性。
var toolMarkupAttrPattern = regexp.MustCompile(`([A-Za-z_][A-Za-z0-9_]*)\s*=\s*"([^"]*)"`)

// toolMarkupBlankLinePattern 匹配三个及以上连续换行，用于把多余空行压成一个空行。
var toolMarkupBlankLinePattern = regexp.MustCompile(`(?:\r?\n){3,}`)

// toolMarkupStructuralPattern 匹配残留文本里带结构关键字的标记开头。
// 标签在 `>` 或闭合标签之前被截断时完整标签正则扫不到它，只能靠这条规则发现；
// 命中它说明模型确实想调用工具但正文被截断，必须报错而不是当答复返回。
// 关键字按前缀匹配（cal / tool_c / inv / para），被截断到一半的标签名同样命中，
// 失败方向是多报一次错并回落单次问答，而不是把半截标记漏给买家。
var toolMarkupStructuralPattern = regexp.MustCompile(`<(/?)\s*[｜|]+｜DSML｜[｜|]+\s*(?:cal|tool_c|inv|para)`)

// toolMarkupTokenPattern 匹配任何标记 token 本身（开头的竖线夹住关键字），全角与半角同口径。
// 它不要求后续存在 `>`：被截断的标记同样属于标记，必须从买家可见的正文里删除。
var toolMarkupTokenPattern = regexp.MustCompile(`<(/?)\s*[｜|]+｜DSML｜[｜|]+`)

// toolMarkupSpecialTokenPattern 匹配 <|…|> 形态的模型特殊 token（如 <|endoftext|>），
// 与运营线程净化（internal/application/opschat/sanitize.go）保持同一口径。
// 名字必须至少含一个字母：纯数字的 <|5|> 更像人工编号，保留它避免误删订单号与比较符号。
var toolMarkupSpecialTokenPattern = regexp.MustCompile(`<\s*[｜|]+\s*[A-Za-z0-9_]*[A-Za-z][A-Za-z0-9_]*\s*[｜|]+\s*>`)

// toolMarkupTag 是正文中一个工具标记标签的位置与解析结果。
type toolMarkupTag struct {
	// closing 表示该标签是闭合标签。
	closing bool
	// name 是标签名，例如 calls、invoke 或 parameter。
	name string
	// attrs 是标签上出现的属性键值；没有属性时为 nil。
	attrs map[string]string
	// start 是标签在正文中的起始字节下标。
	start int
	// end 是标签在正文中的结束字节下标，不包含该字节。
	end int
}

// toolMarkupSpan 是正文中需要删除的一段字节区间。
type toolMarkupSpan struct {
	// start 是区间的起始字节下标。
	start int
	// end 是区间的结束字节下标，不包含该字节。
	end int
}

// ParseToolMarkup 把正文中的原生工具标记解析为工具调用。
// remainder 永远是净化后的正文：删掉完整标记块、残留 token 与被截断的标记开头，
// 压掉多余空行并去掉首尾空白；正文里没有标记时它就是原文。
// found 表示正文里出现过「结构性」标记（工具调用块，或被截断的标记块开头）：
//   - found 为真且 calls 为空：标记不完整，调用方必须报错，不能把正文当答复；
//   - found 为假：只有被引用的孤立 token，已从 remainder 清除，按普通正文返回即可。
func ParseToolMarkup(content string) (calls []ToolCall, remainder string, found bool) {
	// calls、spans、structural、complete 分别是扫描出的调用、待删除区间、
	// 是否出现结构性标记与标记是否完整闭合。
	calls, spans, structural, complete := scanToolMarkup(content)
	if !structural {
		return nil, stripToolMarkupSpans(content, spans), false
	}
	if !complete || len(calls) == 0 {
		return nil, "", true
	}
	return calls, stripToolMarkupSpans(content, spans), true
}

// StripToolMarkup 删除正文中的工具标记块、残留 token 与被截断的标记开头，
// 把连续空行压成一个空行并去掉首尾空白。
// 解析失败（块未闭合）时同样删除整段标记，保证原文的参数不会漏给买家。
func StripToolMarkup(content string) string {
	// _、spans、_、_ 分别是本函数不关心的调用、待删除区间与两个标志位。
	_, spans, _, _ := scanToolMarkup(content)
	return stripToolMarkupSpans(content, spans)
}

// stripToolMarkupSpans 按区间删除完整标记，再删掉剩余的被截断标记开头，最后归一空白。
func stripToolMarkupSpans(content string, spans []toolMarkupSpan) string {
	// text 是删掉完整标记后仍留在正文里的文本。
	text := removeToolMarkupSpans(content, spans)
	// 缺少 `>` 的标记开头无法按标签识别，只能按 token 形态删除。
	text = toolMarkupTokenPattern.ReplaceAllString(text, "")
	// <|…|> 形态的特殊 token 不属于正文，按运营线程净化的同一口径删除。
	text = toolMarkupSpecialTokenPattern.ReplaceAllString(text, "")
	return normalizeToolMarkupText(text)
}

// scanToolMarkup 扫描正文中的全部工具标记。
// 返回值依次是可还原的调用、需要从正文删除的字节区间、正文是否出现过结构性标记、
// 标记是否完整闭合。
// 残留检查是这里的关键：完整标签正则只认带 `>` 的标签，模型在标签内被截断时
// 一个标签都扫不到，若不检查残留，含标记的原文就会被当成最终答复。
func scanToolMarkup(content string) (calls []ToolCall, spans []toolMarkupSpan, structural bool, complete bool) {
	// tags 是正文中全部工具标记标签，按出现顺序排列。
	tags := scanToolMarkupTags(content)
	if len(tags) == 0 {
		// 没有任何完整标签：只有带结构关键字时才可能是被截断的标记块。
		if toolMarkupStructuralPattern.MatchString(content) {
			return nil, nil, true, false
		}
		return nil, nil, false, true
	}
	calls = make([]ToolCall, 0, 1)
	spans = make([]toolMarkupSpan, 0, len(tags))
	// next 是跨块共享的调用序号：同一条消息里的多个块必须给出互不相同的标识。
	next := 0
	// index 是当前待处理的标签下标。
	for index := 0; index < len(tags); {
		// tag 是当前待处理的标签。
		tag := tags[index]
		if !tag.closing && isToolMarkupBlock(tag.name) {
			structural = true
			// closeIndex 是块的闭合标签下标；ok 表示块是否闭合。
			closeIndex, ok := matchToolMarkupClose(tags, index, tag.name)
			if !ok {
				// 块未闭合：从块首一直删到正文末尾，并且不产出任何调用。
				spans = append(spans, toolMarkupSpan{start: tag.start, end: len(content)})
				return nil, spans, true, false
			}
			spans = append(spans, toolMarkupSpan{start: tag.start, end: tags[closeIndex].end})
			// blockCalls、blockOK 分别是块内解析出的调用与块是否可用。
			blockCalls, blockOK := parseToolMarkupBlock(content, tags[index+1:closeIndex], &next)
			if !blockOK {
				return nil, spans, true, false
			}
			calls = append(calls, blockCalls...)
			index = closeIndex + 1
			continue
		}
		// 块外出现 invoke / parameter 说明标记结构错乱（有调用没有 calls 包裹），
		// 其参数原文一旦被当作残留删除就会以裸文本形式漏给买家，因此整体判为不完整。
		if !tag.closing && (tag.name == toolMarkupInvoke || tag.name == toolMarkupParameter) {
			return nil, nil, true, false
		}
		// 其余块外标签只是残留标记：删掉标签本身，保留两侧正文。
		spans = append(spans, toolMarkupSpan{start: tag.start, end: tag.end})
		index++
	}
	// residual 是删掉完整标记后仍留在正文里的文本，用于发现被截断的标记块。
	residual := removeToolMarkupSpans(content, spans)
	if toolMarkupStructuralPattern.MatchString(residual) {
		return nil, spans, true, false
	}
	return calls, spans, structural, true
}

// matchToolMarkupClose 从 start 处的开始标签向后寻找同名闭合标签，允许同名块嵌套。
// 返回闭合标签下标；ok 为 false 表示直到末尾都没有闭合。
func matchToolMarkupClose(tags []toolMarkupTag, start int, name string) (int, bool) {
	// depth 是尚未闭合的同名块层数，从 start 处的开始标签算起。
	depth := 0
	// index 是当前遍历到的标签下标。
	for index := start; index < len(tags); index++ {
		switch {
		case tags[index].name != name:
			continue
		case tags[index].closing:
			depth--
			if depth == 0 {
				return index, true
			}
		default:
			depth++
		}
	}
	return 0, false
}

// parseToolMarkupBlock 解析一个工具调用块内部的全部 invoke。
// next 是跨块共享的调用序号指针，解析成功后按块内调用数递增，保证同一条消息内标识唯一。
// ok 为 false 表示某个 invoke 缺名、嵌套或未闭合，整块不可用。
func parseToolMarkupBlock(content string, inner []toolMarkupTag, next *int) ([]ToolCall, bool) {
	// calls 是块内解析出的工具调用。
	calls := make([]ToolCall, 0, 1)
	// index 是当前待处理的块内标签下标。
	for index := 0; index < len(inner); {
		// tag 是当前待处理的块内标签。
		tag := inner[index]
		if tag.closing || tag.name != toolMarkupInvoke {
			index++
			continue
		}
		// name 是该 invoke 声明的工具名。
		name := strings.TrimSpace(tag.attrs[toolMarkupAttributeName])
		if name == "" {
			return nil, false
		}
		// closeIndex 是该 invoke 的闭合标签下标；ok 表示它是否闭合。
		closeIndex, ok := matchToolMarkupClose(inner, index, toolMarkupInvoke)
		if !ok {
			return nil, false
		}
		// args、argsOK 分别是该 invoke 解析出的入参与该 invoke 是否可用。
		args, argsOK := parseToolMarkupInvoke(content, inner[index+1:closeIndex])
		if !argsOK {
			return nil, false
		}
		*next++
		calls = append(calls, ToolCall{
			ID:   fmt.Sprintf("%s%d", toolMarkupCallIDPrefix, *next),
			Name: name,
			Args: args,
		})
		index = closeIndex + 1
	}
	return calls, true
}

// parseToolMarkupInvoke 解析一个 invoke 内部的全部 parameter，返回入参表。
// ok 为 false 表示某个 parameter 缺名或未闭合，或出现了嵌套的 invoke（标记已错乱，
// 继续解析只会把内层参数并进外层调用，宁可整体判为不完整）。
func parseToolMarkupInvoke(content string, inner []toolMarkupTag) (map[string]any, bool) {
	// args 是该 invoke 的入参表。
	args := make(map[string]any, len(inner))
	// index 是当前待处理的 invoke 内标签下标。
	for index := 0; index < len(inner); index++ {
		// tag 是当前待处理的 invoke 内标签。
		tag := inner[index]
		if tag.closing || tag.name != toolMarkupParameter {
			if !tag.closing && tag.name == toolMarkupInvoke {
				return nil, false
			}
			continue
		}
		// name 是该入参的名称。
		name := strings.TrimSpace(tag.attrs[toolMarkupAttributeName])
		if name == "" {
			return nil, false
		}
		// closeIndex 是该 parameter 的闭合标签下标；ok 表示它是否闭合。
		closeIndex, ok := matchToolMarkupClose(inner, index, toolMarkupParameter)
		if !ok {
			return nil, false
		}
		args[name] = decodeToolMarkupValue(
			content[tag.end:inner[closeIndex].start],
			tag.attrs[toolMarkupAttributeString] == toolMarkupBooleanTrue,
		)
		index = closeIndex
	}
	return args, true
}

// decodeToolMarkupValue 把 parameter 标签内的原文还原为入参值。
// asString 为真表示模型声明该入参就是字符串，此时按原文取值；
// 否则先按 JSON 解码（对象、数组、数字、布尔都按 JSON 形态还原），
// 解码失败时回落原文，保证任何参数都不会被丢弃。
// 取舍：两条路径都只去掉首尾空白——标记内部换行来自排版而不是内容，
// 但保留内部全部字符（含空格与换行），因此「原文」口径是「去首尾空白的原文」。
func decodeToolMarkupValue(raw string, asString bool) any {
	// text 是去掉首尾空白后的参数原文。
	text := strings.TrimSpace(raw)
	if asString {
		return text
	}
	// value 是按 JSON 解码出的入参值。
	var value any
	// err 是 JSON 解码失败原因；失败时按原文回落。
	if err := json.Unmarshal([]byte(text), &value); err == nil {
		return value
	}
	return text
}

// scanToolMarkupTags 扫描正文中的全部工具标记标签，按出现顺序返回。
func scanToolMarkupTags(content string) []toolMarkupTag {
	// matches 是全部标签在正文中的字节下标与捕获分组。
	matches := toolMarkupTagPattern.FindAllStringSubmatchIndex(content, -1)
	if len(matches) == 0 {
		return nil
	}
	// tags 是解析出的工具标记标签。
	tags := make([]toolMarkupTag, 0, len(matches))
	// match 是当前标签的捕获分组下标。
	for _, match := range matches {
		tags = append(tags, toolMarkupTag{
			closing: content[match[2]:match[3]] == toolMarkupCloseSlash,
			name:    content[match[4]:match[5]],
			attrs:   parseToolMarkupAttrs(content[match[6]:match[7]]),
			start:   match[0],
			end:     match[1],
		})
	}
	return tags
}

// parseToolMarkupAttrs 把标签上剩余的属性文本解析为键值表，键统一转小写。
func parseToolMarkupAttrs(raw string) map[string]string {
	// matches 是全部 键="值" 形态的属性分组。
	matches := toolMarkupAttrPattern.FindAllStringSubmatch(raw, -1)
	if len(matches) == 0 {
		return nil
	}
	// attrs 是属性键到属性值的映射。
	attrs := make(map[string]string, len(matches))
	// match 是当前属性的捕获分组。
	for _, match := range matches {
		attrs[strings.ToLower(match[1])] = match[2]
	}
	return attrs
}

// isToolMarkupBlock 判断标签名是否为工具调用块。
func isToolMarkupBlock(name string) bool {
	return name == toolMarkupBlockCalls || name == toolMarkupBlockToolCalls
}

// removeToolMarkupSpans 按字节区间删除标记后拼接剩余正文。
// 区间按升序到达且互不重叠；越界或倒序的区间被忽略，避免切坏正文。
func removeToolMarkupSpans(content string, spans []toolMarkupSpan) string {
	if len(spans) == 0 {
		return content
	}
	// builder 是删除标记后的正文。
	var builder strings.Builder
	builder.Grow(len(content))
	// last 是尚未拷贝的正文起始下标。
	last := 0
	// span 是当前待删除的区间。
	for _, span := range spans {
		if span.start < last || span.start > len(content) || span.end > len(content) {
			continue
		}
		builder.WriteString(content[last:span.start])
		last = span.end
	}
	builder.WriteString(content[last:])
	return builder.String()
}

// normalizeToolMarkupText 把三个及以上连续换行压成一个空行，并去掉首尾空白。
func normalizeToolMarkupText(text string) string {
	return strings.TrimSpace(toolMarkupBlankLinePattern.ReplaceAllString(text, "\n\n"))
}
