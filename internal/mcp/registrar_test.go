// registrar_test.go 验证业务域工具注册函数可被非 MCP 的共享注册器承载。

package mcp

import (
	"testing"

	"xianyu-go/internal/toolkit"
)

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
		if _, ok := registry.Lookup(name); !ok {
			t.Fatalf("共享注册表缺少账号工具 %s，现有=%v", name, registry.Names())
		}
	}
}
