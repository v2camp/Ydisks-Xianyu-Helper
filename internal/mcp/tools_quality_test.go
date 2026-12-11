// tools_quality_test.go 覆盖客服质量与事实源只读工具：注册完整性、
// 风险表登记、会话信号视图、货品档案与知识库过滤检索。
package mcp

import (
	"context"
	"testing"

	knowledgeadminapp "xianyu-go/internal/application/knowledgeadmin"
	productprofileapp "xianyu-go/internal/application/productprofile"
	qualityinsightapp "xianyu-go/internal/application/qualityinsight"
	"xianyu-go/internal/capability"
	"xianyu-go/internal/toolkit"
)

// fakeQualityRepository 是质量视图的消息仓储替身。
type fakeQualityRepository struct {
	// messages 是全量消息。
	messages []qualityinsightapp.Message
}

// LoadMessages 返回全量消息。
func (f *fakeQualityRepository) LoadMessages(context.Context, int64, string, int64) ([]qualityinsightapp.Message, error) {
	return f.messages, nil
}

// LoadChatMessages 返回全量消息。
func (f *fakeQualityRepository) LoadChatMessages(context.Context, int64, string, string, int) ([]qualityinsightapp.Message, error) {
	return f.messages, nil
}

// fakeProfileRepository 是货品档案仓储替身。
type fakeProfileRepository struct {
	// profiles 是按主键索引的档案。
	profiles map[int64]productprofileapp.Profile
}

// List 返回全部档案。
func (f *fakeProfileRepository) List(context.Context, int64) ([]productprofileapp.Profile, error) {
	// rows 是档案切片。
	rows := make([]productprofileapp.Profile, 0, len(f.profiles))
	// profile 是当前内存档案。
	for _, profile := range f.profiles {
		rows = append(rows, profile)
	}
	return rows, nil
}

// Get 返回单档案；不存在时返回 ErrNotFound。
func (f *fakeProfileRepository) Get(_ context.Context, _ int64, profileID int64) (productprofileapp.Profile, error) {
	// profile、ok 是命中结果。
	profile, ok := f.profiles[profileID]
	if !ok {
		return productprofileapp.Profile{}, productprofileapp.ErrNotFound
	}
	return profile, nil
}

// Create 写入档案。
func (f *fakeProfileRepository) Create(context.Context, *productprofileapp.Profile) error { return nil }

// Update 覆盖档案。
func (f *fakeProfileRepository) Update(context.Context, *productprofileapp.Profile) error { return nil }

// Delete 删除档案。
func (f *fakeProfileRepository) Delete(context.Context, int64, int64) error { return nil }

// BindItem 建立绑定。
func (f *fakeProfileRepository) BindItem(context.Context, productprofileapp.Binding) error {
	return nil
}

// UnbindItem 删除绑定。
func (f *fakeProfileRepository) UnbindItem(context.Context, int64, string, string) error { return nil }

// CardOwnedByUser 恒为真。
func (f *fakeProfileRepository) CardOwnedByUser(context.Context, int64, int64) (bool, error) {
	return true, nil
}

// fakeKnowledgeRepository 是知识条目仓储替身。
type fakeKnowledgeRepository struct {
	// entries 是条目集合。
	entries []knowledgeadminapp.Entry
}

// List 返回全部条目。
func (f *fakeKnowledgeRepository) List(context.Context, int64) ([]knowledgeadminapp.Entry, error) {
	return f.entries, nil
}

// Create 写入条目。
func (f *fakeKnowledgeRepository) Create(context.Context, *knowledgeadminapp.Entry) error { return nil }

// Update 覆盖条目。
func (f *fakeKnowledgeRepository) Update(context.Context, *knowledgeadminapp.Entry) error { return nil }

// Delete 删除条目。
func (f *fakeKnowledgeRepository) Delete(context.Context, int64, int64) error { return nil }

// newFakeQualityServices 构造质量、货品档案与知识库三个内存服务，供注册与行为测试共用。
func newFakeQualityServices() (*qualityinsightapp.Service, *productprofileapp.Service, *knowledgeadminapp.Service) {
	// quality 是带一条买家提问消息的质量视图服务。
	quality := qualityinsightapp.NewService(&fakeQualityRepository{messages: []qualityinsightapp.Message{
		{CookieID: "cid", ChatID: "chat-a", Direction: "incoming", MessageType: "text", Content: "能便宜吗"},
	}})
	// profiles 是单档案服务。
	profiles := productprofileapp.NewService(&fakeProfileRepository{profiles: map[int64]productprofileapp.Profile{
		1: {ID: 1, Code: "sku-1", Name: "书影会员", MinPriceMode: "percent", MinPriceValue: 20, Enabled: true},
	}})
	// knowledge 是两条条目的服务，其中一条停用。
	knowledge := knowledgeadminapp.NewService(&fakeKnowledgeRepository{entries: []knowledgeadminapp.Entry{
		{ID: 1, Scope: "global", Kind: "policy", Title: "发货时效", Content: "48 小时内发出", Enabled: true, Source: "human"},
		{ID: 2, Scope: "product", Kind: "sop", Title: "自提说明", Content: "仅支持自提", Enabled: false, Source: "human"},
	}})
	return quality, profiles, knowledge
}

// newQualityRegistry 构造装载质量工具的共享注册表与调用身份。
func newQualityRegistry(t *testing.T) (*toolkit.Registry, *CallIdentity) {
	t.Helper()
	// quality、profiles、knowledge 是三个内存服务。
	quality, profiles, knowledge := newFakeQualityServices()
	// registry 是共享注册表。
	registry := toolkit.NewRegistry()
	RegisterQualityTools(registry, quality, profiles, knowledge)
	return registry, &CallIdentity{UserID: 7, Source: "test"}
}

// TestQualityToolsRegisteredWithRisk 断言七个工具全部注册且危险等级为只读。
func TestQualityToolsRegisteredWithRisk(t *testing.T) {
	// registry、_ 是装载质量工具的注册表。
	registry, _ := newQualityRegistry(t)
	// risks、err 是平台危险等级表。
	risks, err := capability.PlatformToolRisks()
	if err != nil {
		t.Fatalf("读取危险等级表: %v", err)
	}
	// required 是计划要求的七个只读工具。
	required := []string{
		"list_conversation_signals", "get_ai_quality_metrics", "get_conversation_detail",
		"list_product_profiles", "get_product_profile", "list_knowledge_entries", "search_knowledge",
	}
	// name 是当前待核对的工具名。
	for _, name := range required {
		// present 表示该工具是否已登记。
		if _, present := registry.Lookup(name); !present {
			t.Fatalf("缺少工具 %s，现有=%v", name, registry.Names())
		}
		// risk、ok 是该工具登记的危险等级。
		risk, ok := risks.Lookup(name)
		if !ok || risk != capability.RiskRead {
			t.Fatalf("工具 %s 应登记为只读风险，got=%v ok=%v", name, risk, ok)
		}
	}
}

// TestQualityToolsSkipWhenPortsMissing 断言端口缺失时整组跳过，不注册空实现。
func TestQualityToolsSkipWhenPortsMissing(t *testing.T) {
	// registry 是空注册表。
	registry := toolkit.NewRegistry()
	RegisterQualityTools(registry, nil, nil, nil)
	if len(registry.Names()) != 0 {
		t.Fatalf("端口缺失时不应注册工具: %v", registry.Names())
	}
}

// TestQualitySignalHandlers 断言信号列表与指标返回非敏感字段。
func TestQualitySignalHandlers(t *testing.T) {
	// registry、identity 是注册表与调用身份。
	registry, identity := newQualityRegistry(t)
	// ctx 是调用上下文。
	ctx := context.Background()
	// def、ok 是信号列表工具定义。
	def, ok := registry.Lookup("list_conversation_signals")
	if !ok {
		t.Fatal("缺少 list_conversation_signals")
	}
	// out、err 是处理器输出与错误。
	out, err := def.Handler(ctx, identity, Arguments{"days": float64(7), "page": float64(1), "page_size": float64(20)})
	if err != nil {
		t.Fatalf("信号列表执行失败: %v", err)
	}
	// result、cast 是输出断言结果。
	result, cast := out.(conversationSignalResult)
	if !cast || result.Total != 1 || len(result.Signals) != 1 {
		t.Fatalf("信号列表输出不符: %+v", out)
	}
	if result.Signals[0].AccountID != "cid" {
		t.Fatalf("账号字段不符: %+v", result.Signals[0])
	}
	// metricsDef 是质量指标工具定义。
	metricsDef, ok := registry.Lookup("get_ai_quality_metrics")
	if !ok {
		t.Fatal("缺少 get_ai_quality_metrics")
	}
	// metricsOut、metricsErr 是概览输出与错误。
	metricsOut, metricsErr := metricsDef.Handler(ctx, identity, Arguments{})
	if metricsErr != nil {
		t.Fatalf("质量指标执行失败: %v", metricsErr)
	}
	// metrics、metricsCast 是概览断言结果。
	metrics, metricsCast := metricsOut.(qualityMetricsDTO)
	if !metricsCast || metrics.Total != 1 || metrics.Note == "" {
		t.Fatalf("质量指标输出不符: %+v", metricsOut)
	}
}

// TestProfileAndKnowledgeHandlers 断言档案详情与知识库过滤检索。
func TestProfileAndKnowledgeHandlers(t *testing.T) {
	// registry、identity 是注册表与调用身份。
	registry, identity := newQualityRegistry(t)
	// ctx 是调用上下文。
	ctx := context.Background()
	// profileDef 是档案详情工具定义。
	profileDef, _ := registry.Lookup("get_product_profile")
	// profileOut、err 是档案输出与错误。
	profileOut, err := profileDef.Handler(ctx, identity, Arguments{"profile_id": float64(1)})
	if err != nil {
		t.Fatalf("档案详情执行失败: %v", err)
	}
	// profile、cast 是档案断言结果。
	profile, cast := profileOut.(productProfileDTO)
	if !cast || profile.Code != "sku-1" || profile.MinPriceValue != 20 {
		t.Fatalf("档案详情输出不符: %+v", profileOut)
	}
	// 未找到必须上抛，不得返回空档案。
	if _, missingErr := profileDef.Handler(ctx, identity, Arguments{"profile_id": float64(9)}); missingErr == nil {
		t.Fatal("未找到档案应返回错误")
	}
	// knowledgeDef 是条目列表工具定义。
	knowledgeDef, _ := registry.Lookup("list_knowledge_entries")
	// filteredOut、filteredErr 是按作用域过滤后的输出。
	filteredOut, filteredErr := knowledgeDef.Handler(ctx, identity, Arguments{"scope": "product"})
	if filteredErr != nil {
		t.Fatalf("条目列表执行失败: %v", filteredErr)
	}
	// filtered、filteredCast 是过滤结果。
	filtered, filteredCast := filteredOut.(map[string]any)
	if !filteredCast || filtered["total"] != 1 {
		t.Fatalf("作用域过滤不符: %+v", filteredOut)
	}
	// searchDef 是检索工具定义。
	searchDef, _ := registry.Lookup("search_knowledge")
	// searchOut、searchErr 是检索输出与错误。
	searchOut, searchErr := searchDef.Handler(ctx, identity, Arguments{"query": "自提"})
	if searchErr != nil {
		t.Fatalf("知识检索执行失败: %v", searchErr)
	}
	// search、searchCast 是检索结果；停用条目不得命中。
	search, searchCast := searchOut.(map[string]any)
	if !searchCast || search["total"] != 0 {
		t.Fatalf("停用条目不应命中: %+v", searchOut)
	}
}
