// tools_proposals_test.go 覆盖维护提议工具：注册与风险等级、confirm 门禁、
// 个案承诺过滤与草稿待启用语义。
package mcp

import (
	"context"
	"strings"
	"testing"

	proposalapp "xianyu-go/internal/application/proposal"
	"xianyu-go/internal/capability"
	"xianyu-go/internal/toolkit"
)

// newFakeProposalService 用内存替身构造提议服务，避免触达真实存储。
func newFakeProposalService() *proposalapp.Service {
	// profiles、knowledge 是复用同一组内存替身的档案与知识条目用例。
	_, profiles, knowledge := newFakeQualityServices()
	return proposalapp.NewService(knowledge, profiles)
}

// TestProposalToolsRegisteredAsWrite 断言两个提议工具登记为写操作并要求 confirm。
func TestProposalToolsRegisteredAsWrite(t *testing.T) {
	// registry 是共享注册表。
	registry := toolkit.NewRegistry()
	RegisterProposalTools(registry, newFakeProposalService())
	// risks、err 是平台危险等级表。
	risks, err := capability.PlatformToolRisks()
	if err != nil {
		t.Fatalf("读取危险等级表: %v", err)
	}
	// required 是提议工具名。
	required := []string{"propose_knowledge_entry", "propose_product_profile_update"}
	// name 是当前待核对工具名。
	for _, name := range required {
		// def、present 是工具定义与登记状态。
		def, present := registry.Lookup(name)
		if !present {
			t.Fatalf("缺少工具 %s", name)
		}
		if !def.Destructive {
			t.Fatalf("工具 %s 必须标记为破坏性以触发 confirm 门禁", name)
		}
		// risk、ok 是登记的危险等级。
		risk, ok := risks.Lookup(name)
		if !ok || risk != capability.RiskWrite {
			t.Fatalf("工具 %s 应登记为写风险，got=%v ok=%v", name, risk, ok)
		}
	}
}

// TestProposeKnowledgeToolFiltersPromises 断言工具返回过滤后正文与移除说明。
func TestProposeKnowledgeToolFiltersPromises(t *testing.T) {
	// registry 是共享注册表。
	registry := toolkit.NewRegistry()
	RegisterProposalTools(registry, newFakeProposalService())
	// def、_ 是工具定义。
	def, _ := registry.Lookup("propose_knowledge_entry")
	// out、err 是处理器输出与错误。
	out, err := def.Handler(context.Background(), &CallIdentity{UserID: 7},
		Arguments{"content": "支持七天无理由。张三已退款。", "title": "退款口径"})
	if err != nil {
		t.Fatalf("提议执行失败: %v", err)
	}
	// result、cast 是输出断言结果。
	result, cast := out.(proposalResultDTO)
	if !cast || !result.Pending || len(result.Removed) != 1 {
		t.Fatalf("提议结果不符: %+v", out)
	}
	if strings.Contains(result.Sanitized, "张三") {
		t.Fatalf("返回值仍含个案信息: %s", result.Sanitized)
	}
	if result.Hint == "" {
		t.Fatal("应给出人工启用提示")
	}
}

// TestProposeProductProfileToolRejectsMissingProfile 不存在档案必须报错，不静默成功。
func TestProposeProductProfileToolRejectsMissingProfile(t *testing.T) {
	// registry 是共享注册表。
	registry := toolkit.NewRegistry()
	RegisterProposalTools(registry, newFakeProposalService())
	// def、_ 是工具定义。
	def, _ := registry.Lookup("propose_product_profile_update")
	// err 是返回错误，期望非空。
	_, err := def.Handler(context.Background(), &CallIdentity{UserID: 7},
		Arguments{"profile_id": float64(999), "after_sales": "七天无理由。"})
	if err == nil {
		t.Fatal("不存在的档案应返回错误")
	}
}
