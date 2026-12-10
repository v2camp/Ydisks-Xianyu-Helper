// sanitize_test.go 验证运营消息净化：工具标记块、残留 token、多余空行与幂等性。
package opschat

import (
	"context"
	"strings"
	"testing"
	"time"
)

// TestSanitizeContentStripsToolMarkup 验证完整工具标记块被整段删除，正文只留自然语言。
func TestSanitizeContentStripsToolMarkup(t *testing.T) {
	// raw 是线上典型脏回复：正文后跟着完整工具调用块。
	raw := "已核对。\n<｜｜DSML｜｜ calls>\n<｜｜DSML｜｜ invoke name=\"item_get\">\n</｜｜DSML｜｜ invoke>\n</｜｜DSML｜｜ calls>"
	// got 是净化后的正文。
	if got := SanitizeContent(raw); strings.Contains(got, "｜DSML｜") || strings.Contains(got, "invoke") {
		t.Fatalf("标记未清除: %q", got)
	}
}

// TestSanitizeContentDropsBlockPayload 验证标记块内的参数原文不会漏到正文里。
func TestSanitizeContentDropsBlockPayload(t *testing.T) {
	// raw 是块内带参数原文的脏回复。
	raw := "开始处理。\n<｜｜DSML｜｜ calls>\n<｜｜DSML｜｜ invoke name=\"refund_order\">\n<｜｜DSML｜｜ parameter name=\"order_id\">SN20261210001</｜｜DSML｜｜ parameter>\n</｜｜DSML｜｜ invoke>\n</｜｜DSML｜｜ calls>"
	// got 是净化后的正文。
	got := SanitizeContent(raw)
	if strings.Contains(got, "SN20261210001") || strings.Contains(got, "｜DSML｜") || strings.Contains(got, "parameter") {
		t.Fatalf("块内参数未删除: %q", got)
	}
	if got != "开始处理。" {
		t.Fatalf("正文应只保留自然语言，得到 %q", got)
	}
}

// TestSanitizeContentRemovesStrayTokens 验证缺失闭合或被截断的标记 token 同样被删除。
func TestSanitizeContentRemovesStrayTokens(t *testing.T) {
	// cases 是各类残留 token 与其期望结果。
	cases := []struct {
		name string
		raw  string
	}{
		{name: "全角残留开标签", raw: "结论如下。<｜｜DSML｜｜ invoke name=\"item_get\">"},
		{name: "截断的全角 token", raw: "结论如下。\n<｜｜DSML｜｜ call"},
		{name: "ASCII 竖线 token", raw: "结论如下。<|｜DSML｜|>"},
		{name: "特殊 token", raw: "结论如下。<|endoftext|>"},
	}
	// tc 是当前待验证的残留 token 用例。
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// got 是净化后的正文。
			got := SanitizeContent(tc.raw)
			if got != "结论如下。" {
				t.Fatalf("残留标记未清除: %q", got)
			}
		})
	}
}

// TestSanitizeContentCollapsesBlankLines 验证三个以上连续换行被压成一个空行。
func TestSanitizeContentCollapsesBlankLines(t *testing.T) {
	// raw 是首尾带空白、中间多余空行的正文。
	raw := "\n\n第一行\n\n\n\n第二行   \n\n"
	// got 是空行归一后的正文。
	if got := SanitizeContent(raw); got != "第一行\n\n第二行" {
		t.Fatalf("空行未归一: %q", got)
	}
}

// TestSanitizeContentKeepsPlainText 验证无标记正文除空行与首尾空白外保持原样。
func TestSanitizeContentKeepsPlainText(t *testing.T) {
	// raw 是不含模型标记的普通正文。
	raw := "订单 <100 元的商品已全部发货。\n第 2 行与 `代码` 保持不变。"
	// got 是净化后的正文，应与原文完全一致。
	if got := SanitizeContent(raw); got != raw {
		t.Fatalf("纯文本被改写: %q", got)
	}
}

// TestSanitizeContentIsIdempotent 验证净化结果再次净化不再变化。
func TestSanitizeContentIsIdempotent(t *testing.T) {
	// raw 是同时含块、特殊 token 与正常正文的脏回复。
	raw := "已核对。\n\n\n<｜｜DSML｜｜ calls>\n<｜｜DSML｜｜ invoke name=\"item_get\">\n</｜｜DSML｜｜ invoke>\n</｜｜DSML｜｜ calls>\n<|endoftext|>\n结果：3 条待处理。"
	// once 是首次净化结果。
	once := SanitizeContent(raw)
	// twice 是再次净化的结果，必须与首次一致。
	twice := SanitizeContent(once)
	if once != twice {
		t.Fatalf("净化不幂等: once=%q twice=%q", once, twice)
	}
	if !strings.Contains(once, "结果：3 条待处理。") {
		t.Fatalf("正常正文被误删: %q", once)
	}
}

// dirtyReply 是夹杂工具标记与空行的 Agent 原始回复，用于写读两侧的集成断言。
const dirtyReply = "已核对销量。\n<｜｜DSML｜｜ calls>\n<｜｜DSML｜｜ invoke name=\"item_get\">\n</｜｜DSML｜｜ invoke>\n</｜｜DSML｜｜ calls>"

// TestSendRemoteMessageSanitizesStoredReply 验证写入侧在落库与回包前清除标记。
func TestSendRemoteMessageSanitizesStoredReply(t *testing.T) {
	// repository 是内存线程仓储。
	repository := &fakeThreadRepository{}
	// release 是放行回合的通道；同步回合调用前先放行，避免测试自我等待。
	release := make(chan struct{})
	close(release)
	// runner 是返回带标记正文的回合替身。
	runner := &fakeTurnRunner{started: make(chan struct{}), release: release, reply: dirtyReply}
	// service 是装配回合运行时的线程服务；远程通道走同步回合，回包可直接断言。
	service := NewThreadServiceWithTurns(repository, &fakeThreadPublisher{}, context.Background(), ThreadServiceOptions{Runner: runner})
	service.SetClock(func() time.Time { return time.Date(2026, 12, 10, 10, 0, 0, 0, time.Local) })
	defer service.Close()
	// reply、err 是回给远程通道的文本与调用错误。
	reply, err := service.SendRemoteMessage(context.Background(), 7, "qq", "查一下销量")
	if err != nil {
		t.Fatalf("远程消息发送失败: %v", err)
	}
	if strings.Contains(reply, "｜DSML｜") || strings.Contains(reply, "invoke") {
		t.Fatalf("回包仍含标记: %q", reply)
	}
	// 落库的 Agent 回复同样不得含标记。
	for _, message := range repository.snapshotMessages() {
		if message.Actor == "agent" && strings.Contains(message.Content, "｜DSML｜") {
			t.Fatalf("落库回复仍含标记: %q", message.Content)
		}
	}
}

// TestMessagesSanitizesHistoricalRows 验证读取侧净化历史脏行，无需回改数据库。
func TestMessagesSanitizesHistoricalRows(t *testing.T) {
	// repository 是预置了脏数据的内存仓储。
	repository := &fakeThreadRepository{
		threads: []Thread{{ID: 1, UserID: 7, ThreadDate: "2026-12-01"}},
		messages: []ThreadMessage{{
			ID: 10, ThreadID: 1, Actor: "agent", SourceChannel: "web", Direction: "outbound", Content: dirtyReply, Status: "sent",
		}},
		nextID: 10,
	}
	// service 是只读线程服务。
	service := NewThreadService(repository, nil)
	// page、err 是读取到的消息页与错误。
	page, err := service.Messages(context.Background(), 7, 1, 0, 10)
	if err != nil {
		t.Fatalf("读取消息失败: %v", err)
	}
	if len(page.Messages) != 1 {
		t.Fatalf("消息条数异常: %+v", page.Messages)
	}
	// got 是读取侧返回的正文。
	if got := page.Messages[0].Content; got != "已核对销量。" {
		t.Fatalf("历史脏行未净化: %q", got)
	}
}

// TestSanitizeContentKeepsNumericSpecialToken 验证纯数字的 <|5|> 不会被当成特殊 token 误删。
func TestSanitizeContentKeepsNumericSpecialToken(t *testing.T) {
	// raw 是含纯数字尖括号片段与比较符号的正文。
	raw := "编号 <|5|> 与阈值 <|9|> 都要保留，比较 3<4 也不能变。"
	// got 是净化后的正文，应与原文一致。
	if got := SanitizeContent(raw); got != raw {
		t.Fatalf("纯数字片段被误删: %q", got)
	}
}

// TestThreadsSanitizesAgentPreview 验证末条为含标记的 agent 消息时线程预览被净化。
func TestThreadsSanitizesAgentPreview(t *testing.T) {
	// repository 是末条预览来自 agent 脏消息的内存仓储。
	repository := &fakeThreadRepository{threads: []Thread{{
		ID: 1, UserID: 7, ThreadDate: "2026-12-01", LastMessageAt: 1000,
		LastMessagePreview: "已核对。<｜｜DSML｜｜ calls>", LastMessageActor: "agent",
	}}}
	// service 是只读线程服务。
	service := NewThreadService(repository, nil)
	// threads、err 是线程列表与读取错误。
	threads, err := service.Threads(context.Background(), 7, 10)
	if err != nil {
		t.Fatalf("读取线程失败: %v", err)
	}
	if len(threads) != 1 {
		t.Fatalf("线程条数异常: %+v", threads)
	}
	// got 是返回给前端的线程预览。
	if got := threads[0].LastMessagePreview; strings.Contains(got, "｜DSML｜") {
		t.Fatalf("线程预览仍含标记: %q", got)
	}
}

// TestThreadsKeepsAdminPreview 验证管理员消息的预览保持原文，不被净化改写。
func TestThreadsKeepsAdminPreview(t *testing.T) {
	// preview 是管理员粘贴的含标记日志片段。
	preview := "日志片段 <｜｜DSML｜｜ calls>"
	// repository 是末条预览来自 admin 消息的内存仓储。
	repository := &fakeThreadRepository{threads: []Thread{{
		ID: 1, UserID: 7, ThreadDate: "2026-12-01", LastMessageAt: 1000,
		LastMessagePreview: preview, LastMessageActor: "admin",
	}}}
	// service 是只读线程服务。
	service := NewThreadService(repository, nil)
	// threads、err 是线程列表与读取错误。
	threads, err := service.Threads(context.Background(), 7, 10)
	if err != nil {
		t.Fatalf("读取线程失败: %v", err)
	}
	if threads[0].LastMessagePreview != preview {
		t.Fatalf("管理员预览被改写: %q", threads[0].LastMessagePreview)
	}
}

// TestMessagesKeepsNonAgentMarkup 验证读取侧只净化 agent 消息，管理员与系统消息保持原文。
func TestMessagesKeepsNonAgentMarkup(t *testing.T) {
	// adminContent 是管理员粘贴的含标记日志原文。
	adminContent := "我来贴一段日志：<｜｜DSML｜｜ calls>"
	// repository 是混有 admin、system 与 agent 消息的内存仓储。
	repository := &fakeThreadRepository{
		threads: []Thread{{ID: 1, UserID: 7, ThreadDate: "2026-12-01"}},
		messages: []ThreadMessage{
			{ID: 10, ThreadID: 1, Actor: "agent", SourceChannel: "web", Direction: "outbound", Content: dirtyReply, Status: "sent"},
			{ID: 11, ThreadID: 1, Actor: "admin", SourceChannel: "web", Direction: "inbound", Content: adminContent, Status: "sent"},
			{ID: 12, ThreadID: 1, Actor: "system", SourceChannel: "web", Direction: "outbound", Content: adminContent, Status: "failed"},
		},
		nextID: 12,
	}
	// service 是只读线程服务。
	service := NewThreadService(repository, nil)
	// page、err 是读取到的消息页与错误。
	page, err := service.Messages(context.Background(), 7, 1, 0, 10)
	if err != nil {
		t.Fatalf("读取消息失败: %v", err)
	}
	if len(page.Messages) != 3 {
		t.Fatalf("消息条数异常: %+v", page.Messages)
	}
	// got 是 Agent 消息的正文，必须已经被净化。
	if got := page.Messages[0].Content; got == dirtyReply {
		t.Fatalf("agent 消息未净化: %q", got)
	}
	// got 是管理员消息的正文，必须与原文逐字一致。
	if got := page.Messages[1].Content; got != adminContent {
		t.Fatalf("管理员消息被改写: %q", got)
	}
	// got 是系统消息的正文，同样保持原文。
	if got := page.Messages[2].Content; got != adminContent {
		t.Fatalf("系统消息被改写: %q", got)
	}
}
