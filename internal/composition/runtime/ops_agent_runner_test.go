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
	accountapp "xianyu-go/internal/application/account"
	automationapp "xianyu-go/internal/application/automation"
	opschatapp "xianyu-go/internal/application/opschat"
	"xianyu-go/internal/capability"
	composition "xianyu-go/internal/composition"
	"xianyu-go/internal/db"
	"xianyu-go/internal/mcp"
	"xianyu-go/internal/skill"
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
	source := newOpsTurnToolSource(registry, 0, nil, nil)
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

// TestOpsSystemPrompt 验证系统提示携带日期、写操作约束与动线摘要，且不含 L2 正文。
func TestOpsSystemPrompt(t *testing.T) {
	// skills 是运营动线注册表。
	skills := opsSkillCatalog()
	if skills == nil {
		t.Fatalf("构造运营动线注册表失败")
	}
	// prompt 是固定日期渲染出的系统提示。
	prompt := opsSystemPrompt(time.Date(2026, 12, 6, 10, 0, 0, 0, time.Local), skills)
	// want 是必须出现的关键词：日期、写操作约束、加载指令与动线名。
	want := []string{"2026-12-06", "只读工具", "propose_", "status=succeeded", "删除只能由管理员", "skill_load", "ops.sales-forecast"}
	// w 是当前期望关键词。
	for _, w := range want {
		if !strings.Contains(prompt, w) {
			t.Fatalf("系统提示缺少 %q: %q", w, prompt)
		}
	}
	// L2 正文不得进入提示词：流程步骤按需加载，不能常驻。
	if strings.Contains(prompt, "先用 analytics_dashboard") {
		t.Fatalf("系统提示不应包含动线流程正文")
	}
}

// TestOpsSystemPromptWithoutSkills 动线注册表缺失时降级为基础提示，不报错。
func TestOpsSystemPromptWithoutSkills(t *testing.T) {
	// prompt 是无动线时的系统提示。
	prompt := opsSystemPrompt(time.Date(2026, 12, 6, 10, 0, 0, 0, time.Local), nil)
	if !strings.Contains(prompt, "2026-12-06") || !strings.Contains(prompt, "propose_") {
		t.Fatalf("基础提示缺失约束: %q", prompt)
	}
	if strings.Contains(prompt, "skill_load") {
		t.Fatalf("无动线时不应出现加载指令: %q", prompt)
	}
}

// TestOpsToolSourceExposesSkillLoad 动线注册表非空时暴露 skill_load。
func TestOpsToolSourceExposesSkillLoad(t *testing.T) {
	// skills 是运营动线注册表。
	skills := opsSkillCatalog()
	// source 是绑定线程 0 的工具源。
	source := newOpsTurnToolSource(toolkit.NewRegistry(), 0, nil, skills)
	// schemas 是暴露给模型的声明。
	schemas := source.Schemas(context.Background(), agent.Session{UserID: 7})
	// found 表示是否出现 skill_load。
	found := false
	// schema 是当前工具声明。
	for _, schema := range schemas {
		if schema.Name == skill.LoadToolName {
			found = true
		}
	}
	if !found {
		t.Fatalf("应暴露 skill_load: %+v", schemas)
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
	source := newOpsTurnToolSource(registry, 3, proposal, nil)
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

// opsRuleRegistry 构造只注册规则域的内存工具目录。
// 它复用与 MCP 端点完全一致的规则工具声明，用于验证运营回合的规则工具投影。
func opsRuleRegistry(t *testing.T) *toolkit.Registry {
	t.Helper()
	// registry 是待登记规则域工具的内存目录。
	registry := toolkit.NewRegistry()
	// rulePorts 是规则域端口投影；构造只要求规则服务非 nil，处理器在本测试中不会被调用。
	rulePorts := newMCPRulePorts(composition.TransportPorts{AutomationRules: &automationapp.RuleService{}})
	if rulePorts == nil {
		t.Fatal("规则端口投影不应为 nil")
	}
	mcp.RegisterRuleTools(registry, rulePorts)
	return registry
}

// TestOpsToolRegistryRegistersRuleDomain 验证运营共享工具目录登记规则域工具。
// 运营 Agent 只能看到注册表内存在的工具，缺少登记时模型既无法查询规则也无法提议创建。
func TestOpsToolRegistryRegistersRuleDomain(t *testing.T) {
	// ports 是仅提供依赖判定所需服务的端口快照；规则服务提供规则域工具。
	ports := composition.TransportPorts{
		AccountSummaries: &accountapp.SummaryService{},
		AccountRuntime:   &accountapp.RuntimeService{},
		AutomationRules:  &automationapp.RuleService{},
	}
	// registry 是运营共享工具目录。
	registry := newOpsToolRegistry(ports, context.Background())
	if registry == nil {
		t.Fatal("依赖齐备时应构造工具目录")
	}
	// riskCases 是规则域四个工具的期望危险等级。
	// 等级是运营可见性与执行器的唯一依据：只读投影要求 RiskRead，执行器拒绝只读/报价，
	// 因此创建与更新必须投影为 RiskWrite，任一标注漂移都会造成「可见但调用被拒」或「确认后执行被拒」。
	riskCases := []struct {
		// name 是规则工具名。
		name string
		// want 是该工具必须投影的危险等级。
		want capability.Risk
	}{
		{name: "rule_list", want: capability.RiskRead},
		{name: "rule_preview", want: capability.RiskRead},
		{name: "rule_create", want: capability.RiskWrite},
		{name: "rule_update", want: capability.RiskWrite},
	}
	// c 是当前待校验的规则工具名与期望等级。
	for _, c := range riskCases {
		// def、ok 是该规则工具的定义与命中标志。
		def, ok := registry.Lookup(c.name)
		if !ok {
			t.Fatalf("运营工具目录缺少 %s", c.name)
		}
		if def.Risk != c.want {
			t.Fatalf("%s 的危险等级错误: got=%q want=%q", c.name, def.Risk, c.want)
		}
	}
}

// TestOpsToolSourceExposesRuleProposal 验证运营回合同时暴露规则只读工具与规则提议工具。
// 删除与计数工具不进入运营白名单，避免模型绕过确认链路或做无意义统计。
func TestOpsToolSourceExposesRuleProposal(t *testing.T) {
	// proposal 是记录提议的替身。
	proposal := &fakeProposalPort{}
	// source 是绑定线程 7 的回合工具源；规则能力由动线声明，必须传注册表。
	source := newOpsTurnToolSource(opsRuleRegistry(t), 7, proposal, opsSkillCatalog())
	// createOK 是 propose_rule_create 是否已投影为提议工具的标志。
	if _, createOK := source.proposals["propose_rule_create"]; !createOK {
		t.Fatal("缺少 propose_rule_create 提议工具")
	}
	// updateOK 是 propose_rule_update 是否已投影为提议工具的标志。
	if _, updateOK := source.proposals["propose_rule_update"]; !updateOK {
		t.Fatal("缺少 propose_rule_update 提议工具")
	}
	// listOK 是 rule_list 是否进入只读投影的标志。
	if _, listOK := source.defs["rule_list"]; !listOK {
		t.Fatal("缺少 rule_list 只读工具")
	}
	// previewOK 是 rule_preview 是否进入只读投影的标志。
	if _, previewOK := source.defs["rule_preview"]; !previewOK {
		t.Fatal("缺少 rule_preview 只读工具")
	}
	// deleteProposalOK 是规则删除是否被投影为提议工具的标志，期望为 false。
	if _, deleteProposalOK := source.proposals["propose_rule_delete"]; deleteProposalOK {
		t.Fatal("规则删除不得进入运营提议白名单")
	}
	// countsOK 是触发类型计数是否进入只读投影的标志，期望为 false。
	if _, countsOK := source.defs["rule_trigger_counts"]; countsOK {
		t.Fatal("触发类型计数不属于运营只读白名单")
	}
	// params 是 propose_rule_create 的入参 schema；actions 必须是对象数组，否则模型会提交字符串动作。
	params := source.proposals["propose_rule_create"].JSONSchema()
	// properties、propertiesOK 是入参属性映射与类型断言结果。
	properties, propertiesOK := params["properties"].(map[string]any)
	if !propertiesOK {
		t.Fatalf("提议工具缺少入参声明: %+v", params)
	}
	// actionsProp、actionsOK 是 actions 入参声明与类型断言结果。
	actionsProp, actionsOK := properties["actions"].(map[string]any)
	// items、itemsOK 是 actions 的元素 schema 与类型断言结果。
	items, itemsOK := actionsProp["items"].(map[string]any)
	if !actionsOK || !itemsOK || items["type"] != "object" {
		t.Fatalf("actions 必须声明为对象数组: %+v", properties["actions"])
	}
}

// TestProposeRuleCreateRejectsUnknownKey 验证规则提议工具在提议前拒绝未声明键。
// 严格校验保证审计参数不会夹带模型臆造的敏感键，也保证被拒绝的入参不产生待确认动作。
func TestProposeRuleCreateRejectsUnknownKey(t *testing.T) {
	// registry 是注册规则域工具的内存目录。
	registry := opsRuleRegistry(t)
	// def、ok 是真实 rule_create 工具定义与命中标志。
	def, ok := registry.Lookup("rule_create")
	if !ok {
		t.Fatal("缺少 rule_create 工具定义")
	}
	// args 是夹带未声明键 cookie_secret 的规则创建入参。
	args := map[string]any{
		"account_id": "213683525", "trigger_type": "order_paid",
		"actions":       []any{map[string]any{"action_type": "send_card", "card_id": float64(3)}},
		"cookie_secret": "should-be-rejected",
	}
	// err 是严格校验未声明键的返回错误，必须非 nil。
	if err := toolkit.ValidateArguments(def, args); err == nil {
		t.Fatal("未声明键应被拒绝")
	}
	// proposal 是记录提议的替身。
	proposal := &fakeProposalPort{}
	// source 是绑定线程 7 的回合工具源。
	source := newOpsTurnToolSource(registry, 7, proposal, nil)
	// valid 是不含未声明键的合法入参，用于证明拒绝原因就是未声明键。
	valid := map[string]any{
		"account_id": "213683525", "trigger_type": "order_paid",
		"actions": []any{map[string]any{"action_type": "send_card", "card_id": float64(3)}},
	}
	// err 是合法入参的提议调用错误。
	if _, err := source.Call(context.Background(), agent.Session{UserID: 7}, agent.ToolCall{Name: "propose_rule_create", Args: valid}); err != nil {
		t.Fatalf("合法入参应提议成功: %v", err)
	}
	if len(proposal.inputs) != 1 || proposal.inputs[0].ToolName != "rule_create" || proposal.inputs[0].ThreadID != 7 {
		t.Fatalf("提议输入不符: %+v", proposal.inputs)
	}
	// 夹带未声明键的提议必须拒绝，且不得触达提议端口。
	if _, err := source.Call(context.Background(), agent.Session{UserID: 7}, agent.ToolCall{Name: "propose_rule_create", Args: args}); err == nil {
		t.Fatal("未声明键的提议必须拒绝")
	}
	if len(proposal.inputs) != 1 {
		t.Fatalf("被拒绝的提议不得触达端口，实际 %d 次", len(proposal.inputs))
	}
	// 字符串动作元素同样必须拒绝，避免模型退回旧的动作字符串形态。
	// stringAction 是动作元素为字符串的入参。
	stringAction := map[string]any{
		"account_id": "213683525", "trigger_type": "order_paid",
		"actions": []any{"send_card"},
	}
	// err 是非对象动作元素的提议调用错误，必须非 nil。
	if _, err := source.Call(context.Background(), agent.Session{UserID: 7}, agent.ToolCall{Name: "propose_rule_create", Args: stringAction}); err == nil {
		t.Fatal("非对象动作元素必须拒绝")
	}
}

// TestOpsToolRegistrySkipsRuleDomainWithoutService 验证规则服务缺失时不注册规则域工具。
// 投影器必须返回 nil 接口而不是 nil 指针，否则 nil 服务仍会注册出调用即崩溃的工具。
func TestOpsToolRegistrySkipsRuleDomainWithoutService(t *testing.T) {
	// ports 是缺少规则服务的端口快照。
	ports := composition.TransportPorts{
		AccountSummaries: &accountapp.SummaryService{},
		AccountRuntime:   &accountapp.RuntimeService{},
	}
	// registry 是运营共享工具目录。
	registry := newOpsToolRegistry(ports, context.Background())
	if registry == nil {
		t.Fatal("账号依赖齐备时应构造工具目录")
	}
	// name 是缺失规则服务时不应出现的规则工具名。
	for _, name := range []string{"rule_list", "rule_preview", "rule_create", "rule_update"} {
		// ok 是该规则工具是否意外登记进运营工具目录。
		if _, ok := registry.Lookup(name); ok {
			t.Fatalf("规则服务缺失时不得注册 %s", name)
		}
	}
}
