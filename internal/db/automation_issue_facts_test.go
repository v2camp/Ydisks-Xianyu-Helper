package db

import (
	"context"
	"testing"
)

// createFactsTestUser 为死信事实测试建立账号归属所需的用户行。
func createFactsTestUser(t *testing.T, store *Store, ctx context.Context, userID int64) {
	t.Helper()
	// 用户 ID 显式写入，保证 cookies.user_id 外键可满足。
	// err 保存本条测试断言的数据库操作错误。
	if _, err := store.DB.ExecContext(ctx, `INSERT INTO users (id,username,email,password_hash) VALUES (?,?,?,?)`, userID, "facts-user", "facts@example.com", "hash"); err != nil {
		t.Fatal(err)
	}
}

// TestParseDeferredTaskFacts 验证死信任务快照只解析白名单定位字段并裁掉历史会话后缀。
func TestParseDeferredTaskFacts(t *testing.T) {
	// facts 是包含业务标识、事件文本和敏感字段的完整任务快照。
	facts := parseDeferredTaskFacts(`{"ChatID":"70044815174@goofish","OrderID":"order-1","ItemID":"item-1","BuyerID":"buyer-1","Text":"等待买家付款","CookieStr":"secret","Raw":{"token":"secret"}}`)
	if facts.ChatID != "70044815174" {
		t.Fatalf("会话后缀未裁剪: %q", facts.ChatID)
	}
	if facts.OrderID != "order-1" || facts.ItemID != "item-1" || facts.BuyerID != "buyer-1" {
		t.Fatalf("业务标识解析错误: %+v", facts)
	}
	if facts.Text != "等待买家付款" {
		t.Fatalf("事件文本解析错误: %q", facts.Text)
	}
	// empty 验证坏 JSON 与空快照都返回零值而不 panic。
	empty := parseDeferredTaskFacts("not-json")
	if empty != (deferredTaskFacts{}) {
		t.Fatalf("坏 JSON 应返回空事实: %+v", empty)
	}
}

// TestListIssuesExposesDeferredBusinessFacts 验证死信问题列表暴露会话、订单等业务定位字段并用本地会话补齐展示信息。
func TestListIssuesExposesDeferredBusinessFacts(t *testing.T) {
	// store、cleanup 初始化独立 SQLite 测试库。
	store, cleanup := newTestDB(t)
	defer cleanup()
	// ctx 是当前测试的取消上下文。
	ctx := context.Background()
	// userID、cid 保存测试账号归属。
	userID, cid := int64(1), "facts-account"
	createFactsTestUser(t, store, ctx, userID)
	// err 保存本条测试断言的数据库操作错误。
	if _, err := store.DB.ExecContext(ctx, `INSERT INTO cookies (id,value,user_id) VALUES (?,?,?)`, cid, "cookie", userID); err != nil {
		t.Fatal(err)
	}
	// taskJSON 模拟未知角色拍下事件快照，仅含会话与事件文本。
	taskJSON := `{"ChatID":"70044815174","OrderID":"","ItemID":"","BuyerID":"","Text":"等待买家付款"}`
	// deferred 写入一条死信延期任务。
	deferred := DeferredAutomationTask{TaskKey: "facts-key", CookieID: cid, TriggerType: "order_created", TaskJSON: taskJSON, ErrorMessage: "等待本地卖家事实"}
	// err 保存本条测试断言的数据库操作错误。
	if err := store.Automation.DeferTask(ctx, deferred); err != nil {
		t.Fatal(err)
	}
	// err 保存本条测试断言的数据库操作错误。
	if _, err := store.DB.ExecContext(ctx, `UPDATE automation_pending_tasks SET status='dead_letter',attempt_count=5 WHERE task_key='facts-key'`); err != nil {
		t.Fatal(err)
	}
	// err 保存本条测试断言的数据库操作错误。
	if _, err := store.DB.ExecContext(ctx, `INSERT INTO chat_sessions (cookie_id,chat_id,buyer_id,buyer_name,item_id,item_title,last_message_at,created_at,updated_at) VALUES (?,?,?,?,?,?,?,?,?)`, cid, "70044815174", "2214484502793", "书语听阁", "1092113306977", "有声小说", 1, 1, 1); err != nil {
		t.Fatal(err)
	}
	// runs、tasks、err 读取异常列表。
	_, tasks, err := store.Automation.ListIssues(ctx, userID)
	if err != nil || len(tasks) != 1 {
		t.Fatalf("tasks=%+v err=%v", tasks, err)
	}
	// issue 是唯一的死信摘要。
	issue := tasks[0]
	if issue.ChatID != "70044815174" || issue.EventText != "等待买家付款" {
		t.Fatalf("事件快照定位字段缺失: %+v", issue)
	}
	if issue.BuyerName != "书语听阁" || issue.ItemTitle != "有声小说" || issue.BuyerID != "2214484502793" {
		t.Fatalf("本地会话补齐失败: %+v", issue)
	}
}

// TestEnrichDeferredIssuesSkipsDuplicateAndMissingSessions 验证重复会话只查询一次且未命中会话保持空展示字段。
func TestEnrichDeferredIssuesSkipsDuplicateAndMissingSessions(t *testing.T) {
	// store、cleanup 初始化独立 SQLite 测试库。
	store, cleanup := newTestDB(t)
	defer cleanup()
	// ctx 是当前测试的取消上下文。
	ctx := context.Background()
	// userID、cid 保存测试账号归属。
	userID, cid := int64(1), "facts-account"
	createFactsTestUser(t, store, ctx, userID)
	// err 保存本条测试断言的数据库操作错误。
	if _, err := store.DB.ExecContext(ctx, `INSERT INTO cookies (id,value,user_id) VALUES (?,?,?)`, cid, "cookie", userID); err != nil {
		t.Fatal(err)
	}
	// issues 包含两条指向同一会话和一条指向不存在会话的任务。
	issues := []DeferredAutomationIssue{
		{CookieID: cid, ChatID: "shared-chat"},
		{CookieID: cid, ChatID: "shared-chat"},
		{CookieID: cid, ChatID: "missing-chat"},
	}
	// err 保存本条测试断言的数据库操作错误。
	if err := store.Automation.enrichDeferredIssuesWithChatSessions(ctx, issues); err != nil {
		t.Fatal(err)
	}
	// 无会话记录时所有任务保持空展示字段。
	for _, issue := range issues {
		if issue.BuyerName != "" || issue.ItemTitle != "" || issue.BuyerID != "" {
			t.Fatalf("未命中会话不应补齐字段: %+v", issue)
		}
	}
}

// TestEnrichDeferredIssuesQueryError 验证数据库不可用时补齐函数上抛错误而不静默。
func TestEnrichDeferredIssuesQueryError(t *testing.T) {
	// store、cleanup 初始化独立 SQLite 测试库。
	store, cleanup := newTestDB(t)
	defer cleanup()
	// ctx 是当前测试的取消上下文。
	ctx := context.Background()
	// 关闭数据库后查询必然失败，错误必须上抛供调用方感知。
	_ = store.DB.Close()
	// issues 指向一个待补齐会话。
	issues := []DeferredAutomationIssue{{CookieID: "cid", ChatID: "chat"}}
	// err 保存本条测试断言的数据库操作错误。
	if err := store.Automation.enrichDeferredIssuesWithChatSessions(ctx, issues); err == nil {
		t.Fatal("数据库不可用时补齐会话事实必须返回错误")
	}
}

// TestListIssuesKeepsSnapshotBuyerID 验证事件快照已有买家标识时不被本地会话覆盖。
func TestListIssuesKeepsSnapshotBuyerID(t *testing.T) {
	// store、cleanup 初始化独立 SQLite 测试库。
	store, cleanup := newTestDB(t)
	defer cleanup()
	// ctx 是当前测试的取消上下文。
	ctx := context.Background()
	// userID、cid 保存测试账号归属。
	userID, cid := int64(1), "facts-account"
	createFactsTestUser(t, store, ctx, userID)
	// err 保存本条测试断言的数据库操作错误。
	if _, err := store.DB.ExecContext(ctx, `INSERT INTO cookies (id,value,user_id) VALUES (?,?,?)`, cid, "cookie", userID); err != nil {
		t.Fatal(err)
	}
	// taskJSON 中的买家标识是原始证据，补齐逻辑不得覆盖。
	taskJSON := `{"ChatID":"chat-2","BuyerID":"snapshot-buyer","Text":"等待买家付款"}`
	// deferred 写入一条死信延期任务。
	deferred := DeferredAutomationTask{TaskKey: "facts-key-2", CookieID: cid, TriggerType: "order_created", TaskJSON: taskJSON}
	// err 保存本条测试断言的数据库操作错误。
	if err := store.Automation.DeferTask(ctx, deferred); err != nil {
		t.Fatal(err)
	}
	// err 保存本条测试断言的数据库操作错误。
	if _, err := store.DB.ExecContext(ctx, `UPDATE automation_pending_tasks SET status='dead_letter' WHERE task_key='facts-key-2'`); err != nil {
		t.Fatal(err)
	}
	// err 保存本条测试断言的数据库操作错误。
	if _, err := store.DB.ExecContext(ctx, `INSERT INTO chat_sessions (cookie_id,chat_id,buyer_id,buyer_name,item_id,item_title,last_message_at,created_at,updated_at) VALUES (?,?,?,?,?,?,?,?,?)`, cid, "chat-2", "local-buyer", "本地买家", "", "", 1, 1, 1); err != nil {
		t.Fatal(err)
	}
	// tasks、err 读取异常列表。
	_, tasks, err := store.Automation.ListIssues(ctx, userID)
	if err != nil || len(tasks) != 1 {
		t.Fatalf("tasks=%+v err=%v", tasks, err)
	}
	if tasks[0].BuyerID != "snapshot-buyer" {
		t.Fatalf("事件快照买家标识被覆盖: %q", tasks[0].BuyerID)
	}
}
