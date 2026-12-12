# 核心链路覆盖率清单

> 本文件是 `AGENTS.md` §2.4「核心链路回归门槛」的执行清单：登记哪些文件属于核心链路、
> 当前语句覆盖率、以及无法覆盖分支的例外。任何代码改动合入前都要按本清单核对。

## 统计口径

- 覆盖率 = Go 语句覆盖率（`go test -coverprofile`，`-covermode=set`）。
- 统计必须显式列出核心链路全部包；跨包调用只有把被调包加入统计才会被计入。
- 报告是生成文件，禁止提交（`cover*.out` 已被 `.gitignore` 忽略）。

```bash
# 本机执行：AGENTS.md §0.1「合并到 main 以本机门禁为准」，且 §2.4 禁止为门禁启动数据库容器。
go test -count=1 -covermode=set -coverprofile=/tmp/cover-core.out \
  ./internal/automation ./internal/engine ./internal/adapter ./internal/db ./internal/xianyu/ws \
  && go tool cover -func=/tmp/cover-core.out | tail -1

# 需要与基线逐包对照时（判断「本轮改动是否拉低覆盖率」）：
# 1) 在基线的 detached worktree 里跑同一条命令，输出另一份 profile；
# 2) 对两份 profile 分别做语句加权求和（cover 的 total 行只是整体合计，不给逐包值）：
#    awk 累加每行第三个字段（语句数）与第四个字段（命中数）即可得到逐包逐文件覆盖率。
git worktree add --detach /tmp/cover-baseline <基线commit>
cd /tmp/cover-baseline && go test -count=1 -covermode=set -coverprofile=/tmp/cover-base.out \
  ./internal/automation ./internal/engine ./internal/adapter ./internal/db ./internal/xianyu/ws
```

`-count=1` 是刻意的：它禁用测试结果缓存，保证每次拿到的都是本次真实执行的 profile。

## 核心链路定义

「自动化发货 / 回复主链路」= 平台事件或调度扫描 → 运行创建 → 动作执行 → 消息发送 →
自身回显/受理凭证确认 → 订单状态与运行状态落库，以及这条链上的持久化与协议层。

> ⚠️ 2026-09-14 复核：下表 2026-09-13 的数值已因 09-14 两次上游合并而失效——上游新增代码未配套测试，
> 且移除了 SendReceipt 相关用例。实测（2026-09-14，commit 74dd650，本轮批次全部合入后，口径同上）：
> ws/sync.go 86.3%、outgoing_message_coordinator.go 73.0%、outgoing_echo_confirmation.go 67.1%、
> run_coordinator.go 86.4%、scheduler.go 85.4%、center.go 88.4%、action_executor.go 91.1%。
> 与基线 a2ae5ea（本轮批次之前）逐项持平，说明**本轮本地改动未拉低核心链路覆盖率**，
> 与下表 09-13 数值的差额来自上游合并。表格待下次整体统计时刷新。

> ⚠️ 2026-10-10 复核（客服 Agent 能力内核合并前，分支 commit `016499c`）：下表 09-13 数值距本次
> 已隔约 20 次上游合并，绝对值不可直接比，因此本轮改用**逐包对照基线**：基线 `main`＝`28c2473`
> （与本分支同源、无分叉）。执行环境：本机 `go1.27.1`（容器口径见 §0.1 豁免说明），
> 口径 `-count=1 -covermode=set`，命令见上。
>
> 五个链路包（语句加权）：automation 90.06%→**90.06%**、engine 90.30%→**90.43%**、
> adapter 85.55%→**85.59%**、db 84.94%→**85.02%**、xianyu/ws 88.17%→**88.17%**；
> 合计 87.25%→**87.31%**。下表 15 个具名文件**逐项不变**（无一个被本次改动触及）。
>
> 结论：**本轮改动未拉低核心链路覆盖率**。过程记录：首次测量时 adapter 曾落到 85.4%，
> 原因是新增的 `internal/adapter/agent_support_repository.go`（10 语句）与
> `NewAgentSupportRepository` 的 nil 分支未配套测试——这正是 §2.4「核心链路新增代码必须与
> 测试同批提交」要拦的情形，已补测（`internal/adapter/agent_support_repository_test.go`）
> 后回到 85.59%，该文件自身 100%。
>
> 本轮新增代码的未覆盖项全为存储故障分支（`db/user_settings.go:21,31,77,89` 的查询/扫描
> 错误返回、`db/agent_config.go:46,71,104` 的读错误返回），属既有「仅外部环境」例外类别，
> 未单列例外条目。

> ⚠️ 2026-10-11 复核（修复 engine 退避测试假失败与 qqbot 格式遗留）：仍用逐包对照基线，
> 基线 `main`＝`9fe5145`。执行环境：本机 `go1.27.1`，口径 `-count=1 -covermode=set`，命令见上。
>
> 五个链路包（语句加权）：automation 90.06%→**90.06%**、engine 90.43%→**90.82%**、
> adapter 85.59%→**85.59%**、db 85.02%→**85.02%**、xianyu/ws 88.17%→**88.17%**；
> 合计 87.31%→**87.38%**。下表 15 个具名文件**逐项不变**（本次未触及）。
>
> 过程记录：为修 `TestRecordNetworkFailureDrivesBackoff` 的假失败而抽出
> `networkRetryBase`（纯重构，行为不变）后，`account_network_retry.go` 语句数由 108 降为
> 105、未覆盖数仍为 2，engine 包一度落到 **90.42%**——正是 §2.4 要拦的「核心链路覆盖率
> 回落」。按 §2.4 补测而非登记摊薄：新增
> `TestHandleConnectFailureBacksOffTransientDialError`，覆盖此前**完全无测试**的
> `handleConnectFailure` 瞬时故障分支（即 2026-09-15 停摆事故的生产侧路径），engine 回到
> **90.82%**，净增 15 条已覆盖语句，核心链路合计净增 15 条。
>
> 本次未引入任何新的未覆盖语句。`account_network_retry.go` 自身的 2 条未覆盖语句已在
> 下方例外登记表补录。

> ⚠️ 2026-11-19 复核（Agent 控制台拆分：运营会话留痕 + 客服接管会话查询）：基线 `main`＝`9bbef527`，
> 分支 `feature/agent-console-split`。执行环境：本机 macOS，口径 `-count=1 -covermode=set`，命令同上。
>
> 五个链路包（语句加权）：automation 90.1%→**90.1%**、engine 88.472%→**88.398%**（未触及该包，
> 测试覆盖存在运行间抖动）、adapter 85.1%→**85.2%**、db 85.1%→**85.3%**、xianyu/ws 88.2%→**88.2%**；
> 合计 86.910%→**86.927%**，未低于基线。
>
> 新增 `internal/db/ops_chat.go`（79.7%）与 `internal/db/chat_takeover.go`（90.2%）；未覆盖项
> 全为存储故障返回、`rows.Err()` 中断、Postgres `RETURNING` 分支，属既有「仅外部环境」例外类别，
> 已补测试覆盖成功路径、参数默认值、去重、游标、会话摘要与数据库关闭后的错误返回。
>
> ⚠️ 2026-11-21 复核（租户级集成资产：通知渠道/QQ/SMTP/AI 按本地用户归属）：基线 `main`，
> 分支 `feature/tenant-integration-assets`。执行环境：本机 macOS，口径 `-count=1 -covermode=set`，命令同上。
>
> 五个链路包：automation 90.2%→**90.2%**、engine 88.4%→**88.4%**、adapter 85.2%→**85.2%**、
> db 85.3%→**85.4%**、xianyu/ws 88.2%→**88.2%**；合计 **86.9%**，不低于基线。
>
> 新增 `internal/db/integration_scope_migration.go`（74%）、`internal/db/integration_settings.go`（93%）、
> `internal/db/user_settings.go` 用户级加密读写（85%+）。已补测试覆盖全局键与渠道级凭据折叠、冲突保留、
> 全新库默认键清理、三态命令、脱敏视图、账号所有者分流与数据库关闭后的错误返回。
> 未覆盖项为存储故障分支、加密器故障与 `rows.Err()` 中断，属既有「仅外部环境」例外类别。
> 绑定表相关适配与测试随 `message_notifications` 删除而移除，adapter 仍保持基线 85.2%。

> ⚠️ 2026-11-21 复核（系统通知隔离与站内通知中心）：基线 `main`（含租户级集成资产合并），
> 分支 `feature/system-notifications`。执行环境：本机 macOS，口径 `-count=1 -covermode=set`，命令同上。
>
> 五个链路包：automation 90.2%→**90.2%**、engine 88.4%→**88.4%**、adapter 85.2%→**85.5%**、
> db 85.4%→**85.5%**、xianyu/ws 88.2%→**88.2%**；合计 86.9%→**87.0%**，未低于基线。
>
> 新增 `internal/db/notification_events.go`、`internal/db/notification_channels_scope.go`，并把
> notify 的订阅过滤拆到 `internal/notify/event_filter.go`。已补测试覆盖事件写入/去重、租户/系统视图隔离、
> 未读与已读、系统渠道 scope 与 system 加密归属、静默告警改道、跨管理员渠道共享与接口契约。
> 未覆盖项为存储故障分支与加密器故障，属既有「仅外部环境」例外类别。

> ⚠️ 2026-12-12 复核（市场情报 M1：七张 market_* 表、设置/导入/刷新/候选用例与 HTTP 契约）：
> 基线 `main`＝`76300b97`，分支 `feat/market-intel`。执行环境：本机 macOS，口径 `-count=1 -covermode=set`，命令同上。
>
> 五个链路包（语句加权）：automation 90.267%→**90.267%**、engine 87.512%→**87.479%**
> （未触及该包；单独复测为 **87.529%**，差额属运行间抖动）、adapter 83.622%→**83.909%**、
> db 84.152%→**84.557%**、xianyu/ws 88.258%→**88.258%**；合计 85.982%→**86.155%**，未低于基线。
>
> 新增 `internal/db/market_settings.go`、`market_listings.go`、`market_candidates.go`、`market_runs.go`
> 与 `internal/adapter/market_repository.go`、`market_detail_source.go`、`market_credential_source.go`。
> 已补测试覆盖成功路径、列默认值、分页归一、跨用户隔离、同键更新、扫描错误（SQLite 错类型列）、
> 连接关闭后的错误返回与未找到映射：三个 adapter 文件 **100%**；db 四个文件
> `market_runs.go` **100%**、`market_candidates.go` **96.7%**、`market_settings.go` **96.7%**、
> `market_listings.go` **97.8%**。剩余 8 条语句全部登记为下方例外（存储中途故障与驱动不返回错误的分支）。
>
> 过程记录：首轮统计 adapter 仅 17.4%、db 66.7%–83.3%，原因是只测了设置与候选的往返转换与
> 未找到映射，未覆盖商品/运行端口；已按 §2.4 补测而非登记摊薄。

> 最近一次统计（2026-09-13，`go1.26.8` 容器，未启用 `RUN_BROWSER_INTEGRATION`）：

| 文件 | 链路职责 | 未覆盖/总语句 | 覆盖率 | 门槛 |
|---|---|---|---|---|
| internal/xianyu/ws/sync.go | 发送协议与受理凭证 | 0 / 167 | **100.0%** | 达标 |
| internal/engine/outgoing_message_coordinator.go | 出站消息发送 | 2 / 135 | **98.5%** | 差 1 个例外分支 |
| internal/engine/outgoing_echo_confirmation.go | 自身回显确认 | 1 / 74 | **98.6%** | 差 1 个例外分支 |
| internal/automation/run_coordinator.go | 运行编排、不确定语义 | 23 / 211 | **89.1%** | 未达标（余项全为存储故障分支） |
| internal/automation/scheduler.go | 计划任务扫描、待发货兜底 | 38 / 287 | 86.8% | 未达标 |
| internal/automation/center.go | 自动化中心入口 | 25 / 218 | 88.5% | 未达标 |
| internal/automation/action_executor.go | 各类动作执行 | 26 / 280 | 90.7% | 未达标 |
| internal/automation/manual_delivery.go | 人工补发 | 49 / 148 | 66.9% | 未达标 |
| internal/automation/card_delivery.go | 卡密发货 | 22 / 89 | 75.3% | 未达标 |
| internal/engine/dispatch.go | 消息分发与回显识别 | 21 / 295 | 92.9% | 未达标 |
| internal/engine/reply.go | 回复链 | 13 / 99 | 86.9% | 未达标 |
| internal/adapter/adapter_events.go | 事件接线 | 82 / 364 | 77.5% | 未达标 |
| internal/db/automation_recovery.go | 运行恢复与兜底查询 | 45 / 328 | 86.3% | 未达标 |
| internal/db/automation_delivery_proof.go | 发货凭证持久化 | 21 / 68 | 69.1% | 未达标 |
| internal/db/automation.go | 规则与运行仓储 | 39 / 245 | 84.1% | 未达标 |

包级汇总：automation 88.5%、engine 89.3%、adapter 83.7%、db 82.1%、xianyu/ws 88.8%。

### 与门槛的差距（按优先级）

1. `adapter/adapter_events.go`（82 条）：滑块验证恢复与协议续期链，需要浏览器与续期服务替身。
2. `scheduler.go`（38 条）：恢复任务与延迟任务的存储故障收口分支。
3. `manual_delivery.go`（49）、`card_delivery.go`（22）、`db/automation_delivery_proof.go`（21）、`db/automation.go`（39）：发货持久化细节。
4. `center.go`（25）、`action_executor.go`（26）、`dispatch.go`（21）、`reply.go`（13）。

## 例外登记

只允许三类例外：**可证明不可达**、**仅外部环境**、**需要真实平台账号**。
每条必须写明文件、行号、原因与最近复查日期。

| 文件:行号 | 语句数 | 类别 | 原因 | 复查日期 |
|---|---|---|---|---|
| internal/engine/outgoing_message_coordinator.go:203-206 | 2 | 可证明不可达 | 对仅含 string 字段的结构体做 `json.Marshal` 的 error 分支；Go 编码器对该形态不可能返回错误 | 2026-09-13 |
| internal/automation/scheduler.go:248-250 | 1 | 可证明不可达 | 兜底扫描的账号状态读取失败分支：`orders.cookie_id` 受外键约束必须指向真实账号，扫描查询与门禁读取之间不存在能产生读错误的窗口 | 2026-09-13 |
| internal/automation/run_coordinator.go:52-54 | 1 | 可证明不可达 | `prepareRuleRun` 所有 `run=nil` 的返回路径都同时置 `skipped=true`，`executeRule` 的空运行保护无法触达 | 2026-09-13 |
| internal/automation/run_coordinator.go:118-122,141-152 | 7 | 仅外部环境 | 人工核对/求评价计数落库失败分支：需在动作成功与状态写入之间制造存储故障 | 2026-09-13 |
| internal/automation/run_coordinator.go:341-348,358-361,369-371,395-401,413-416 | 13 | 仅外部环境 | 检查点推进与人工核对收口的存储故障分支：`StartRunAction` 与后续写入之间需数据库中途故障 | 2026-09-13 |
| internal/db/automation_recovery.go:582-584,693-695 | 2 | 仅外部环境 | `rows.Err()` 迭代中断分支，需要数据库连接在扫描中途物理损坏才能触发 | 2026-09-13 |
| internal/engine/account_network_retry.go:71 | 1 | 可证明不可达 | `accountReconnectStagger` 的 `sum = -sum`：`sum` 由 `(sum*31 + int(ch)) % reconnectStaggerSpan` 迭代得出，`int(ch)` 对 byte 恒在 [0,255]、初值 0，取模结果不可能为负 | 2026-10-11 |
| internal/engine/account_network_retry.go:101 | 1 | 仅外部环境 | `withRetryJitter` 的 `crypto/rand.Int` 错误兜底：需系统熵源故障才能触发 | 2026-10-11 |
| internal/db/market_candidates.go:158-159 | 1 | 仅外部环境 | 候选插入成功后回读 `INTEGER PRIMARY KEY` 的扫描失败分支：需在插入与回读之间制造数据库故障 | 2026-12-12 |
| internal/db/market_candidates.go:207-208 | 1 | 仅外部环境 | 候选计数成功后分页查询失败分支：需在同一次调用内制造存储故障 | 2026-12-12 |
| internal/db/market_candidates.go:222-223 | 1 | 仅外部环境 | `rows.Err()` 迭代中断分支：需结果集遍历期间连接物理损坏 | 2026-12-12 |
| internal/db/market_candidates.go:254-255 | 1 | 可证明不可达 | SQLite 与 PostgreSQL 驱动的 `Result.RowsAffected` 均不返回错误 | 2026-12-12 |
| internal/db/market_listings.go:137-138 | 1 | 可证明不可达 | 同一 `RowsAffected` 恒返回 nil 错误的驱动前提 | 2026-12-12 |
| internal/db/market_listings.go:163-164 | 1 | 仅外部环境 | 商品插入成功后回读主键的扫描失败分支：需中途存储故障 | 2026-12-12 |
| internal/db/market_settings.go:151-152 | 1 | 可证明不可达 | 同一 `RowsAffected` 恒返回 nil 错误的驱动前提 | 2026-12-12 |
| internal/db/market_settings.go:161-162 | 1 | 仅外部环境 | 条件更新成功后回读当日计数的失败分支：需中途存储故障 | 2026-12-12 |
