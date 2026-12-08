# 卡券领域字段更名实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 把 `total_cards` → `total_card_groups`、`available_card_stock` → `available_stock_lines` 贯穿契约、后端、MCP 与前端，消除"总量 vs 可用"的对称命名幻觉。

**Architecture:** 三段式：先改 OpenAPI 契约并重生成 TypeScript 类型；再改后端 Go 全链路（应用模型 → 仓储 → 传输 DTO → MCP）；最后改前端引用并重建嵌入产物。无数据库变更，无兼容别名。

**Tech Stack:** Go 1.26、React + Vite、openapi-typescript、SQLite/PostgreSQL 双方言。

**Spec:** `docs/superpowers/specs/2026-12-08-card-stock-naming-design.md`

## Global Constraints

- 字段映射固定：`total_cards` → `total_card_groups`；`available_card_stock` → `available_stock_lines`。
- 不留兼容别名，旧字段名从所有输出中消失。
- 不改计算逻辑、不改 `internal/db/card_stock.go` 的 `AvailableDataStock` 函数名、不改数据库 schema。
- `frontend/shared/api-contract/generated/schema.ts` 只读，必须由 `npm run api:generate --prefix frontend` 重生成。
- 改前端源码后必须 `npm run build` 重建 `internal/webui/static`，并单独一条提交。
- 所有新增或修改 Go 声明保持中文语义注释。
- 每步新增/修改后核对 `git status`，不得夹带无关文件。

## Review Focus

- **MCP 两条输出路径必须同时改**：`analytics_dashboard` 工具（map 返回）与 `dashboard` 资源（DTO json tag）。Agent 可能走任一，只改一条会留下一半旧名。
- **前端真实运行时**：fixture 测试全绿不代表真实响应字段对得上，前端 interface 字段名必须与后端 JSON tag 逐字一致。
- **`orders/models.ts` 有两处 `total_cards`**（`AdminStats` 与 `DashboardStats` 各一），漏改一处 TypeScript 不会报错但运行期读不到值。
- **openapi `required` 列表与 `properties` 必须同步**，只改 properties 会让契约校验或生成器行为不一致。
- **生成文件禁止手改**：`schema.ts` 若手工替换字段名，`api:check` 的逐字节比对会失败。

---

### Task 1: OpenAPI 契约与生成类型更名

**Files:**
- Modify: `api/openapi.yaml`（`AdminStatsResponse`、`DashboardStatsResponse`）
- Regenerate: `frontend/shared/api-contract/generated/schema.ts`

**Interfaces:**
- Consumes: 无
- Produces: 契约层的 `total_card_groups`、`available_stock_lines` 字段名，供 Task 3 的前端类型对齐

- [ ] **Step 1: 改 `AdminStatsResponse`**

把 `required` 列表中的 `total_cards` 改为 `total_card_groups`，把 `properties` 的 `total_cards: {type: integer}` 改为 `total_card_groups: {type: integer}`。

- [ ] **Step 2: 改 `DashboardStatsResponse`**

`required` 列表中 `total_cards` → `total_card_groups`、`available_card_stock` → `available_stock_lines`；`properties` 同步改这两个键名。

- [ ] **Step 3: 重生成类型**

Run: `npm run api:generate --prefix frontend`
Expected: `frontend/shared/api-contract/generated/schema.ts` 中出现 `total_card_groups` 与 `available_stock_lines`，不再出现 `total_cards` / `available_card_stock`。

- [ ] **Step 4: 校验契约**

Run: `npm run api:check --prefix frontend`
Expected: 通过（生成产物与 openapi.yaml 逐字节一致）。若 worktree 缺 `node_modules`，先在 worktree 内 `npm ci --prefix frontend`。

- [ ] **Step 5: 提交**

```bash
git add api/openapi.yaml frontend/shared/api-contract/generated/schema.ts
git commit -m "refactor(api): 卡券统计字段更名为 total_card_groups 与 available_stock_lines"
```

---

### Task 2: 后端 Go 全链路更名

**Files:**
- Modify: `internal/application/analytics/models.go`
- Modify: `internal/application/analytics/service.go`
- Modify: `internal/application/admin/service.go`
- Modify: `internal/adapter/analytics_repository.go`
- Modify: `internal/adapter/admin_repository.go`
- Modify: `internal/db/admin_queries.go`
- Modify: `internal/server/success_contract_support.go`
- Modify: `internal/server/admin_handlers.go`
- Modify: `internal/server/analytics_handlers.go`
- Modify: `internal/mcp/tools_orders.go`
- Modify: `internal/mcp/resources.go`
- Test: `internal/mcp/resources_test.go`、`internal/mcp/tools_orders_test.go`、`internal/mcp/tools_admin_test.go`、`internal/server/analytics_handlers_test.go`、`internal/server/admin_auth_test.go`、`internal/application/analytics/service_test.go`、`internal/adapter/analytics_repository_coverage_test.go`、`internal/server/account_task_handlers_coverage_more_test.go`

**Interfaces:**
- Consumes: Task 1 的契约字段名
- Produces: `analyticsapp.DashboardStats.TotalCardGroups`、`analyticsapp.DashboardStats.AvailableStockLines`、接口方法 `AvailableStockLines(ctx, userID) (int64, error)`、`adminapp.Stats.TotalCardGroups`、`db.AdminStats.TotalCardGroups`

- [ ] **Step 1: 先改测试断言与 fixture（制造失败）**

按下列映射批量改测试中的字段名与 JSON 字面量：
- `TotalCards` → `TotalCardGroups`（fixture 结构体字段）
- `AvailableCardStock` → `AvailableStockLines`
- `"total_cards"` → `"total_card_groups"`（JSON 断言字符串）
- `"available_card_stock"` → `"available_stock_lines"`

涉及文件见 Files 段 Test 行。注意 `internal/mcp/tools_admin_test.go` 断言的是 MCP admin_stats 的 `total_card_groups`，其 Go 字段 `TotalCardGroups` 已存在，只需确保 fixture 的 `adminapp.Stats.TotalCards` 改名后仍编译。

- [ ] **Step 2: 跑测试确认失败**

Run: `go test ./internal/mcp/... ./internal/application/analytics/... ./internal/adapter/... -count=1`
Expected: 编译失败，报 `TotalCardGroups` / `AvailableStockLines` 未定义。

- [ ] **Step 3: 改应用层模型**

`internal/application/analytics/models.go`：`DashboardStats.TotalCards` → `TotalCardGroups`，`AvailableCardStock` → `AvailableStockLines`，Repository 接口方法 `AvailableCardStock` → `AvailableStockLines`。中文注释按 spec 语义重写（卡券组=发货配置总数；stock lines=启用且 type=data 的非空行）。

`internal/application/admin/service.go`：`Stats.TotalCards` → `TotalCardGroups`。

- [ ] **Step 4: 改服务与仓储**

`internal/application/analytics/service.go`：调用 `svc.repository.AvailableStockLines`，赋值 `stats.AvailableStockLines`。

`internal/adapter/analytics_repository.go`：方法名 `AvailableCardStock` → `AvailableStockLines`（内部仍调 `store.Cards.AvailableDataStock`，不改该函数）；`stats.TotalCards` 赋值改 `stats.TotalCardGroups`。

`internal/adapter/admin_repository.go`：`TotalCards: stats.TotalCardGroups`。

`internal/db/admin_queries.go`：`AdminStats.TotalCards` → `TotalCardGroups`，SQL 扫描目标同步。

- [ ] **Step 5: 改传输 DTO 与 HTTP 处理器**

`internal/server/success_contract_support.go`：`adminStatsResponse.TotalCards`（json `total_cards`）→ `TotalCardGroups`（json `total_card_groups`）；`dashboardStatsResponse` 两字段同步。

`internal/server/admin_handlers.go`、`internal/server/analytics_handlers.go`：赋值改名。

- [ ] **Step 6: 改 MCP 两条输出路径**

`internal/mcp/tools_orders.go`：map key `"total_cards"` → `"total_card_groups"`、`"available_card_stock"` → `"available_stock_lines"`，取值改名。

`internal/mcp/resources.go`：`dashboardResourceDTO.TotalCards` → `TotalCardGroups`（json tag 同步）、`AvailableCardStock` → `AvailableStockLines`；赋值处改名。

- [ ] **Step 7: 跑测试确认通过**

Run: `go test ./internal/mcp/... ./internal/application/analytics/... ./internal/application/admin/... ./internal/adapter/... ./internal/db/... ./internal/server/... -count=1`
Expected: 全部 ok。

- [ ] **Step 8: 确认无残留旧名**

Run: `grep -rn "total_cards\|available_card_stock\|AvailableCardStock" internal/ | grep -v "_test.go"`
Expected: 无输出（测试文件由 Step 1 同步，若仍有则补改）。

- [ ] **Step 9: 提交**

```bash
git add internal/
git commit -m "refactor(cards): 后端卡券统计字段更名为 total_card_groups 与 available_stock_lines"
```

---

### Task 3: 前端引用更名与嵌入产物重建

**Files:**
- Modify: `frontend/app/features/dashboard/models.ts`
- Modify: `frontend/app/features/orders/models.ts`
- Modify: `frontend/app/features/dashboard/pages/Dashboard.tsx`
- Modify: `frontend/app/features/dashboard/hooks.test.tsx`
- Modify: `frontend/app/features/apiAdapters.test.ts`
- Rebuild: `internal/webui/static`

**Interfaces:**
- Consumes: Task 2 的后端 JSON 字段名与 Task 1 的生成类型
- Produces: 前端 UI 模型字段 `total_card_groups`、`available_stock_lines`

- [ ] **Step 1: 改前端模型与测试**

`dashboard/models.ts`：`AdminStats` 与 `DashboardStats` 中 `total_cards` → `total_card_groups`，`DashboardStats.available_card_stock` → `available_stock_lines`。

`orders/models.ts`：两处 `total_cards` 均改（`AdminStats` 与 `DashboardStats`），`available_card_stock` 同步改。

`dashboard/hooks.test.tsx`：fixture 字段更名。

`apiAdapters.test.ts`：两处 JSON fixture 更名（约第 358 行与第 1696-1697 行）。

- [ ] **Step 2: 改页面引用**

`dashboard/pages/Dashboard.tsx`：`stats.available_card_stock` → `stats.available_stock_lines`。

- [ ] **Step 3: 跑前端测试**

Run: `npm --prefix frontend run test -- --run`
Expected: 全部通过。

- [ ] **Step 4: 跑前端类型与注释门禁**

Run: `npm --prefix frontend run build`（同时产出 `internal/webui/static`）与 `npm --prefix frontend run comments:check`
Expected: 构建成功，注释门禁通过。

- [ ] **Step 5: 确认无残留旧名**

Run: `grep -rn "available_card_stock" frontend/app/ frontend/shared/api-contract/generated/`
Expected: 无输出。

- [ ] **Step 6: 提交源码**

```bash
git add frontend/
git commit -m "refactor(cards): 前端卡券统计字段引用改为新名"
```

- [ ] **Step 7: 单独提交重建的嵌入产物**

```bash
git add internal/webui/static
git commit -m "build(webui): 重建前端嵌入产物"
```

---

### Task 4: 全量门禁与核心链路覆盖率

**Files:** 无新增，仅验证。

- [ ] **Step 1: 默认门禁**

Run: `make check`
Expected: fmt、架构、契约、vet、lint、单测、注释全部通过。若 `api-check` 因 worktree 缺依赖失败，先在 worktree 内 `npm ci --prefix frontend` 再重跑。

- [ ] **Step 2: 核心链路覆盖率**

Run:
```bash
go test -count=1 -covermode=set -coverprofile=/tmp/cover-core.out \
  ./internal/automation ./internal/engine ./internal/adapter ./internal/db ./internal/xianyu/ws
```
Expected: 全部 ok；`internal/adapter` 因本次改名被触及，覆盖率不得低于基线。

- [ ] **Step 3: 核对改动范围**

Run: `git status --short`
Expected: 仅本次任务涉及的文件，无无关格式化改动（注意 `go fmt ./...` 会改脏 main 上 7 个历史未格式化文件，只能用 `gofmt -w` 精确作用于本次文件）。
