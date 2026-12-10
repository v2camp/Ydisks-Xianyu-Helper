package evalexport

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestWriteSamplesKeepsOneLinePerSession 验证样本文件是每会话一行的 JSONL，
// 保留脱敏后的账号字段，且原始账号标识不出现在文件里。
func TestWriteSamplesKeepsOneLinePerSession(t *testing.T) {
	// dir 是本用例的临时输出目录，用例结束后自动清理。
	dir := t.TempDir()
	// path 是样本文件路径。
	path := filepath.Join(dir, "samples.jsonl")
	// sessions 是两条最小会话，只填写出所需字段。
	sessions := []*exportedSession{
		{CookieID: "acc-secret-1", ChatID: "chat1", Verdicts: []string{verdictBaseline}},
		{CookieID: "acc-secret-2", ChatID: "chat2", Verdicts: []string{verdictAutoFailed}},
	}
	// err 是样本写出的失败原因。
	if err := writeSamples(path, sessions); err != nil {
		t.Fatalf("写样本失败: %v", err)
	}
	// raw 是写出的文件内容。
	raw, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatalf("读样本失败: %v", readErr)
	}
	// lines 是按行切分的样本记录。
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != len(sessions) {
		t.Fatalf("行数=%d，期望 %d", len(lines), len(sessions))
	}
	if !strings.Contains(lines[0], `"account"`) {
		t.Fatalf("样本行缺少 account 字段: %s", lines[0])
	}
	if strings.Contains(string(raw), "acc-secret-1") {
		t.Fatal("原始账号标识未哈希脱敏，样本不得含明文账号")
	}
}

// TestExportRequiresStore 验证未注入存储时立即报错，而不是继续执行到建目录。
func TestExportRequiresStore(t *testing.T) {
	// err 是缺少存储时的返回错误。
	_, err := Export(context.Background(), nil, Options{OutDir: t.TempDir(), Limit: 1})
	if err == nil {
		t.Fatal("期望返回错误")
	}
}
