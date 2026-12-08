// tier_filter.go 实现基于运营档位的工具可见性过滤器：
//   - 过滤器在 tools/list 与 tools/call 两处同时执行，被过滤的工具既不可发现也不可调用；
//   - 档位状态每次请求从 Guard 的配置快照读取，管理员切换档位后立即生效；
//   - 未在档位表登记的工具一律过滤，与 registerOne 的 fail-closed 语义保持一致。

package mcp

import (
	"context"
	"log/slog"

	mcpproto "github.com/mark3labs/mcp-go/mcp"
	mcpserver "github.com/mark3labs/mcp-go/server"

	"xianyu-go/internal/capability"
)

// newTierFilter 构造工具档位过滤器。
// guard 提供每次请求读取的档位快照；tiers 是工具名到运营档位的只读映射表。
func newTierFilter(guard *Guard, tiers *capability.ToolTierTable) mcpserver.ToolFilterFunc {
	// filter 是返回给 mcp-go 的过滤函数，在 list 与 call 两处被调用。
	return func(ctx context.Context, tools []mcpproto.Tool) []mcpproto.Tool {
		// enabled 是当前开放的档位集合；nil 表示读取失败或全部关闭。
		enabled := guard.EnabledTiers(ctx)
		if len(enabled) == 0 {
			return nil
		}
		// visible 是本次允许暴露的工具切片。
		visible := make([]mcpproto.Tool, 0, len(tools))
		// tool 是当前候选工具。
		for _, tool := range tools {
			// tier、ok 是工具的运营档位及其登记状态。
			tier, ok := tiers.Lookup(tool.Name)
			if !ok {
				// 未登记档位的工具不暴露，避免绕过能力面控制。
				slog.Warn("MCP 工具未登记运营档位，已过滤", "tool", tool.Name)
				continue
			}
			// 仅保留所在档位处于开放状态的工具。
			if enabled[tier] {
				visible = append(visible, tool)
			}
		}
		return visible
	}
}
