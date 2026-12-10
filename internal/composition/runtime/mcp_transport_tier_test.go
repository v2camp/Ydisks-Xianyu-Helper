// mcp_transport_tier_test.go 覆盖档位开关从持久化到传输层投影的端到端映射：
// 发布档默认进入开放集合，显式关闭后退出集合。

package runtime

import (
	"context"
	"path/filepath"
	"testing"

	"xianyu-go/internal/capability"
	"xianyu-go/internal/db"
)

// TestMCPConfigAdapterProjectsPublishTier 验证发布档开关经仓储投影为传输层档位集合。
func TestMCPConfigAdapterProjectsPublishTier(t *testing.T) {
	// database、err 是临时 SQLite 数据库及其打开错误。
	database, _, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "tier-transport.db"))
	if err != nil {
		t.Fatalf("打开测试数据库失败: %v", err)
	}
	defer database.Close()
	// store 是被测 MCP 仓储所在的组合存储。
	store := db.NewStore(database, db.DialectSQLite)
	// adapter 是传输层配置适配器，只做档位投影。
	adapter := mcpConfigAdapter{store: store.MCP}
	// ctx 是本用例共享的数据库上下文。
	ctx := context.Background()

	// enabled 是新库默认档位集合：核心档与发布档开放，按需档与受限档关闭。
	enabled, err := adapter.EnabledTiers(ctx)
	if err != nil {
		t.Fatalf("读取默认档位集合失败: %v", err)
	}
	if !enabled[capability.TierCore] || !enabled[capability.TierPublish] {
		t.Fatalf("默认应开放核心档与发布档，实际 %+v", enabled)
	}
	if enabled[capability.TierOptional] || enabled[capability.TierRestricted] {
		t.Fatalf("默认不应开放按需档与受限档，实际 %+v", enabled)
	}

	// 显式关闭发布档后，发布档必须退出开放集合，而上架工具可见性由档位过滤器据此收敛。
	if setErr := store.MCP.SetTierSettings(ctx, db.MCPTierSettings{Core: true, Publish: false}); setErr != nil {
		t.Fatalf("写入关闭发布档失败: %v", setErr)
	}
	enabled, err = adapter.EnabledTiers(ctx)
	if err != nil {
		t.Fatalf("读取关闭后的档位集合失败: %v", err)
	}
	if enabled[capability.TierPublish] {
		t.Fatalf("关闭发布档后不应投影为开放，实际 %+v", enabled)
	}
	if !enabled[capability.TierCore] {
		t.Fatalf("关闭发布档不应影响核心档，实际 %+v", enabled)
	}
}
