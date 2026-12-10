package db

import (
	"context"
	"errors"
	"testing"
)

// TestMultiDB_KnowledgeEntriesCRUD 覆盖知识条目的三种作用域、布尔读回与归属隔离。
func TestMultiDB_KnowledgeEntriesCRUD(t *testing.T) {
	// target 是当前方言数据库目标。
	for _, target := range allTestTargets(t) {
		t.Run(target.name, func(t *testing.T) {
			defer target.cleanup()
			// ctx 只用于当前测试的仓储调用。
			ctx := context.Background()
			// userID 是条目归属用户。
			userID, cookieID := seedAccount(t, target.store)
			// entries 是三种作用域的条目。
			entries := []*KnowledgeEntry{
				{UserID: userID, Scope: "global", Kind: "policy", Title: "全局政策", Content: "48 小时内发货", Enabled: true, Source: "human"},
				{UserID: userID, Scope: "account", ScopeID: cookieID, Kind: "answer", Title: "账号话术", Content: "本店支持百度网盘", Enabled: true, Source: "human"},
				{UserID: userID, Scope: "product", ScopeID: "1", Kind: "sop", Title: "SOP", Content: "先确认再报价", Enabled: false, Source: "agent_proposed"},
			}
			// entry 是当前遍历到的待写条目。
			for _, entry := range entries {
				// err 是创建失败原因。
				if err := target.store.KnowledgeEntries.Create(ctx, entry); err != nil {
					t.Fatalf("创建条目: %v", err)
				}
				if entry.ID <= 0 {
					t.Fatalf("未回填主键: %+v", entry)
				}
			}
			// got 是按主键读回的条目。
			got, err := target.store.KnowledgeEntries.Get(ctx, userID, entries[0].ID)
			if err != nil || got.Scope != "global" || !got.Enabled {
				t.Fatalf("读回不符: %+v err=%v", got, err)
			}
			// 停用条目读回 false。
			disabled, err := target.store.KnowledgeEntries.Get(ctx, userID, entries[2].ID)
			if err != nil || disabled.Enabled {
				t.Fatalf("停用条目读回不符: %+v err=%v", disabled, err)
			}
			// SearchByScope 只返回该作用域启用条目。
			hits, err := target.store.KnowledgeEntries.SearchByScope(ctx, userID, "global", "")
			if err != nil || len(hits) != 1 || hits[0].ID != entries[0].ID {
				t.Fatalf("作用域查询不符: %+v err=%v", hits, err)
			}
			// 停用条目不进入检索。
			productHits, err := target.store.KnowledgeEntries.SearchByScope(ctx, userID, "product", "1")
			if err != nil || len(productHits) != 0 {
				t.Fatalf("停用条目不应命中: %+v err=%v", productHits, err)
			}
			// 跨用户读取返回 ErrNotFound。
			otherUser := int64(0)
			// err 是插入第二用户的失败原因。
			if _, err := target.store.DB.ExecContext(ctx,
				`INSERT INTO users (username,email,password_hash) VALUES (?,?,?)`, "knowledge-other", "knowledge-other@e.com", "pw"); err != nil {
				t.Fatalf("创建第二用户: %v", err)
			}
			// err 是读取第二用户主键的失败原因。
			// err 是读取第二用户主键的失败原因。
			if err := target.store.DB.QueryRowContext(ctx, `SELECT id FROM users WHERE username=?`, "knowledge-other").Scan(&otherUser); err != nil {
				t.Fatalf("读取第二用户: %v", err)
			}
			// err 是跨用户读取返回错误，期望 ErrNotFound。
			if _, err := target.store.KnowledgeEntries.Get(ctx, otherUser, entries[0].ID); !errors.Is(err, ErrNotFound) {
				t.Fatalf("跨用户读取应 ErrNotFound，got=%v", err)
			}
			// 更新与删除。
			entries[0].Title = "改名"
			// err 是更新失败原因。
			if err := target.store.KnowledgeEntries.Update(ctx, entries[0]); err != nil {
				t.Fatalf("更新条目: %v", err)
			}
			// err 是删除失败原因。
			if err := target.store.KnowledgeEntries.Delete(ctx, userID, entries[0].ID); err != nil {
				t.Fatalf("删除条目: %v", err)
			}
			// err 是删除后读取返回错误，期望 ErrNotFound。
			if _, err := target.store.KnowledgeEntries.Get(ctx, userID, entries[0].ID); !errors.Is(err, ErrNotFound) {
				t.Fatalf("删除后应 ErrNotFound，got=%v", err)
			}
			// List 返回剩余两条。
			list, err := target.store.KnowledgeEntries.List(ctx, userID)
			if err != nil || len(list) != 2 {
				t.Fatalf("列表不符: %+v err=%v", list, err)
			}
		})
	}
}

// TestNormalizeKnowledgeFields 非法作用域/类型/来源必须收敛到安全默认。
func TestNormalizeKnowledgeFields(t *testing.T) {
	if normalizeKnowledgeScope("weird") != "global" {
		t.Fatal("非法作用域应收敛到 global")
	}
	if normalizeKnowledgeKind("weird") != "policy" {
		t.Fatal("非法类型应收敛到 policy")
	}
	if normalizeKnowledgeSource("weird") != "human" {
		t.Fatal("非法来源应收敛到 human")
	}
	if normalizeKnowledgeScope("account") != "account" {
		t.Fatal("合法作用域应保留")
	}
}
