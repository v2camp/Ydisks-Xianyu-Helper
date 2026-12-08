// ops_agent_runner_test.go 验证运营只读工具源、结果截断与 Runner 的模型配置读取。
package runtime

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"xianyu-go/internal/agent"
	opschatapp "xianyu-go/internal/application/opschat"
	"xianyu-go/internal/capability"
	composition "xianyu-go/internal/composition"
	"xianyu-go/internal/db"
	"xianyu-go/internal/toolkit"
)

// newOpsAgentTestStore 构造带管理员用户的 SQLite 测试仓储。
func newOpsAgentTestStore(t *testing.T) (*db.Store, int64) {
	t.Helper()
	// database 是每个测试独占的临时 SQLite 连接池。
	database, _, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "ops-agent.db"))
	if err != nil {
		t.Fatalf("打开测试数据库失败: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	// store 是完成迁移的测试仓储。
	store := db.NewStore(database, db.DialectSQLite)
	// createErr 是创建管理员用户的失败原因。
	if _, createErr := store.Users.Create(context.Background(), "admin", "admin@example.com", "pw"); createErr != nil {
		t.Fatalf("创建管理员失败: %v", createErr)
	}
	// admin 是刚创建的管理员用户。
	admin, adminErr := store.Users.GetByUsername(context.Background(), "admin")
	if adminErr != nil || admin == nil {
		t.Fatalf("读取管理员失败: %v", adminErr)
	}
	return store, admin.ID
}

// fakeOpsModel 是记录补全请求并返回固定答复的模型替身。
type fakeOpsModel struct {
	// requests 保存每次收到的补全请求。
	requests []agent.StepRequest
	// reply 是固定答复正文。
	reply string
}

// Step 记录请求并返回固定答复。
func (m *fakeOpsModel) Step(_ context.Context, req agent.StepRequest) (agent.StepResult, error) {
	m.requests = append(m.requests, req)
	return agent.StepResult{Content: m.reply}, nil
}

// fakeProposalPort 记录提议调用并返回固定动作。
type fakeProposalPort struct {
	// inputs 是收到的提议输入。
	inputs []opschatapp.ProposalInput
}

// Propose 返回固定动作并记录输入。
func (p *fakeProposalPort) Propose(_ context.Context, input opschatapp.ProposalInput) (opschatapp.ProposalResult, error) {
	p.inputs = append(p.inputs, input)
	return opschatapp.ProposalResult{Action: opschatapp.PendingAction{ID: 9, Status: opschatapp.PendingActionPending, Summary: "更新商品"}}, nil
}

// TestNewOpsAgentRunnerRequiresDependencies 验证必需依赖缺失时返回 nil。
func TestNewOpsAgentRunnerRequiresDependencies(t *testing.T) {
	// ports 返回空端口快照。
	ports := func() composition.TransportPorts { return composition.TransportPorts{} }
	// lifecycle 返回空背景上下文。
	lifecycle := func() context.Context { return context.Background() }
	// runner 是缺少 store 时构造的 Runner，预期为 nil。
	if runner := newOpsAgentRunner(nil, ports, lifecycle, nil, nil); runner != nil {
		t.Fatalf("缺少 store 时应返回 nil: %+v", runner)
	}
	// runner 是缺少 ports 时构造的 Runner，预期为 nil。
	if runner := newOpsAgentRunner(&db.Store{}, nil, lifecycle, nil, nil); runner != nil {
		t.Fatalf("缺少 ports 时应返回 nil: %+v", runner)
	}
	// runner 是缺少 lifecycle 时构造的 Runner，预期为 nil。
	if runner := newOpsAgentRunner(&db.Store{}, ports, nil, nil, nil); runner != nil {
		t.Fatalf("缺少 lifecycle 时应返回 nil: %+v", runner)
	}
}

// TestOpsAgentRunnerRegistryOnce 验证共享工具目录只构造一次。
func TestOpsAgentRunnerRegistryOnce(t *testing.T) {
	// calls 统计 ports 被读取的次数。
	calls := 0
	// ports 返回空端口快照并累计读取次数。
	ports := func() composition.TransportPorts {
		calls++
		return composition.TransportPorts{}
	}
	// lifecycle 返回空背景上下文。
	lifecycle := func() context.Context { return context.Background() }
	// runner 是用于验证工具目录惰性构造的实例。
	runner := newOpsAgentRunner(&db.Store{}, ports, lifecycle, nil, nil)
	if runner == nil {
		t.Fatal("完整依赖应构造成功")
	}
	// registry 是首次读取的工具目录，空端口下预期为 nil。
	if registry := runner.toolRegistry(); registry != nil {
		t.Fatalf("空端口不应生成工具目录: %+v", registry)
	}
	// registry 是第二次读取的工具目录，预期复用首次结果。
	if registry := runner.toolRegistry(); registry != nil {
		t.Fatalf("第二次读取应复用空工具目录: %+v", registry)
	}
	if calls != 1 {
		t.Fatalf("工具目录应只构造一次，实际 ports 读取 %d 次", calls)
	}
}

// TestOpsToolSourceFiltersReadTools 验证只读白名单、调用透传与非只读拒绝。
func TestOpsToolSourceFiltersReadTools(t *testing.T) {
	// executed 标记写工具处理器是否被调用。
	executed := false
	// registry 是含只读与写工具的内存注册表。
	registry := toolkit.NewRegistry()
	registry.RegisterTools(
		toolkit.ToolDef{Name: "order_list", Description: "订单", Risk: capability.RiskRead, Handler: func(context.Context, *toolkit.CallIdentity, toolkit.Arguments) (any, error) {
			return "ok", nil
		}},
		toolkit.ToolDef{Name: "item_delete", Description: "删除", Risk: capability.RiskDestructive, Handler: func(context.Context, *toolkit.CallIdentity, toolkit.Arguments) (any, error) {
			executed = true
			return "deleted", nil
		}},
	)
	// source 是仅含只读白名单的回合工具源；未提供提议端口时不应暴露提议工具。
	source := newOpsTurnToolSource(registry, 0, nil)
	// schemas 是白名单内暴露给模型的工具声明。
	schemas := source.Schemas(context.Background(), agent.Session{UserID: 7})
	if len(schemas) != 1 || schemas[0].Name != "order_list" {
		t.Fatalf("只读工具筛选错误: %+v", schemas)
	}
	// content、err 是只读工具调用的序列化结果与错误。
	content, err := source.Call(context.Background(), agent.Session{UserID: 7}, agent.ToolCall{Name: "order_list", Args: map[string]any{}})
	if err != nil || content != `"ok"` {
		t.Fatalf("工具调用透传错误: %q err=%v", content, err)
	}
	// blockedErr 是裸写工具调用被拒绝的原因；裸写工具永不进入工具源。
	if _, blockedErr := source.Call(context.Background(), agent.Session{UserID: 7}, agent.ToolCall{Name: "item_delete"}); blockedErr == nil {
		t.Fatal("裸写工具必须拒绝调用")
	}
	if executed {
		t.Fatal("被拒绝的写工具不得执行处理器")
	}
	// missingErr 是白名单外工具调用被拒绝的原因。
	if _, missingErr := source.Call(context.Background(), agent.Session{UserID: 7}, agent.ToolCall{Name: "missing"}); missingErr == nil {
		t.Fatal("白名单外工具必须拒绝调用")
	}
}

// TestTruncateToolResult 验证按字符截断并追加截断提示。
func TestTruncateToolResult(t *testing.T) {
	// text 是超过上限一个字符的中文文本。
	text := strings.Repeat("中", 5)
	// got 是不超限时的截断结果。
	if got := truncateToolResult(text, 5); got != text {
		t.Fatalf("未超限不应截断: %q", got)
	}
	// truncated 是超限后的截断结果。
	truncated := truncateToolResult(text, 3)
	if !strings.HasPrefix(truncated, "中中中") || !strings.Contains(truncated, "已截断") {
		t.Fatalf("截断结果不符合预期: %q", truncated)
	}
	// got 是零上限回落默认值后的结果。
	if got := truncateToolResult("短", 0); got != "短" {
		t.Fatalf("零上限应回落默认值: %q", got)
	}
}

// TestOpsSystemPrompt 验证系统提示携带日期、只读工具与提议工具约束。
func TestOpsSystemPrompt(t *testing.T) {
	// prompt 是固定日期渲染出的系统提示。
	prompt := opsSystemPrompt(time.Date(2026, 12, 6, 10, 0, 0, 0, time.Local))
	if !strings.Contains(prompt, "2026-12-06") || !strings.Contains(prompt, "只读工具") || !strings.Contains(prompt, "propose_") || !strings.Contains(prompt, "status=succeeded") {
		t.Fatalf("系统提示缺少日期、只读或提议约束: %q", prompt)
	}
}

// TestOpsToolSourceExposesProposalTools 验证裸写工具不暴露，提议工具带线程号调用端口。
func TestOpsToolSourceExposesProposalTools(t *testing.T) {
	// registry 是含写工具的内存注册表。
	registry := toolkit.NewRegistry()
	registry.RegisterTools(toolkit.ToolDef{Name: "item_update", Description: "更新", Risk: capability.RiskWrite,
		Args: []toolkit.ArgSpec{{Name: "account_id", Type: toolkit.ArgString, Required: true}},
		Handler: func(context.Context, *toolkit.CallIdentity, toolkit.Arguments) (any, error) {
			return "raw", nil
		}})
	// proposal 是记录提议的替身。
	proposal := &fakeProposalPort{}
	// source 是绑定线程 3 的回合工具源。
	source := newOpsTurnToolSource(registry, 3, proposal)
	// schemas 是暴露给模型的声明。
	schemas := source.Schemas(context.Background(), agent.Session{UserID: 7})
	if len(schemas) != 1 || schemas[0].Name != "propose_item_update" {
		t.Fatalf("应只暴露提议工具: %+v", schemas)
	}
	// 裸写工具必须拒绝。
	if _, err := source.Call(context.Background(), agent.Session{UserID: 7}, agent.ToolCall{Name: "item_update", Args: map[string]any{"account_id": "acc"}}); err == nil {
		t.Fatal("裸写工具必须拒绝")
	}
	// 提议工具必须透传线程与参数。
	if _, err := source.Call(context.Background(), agent.Session{UserID: 7}, agent.ToolCall{Name: "propose_item_update", Args: map[string]any{"account_id": "acc"}}); err != nil {
		t.Fatalf("提议调用失败: %v", err)
	}
	if len(proposal.inputs) != 1 || proposal.inputs[0].ThreadID != 3 || proposal.inputs[0].ToolName != "item_update" {
		t.Fatalf("提议输入不符: %+v", proposal.inputs)
	}
	// 未知参数必须拒绝，不产生第二次提议。
	if _, err := source.Call(context.Background(), agent.Session{UserID: 7}, agent.ToolCall{Name: "propose_item_update", Args: map[string]any{"account_id": "acc", "api_key": "x"}}); err == nil {
		t.Fatal("未知参数必须拒绝")
	}
}

// TestOpsAgentRunnerRun 验证模型配置读取、消息拼装与只读回合执行。
func TestOpsAgentRunnerRun(t *testing.T) {
	// store、userID 是测试仓储与管理员主键。
	store, userID := newOpsAgentTestStore(t)
	// model 是记录补全请求的模型替身。
	model := &fakeOpsModel{reply: "已完成"}
	// runner 是注入测试模型与工具源的回合执行器。
	runner := &opsAgentRunner{store: store, logger: slog.Default(), model: model}
	// 预先标记工具目录已构造，避免测试触达真实端口装配。
	runner.registryOnce.Do(func() {})
	runner.registry = toolkit.NewRegistry()
	// input 是包含管理员与 Agent 历史的回合输入。
	input := opschatapp.TurnInput{UserID: userID, ThreadID: 1, History: []opschatapp.ThreadMessage{
		{Actor: "admin", Content: "旧问题"},
		{Actor: "agent", Content: "旧答复"},
		{Actor: "admin", Content: "查销量"},
	}}
	// err 是缺少 AI 密钥时的回合失败原因。
	if _, err := runner.Run(context.Background(), input); err == nil {
		t.Fatal("缺少 AI 密钥时回合必须失败")
	}
	// ctx 是写入测试配置与执行回合使用的上下文。
	ctx := context.Background()
	// err 是写入测试密钥的失败原因。
	if err := store.UserSettings.SetForUser(ctx, userID, "ai_api_key", "sk-test"); err != nil {
		t.Fatalf("写入测试密钥失败: %v", err)
	}
	// err 是缺少 AI 模型时的回合失败原因。
	if _, err := runner.Run(ctx, input); err == nil {
		t.Fatal("缺少 AI 模型时回合必须失败")
	}
	// err 是写入测试接口地址的失败原因。
	if err := store.UserSettings.SetForUser(ctx, userID, "ai_api_url", "https://ai.example.com/v1"); err != nil {
		t.Fatalf("写入测试地址失败: %v", err)
	}
	// err 是写入测试模型名的失败原因。
	if err := store.UserSettings.SetForUser(ctx, userID, "ai_model", "qwen-test"); err != nil {
		t.Fatalf("写入测试模型失败: %v", err)
	}
	// reply 是回合最终答复正文。
	reply, runErr := runner.Run(ctx, input)
	if runErr != nil || reply != "已完成" {
		t.Fatalf("回合执行失败: reply=%q err=%v", reply, runErr)
	}
	if len(model.requests) != 1 {
		t.Fatalf("应发起一次模型补全，实际 %d 次", len(model.requests))
	}
	// request 是本次模型补全请求。
	request := model.requests[0]
	if request.APIKey != "sk-test" || request.Model != "qwen-test" || request.BaseURL != "https://ai.example.com/v1" || request.Temperature != 0.2 {
		t.Fatalf("模型配置投影错误: %+v", request)
	}
	if len(request.Messages) != 4 {
		t.Fatalf("消息拼装数量错误: %+v", request.Messages)
	}
	// wantRoles 是期望的消息角色顺序。
	wantRoles := []string{"system", "user", "assistant", "user"}
	// wantContents 是期望的消息正文片段；system 提示词只校验非空以外的角色顺序。
	wantContents := []string{"", "旧问题", "旧答复", "查销量"}
	// index、message 是当前消息的位置与内容。
	for index, message := range request.Messages {
		if message.Role != wantRoles[index] || !strings.Contains(message.Content, wantContents[index]) {
			t.Fatalf("第 %d 条消息错误: role=%q content=%q", index, message.Role, message.Content)
		}
	}
	if strings.Count(strings.Join([]string{request.Messages[1].Content, request.Messages[3].Content}, "|"), "查销量") != 1 {
		t.Fatal("当前管理员消息不得在历史中重复")
	}
}

// TestOpsAgentRunnerMapsConfigErrorToUnavailable 验证模型配置缺失被映射为可分类的哨兵错误。
// 应用层只认 opschat 的哨兵错误，直接透传 agent 包内部错误会让失败退化成「未知」。
func TestOpsAgentRunnerMapsConfigErrorToUnavailable(t *testing.T) {
	// store、userID 是测试仓储与管理员主键。
	store, userID := newOpsAgentTestStore(t)
	// runner 是未配置任何 AI 参数的回合执行器。
	runner := &opsAgentRunner{store: store, logger: slog.Default(), model: &fakeOpsModel{reply: "x"}, budget: opsAgentBudget()}
	runner.registryOnce.Do(func() {})
	runner.registry = toolkit.NewRegistry()
	// err 是本次调用的失败原因。
	_, err := runner.Run(context.Background(), opschatapp.TurnInput{UserID: userID, ThreadID: 1})
	if !errors.Is(err, opschatapp.ErrTurnModelUnavailable) {
		t.Fatalf("err = %v, want ErrTurnModelUnavailable", err)
	}
}

// TestOpsAgentRunnerMapsBudgetExhaustion 验证预算不足被映射为 ErrTurnBudgetExhausted。
func TestOpsAgentRunnerMapsBudgetExhaustion(t *testing.T) {
	// store、userID 是测试仓储与管理员主键。
	store, userID := newOpsAgentTestStore(t)
	// ctx 是写入测试配置使用的上下文。
	ctx := context.Background()
	// err 是本次调用的失败原因。
	if err := store.UserSettings.SetForUser(ctx, userID, "ai_api_key", "sk-test"); err != nil {
		t.Fatalf("写入密钥失败: %v", err)
	}
	// err 是本次调用的失败原因。
	if err := store.UserSettings.SetForUser(ctx, userID, "ai_model", "qwen-test"); err != nil {
		t.Fatalf("写入模型失败: %v", err)
	}
	// runner 的总预算远小于单次补全预算，循环必须在调用模型前终止。
	runner := &opsAgentRunner{
		store: store, logger: slog.Default(), model: &fakeOpsModel{reply: "x"},
		budget: agent.Budget{TotalTimeout: time.Second, MaxRounds: 1, MaxCallsPerRound: 1, ToolTimeout: time.Second, StepTimeout: 20 * time.Second},
	}
	runner.registryOnce.Do(func() {})
	runner.registry = toolkit.NewRegistry()
	// err 是本次调用的失败原因。
	_, err := runner.Run(ctx, opschatapp.TurnInput{UserID: userID, ThreadID: 1})
	if !errors.Is(err, opschatapp.ErrTurnBudgetExhausted) {
		t.Fatalf("err = %v, want ErrTurnBudgetExhausted", err)
	}
}
