package proposal

import (
	"context"
	"errors"
	"strings"
	"testing"

	knowledgeadminapp "xianyu-go/internal/application/knowledgeadmin"
	productprofileapp "xianyu-go/internal/application/productprofile"
)

// memoryKnowledge 是知识条目用例的内存替身。
type memoryKnowledge struct {
	// entry 是最近一次写入的条目。
	entry knowledgeadminapp.Entry
	// err 是强制返回的错误。
	err error
}

// List 返回空列表。
func (m *memoryKnowledge) List(context.Context, int64) ([]knowledgeadminapp.Entry, error) {
	return nil, m.err
}

// Create 记录写入条目并回填主键。
func (m *memoryKnowledge) Create(_ context.Context, entry *knowledgeadminapp.Entry) error {
	if m.err != nil {
		return m.err
	}
	entry.ID = 42
	m.entry = *entry
	return nil
}

// Update 覆盖条目。
func (m *memoryKnowledge) Update(context.Context, *knowledgeadminapp.Entry) error { return m.err }

// Delete 删除条目。
func (m *memoryKnowledge) Delete(context.Context, int64, int64) error { return m.err }

// memoryProfiles 是货品档案用例的内存替身。
type memoryProfiles struct {
	// profile 是当前档案。
	profile productprofileapp.Profile
	// err 是强制返回的错误。
	err error
}

// List 返回当前档案。
func (m *memoryProfiles) List(context.Context, int64) ([]productprofileapp.Profile, error) {
	return []productprofileapp.Profile{m.profile}, m.err
}

// Get 返回当前档案。
func (m *memoryProfiles) Get(context.Context, int64, int64) (productprofileapp.Profile, error) {
	if m.err != nil {
		return productprofileapp.Profile{}, m.err
	}
	return m.profile, nil
}

// Update 覆盖当前档案。
func (m *memoryProfiles) Update(_ context.Context, profile *productprofileapp.Profile) error {
	if m.err != nil {
		return m.err
	}
	m.profile = *profile
	return nil
}

// TestProposeKnowledgeStoresDisabledDraft 断言草稿以停用状态落库并过滤个案承诺。
func TestProposeKnowledgeStoresDisabledDraft(t *testing.T) {
	// knowledge 是内存知识条目用例。
	knowledge := &memoryKnowledge{}
	// svc 是被测服务。
	svc := NewService(knowledgeadminapp.NewService(knowledge), productprofileapp.NewService(&memoryProfiles{}))
	// result、err 是提议结果与失败原因。
	result, err := svc.ProposeKnowledge(context.Background(), 7, KnowledgeInput{
		Scope: "global", Kind: "policy", Title: "退款口径",
		Content: "支持七天无理由。张三已经退过。仅此一次给你便宜 5 元。",
	})
	if err != nil {
		t.Fatalf("ProposeKnowledge: %v", err)
	}
	if result.ID != 42 || !result.Pending {
		t.Fatalf("草稿应为待启用状态: %+v", result)
	}
	if len(result.Removed) != 2 {
		t.Fatalf("应移除两个个案分句: %v", result.Removed)
	}
	if knowledge.entry.Enabled || knowledge.entry.Source != "agent_proposed" {
		t.Fatalf("草稿必须停用且标记为 agent_proposed: %+v", knowledge.entry)
	}
	if strings.Contains(knowledge.entry.Content, "张三") {
		t.Fatalf("正文仍含个案信息: %s", knowledge.entry.Content)
	}
}

// TestProposeKnowledgeRejectsFullyFiltered 全部内容都是个案表述时必须拒绝写入。
func TestProposeKnowledgeRejectsFullyFiltered(t *testing.T) {
	// svc 是被测服务。
	svc := NewService(knowledgeadminapp.NewService(&memoryKnowledge{}), productprofileapp.NewService(&memoryProfiles{}))
	// err 是写入返回错误，期望 ErrInvalidInput。
	if _, err := svc.ProposeKnowledge(context.Background(), 7, KnowledgeInput{Content: "仅此一次给你便宜 5 元。"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("全个案表述应拒绝: %v", err)
	}
}

// TestProposeProductProfileUpdatesOnlyGivenFields 断言只更新显式字段。
func TestProposeProductProfileUpdatesOnlyGivenFields(t *testing.T) {
	// profiles 是带既有发货口径的档案用例。
	profiles := &memoryProfiles{profile: productprofileapp.Profile{
		ID: 3, Name: "书影会员", AfterSales: "旧售后", DeliveryJSON: `{"postInfo":"快递"}`, Enabled: true,
	}}
	// svc 是被测服务。
	svc := NewService(knowledgeadminapp.NewService(&memoryKnowledge{}), productprofileapp.NewService(profiles))
	// result、err 是提议结果与失败原因。
	result, err := svc.ProposeProductProfile(context.Background(), 7, ProfileInput{ProfileID: 3, AfterSales: "七天无理由。张三特批过。"})
	if err != nil {
		t.Fatalf("ProposeProductProfile: %v", err)
	}
	if len(result.Removed) != 1 {
		t.Fatalf("应移除一个人名分句: %v", result.Removed)
	}
	if profiles.profile.AfterSales != "七天无理由。" {
		t.Fatalf("售后口径过滤不符: %q", profiles.profile.AfterSales)
	}
	if profiles.profile.DeliveryJSON != `{"postInfo":"快递"}` {
		t.Fatalf("未提供的字段不得被改写: %q", profiles.profile.DeliveryJSON)
	}
}

// TestProposeProductProfileNotFound 档案不存在时返回 ErrNotFound。
func TestProposeProductProfileNotFound(t *testing.T) {
	// svc 的档案用例固定返回未找到。
	svc := NewService(knowledgeadminapp.NewService(&memoryKnowledge{}),
		productprofileapp.NewService(&memoryProfiles{err: productprofileapp.ErrNotFound}))
	// err 是返回错误，期望 ErrNotFound。
	if _, err := svc.ProposeProductProfile(context.Background(), 7, ProfileInput{ProfileID: 3, AfterSales: "x"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("档案不存在应返回 ErrNotFound: %v", err)
	}
}

// TestProposeRejectsInvalidInput 缺少依赖或关键参数时拒绝。
func TestProposeRejectsInvalidInput(t *testing.T) {
	// svc 缺知识条目依赖。
	svc := NewService(nil, nil)
	// err 是缺依赖时的返回错误，期望 ErrInvalidInput。
	if _, err := svc.ProposeKnowledge(context.Background(), 7, KnowledgeInput{Content: "x"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("缺依赖应拒绝: %v", err)
	}
	// 空正文同样拒绝。
	full := NewService(knowledgeadminapp.NewService(&memoryKnowledge{}), productprofileapp.NewService(&memoryProfiles{}))
	// err 是空正文的返回错误，期望 ErrInvalidInput。
	if _, err := full.ProposeKnowledge(context.Background(), 7, KnowledgeInput{Content: "  "}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("空正文应拒绝: %v", err)
	}
	// 两个字段都没提供时拒绝回写。
	// err 是无字段的返回错误，期望 ErrInvalidInput。
	if _, err := full.ProposeProductProfile(context.Background(), 7, ProfileInput{ProfileID: 3}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("无字段应拒绝: %v", err)
	}
}

// Create 写入档案并回填主键。
func (m *memoryProfiles) Create(context.Context, *productprofileapp.Profile) error { return m.err }

// Delete 删除档案。
func (m *memoryProfiles) Delete(context.Context, int64, int64) error { return m.err }

// BindItem 建立绑定。
func (m *memoryProfiles) BindItem(context.Context, productprofileapp.Binding) error { return m.err }

// UnbindItem 删除绑定。
func (m *memoryProfiles) UnbindItem(context.Context, int64, string, string) error { return m.err }

// CardOwnedByUser 恒为真。
func (m *memoryProfiles) CardOwnedByUser(context.Context, int64, int64) (bool, error) {
	return true, m.err
}
