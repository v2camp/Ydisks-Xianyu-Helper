# MCP 工具档位开放控制 实施计划（2026-12-08）

## 目标与决策

客户端提示「启用工具过多可能影响 AI 回复质量」。目标是在**服务端**提供按档位开放工具的能力，让所有接入客户端统一收敛。

已定决策：

- 三档：核心（core）/ 按需（optional）/ 受限（restricted），对应已验证的 66 / 33 / 31 分类。
- **默认只开核心 66 个**；按需与受限默认关闭。核心 66 覆盖全部 5 条运营动线的必需工具。
- 切换即时生效，不重启服务。
- 映射表是代码常量，与 `tool_risk.go` 并列；新增工具必须同时登记危险等级与档位，否则不注册。

## 技术路径

mcp-go v1.1.1 提供 `server.WithToolFilter(ToolFilterFunc)`。`ToolFilterFunc` 在 `tools/list` 与 `tools/call` 两处同时执行：被过滤的工具既不可发现也不可调用，是访问控制边界而非视觉提示。过滤器每次请求执行，读配置端口的档位快照，因此切换即时生效。

不采用「重新注册/DeleteTools」方案：那会触碰有状态会话，且与现有「启动时注册、请求期判定」的分层冲突。

## 档位映射

数据源：`references/tool-trimming.md` 的三档清单（由源码导出、逐条核对，130 个全覆盖）。

- 新建 `internal/capability/tool_tiers.go`，定义 `ToolTier`（core/optional/restricted）、`ToolTierTable`、`PlatformToolTiers()` 返回全部 130 条映射。
- 构造期校验：名称非空、档位合法、名称不重复。缺登记与 `ToolRiskTable` 一样按 fail-closed 处理。
- 新增工具时必须在 `tool_risk.go` 与 `tool_tiers.go` 双表登记；`ToolDefs()` 与两张表的双向对照测试覆盖此约束。

## 配置与状态

- `system_settings` 新增三个非敏感普通键，沿用 `1`/空字符串布尔风格（与 `mcp.server.enabled` 一致，避免跨方言布尔问题）：

  | 键 | 默认 | 含义 |
  | --- | --- | --- |
  | `mcp.tier.core` | `1` | 开放核心工具 |
  | `mcp.tier.optional` | 空 | 开放按需工具 |
  | `mcp.tier.restricted` | 空 | 开放受限工具 |

- 读取失败按 fail-closed：该档位视为关闭。核心档读取失败时过滤器返回空集，并在日志留可诊断信息（不含凭证）。
- 档位变更经 `Invalidate` 立即失效 Guard 缓存，与现有启用开关一致。

## 分层改动

### 提交 1：档位表与过滤器（后端核心）

- `internal/capability/tool_tiers.go`：档位常量、表构造、130 条映射、Lookup。
- `internal/mcp/ports.go`：`ConfigPort` 增加 `EnabledTiers(ctx) (TierSet, error)`。
- `internal/mcp/endpoint.go`：`EndpointConfig` 注入 `ToolTiers`；`NewEndpoint` 用 `WithToolFilter` 装配过滤器；fail-closed 语义。
- `internal/mcp/tier_filter.go`：过滤器实现，读配置快照按工具名映射档位决定可见性。
- `internal/composition/runtime/mcp_transport.go`：构造档位表并注入端点。
- 测试：档位表构造与双向对照、过滤器在 list/call 两处的生效、缺配置 fail-closed。

### 提交 2：档位配置读写与管理 API

- `internal/db/mcp_auth.go`：三个设置键常量、`ReadTierSettings`、`UpdateTierSettings`（保留现有启用/网络策略接口）。
- `internal/application/mcpadmin/service.go`：`Status` 返回档位状态，`UpdateSettings` 接受档位。
- `internal/composition/runtime/mcp_transport.go`：配置适配器新增 `EnabledTiers`，档位变更后调用 `Invalidate`。
- `internal/server/mcp_admin_handlers.go`：`mcpStatusResponse`、`mcpSettingsUpdateRequest` 加档位字段。
- `api/openapi.yaml`：`McpStatusResponse`、`McpSettingsUpdateRequest` schema 加字段。
- `npm run api:generate --prefix frontend` 重生成类型，`make api-check`。
- 测试：默认档位、更新读回、越权键拒绝、双方言设置读写。

### 提交 3：前端三档复选框

- `frontend/app/features/settings/models.ts`：`MCPServiceStatus` 与更新请求加档位字段。
- `frontend/app/features/settings/state.ts`、`api.ts`、`mcpHooks.ts`：透传档位状态与提交。
- `frontend/app/features/settings/components/MCPServiceCard.tsx`：三个复选框，禁用时提示「关闭的工具不可见也不可调用」。
- 测试：勾选状态回显、保存失败回滚、待保存态正确性。

### 提交 4：文档与 skill 同步

- `docs/wiki/MCP开放服务.zh-CN.md`：新增档位开放章节，更新工具清单说明与默认档位。
- skill 两份 `references/installation.md` 与 `references/tool-trimming.md`：补档位控制说明。
- 核对工具数口径仍为 130，档位分类与代码表一致。

### 提交 5：门禁与回归

- `make check`（fmt、架构、契约、vet、lint、单测、注释）。
- 核心链路覆盖率：`go test -count=1 -covermode=set -coverprofile=/tmp/cover-core.out ./internal/automation ./internal/engine ./internal/adapter ./internal/db ./internal/xianyu/ws`。
- `make e2e-webui`（worktree 内 functional 栈，用例 `TestWebUISmokeAdminFlow`）。
- 提交后 `--no-ff` 合并回 main，清理 worktree。

## 风险与边界

- **双重控制源**：客户端工具开关与服务端档位开关并存。服务端过滤在 `tools/list` 阶段生效，被关掉的工具在客户端列表里直接消失，客户端开关对其无效。文档必须明确「服务端档位是上限，客户端开关是在上限内进一步收敛」。
- **提示剧本联动**：`prompts.go` 的五个剧本写死工具名。核心档覆盖其必需工具；按需档工具被关闭时，剧本中相关步骤应提示「该工具当前未开放」。提交 4 核对剧本工具集与核心档的差集。
- **新增工具漏登记**：双表登记由对照测试强制；测试失败即门禁失败，不用白名单绕过。
- **前端结构门禁**：改配置类型后需同步所有 `vi.mock('./api')` 工厂导出，并跑 `featureArchitecture.test.ts`、`colorTokens.test.ts` 与分片预算。

## 验证口径

- 功能：默认 `tools/list` 返回 66 个工具；逐个打开按需/受限档后数量相应增加；被关闭工具即使直接 `tools/call` 也被拒绝。
- 即时生效：改档位后不重启，下一次请求即按新档位返回。
- 数据：`system_settings` 三键默认值为 core=`1`、其余空；更新后读回一致。
- 门禁：全部通过，覆盖率不低于改动前基线。
