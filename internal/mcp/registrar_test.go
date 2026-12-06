// registrar_test.go 验证业务域工具注册函数可被非 MCP 的共享注册器承载。

package mcp

import (
	"testing"

	"xianyu-go/internal/toolkit"
)

// TestItemToolsRegisterIntoSharedRegistry 验证商品域工具可由非 MCP 注册表承载。
func TestItemToolsRegisterIntoSharedRegistry(t *testing.T) {
	// registry 是共享工具注册表。
	registry := toolkit.NewRegistry()
	// accounts、items 是零值可用的商品域假端口。
	accounts, items := &fakeAccountPorts{}, &fakeItemPorts{}
	RegisterItemTools(registry, accounts, items)
	// required 是运营 Agent 依赖的商品工具名。
	required := []string{"item_list", "item_get", "item_publish_single", "item_update"}
	// name 是当前要核对的商品工具名。
	for _, name := range required {
		// present 表示当前商品工具是否已登记。
		_, present := registry.Lookup(name)
		if !present {
			t.Fatalf("共享注册表缺少商品工具 %s，现有=%v", name, registry.Names())
		}
	}
}

// TestAccountToolsRegisterIntoSharedRegistry 验证账号域工具可由非 MCP 注册表承载。
func TestAccountToolsRegisterIntoSharedRegistry(t *testing.T) {
	// registry 是共享工具注册表。
	registry := toolkit.NewRegistry()
	// ports 是零值可用的账号域假端口。
	ports := &fakeAccountPorts{}
	RegisterAccountTools(registry, ports)
	// required 是运营 Agent 依赖的账号工具名。
	required := []string{"account_list", "account_get", "account_runtime_status", "account_set_status"}
	// name 是当前要核对的账号工具名。
	for _, name := range required {
		// present 表示当前账号工具是否已登记。
		_, present := registry.Lookup(name)
		if !present {
			t.Fatalf("共享注册表缺少账号工具 %s，现有=%v", name, registry.Names())
		}
	}
}

// TestOrderToolsRegisterIntoSharedRegistry 验证订单、分析与异常域工具可共享注册。
func TestOrderToolsRegisterIntoSharedRegistry(t *testing.T) {
	// registry 是共享工具注册表。
	registry := toolkit.NewRegistry()
	// orders、analytics、issues 是零值可用的订单、分析与异常域假端口。
	orders, analytics, issues := &fakeOrderPorts{}, &fakeAnalyticsPorts{}, &fakeIssuePorts{}
	RegisterOrderTools(registry, orders, analytics, issues)
	// required 是运营 Agent 依赖的订单、分析与异常工具名。
	required := []string{"order_list", "order_get", "order_refresh_single", "analytics_dashboard", "issue_list"}
	// name 是当前要核对的工具名。
	for _, name := range required {
		// present 表示当前工具是否已登记。
		_, present := registry.Lookup(name)
		if !present {
			t.Fatalf("共享注册表缺少订单工具 %s，现有=%v", name, registry.Names())
		}
	}
}

// TestAIToolsRegisterIntoSharedRegistry 验证 AI 回复设置工具可共享注册。
func TestAIToolsRegisterIntoSharedRegistry(t *testing.T) {
	// registry 是共享工具注册表。
	registry := toolkit.NewRegistry()
	// ports 是零值可用的设置与 AI 域假端口。
	ports := &fakeSettingsPorts{}
	RegisterAITools(registry, ports)
	// required 是运营 Agent 依赖的 AI 回复设置工具名。
	required := []string{"ai_reply_list", "ai_reply_get", "ai_reply_set"}
	// name 是当前要核对的 AI 工具名。
	for _, name := range required {
		// present 表示当前 AI 工具是否已登记。
		_, present := registry.Lookup(name)
		if !present {
			t.Fatalf("共享注册表缺少 AI 工具 %s，现有=%v", name, registry.Names())
		}
	}
}
