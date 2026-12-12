// knowledge_legacy_test.go 验证旧语料 FAQ 向知识条目的迁移幂等与兼容投影行为。
package engine

import (
	"context"
	"strings"
	"testing"

	"xianyu-go/internal/db"
)

// TestMigrateLegacyFAQIdempotent 迁移必须可重复执行：第二次不新增条目，
// 且空答案条目被跳过。
func TestMigrateLegacyFAQIdempotent(t *testing.T) {
	// s、cleanup 是带账号的测试 store。
	s, cleanup := newAIStore(t)
	defer cleanup()
	// ctx 是测试上下文。
	ctx := context.Background()
	// ownerID 是账号所有者。
	ownerID, err := s.Cookies.GetOwnerID(ctx, "cid")
	if err != nil {
		t.Fatalf("GetOwnerID: %v", err)
	}
	// 写入两条 FAQ：一条有效、一条答案为空应被跳过。
	legacy := `{"faq":[
		{"category":"发货","match":"多久发货","answer":"48 小时内发出。"},
		{"category":"空","match":"无效","answer":"   "}
	]}`
	// writeErr 是写入旧语料配置的失败原因。
	if writeErr := s.Settings.Set(ctx, settingAIKnowledgeKey, legacy); writeErr != nil {
		t.Fatalf("写入旧语料失败: %v", writeErr)
	}
	// created 是首次迁移新增条数。
	created, err := MigrateLegacyFAQ(ctx, s, ownerID)
	if err != nil {
		t.Fatalf("首次迁移失败: %v", err)
	}
	if created != 1 {
		t.Fatalf("首次迁移应新增 1 条: %d", created)
	}
	// again 是第二次迁移新增条数，必须为 0。
	again, err := MigrateLegacyFAQ(ctx, s, ownerID)
	if err != nil {
		t.Fatalf("二次迁移失败: %v", err)
	}
	if again != 0 {
		t.Fatalf("重复迁移不应新增: %d", again)
	}
	// entries 是迁移后的全局条目。
	entries, err := s.KnowledgeEntries.SearchByScope(ctx, ownerID, "global", "")
	if err != nil {
		t.Fatalf("读取条目: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("迁移后应只有 1 条: %d", len(entries))
	}
	if entries[0].Kind != "answer" || entries[0].Source != "human" || !strings.Contains(entries[0].Content, "48 小时") {
		t.Fatalf("迁移条目字段不符: %+v", entries[0])
	}
}

// TestMigrateLegacyFAQEmptyConfig 未配置旧语料时迁移不新增、不报错。
func TestMigrateLegacyFAQEmptyConfig(t *testing.T) {
	// s、cleanup 是带账号的测试 store。
	s, cleanup := newAIStore(t)
	defer cleanup()
	// ctx 是测试上下文。
	ctx := context.Background()
	// ownerID 是账号所有者。
	ownerID, err := s.Cookies.GetOwnerID(ctx, "cid")
	if err != nil {
		t.Fatalf("GetOwnerID: %v", err)
	}
	// created 是迁移新增条数。
	created, err := MigrateLegacyFAQ(ctx, s, ownerID)
	if err != nil || created != 0 {
		t.Fatalf("空配置不应新增: created=%d err=%v", created, err)
	}
}

// TestMigrateLegacyFAQAgainstRealStore 用真实 SQLite 校验迁移条目的作用域固定为 global。
func TestMigrateLegacyFAQAgainstRealStore(t *testing.T) {
	// s、cleanup 是带账号的测试 store。
	s, cleanup := newAIStore(t)
	defer cleanup()
	// ctx 是测试上下文。
	ctx := context.Background()
	// ownerID 是账号所有者。
	ownerID, err := s.Cookies.GetOwnerID(ctx, "cid")
	if err != nil {
		t.Fatalf("GetOwnerID: %v", err)
	}
	// 写入一条 FAQ。
	if writeErr := s.Settings.Set(ctx, settingAIKnowledgeKey, `{"faq":[{"category":"退款","match":"退款","answer":"不支持退款"}]}`); writeErr != nil {
		t.Fatalf("写入旧语料失败: %v", writeErr)
	}
	// migrateErr 是迁移执行失败原因。
	if _, migrateErr := MigrateLegacyFAQ(ctx, s, ownerID); migrateErr != nil {
		t.Fatalf("迁移失败: %v", migrateErr)
	}
	// entries 全部条目。
	entries, err := s.KnowledgeEntries.List(ctx, ownerID)
	if err != nil || len(entries) != 1 {
		t.Fatalf("迁移后条目数不符: %v err=%v", entries, err)
	}
	if entries[0].Scope != "global" || entries[0].ScopeID != "" {
		t.Fatalf("迁移条目作用域应为 global 且无 scope_id: %+v", entries[0])
	}
}

// 断言 db 包类型在测试中被使用，避免导入被优化掉。
var _ = db.KnowledgeEntry{}

// TestMigrateLegacyFAQSkipsDisabledEntries 已禁用的同内容条目必须参与幂等比对。
// 否则管理员关闭迁移结果后再执行迁移会重建一份启用副本，等于覆盖管理员的意图。
func TestMigrateLegacyFAQSkipsDisabledEntries(t *testing.T) {
	// s、cleanup 是带账号的测试 store。
	s, cleanup := newAIStore(t)
	defer cleanup()
	// ctx 是测试上下文。
	ctx := context.Background()
	// ownerID 是账号所有者。
	ownerID, err := s.Cookies.GetOwnerID(ctx, "cid")
	if err != nil {
		t.Fatalf("GetOwnerID: %v", err)
	}
	// 写入一条 FAQ 并完成首次迁移。
	legacy := `{"faq":[{"category":"发货","match":"多久发货","answer":"48 小时内发出。"}]}`
	if /* writeErr 是写入旧语料配置的失败原因。 */ writeErr := s.Settings.Set(ctx, settingAIKnowledgeKey, legacy); writeErr != nil {
		t.Fatalf("写入旧语料失败: %v", writeErr)
	}
	if /* created、migrateErr 是首次迁移新增条数与失败原因。 */ created, migrateErr := MigrateLegacyFAQ(ctx, s, ownerID); migrateErr != nil || created != 1 {
		t.Fatalf("首次迁移应新增 1 条: created=%d err=%v", created, migrateErr)
	}
	// 禁用迁移结果，模拟管理员主动关闭该口径。
	entries, err := s.KnowledgeEntries.SearchByScope(ctx, ownerID, "global", "")
	if err != nil || len(entries) != 1 {
		t.Fatalf("读取迁移结果: entries=%d err=%v", len(entries), err)
	}
	// disabled 是待禁用的条目副本。
	disabled := *entries[0]
	disabled.Enabled = false
	if /* updateErr 是禁用条目的写入失败原因。 */ updateErr := s.KnowledgeEntries.Update(ctx, &disabled); updateErr != nil {
		t.Fatalf("禁用条目: %v", updateErr)
	}
	// 再次迁移不得重建启用副本。
	if /* again、migrateErr 是二次迁移新增条数与失败原因。 */ again, migrateErr := MigrateLegacyFAQ(ctx, s, ownerID); migrateErr != nil || again != 0 {
		t.Fatalf("禁用条目应参与幂等比对: created=%d err=%v", again, migrateErr)
	}
	// all 是含禁用条目的全部全局条目，必须仍是那一条且保持禁用。
	all, err := s.KnowledgeEntries.ListAllByScope(ctx, ownerID, "global", "")
	if err != nil || len(all) != 1 || all[0].Enabled {
		t.Fatalf("不得重建启用副本: entries=%d err=%v", len(all), err)
	}
}
