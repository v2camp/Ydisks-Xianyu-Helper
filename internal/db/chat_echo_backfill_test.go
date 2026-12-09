// chat_echo_backfill_test.go 验证 00075 存量合并迁移在 SQLite 上的实际效果。
package db

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// migrationStatements 读取指定迁移文件并拆出可执行的语句；以 -- 开头的行按注释丢弃。
func migrationStatements(t *testing.T, path string) []string {
	t.Helper()
	// raw 是迁移文件原文。
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取迁移文件失败: %v", err)
	}
	// body 是去掉注释行后的 SQL 正文。
	var body []string
	// line 是当前待判定的文件行。
	for _, line := range strings.Split(string(raw), "\n") {
		// trimmed 是当前行的首尾空白裁剪结果。
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "--") {
			continue
		}
		body = append(body, line)
	}
	// statements 是按分号拆出的单条语句。
	var statements []string
	// part 是按分号切出的候选语句片段。
	for _, part := range strings.Split(strings.Join(body, "\n"), ";") {
		// stmt 是去掉首尾空白后的可执行语句；空片段跳过。
		if stmt := strings.TrimSpace(part); stmt != "" {
			statements = append(statements, stmt)
		}
	}
	return statements
}

// TestMergeEchoDuplicateMigration 断言存量合并迁移继承来源并删除平台已有孪生的临时行。
func TestMergeEchoDuplicateMigration(t *testing.T) {
	// store 是带迁移的临时存储；00075 此时对空库不产生副作用。
	store := newSourceTestStore(t)
	// ctx 是用例取消边界。
	ctx := context.Background()
	// err 是用户与账号准备阶段的失败原因。
	if _, err := store.Users.Create(ctx, "owner", "o@e.com", "pw"); err != nil {
		t.Fatalf("创建用户失败: %v", err)
	}
	// owner 是账号所有者。
	owner, _ := store.Users.GetByUsername(ctx, "owner")
	// err 是账号写入失败原因。
	if err := store.Cookies.Save(ctx, "acc-1", "unb=1;", owner.ID); err != nil {
		t.Fatalf("写入账号失败: %v", err)
	}
	// session 是测试会话。
	session := ChatSession{CookieID: "acc-1", ChatID: "chat-1", BuyerID: "buyer-1"}
	// 造三条历史：一对 AI 孪生、一条无孪生的 AI 临时行、一条无孪生的自动化临时行。
	type seed struct {
		key     string
		content string
		source  string
		sentAt  int64
	}
	// seeds 覆盖「有回显的 AI」「无回显的 AI」「无回显的自动化」三种历史形态。
	seeds := []seed{
		{"sent-ai-pair", "有回显的 AI 回复", "ai", 1_700_000_000_000},
		{"8888000111222.PNM", "有回显的 AI 回复", "unknown", 1_700_000_000_300},
		{"sent-ai-lone", "没有回显的 AI 回复", "ai", 1_700_000_100_000},
		{"sent-auto-lone", "没有回显的自动化消息", "unknown", 1_700_000_200_000},
		{"local-manual-pair", "有回显的人工回复", "manual", 1_700_000_300_000},
		{"9999000111222.PNM", "有回显的人工回复", "unknown", 1_700_000_300_400},
	}
	// item 是当前待写入的历史形态。
	for _, item := range seeds {
		// message 是当前待写入的历史消息。
		message := ChatMessage{MessageKey: item.key, Direction: "outgoing", SenderID: "acc-1", SenderName: "我",
			MessageType: "text", Content: item.content, Status: "sent", Source: item.source, SentAt: item.sentAt}
		// saveErr 是历史写入失败原因。
		if _, _, saveErr := store.Chats.SaveMessage(ctx, session, message, false); saveErr != nil {
			t.Fatalf("写入历史失败: %v", saveErr)
		}
	}
	// 执行迁移语句：先继承来源，再删除孪生临时行。
	for _, statement := range migrationStatements(t, filepath.Join("migrations", "sqlite", "00075_merge_echo_duplicate_messages.sql")) {
		// execErr 是迁移语句执行失败原因。
		if _, execErr := store.DB.ExecContext(ctx, statement); execErr != nil {
			t.Fatalf("执行迁移语句失败: %v\n%s", execErr, statement)
		}
	}
	// rows 是迁移后的全部消息。
	rows, listErr := store.Chats.ListMessages(ctx, owner.ID, "acc-1", "chat-1", 0, 50)
	if listErr != nil {
		t.Fatalf("读取消息失败: %v", listErr)
	}
	if len(rows) != 4 {
		t.Fatalf("迁移后 %d 行，期望 4 行（两对孪生各合并为一行）", len(rows))
	}
	// platform 是继承来源后的平台行。
	platform, findErr := store.Chats.GetMessageByKey(ctx, "acc-1", "8888000111222.PNM")
	if findErr != nil {
		t.Fatalf("平台行应保留: %v", findErr)
	}
	if platform.Source != "ai" {
		t.Fatalf("平台行来源 %q，期望 ai", platform.Source)
	}
	// manualPlatform 是继承人工来源后的平台行。
	manualPlatform, manualErr := store.Chats.GetMessageByKey(ctx, "acc-1", "9999000111222.PNM")
	if manualErr != nil || manualPlatform.Source != "manual" {
		t.Fatalf("人工平台行来源异常: %+v err=%v", manualPlatform, manualErr)
	}
	// goneErr 应表示孪生临时行已不存在。
	if _, goneErr := store.Chats.GetMessageByKey(ctx, "acc-1", "sent-ai-pair"); goneErr == nil {
		t.Fatalf("孪生临时行应被删除")
	}
	// lone 是没有回显的临时行，必须原样保留，避免把未回显的消息一并删掉。
	if _, loneErr := store.Chats.GetMessageByKey(ctx, "acc-1", "sent-ai-lone"); loneErr != nil {
		t.Fatalf("无回显临时行不应被删除: %v", loneErr)
	}
}
