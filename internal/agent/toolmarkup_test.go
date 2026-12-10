// toolmarkup_test.go 覆盖模型原生工具标记的解析与清除：单调用、多调用、参数类型与不完整标记。
//
// 这些用例的目的不是兼容某种「正常格式」，而是把线上真实出现过的畸形标记固定成回归样本：
// 配置的模型会绕开 OpenAI 的 tool_calls 字段，直接把工具调用写成正文，若不解析就会
// 原样进入买家可见的答复里。

package agent

import (
	"strings"
	"testing"
)

// productionToolMarkup 是运营对话 ops_thread_messages.id=61 中模型返回的原文样本。
// 它保留了线上真实的畸形细节：标签名后的空格、闭合标签多出一个全角竖线。
const productionToolMarkup = `<｜｜DSML｜｜ calls>
<｜｜DSML｜｜ invoke name="propose_item_publish_single">
<｜｜DSML｜｜ parameter name="account_id" string="true">2206802628110</｜｜DSML｜｜ parameter>
<｜｜DSML｜｜ parameter name="location" string="false">{"area": "顺义区", "city": "北京市", "division_id": "110113", "latitude": 40.125, "longitude": 116.535, "province": "北京市"}</｜｜DSML｜｜ parameter>
<｜｜DSML｜｜ parameter name="price_cents" string="false">269</｜｜｜DSML｜｜ parameter>
<｜｜DSML｜｜ parameter name="title" string="true">闲置机械键盘</｜｜｜DSML｜｜ parameter>
</｜｜｜DSML｜｜ invoke>
</｜｜｜DSML｜｜ calls>`

// TestParseToolMarkupSingleInvoke 验证单个 invoke 的全部字符串参数被原样还原，且正文被清空。
func TestParseToolMarkupSingleInvoke(t *testing.T) {
	// raw 是只含一个 invoke 的最小标记块。
	raw := "<｜｜DSML｜｜ calls>\n<｜｜DSML｜｜ invoke name=\"item_get\">\n" +
		"<｜｜DSML｜｜ parameter name=\"account_id\" string=\"true\">213683525</｜｜DSML｜｜ parameter>\n" +
		"<｜｜DSML｜｜ parameter name=\"item_id\" string=\"true\">1088</｜｜DSML｜｜ parameter>\n" +
		"</｜｜DSML｜｜ invoke>\n</｜｜DSML｜｜ calls>"
	// calls、rest、found 分别是解析出的调用、剩余正文与是否命中标记。
	calls, rest, found := ParseToolMarkup(raw)
	if !found || len(calls) != 1 || calls[0].Name != "item_get" {
		t.Fatalf("解析失败: found=%v calls=%+v", found, calls)
	}
	if calls[0].Args["account_id"] != "213683525" {
		t.Fatalf("字符串参数错误: %v", calls[0].Args)
	}
	if strings.TrimSpace(rest) != "" {
		t.Fatalf("正文应清空，实际 %q", rest)
	}
}

// TestParseToolMarkupRecoversProductionSample 验证线上样本被完整还原：
// 字符串参数保持原文，JSON 对象参数解码为 map，数字参数解码为 float64。
func TestParseToolMarkupRecoversProductionSample(t *testing.T) {
	// calls、rest、found 分别是解析出的调用、剩余正文与是否命中标记。
	calls, rest, found := ParseToolMarkup(productionToolMarkup)
	if !found || len(calls) != 1 {
		t.Fatalf("样本应解析出一个调用: found=%v calls=%+v", found, calls)
	}
	// call 是样本中唯一的发布调用。
	call := calls[0]
	if call.Name != "propose_item_publish_single" {
		t.Fatalf("工具名错误: %q", call.Name)
	}
	if call.Args["account_id"] != "2206802628110" || call.Args["title"] != "闲置机械键盘" {
		t.Fatalf("字符串参数错误: %v", call.Args)
	}
	// price、okPrice 分别是数字参数值及其是否被解码为数字。
	price, okPrice := call.Args["price_cents"].(float64)
	if !okPrice || price != 269 {
		t.Fatalf("数字参数必须解码为 float64: %#v", call.Args["price_cents"])
	}
	// location、okLocation 分别是对象参数值及其是否被解码为对象。
	location, okLocation := call.Args["location"].(map[string]any)
	if !okLocation {
		t.Fatalf("对象参数必须解码为 map: %#v", call.Args["location"])
	}
	if location["city"] != "北京市" || location["division_id"] != "110113" {
		t.Fatalf("对象参数内容错误: %v", location)
	}
	if strings.TrimSpace(rest) != "" {
		t.Fatalf("样本正文应清空，实际 %q", rest)
	}
}

// TestParseToolMarkupNestedJSONParameter 验证嵌套 JSON 参数、数字参数与非 JSON 原文的回落。
func TestParseToolMarkupNestedJSONParameter(t *testing.T) {
	// raw 是同时含对象、数字与不可解码原文的标记块。
	raw := "<｜｜DSML｜｜ calls>\n<｜｜DSML｜｜ invoke name=\"propose_item_publish_single\">\n" +
		"<｜｜DSML｜｜ parameter name=\"location\" string=\"false\">{\"area\": \"顺义区\", \"nested\": {\"k\": [1, 2]}}</｜｜DSML｜｜ parameter>\n" +
		"<｜｜DSML｜｜ parameter name=\"price_cents\" string=\"false\">269</｜｜DSML｜｜ parameter>\n" +
		"<｜｜DSML｜｜ parameter name=\"note\" string=\"false\">九成新，见实物</｜｜DSML｜｜ parameter>\n" +
		"</｜｜DSML｜｜ invoke>\n</｜｜DSML｜｜ calls>"
	// calls、_、found 分别是解析出的调用、剩余正文与是否命中标记。
	calls, _, found := ParseToolMarkup(raw)
	if !found || len(calls) != 1 {
		t.Fatalf("解析失败: found=%v calls=%+v", found, calls)
	}
	// location、okLocation 分别是对象参数值及其是否被解码为对象。
	location, okLocation := calls[0].Args["location"].(map[string]any)
	if !okLocation || location["area"] != "顺义区" {
		t.Fatalf("对象参数错误: %#v", calls[0].Args["location"])
	}
	// nested、okNested 分别是嵌套对象及其是否被解码为对象。
	nested, okNested := location["nested"].(map[string]any)
	if !okNested {
		t.Fatalf("嵌套对象必须保持对象形态: %#v", location["nested"])
	}
	// items、okItems 分别是嵌套数组及其是否被解码为数组。
	items, okItems := nested["k"].([]any)
	if !okItems || len(items) != 2 {
		t.Fatalf("嵌套数组必须保持数组形态: %#v", nested["k"])
	}
	if calls[0].Args["note"] != "九成新，见实物" {
		t.Fatalf("不可解码的原文必须回落为字符串: %#v", calls[0].Args["note"])
	}
}

// TestParseToolMarkupMultipleInvokesKeepsRemainder 验证多个 invoke 按出现顺序还原，
// 且块外的正文保留为剩余正文。
func TestParseToolMarkupMultipleInvokesKeepsRemainder(t *testing.T) {
	// raw 是两个 invoke 夹在正文之间的标记块。
	raw := "我先查两个商品。\n" +
		"<｜｜DSML｜｜ calls>\n" +
		"<｜｜DSML｜｜ invoke name=\"item_get\">\n<｜｜DSML｜｜ parameter name=\"item_id\" string=\"true\">1088</｜｜DSML｜｜ parameter>\n</｜｜DSML｜｜ invoke>\n" +
		"<｜｜DSML｜｜ invoke name=\"item_get\">\n<｜｜DSML｜｜ parameter name=\"item_id\" string=\"true\">1089</｜｜DSML｜｜ parameter>\n</｜｜DSML｜｜ invoke>\n" +
		"</｜｜DSML｜｜ calls>\n" +
		"以上。"
	// calls、rest、found 分别是解析出的调用、剩余正文与是否命中标记。
	calls, rest, found := ParseToolMarkup(raw)
	if !found || len(calls) != 2 {
		t.Fatalf("应解析出两个调用: found=%v calls=%+v", found, calls)
	}
	if calls[0].Args["item_id"] != "1088" || calls[1].Args["item_id"] != "1089" {
		t.Fatalf("调用顺序或参数错误: %+v", calls)
	}
	if calls[0].ID == "" || calls[0].ID == calls[1].ID {
		t.Fatalf("每个调用必须有可区分的标识: %+v", calls)
	}
	if rest != "我先查两个商品。\n\n以上。" {
		t.Fatalf("剩余正文错误: %q", rest)
	}
}

// TestParseToolMarkupWithoutMarkup 验证纯文本正文不会被误判为标记，且原样返回。
func TestParseToolMarkupWithoutMarkup(t *testing.T) {
	// raw 是不含任何标记的正文。
	raw := "已经帮你改好价格了。"
	// calls、rest、found 分别是解析出的调用、剩余正文与是否命中标记。
	calls, rest, found := ParseToolMarkup(raw)
	if found || len(calls) != 0 || rest != raw {
		t.Fatalf("纯文本不应命中标记: found=%v calls=%+v rest=%q", found, calls, rest)
	}
}

// TestParseToolMarkupUnparsableKeepsFound 验证未闭合的标记仍标记为命中但不产出调用，
// 让调用方报错而不是把半截标记当答复。
func TestParseToolMarkupUnparsableKeepsFound(t *testing.T) {
	// cases 是各种半截标记的样本。
	cases := []struct {
		// name 是该样本的说明。
		name string
		// raw 是该样本的正文。
		raw string
	}{
		{name: "块未闭合", raw: "<｜｜DSML｜｜ calls>\n<｜｜DSML｜｜ invoke name=\"item_get\">\n<｜｜DSML｜｜ parameter name=\"item_id\" string=\"true\">1088</｜｜DSML｜｜ parameter>"},
		{name: "参数未闭合", raw: "<｜｜DSML｜｜ calls>\n<｜｜DSML｜｜ invoke name=\"item_get\">\n<｜｜DSML｜｜ parameter name=\"item_id\" string=\"true\">1088\n</｜｜DSML｜｜ invoke>\n</｜｜DSML｜｜ calls>"},
		{name: "invoke 未闭合", raw: "<｜｜DSML｜｜ calls>\n<｜｜DSML｜｜ invoke name=\"item_get\">\n</｜｜DSML｜｜ calls>"},
		{name: "invoke 缺名", raw: "<｜｜DSML｜｜ calls>\n<｜｜DSML｜｜ invoke>\n</｜｜DSML｜｜ invoke>\n</｜｜DSML｜｜ calls>"},
	}
	// testCase 是当前遍历到的样本。
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			// calls、rest、found 分别是解析出的调用、剩余正文与是否命中标记。
			calls, rest, found := ParseToolMarkup(testCase.raw)
			if !found {
				t.Fatalf("半截标记必须判定为命中: %q", testCase.raw)
			}
			if len(calls) != 0 {
				t.Fatalf("半截标记不得产出调用: %+v", calls)
			}
			if strings.TrimSpace(rest) != "" {
				t.Fatalf("半截标记不得作为正文返回: %q", rest)
			}
		})
	}
}

// TestParseToolMarkupStrayTokenKeepsFound 验证只剩残留标记时同样判定为命中，
// 保证这些标记不会被当成正常答复透传给买家。
func TestParseToolMarkupStrayTokenKeepsFound(t *testing.T) {
	// raw 是只含残留标记的正文。
	raw := "好的<｜｜DSML｜｜>已处理"
	// calls、_, found 分别是解析出的调用、剩余正文与是否命中标记。
	calls, _, found := ParseToolMarkup(raw)
	if !found || len(calls) != 0 {
		t.Fatalf("残留标记必须判定为命中且无调用: found=%v calls=%+v", found, calls)
	}
}

// TestStripToolMarkupRemovesBlocksAndStrayTokens 验证清除后正文不再含标记，
// 连续空行被压成一行空行且首尾空白被去掉。
func TestStripToolMarkupRemovesBlocksAndStrayTokens(t *testing.T) {
	// raw 是含完整标记块、残留标记与多余空行的正文。
	raw := "已核对。\n\n\n\n" +
		"<｜｜DSML｜｜ calls>\n<｜｜DSML｜｜ invoke name=\"item_get\">\n<｜｜DSML｜｜ parameter name=\"item_id\" string=\"true\">1088</｜｜DSML｜｜ parameter>\n</｜｜DSML｜｜ invoke>\n</｜｜DSML｜｜ calls>" +
		"\n\n\n已上架<｜｜DSML｜｜>。  "
	// got 是清除标记后的正文。
	got := StripToolMarkup(raw)
	if strings.Contains(got, "｜DSML｜") {
		t.Fatalf("清除后不得残留标记: %q", got)
	}
	if got != "已核对。\n\n已上架。" {
		t.Fatalf("清除结果错误: %q", got)
	}
}

// TestStripToolMarkupDropsUnterminatedBlock 验证未闭合的标记块被整段删除，
// 不把其中的参数原文留给买家。
func TestStripToolMarkupDropsUnterminatedBlock(t *testing.T) {
	// raw 是尾部未闭合的标记块。
	raw := "已核对。\n<｜｜DSML｜｜ calls>\n<｜｜DSML｜｜ invoke name=\"item_get\">\n<｜｜DSML｜｜ parameter name=\"item_id\" string=\"true\">1088"
	// got 是清除标记后的正文。
	got := StripToolMarkup(raw)
	if got != "已核对。" {
		t.Fatalf("未闭合块必须整段删除: %q", got)
	}
}
