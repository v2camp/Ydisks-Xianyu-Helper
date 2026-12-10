// tier_filter_test.go 覆盖运营档位过滤器在 tools/list 与 tools/call 两处的生效，
// 以及档位切换后的即时生效与未见档位工具的 fail-closed 行为。

package mcp

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/client/transport"
	mcpproto "github.com/mark3labs/mcp-go/mcp"

	"xianyu-go/internal/capability"
)

// newTieredClient 构造一个已注册系统工具、档位由 fakeConfig 控制的协议测试客户端。
func newTieredClient(t *testing.T, cfg *fakeConfig, audit *fakeAudit) (*client.Client, *Endpoint, func()) {
	t.Helper()
	// endpoint、err 是被测端点。
	endpoint, err := NewEndpoint(EndpointConfig{
		Config:           cfg,
		Identity:         fakeIdentity{userID: 1},
		Audit:            audit,
		ToolRisks:        mustToolRisks(t),
		ToolTiers:        mustToolTiers(t),
		EnvironmentToken: "tier-secret",
		Now:              func() time.Time { return time.Unix(4000, 0) },
	})
	if err != nil {
		t.Fatalf("构造端点失败: %v", err)
	}
	endpoint.RegisterSystemTools()
	// server 是本机 HTTP 测试服务。
	server := httptest.NewServer(endpoint.Handler())
	// trans、transErr 是携带令牌的 streamable 传输。
	trans, transErr := transport.NewStreamableHTTP(server.URL,
		transport.WithHTTPHeaders(map[string]string{"Authorization": "Bearer tier-secret"}))
	if transErr != nil {
		server.Close()
		t.Fatalf("构造传输失败: %v", transErr)
	}
	// mcpc 是协议客户端。
	mcpc := client.NewClient(trans)
	// ctx 是握手与启动使用的上下文。
	ctx := context.Background()
	// startErr 是传输建连错误。
	if startErr := mcpc.Start(ctx); startErr != nil {
		server.Close()
		t.Fatalf("启动客户端失败: %v", startErr)
	}
	// initRequest 是握手请求。
	initRequest := mcpproto.InitializeRequest{}
	initRequest.Params.ProtocolVersion = mcpproto.LATEST_PROTOCOL_VERSION
	initRequest.Params.ClientInfo = mcpproto.Implementation{Name: "tier-test", Version: "1.0.0"}
	// initErr 是握手错误。
	if _, initErr := mcpc.Initialize(ctx, initRequest); initErr != nil {
		_ = mcpc.Close()
		server.Close()
		t.Fatalf("握手失败: %v", initErr)
	}
	// cleanup 关闭客户端、会话与测试服务。
	cleanup := func() {
		_ = mcpc.Close()
		server.Close()
	}
	return mcpc, endpoint, cleanup
}

// listToolNames 返回当前 tools/list 暴露的工具名集合。
func listToolNames(t *testing.T, mcpc *client.Client) map[string]bool {
	t.Helper()
	// listed、err 是工具列表及其错误。
	listed, err := mcpc.ListTools(context.Background(), mcpproto.ListToolsRequest{})
	if err != nil {
		t.Fatalf("tools/list 失败: %v", err)
	}
	// names 是工具名集合。
	names := make(map[string]bool, len(listed.Tools))
	// tool 是当前工具。
	for _, tool := range listed.Tools {
		names[tool.Name] = true
	}
	return names
}

// TestTierFilterListAndCall 验证过滤同时在 list 与 call 生效，并在档位切换后立即反映。
func TestTierFilterListAndCall(t *testing.T) {
	// cfg 是档位可控的配置桩；system_ping 属核心档。
	cfg := &fakeConfig{enabled: true, hasToken: true, validToken: "tier-secret"}
	// mcpc、endpoint、cleanup 是协议客户端、端点与清理函数。
	mcpc, endpoint, cleanup := newTieredClient(t, cfg, &fakeAudit{})
	defer cleanup()

	// names 是默认（仅核心）档位下可见的工具集合；系统工具全部属核心档，应全部可见。
	names := listToolNames(t, mcpc)
	// name 是应当可见的核心工具名。
	for _, name := range []string{"system_ping", "system_version", "auth_whoami", "mcp_audit_list"} {
		if !names[name] {
			t.Fatalf("核心档工具 %s 应可见", name)
		}
	}

	// 关闭全部档位后，tools/list 必须为空。
	// 与生产管理 API 一致：配置变更后立即失效 Guard 缓存，下一次请求即按新档位过滤。
	cfg.enabledTiers = map[capability.ToolTier]bool{}
	endpoint.Guard().Invalidate()
	names = listToolNames(t, mcpc)
	if len(names) != 0 {
		t.Fatalf("全部档位关闭后工具列表应为空，实际 %d 个", len(names))
	}

	// 被过滤的工具即便直接调用也必须失败（访问控制边界，而非视觉提示）。
	callRequest := mcpproto.CallToolRequest{}
	callRequest.Params.Name = "system_ping"
	callRequest.Params.Arguments = map[string]any{}
	// result、callErr 是直接调用结果。
	result, callErr := mcpc.CallTool(context.Background(), callRequest)
	if callErr == nil && result != nil && !result.IsError {
		t.Fatal("被档位过滤的工具直接调用应失败")
	}
}

// TestTierFilterPublishTierVisibility 验证仅开放发布档时上架族可见，核心与受限写工具一律不可见。
func TestTierFilterPublishTierVisibility(t *testing.T) {
	// cfg 是仅开放发布档的配置桩；其余档位保持关闭。
	cfg := &fakeConfig{
		enabled: true, hasToken: true, validToken: "tier-secret",
		enabledTiers: map[capability.ToolTier]bool{capability.TierPublish: true},
	}
	// mcpc、endpoint、cleanup 是协议客户端、端点与清理函数。
	mcpc, endpoint, cleanup := newTieredClient(t, cfg, &fakeAudit{})
	defer cleanup()
	// 商品域工具在档位快照生效后注册，用于核对发布族在协议层的可见边界。
	endpoint.RegisterItemTools(&fakeAccountPorts{}, &fakeItemPorts{})

	// names 是仅开放发布档时可见的工具集合。
	names := listToolNames(t, mcpc)
	// name 是应当可见的发布族工具名。
	for _, name := range []string{
		"item_publish_single", "item_batch_preview", "item_batch_create", "item_batch_start",
		"item_batch_list", "item_batch_get", "item_batch_result_csv", "item_category_recommend",
	} {
		if !names[name] {
			t.Fatalf("发布档工具 %s 应可见，实际可见 %v", name, names)
		}
	}
	// name 是不得可见的核心档、按需档与受限档工具名；发布档开放不应连带放开它们。
	for _, name := range []string{"item_list", "item_delete", "item_update", "system_ping"} {
		if names[name] {
			t.Fatalf("档位未开放的 %s 不应可见", name)
		}
	}

	// 被档位过滤的工具即便直接调用也必须失败，证明可见性是访问控制而非提示。
	callRequest := mcpproto.CallToolRequest{}
	callRequest.Params.Name = "item_delete"
	callRequest.Params.Arguments = map[string]any{"account_id": "a1", "item_id": "i1", "confirm": true}
	// result、callErr 是直接调用结果。
	result, callErr := mcpc.CallTool(context.Background(), callRequest)
	if callErr == nil && result != nil && !result.IsError {
		t.Fatal("受限档工具在仅开放发布档时直接调用应失败")
	}
}

// TestTierFilterUnregisteredToolHidden 验证未登记档位的工具被 fail-closed 过滤。
func TestTierFilterUnregisteredToolHidden(t *testing.T) {
	// table 是仅登记一个核心工具的档位表；另一工具未登记。
	table, err := capability.NewToolTierTable(
		capability.ToolTierSpec{Name: "system_ping", Tier: capability.TierCore},
	)
	if err != nil {
		t.Fatalf("构造档位表失败: %v", err)
	}
	// filter 是待测过滤器；档位集合开放核心档。
	filter := newTierFilter(&Guard{config: &fakeConfig{}, now: time.Now}, table)
	// tools 是候选工具列表，含一个未登记工具。
	tools := []mcpproto.Tool{
		{Name: "system_ping"},
		{Name: "unregistered_tool"},
	}
	// ctx 携带调用身份，过滤器读取档位快照需要身份上下文。
	ctx := context.WithValue(context.Background(), identityContextKey{}, &CallIdentity{UserID: 1})
	// visible 是过滤结果。
	visible := filter(ctx, tools)
	if len(visible) != 1 || visible[0].Name != "system_ping" {
		t.Fatalf("未登记档位工具应被过滤，实际可见 %d 个", len(visible))
	}
}
