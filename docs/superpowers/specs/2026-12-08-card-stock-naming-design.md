# 卡券领域命名修正设计（2026-12-08）

## 凭据

- 2026-12-08 运营 Agent 报 `available_card_stock=0` 疑似 bug，实为口径误读。
- 已确认根因是接口层命名：`total_cards` 与 `available_card_stock` 构成"总量 vs 可用"的对称幻觉，实为两个正交域（卡券组数 vs 卡密行数）。
- 前一轮已在 worktree `card-stock-domain-wording` 修正 description/prompt/注释（仅说明层），未改字段名。
- 本轮决定：改名，彻底解决，不留兼容别名。

## 目标

1. 让字段名自解释：读到名字即可判断是"组"还是"行"，不再需要文档兜底。
2. 消除同一概念的多名分裂：`total_cards`（HTTP）与 `total_card_groups`（MCP admin_stats）收敛为一个名字。
3. 让"卡券组数量"与"可售卡密行数"两个正交域在命名上无法被当成子集关系。

## 非目标

- 不改计算逻辑：`AvailableDataStock` 的统计口径（仅 enabled 且 type=data 的非空行）保持原样。
- 不改数据库 schema：`cards` 表结构不动。
- 不改低库存告警阈值语义。
- 不改前端 Dashboard 展示的指标含义，只改字段引用。

## 反目标（即使技术通过也算失败）

- 保留 `total_cards` / `available_card_stock` 作为兼容别名输出。这会把已拆除的陷阱重新装回，违反 AGENTS.md §1.3「禁止新增 detail、msg 或 error 别名」。
- 只改 MCP 不改 HTTP，或反之。那会制造第三套名字，比现状更差。

## 约束

- `api/openapi.yaml` 是唯一契约源，必须先改规范、重生成类型、再跑 `make api-check`。
- 前端 `shared/api-contract/generated/schema.ts` 是生成产物，只读，只能靠重生成更新。
- `internal/db` 属核心链路包（core-chain-coverage.md），改动需回归该包单测与覆盖率。
- 本次属公开 API 契约变更，按 AGENTS.md §2.3 需先获授权；用户已明确要求改名，视为授权。
- 改动必须在一个 worktree 内完成，且不要跨 worktree 改同一文件。

## 方案对比

| 方案 | total 字段 | stock 字段 | 评价 |
|---|---|---|---|
| A（选定） | `total_card_groups` | `available_stock_lines` | total 收敛到 MCP 已有正确名；stock 与既有 `stock_lines` 词族一致 |
| B | `total_card_groups` | `available_data_stock` | `stock` 仍含糊（可指组或行），未形成词族 |

选 A。`available_stock_lines` 中 `lines` 明确指"行"，与 `card_list` 明细的 `stock_lines`、代码既有"库存行/逐行卡密"表述一致。

## 字段映射

| 旧 JSON 名 | 新 JSON 名 | 语义 |
|---|---|---|
| `total_cards` | `total_card_groups` | 卡券组（发货配置）总数，含 text/api/image/data 全部类型 |
| `available_card_stock` | `available_stock_lines` | 启用且 type=data 组内非空卡密行数 |

## 改动清单

### 契约与生成

- `api/openapi.yaml`：`AdminStatsResponse.total_cards` → `total_card_groups`；`DashboardStatsResponse.total_cards` → `total_card_groups`、`available_card_stock` → `available_stock_lines`；`required` 列表同步。
- 重生成 `frontend/shared/api-contract/generated/schema.ts`。

### 后端

| 文件 | 改动 |
|---|---|
| `application/analytics/models.go` | `DashboardStats.TotalCards`→`TotalCardGroups`；`AvailableCardStock`→`AvailableStockLines`；接口方法 `AvailableCardStock`→`AvailableStockLines` |
| `application/analytics/service.go` | 调用与赋值改名 |
| `application/admin/service.go` | `Stats.TotalCards`→`TotalCardGroups` |
| `adapter/analytics_repository.go` | 方法 `AvailableCardStock`→`AvailableStockLines`；`stats.TotalCards` 赋值改名 |
| `adapter/admin_repository.go` | 字段映射改名 |
| `db/admin_queries.go` | `AdminStats.TotalCards`→`TotalCardGroups` |
| `server/success_contract_support.go` | 两处 DTO：Go 字段与 json tag 改名 |
| `server/admin_handlers.go` | 赋值改名 |
| `server/analytics_handlers.go` | 赋值改名 |
| `mcp/tools_orders.go` | map key、取值改名 |
| `mcp/resources.go` | DTO Go 字段与 json tag、赋值改名 |

### 前端

| 文件 | 改动 |
|---|---|
| `features/dashboard/models.ts` | `AdminStats`/`DashboardStats` 字段改名 |
| `features/orders/models.ts` | 同上（两处接口各含 `total_cards`） |
| `features/dashboard/pages/Dashboard.tsx` | `stats.available_card_stock` → `stats.available_stock_lines` |
| `features/dashboard/hooks.test.tsx` | fixture 改名 |
| `features/apiAdapters.test.ts` | 两处 JSON fixture 改名 |

改前端源码后必须 `npm run build` 重建 `internal/webui/static` 嵌入产物，并单独一条 `build(webui): 重建前端嵌入产物` 提交（AGENTS.md §1.1）。

### 测试

- 6 个 Go 测试文件的 JSON 断言与 fixture 同步改名：`mcp/resources_test.go`、`mcp/tools_orders_test.go`、`mcp/tools_admin_test.go`、`server/analytics_handlers_test.go`、`server/admin_auth_test.go`、`application/analytics/service_test.go`、`adapter/analytics_repository_coverage_test.go`、`server/account_task_handlers_coverage_more_test.go`。

## 不改的部分（明确边界）

- `internal/db/card_stock.go` 的 `AvailableDataStock` 函数名保持不变：它是内部实现，名字已指明 data 域，且属核心链路文件，改名无对外收益却要过全量覆盖门禁。应用层 `AvailableStockLines` 调用它是分层命名，可接受。
- MCP `admin_stats` 的 `TotalCardGroups` 已是正确名，无需改；仅其数据来源 `adminapp.Stats` 字段改名。

## 迁移顺序

1. 改 `api/openapi.yaml`。
2. `npm run api:generate --prefix frontend` 重生成类型。
3. 改后端应用/适配/传输/MCP。
4. 改前端模型、页面、测试。
5. `npm run api:check`。
6. `make check`（含 fmt、架构、契约、vet、lint、单测、注释）。
7. 跑受影响包测试与核心链路覆盖率。

## 回滚

- 单次发布内完成，回滚即 `git revert` 该合并提交，前后端回同一版本。
- 无数据库变更，无数据迁移，回滚无残留状态。

## 验证

- `make check` 全绿。
- `go test ./internal/mcp/... ./internal/application/... ./internal/adapter/... ./internal/db/... ./internal/server/... -count=1`。
- 核心链路：`go test -count=1 -covermode=set -coverprofile=/tmp/cover-core.out ./internal/automation ./internal/engine ./internal/adapter ./internal/db ./internal/xianyu/ws`。
- 前端：`npm --prefix frontend run test:coverage`。
- 前端路由/页面未改结构，仅字段引用，不强制跑 e2e-webui；如需保险可在合并前跑一次。

## 留给实施者

- 各测试文件的具体断言位置按编译错误逐个收敛，不预先臆测。
- 前端更新提示文案"库存卡密余量"可选；本次不改，避免扩大 UI 改动面。
