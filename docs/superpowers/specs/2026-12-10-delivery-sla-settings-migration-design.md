# 发货 SLA 配置迁移到系统设置页设计（2026-12-10）

## 凭据与决策

- 用户要求反思订单页顶部「发货 SLA」配置卡的位置与 UI 合理性。
- 代码核查结论：该卡是**全局系统设置**（`delivery_sla_config`），仅管理员可见；放在高频业务列表页顶部，只有视觉成本，没有操作收益。
- 用户明确其使用模式为「设置一次就不用管了」，并在三个方案中选定 **A：迁到系统设置页，改为受控卡片，复用页级保存条**。
- 订单页只保留消费端「发货倒计时」列与每 30 秒本地重算，不再承载配置入口。

## 目标

1. 让配置入口与配置作用域一致：全局规则归系统设置页，紧跟「发货内容门禁」卡。
2. 订单页回到纯业务列表：表格上移，移除管理员专属的配置卡。
3. 统一保存出口：SLA 配置改走设置页页级 `SaveBar`，不再自带独立保存按钮与行内提示。
4. 顺带修正 UI 噪音：「0=关闭」只保留一处、账号覆盖默认折叠、默认分钟输入宽度自适应可用空间。

## 非目标

- 不改存储键、作用域与后端：`delivery_sla_config` 仍是**系统设置**（scope=system），不是通用用户设置；`internal/server/order_handlers.go` 的 OrderDTO 计算、`internal/automation/sla_watchdog.go` 的看门狗继续读同一键。
- 不改 API 契约：`api/openapi.yaml` 不动，无需重新生成前端类型。
- 不改倒计时计算与展示逻辑：`slaCountdown.ts`、`SlaCountdownCell.tsx` 及其测试原样保留在 orders feature。
- 不改 SLA 语义：临期阈值 20%、看门狗 80%/100% 阶梯、0=关闭、账号覆盖优先，全部保持。

## 反目标（即使技术通过也算失败）

- 把 `delivery_sla_config` 写进用户设置或客服 Agent 租户配置。看门狗和 OrderDTO 读的是系统设置，写入作用域错了会导致倒计时不刷新且提醒失效。
- 让 settings feature 从 orders feature 反向 import 组件、Hook 或解析函数，绕过 `featureArchitecture.test.ts` 的边界门禁。
- 为省事在设置页保留 orders 的自治卡片（自带 fetch 与保存按钮）。那会形成两套保存出口，且管理员改 SLA 后无法从页级保存条感知。
- 删除 `orders/api.ts` 的 `getAccountDetails`：它被 `orders/hooks.ts:116` 的账号筛选继续使用，只删 SLA 专用的三个 API。

## 约束

- `featureArchitecture.test.ts`：feature 之间禁止引用对方内部文件；网络访问只能经本 feature `api.ts`；生产组件禁止直接 `fetch`。迁移必须是**真搬迁**，不是跨 feature 引用。
- `bundleBoundary.test.ts`：页面文件名即 chunk 名。`Settings` 预算 30KiB，当前实测 **30218 字节**，余量仅 502 字节；迁入卡片必然超限，必须按重建后的实测值上调预算并写明校准理由。`OrderList` 预算 40KiB，迁出后会缩小，不要求同步下调。
- `SYSTEM_SETTING_KEYS`（`frontend/app/features/settings/constants.ts`）是系统设置页保存白名单，`delivery_sla_config` 必须加入，否则页级保存会静默丢弃该键。
- `SystemSettings` UI 模型（`frontend/app/features/settings/models.ts`）当前没有 `delivery_sla_config` 字段，需补齐；`normalizeSettings`（`settings/api.ts`）是透传副本，新增字段会被原样保留，无需特判。
- `internal/browser/webui_smoke_integration_test.go` 的 `TestWebUISmokeAdminFlow` 是真实 Chromium 动线门禁；页面落点变化必须同步断言。
- AGENTS.md §0.6：实施必须在 `.worktree/<任务名>` 内完成；主工作区保持部署工作区。
- AGENTS.md §3.1：按可独立验证的子任务拆多条提交，一任务一提交。
- 合并后必须重跑 e2e Web UI 冒烟门禁（`scripts/compose-functional.sh`），不得只跑本机单测。

## 方案对比

| 方案 | 做法 | 优 | 缺 |
|---|---|---|---|
| A（选定） | 卡片迁入系统设置页，改受控模式，复用页级保存条 | 信息架构自洽；同类发货规则聚在一起；统一保存出口 | 改动面最大：跨 feature 迁移、白名单与模型补齐、chunk 预算上调、e2e 断言改 |
| B | 卡片留在订单页，降级为按需展开的抽屉入口 | 改动小，不动跨 feature 边界 | 全局规则仍寄生在高频业务页；与用户「设一次就不管」的使用模式相悖 |
| C | 仅视觉降噪：卡片默认折叠成一行摘要 | 改动最小 | 位置错误的根因未解决，属治标 |

选 A。理由是用户已明确该配置为低频全局规则，放在业务列表页只有视觉成本、没有操作收益；额外改动是一次性迁移成本。

## 实施分解（供 builder 规划）

### 1. orders feature 收缩

- 删除 `frontend/app/features/orders/components/DeliverySlaConfigCard.tsx` 及其 `.test.tsx`。
- 删除 `frontend/app/features/orders/slaConfigHooks.ts`、`slaConfig.ts`、`slaConfig.test.ts`。
- 从 `orders/api.ts` 删除 `getDeliverySlaConfigRaw`、`updateDeliverySlaConfig`、`getSlaAccounts`，以及仅供 SLA 下拉使用的 UI 模型 `SlaAccountOption`（`orders/models.ts`）。
- 从 `orders/pages/OrderList.tsx` 删除 `DeliverySlaConfigCard` 的 import 与渲染，`isAdmin` 参数若因此失去唯一用途则一并移除，并检查路由壳传参同步。
- 保留 `getAccountDetails`（`orders/hooks.ts` 仍用）、`SlaCountdownCell`、`slaCountdown.ts` 及全部倒计时测试。

### 2. settings feature 接收

- 在 `frontend/app/features/settings/` 下新建等价的解析/序列化逻辑（照搬 `slaConfig.ts` 的语义，含非法 JSON 回退与 0=关闭），放入 `state.ts` 或独立 `slaState.ts`，中文注释按 §1.2 补齐。
- 新建受控组件 `frontend/app/features/settings/components/DeliverySlaConfigCard.tsx`，仿 `DeliveryGuardCard`：`settings` + `onChange(patch)` 入参，非法 JSON 提示沿用现有表述。
- 账号下拉数据源经 `settings/api.ts` 自己适配：ID 清单走 `/api/v1/accounts`，备注名走 `/api/v1/accounts/details`，失败时降级为 ID；UI 模型定义在 `settings/models.ts`，不得引用 orders 模型。
- `Settings.tsx` 在「安全阀门」区把新卡插在 `DeliveryGuardCard` 之后；账号列表由页内独立 Hook 异步读取并保证取消与最新代次保护，与 `useSettings` 草稿分离。
- `models.ts` 的 `SystemSettings` 增加 `delivery_sla_config?: string`；`constants.ts` 的 `SYSTEM_SETTING_KEYS` 增加 `'delivery_sla_config'`；`state.test.tsx`/`hooks.test.tsx` 补白名单保留与卡读写测试。

### 3. UI 修正

- 「0 表示关闭」在卡描述与输入帮助文字中只留一处（建议留在输入帮助，描述改说「按付款时间计算发货时限」）。
- 默认分钟输入宽度改为随容器伸缩（如 `w-full max-w-xs`），去掉全宽卡片里的固定 `w-48` 留白。
- 「账号覆盖」区默认折叠为摘要行（如「2 个账号已覆盖」+ 展开按钮），展开后才显示逐行编辑；管理态保持现有增删迁移逻辑。
- 保存动作完全交给页级 `SaveBar`，删掉卡内「保存 SLA 配置」按钮与 `message`/`messageKind` 行内提示；保存成功/失败反馈由页级保存条承担。

### 4. 门禁与产物

- 本机：`npm --prefix frontend test`、`npm --prefix frontend run comments:check`、`go run ./tools/architecturecheck`、`make check`。
- 前端源码变更后必须 `npm run build` 重建 `internal/webui/static`，单开一条 `build(webui): 重建前端嵌入产物` 提交。
- 按重建后 `Settings-*.js` 实测字节数上调 `bundleBoundary.test.ts` 的 `Settings` 预算，注释写明实测值与校准理由；确认 `OrderList` 仍在其预算内。
- e2e：在 `TestWebUISmokeAdminFlow` 增加系统设置页 SLA 卡挂载断言；若原断言依赖订单页配置卡，改为断言倒计时列表头。
- 容器冒烟：`sh scripts/compose-functional.sh build seed-sqlite` → `build webui-e2e-test` → `run --rm webui-e2e-test`，跑前确认 `docker compose ls` 项目名，避免命中生产项目。

## 设计者决定（builder 审查后补充）

- **非法 JSON 的草稿修复**：加载时若 `delivery_sla_config` 原文非法，解析回退到默认值（0/空覆盖）后，立即把回退结果写回页级草稿，同时保留「原文非法、已按默认值展示，保存后覆盖」提示。这样页级保存条提交的永远是合法 JSON，用户改其他设置时不会被一条历史非法值整体卡住；不修改通用保存管线，只在卡片加载分支处理。
- **账号列表失败时的降级**：账号 ID 接口失败只禁用「账号覆盖」区的新增、切换与删除，默认分钟数仍可编辑并随页级保存条提交；已有覆盖行按 `cookie_id` 原样展示。该失败分支不阻断整页配置读取，也不清空草稿，需有专门测试覆盖。

## 提交边界建议

1. `refactor(orders): 移除订单页发货 SLA 配置卡`——orders 收缩 + 测试调整，独立可编译。
2. `feat(settings): 系统设置页接收发货 SLA 配置`——settings 新卡、模型与白名单、测试，独立可编译。
3. `style(settings): 收敛 SLA 卡提示与折叠账号覆盖`——UI 修正。
4. `build(webui): 重建前端嵌入产物`——含 chunk 预算校准。
5. `test(e2e): 同步发货 SLA 配置卡落点断言`——冒烟断言更新。

## 留给实施者

- 具体组件文件是放独立文件还是并入 `state.ts`，由实施者按最小改动决定；只要不跨 feature、不绕过受控保存即可。
- 「账号覆盖」折叠态的默认展开/收起、摘要文案细节，由实施者按界面观感定；不引入新状态源。
- 是否下调 `OrderList` chunk 预算由实施者按重建后实测决定；本设计不要求，避免扩大改动面。
- `isAdmin` 参数在路由壳的传递是否保留，由实施者按是否还有其他用途判断；若删除需同步调用点。
