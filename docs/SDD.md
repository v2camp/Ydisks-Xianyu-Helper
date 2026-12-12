# SDD · 唯一待办与状态真相文档

> **SDD = Single Source of Truth Document（单一真相文档）。**
> 本文件是本仓库**唯一**的未完成待办清单与状态真相源。
> 任何「还有什么事没做完」的问题，答案只在本文件；其它文档只描述方案、设计与证据，不再各自维护待办列表。

## 0. 使用纪律

### 0.1 唯一性

| 允许 | 禁止 |
|---|---|
| 本文件登记未完成待办与状态 | 在其它文档新增「遗留」「待办」「后续」清单 |
| 其它文档写方案、设计、证据、复盘 | 在周报里给出新的优先级排序（只允许在本文件重排） |
| 引用本文件编号（如 `A4`） | 用不同编号体系重复描述同一件事 |

**唯一例外**：`docs/architecture/refactoring-master-plan.md` 仍是「六阶段重构」的阶段状态来源。
该重构六个阶段**已全部完成**，不再新增阶段；本文件只引用、不复制其内容。

### 0.2 四态状态机

| 状态 | 判定依据（必须可机检） |
|---|---|
| `未开始` | 代码树无对应实现，或配置键未写入 |
| `在树` | 代码已合入 main，`git log -S` 能定位提交 |
| `已发布` | 运行镜像构建时间晚于该提交（`/health` 的 version 与构建日期） |
| `已生效` | 线上归因表或评测报告出现预期信号 |

**`在树` ≠ `已修好`**：2026-10 三周的失效全部源于把「已合 main」当成「已上线」。
状态为 `在树` 时必须在「判定依据」列写清**还差什么**。

### 0.3 更新规则

1. 状态变更与判定依据必须在同一次改动内更新本文件。
2. 新增计划文档必须在 §3 索引登记，否则视为孤儿文档。
3. 声称某项完成时，本文件对应行必须已是 `已发布` 或 `已生效`。
4. 排序尺度固定为 **准确性 > 通用性 > 热点 > 性能**，同档内按「是否卡住其它项」排。

## 1. 待办总表

### 1.1 P0 准确性

| 编号 | 事项 | 状态 | 判定依据 / 还差什么 | 方案出处 |
|---|---|---|---|---|
| A1 | 评测口径修正 | `已生效` | 提交 `c9200229`；2026-11-07 在容器网络内完成真实模型跑分（`deepseek-flash`，70 条，采样 1 次）：通过率 72.9%(51/70)、内容层 70.3%(45/64)、决策层 100%(6/6)、判定失败 0，门禁通过。分层与按标签报告均正常产出 → 口径已可用 | `docs/eval-harness-validity-diagnosis-20261101.md` §7 |
| A2 | 发货渠道事实化覆盖率 | `已生效` | 11-29 只读重算：在售 16 个（旧记 27 已过时），**12 个商品绑定卡券动作 + 1 条账号级规则**；无绑定的 4 个全为实物（显示器/内胆包/音响，`card-channel` 本就不适用，走 `postInfo` 快递/自提）。**数字商品 12/12 全覆盖**。12-06 只读复核：`ai_generation_log` 现存 6 行**全部 `card-channel`**（llm 5 / policy-min-price 1），无一条落回 `item-text`。行数 9→8→6 均为 30 天保留清理旧行，非质量变化。**降级说明**：仅 6 行、单账号 | 同上文档 · `docs/customer-service-roi-optimization-20261018.md` |
| A3 | FAQ 通用话术降权 | `已发布` | 配置 `system_settings.ai_knowledge_config` 线上已确认含发货 FAQ 降权条目（match：百度\|度盘\|...\|夸克\|迅雷，answer 降级为「以商品实际为准」，11-14 只读核对）。无评测侧独立信号故不标已生效 | `docs/customer-service-agent-upgrade-plan.md` §12 |
| A4 | 生成后确定性校验兜底 | `已发布` | 提交 `2cc93e09` 已随镜像 `672a9310` 发布（`build_time 2026-11-07T16:00:03Z`，`/health` 已核）。守卫四层齐备：价格守卫 / 回避共现判定 `03079506` / 合规守卫 `0d7b055a` / **话题门控**（本轮）。**跑分(11-07 门控后)**：通过率 77.1%(54/70)，守卫仅触发 4 条且全通过，**守卫导致的回归 0 条**（门控前为 5 条）；`delivery` 7/7、`compliance` 5/7。**差**线上真实信号：`ai_generation_log` 迄 11-04 仍只有 `llm`/`policy-min-price`，`policy-guard`/`policy-compliance` 需等新流量。**残留**：#42 裸「不是」、#39 发票、#41 时效属事实缺口，不在守卫能力内。**12-06 只读**：`ai_generation_log` 6 行（llm 5 / policy-min-price 1×card-channel），仍无 `policy-guard`/`policy-compliance` 行 → **仍非已生效**，待真实流量出现对应 `answer_source`（11-29 的 8 行中 2 行已被 30 天保留清理） | 同上 §12 |
| A5 | 多意图优先级（refund vs order） | `已发布` | `IntentRefund` 已 allowAI。**实测重合极低**：60 条样本中同时命中 refund+order 为 0；线上 47 条决策仅 1 条多命中（「请问自提最低多少」→ bargain,shipping）。**12-11 已改判定语义**：`decide` 不再「任一允许即接管」，改为按 `intentPriority` 取最高优先级意图的 `allowAI`（spec/usage 10 最优先禁答，refund 20 > bargain 30 > shipping 40 > order 50 > stock 60 > inquiry 70 > consult 80，自定义意图 100），`hitIDs` 仍返回全部命中保持归因口径不变。合并 `0075a105`；测试 `ai_scope_priority_test.go`。**已发布**：已随镜像 `f48b9fea` 发布（`/health` version `v1.0.62-local-20261211`，build_time `2026-12-10T17:30:56Z`）；线上多命中标签可能由 `ambiguous` 变为具体意图，属预期语义变化 | 同上 |
| A6 | AI 启用态与凭据启动自检 | `已发布` | 提交 `76542eed` 已随 2026-11-01 镜像发布(`build_time 2026-11-01T15:37:20Z`)；`ai_master_enabled=true`、两账号 `ai_enabled=1`，`ai_decision_log` 录得 `taken` → 自检链路**已生效**。G1(商品归属)依赖具体消息，不在自检范围 | 同上 §12 |
| A7 | 线上边界配置对齐代码基线（补询价意图、收敛 spec/usage） | `已发布` | 线上 `ai_scope_config` **缺 `inquiry`**，而代码基线 `allowAI=true`；`spec`/`usage` 线上 `ai=true` 与基线相反。**12-11 已改配置**（零代码）：`spec.ai=false`、`usage.ai=false`，新增 `inquiry`（可接管）与 `invoice`（标注不接管，发票题转人工）；意图 11 条，其余 9 条（`bargain`/`product_qa`/`delivery`/`stock`/`refund`/`fulfillment`/`shipping`）原样保留，`negative` 保持空串（`loadScope` 以内置投诉词兜底）。**取证修正两处台账旧口径**：线上意图是运营自定义 id（`delivery`≈order、`product_qa`≈consult，并有额外 `fulfillment`），不是内置 `order`/`consult`；`negative` 为空属正常态。**沙箱验证** `POST /api/v1/chat/ai-simulate` 五条样本：询价两问 `inquiry`/接管，规格题 `spec`/不接管且 `latency_ms=0`，渠道问 `delivery`/接管，发票 `invoice`/不接管。**差**：真实归因行待流量；多意图组合仍需 W5 优先级改造。依据 `docs/ops/2026-12-11-ai-config-alignment.md` | 升级计划 §12 · `docs/ops/2026-12-11-ai-config-alignment.md` |
| A7a | 内置边界意图开关守卫测试 | `已发布` | `internal/engine/ai_scope_baseline_test.go` 锁定 `defaultScope` 九条意图的 `allowAI`，防止 `spec`/`usage` 被静默放开。随 W1 合并入 main | 同上 |
| A8 | WS 静默断链检测（读帧空闲超时） | `已发布` | 提交 `0e9a5fd6`（合并 `87743e9c`）：`readPump` 单帧读取由连接级 Context 改为 90 秒空闲上限，到期由底层库关闭连接并走既有重连分支；回归测试 `TestReceiveLoop_SilentConnectionTimesOut`。已随镜像 `v1.0.46-local-20261206-989-g2bccd77a`（`build_time 2026-12-05T17:08:13Z`）部署，`/health` ok、启动无 ERROR。**注**：12-01 事故取证显示该账号断流期间无心跳/重连日志，属凭证失效后主循环退出，**本项不修复该事故**；该风险另记为 A9 | 本文件 §5 · 2026-12-06 记录 |
| A9 | 会话失效后的自动恢复与离线告警 | `已发布`（代码）/ `未开始`（渠道配置） | 账号 213683525 自 12-01 18:24 起静默 4 天 5 小时，期间无重连尝试、无告警投递（线上 `notification_channels` 0 行，日志反复「通知事件未找到已启用渠道」）。**12-11 代码已补**：`Manager` 增加 `superviseAccount` 守护循环——`Account.Run` 返回后按 5s→5min 退避重建实例并重读最新 Cookie，账号禁用/停止 fencing/凭证不可读/正常收束四种情况不重启；`serveWithRestart` 此前只有定义无生产调用，且 `internal/account` 不允许反向依赖 `internal/composition/runtime`，故在包内实现。合并 `37f99872`；测试 `supervision_test.go` + `manager_supervision_test.go`；`go test -race ./internal/account/...` 与 `make check` 全绿。**代码已发布**：已随镜像 `f48b9fea` 发布（`/health` version `v1.0.62-local-20261211`，build_time `2026-12-10T17:30:56Z`）。**差**：告警送达依赖通知渠道，必须按 `docs/ops/2026-12-11-account-offline-alert-checklist.md` 配渠道并用非生产账号演练一次 | 本文件 §5 · `docs/ops/2026-12-11-account-offline-alert-checklist.md` |

**评测里 9/9 失败是冻结指标，不是当前缺陷**：dry-run 重放样本历史回复（`evalharness` 的 `DryRun` 分支），样本停在 10-11，那 9 条回复本身就是回避话术 → 无论代码怎么改都不会通过。要让这 9 条反映现状，必须先做 B4（重新导出样本）。A2/A4 仍是「事实进得去、回避出不来」的正解，但证据只能来自真实跑分，不能来自 dry-run。

### 1.2 P1 通用性

| 编号 | 事项 | 状态 | 判定依据 / 还差什么 | 方案出处 |
|---|---|---|---|---|
| B1 | 配置漂移检测（线上 vs 代码基线） | `已发布` | **12-11 已实现**：`engine.BuiltinIntentDefaults()` 导出内置边界意图开关（唯一真相，不复制第二份期望表），`checkScopeDrift` 在小时级自检里比对线上 `ai_scope_config`，报告「意图缺失」与「开关与基线相反」两类差异；未配置边界不算漂移，线上多出的自定义意图不报，JSON 无法解析本身记为一条漂移；有漂移时探针 Warn。合并 `0075a105`；测试 `ai_scope_defaults_test.go`、`ai_readiness_drift_test.go`。**已发布**：随镜像 `f48b9fea`（build_time `2026-12-10T17:30:56Z`）。**差**：需一次周期日志取证（当前线上配置已与基线对齐，预期无漂移行） | 升级计划 §12 · `docs/SDD.md` A7 |
| B2 | 归因表可用性断言（每周必须有新行） | `已发布` | **原定静态阈值不适用**：30 天保留清理使行数持续下降。**12-11 已实现**：新增 `AIReply.AttributionFreshness`（单条 SQL 同时取两张表全量与近 7 天行数，带索引时间下界）与 `AttributionProbe`（周期默认 24h，`XIANYU_ATTRIBUTION_PROBE_INTERVAL_HOURS`，0 关闭）；两张表 7 天都无新行即 Warn「归因表断流」，单表为空只记 Info。组件名 `attribution-probe`。合并 `0075a105`；测试 `ai_attribution_test.go`、`attribution_probe_test.go`。**已发布**：已随镜像 `f48b9fea` 发布（`/health` version `v1.0.62-local-20261211`，build_time `2026-12-10T17:30:56Z`）；需一次真实周期日志取证 | 同上 |
| B3 | 商品数据自动同步（原：同步失败持续告警） | `已发布` | **11-29「数据陈旧 28 天」假设已被证伪**：12-06 只读 `item_info` 24 行，其中 17 行 `updated_at=2026-12-05`。**12-11 已补定时调度**：`db.Cookies.ListEnabledSyncTargets`（只选 `id`/`user_id`，不解密 Cookie）配合 `items.SyncScheduler`（周期 `XIANYU_ITEM_SYNC_INTERVAL_HOURS`，默认 24h，`0` 关闭），启动后先等满一个周期再逐账号全量同步，单账号失败本轮不重试；组合根以 `itemsync-scheduler` 组件登记，并用 `itemSyncPort` 做 db→application 类型转换。合并 `0075a105`；测试 `cookie_scope_sync_targets_test.go`、`sync_scheduler_test.go`。**已发布**：随镜像 `f48b9fea`。**差**：需一次真实周期日志取证 | 同上 |
| B4 | 周度样本库自动导出 | `已发布` | `cmd/evalexport` 原先只能手动执行，样本库停在 10-11（7 周），dry-run 重放历史回复导致 9/9 永远失败。**12-11 已抽包并接入周期调度**：新增 `internal/evalexport`（`Export` 与全部查询/判定/写出逻辑，样本字段与报告文案零改动），`Scheduler` 按 `XIANYU_EVALEXPORT_INTERVAL_HOURS`（默认 168，`0` 关闭）周期导出到 `XIANYU_EVALEXPORT_DIR`（默认 `data/evalexport`，已被 `.gitignore` 覆盖），由 `evalexport-scheduler` 生命周期组件拥有；`cmd/evalexport` 收敛为参数解析加一次调用。合并 `0097c6e9`；测试 `writers_test.go`/`scheduler_test.go`/`evalexport_scheduler_test.go`；`make check` 全绿。**已发布**：已随镜像 `f48b9fea` 发布（`/health` version `v1.0.62-local-20261211`，build_time `2026-12-10T17:30:56Z`）。**差**：需一次真实周期触发（或手工 `go run ./cmd/evalexport`）后跑 `cmd/evalreplay` 复测，确认 9/9 失败不再因样本冻结 | 同上 · `docs/eval-replay-runbook.md` §七 |

### 1.3 P2 热点

| 编号 | 事项 | 状态 | 判定依据 / 还差什么 | 方案出处 |
|---|---|---|---|---|
| C1 | 砍价边界话术 | `已生效` | 原证据「5 条中 2 条失败」来自 10-11 基线（3/5）。**11-07 真实跑分 bargain 5/5=100%**，价格守卫 + 提示词约束已覆盖。**降级说明**：仅 5 条样本、单次采样，不代表长尾砍价问法 | 升级计划 §12 |
| C2 | 目录/库存前后矛盾 | `已生效`（复核关闭） | **12-11 复采样结论：不可独立复现，关闭**。近 30 天 `ai_decision_log` 101 行中数量类问法仅 3 条：「那一共多少钱」=询价漏接（A7 已修）、「请问自提最低多少」=多意图 ambiguous（A5 已修）、「你好最低多少出?」=正常砍价；**无一条涉及库存/目录口径矛盾**。原 11-07 失败本身是「编造集数」，属规格事实缺口（C3/A7）。局限：样本仅 3 条、`message_preview` 为 60 字预览可能漏采，不足以证明该类问题不存在。依据 `docs/ops/2026-12-11-catalog-stock-resample.md` | 同上 · 该文档 |
| C3 | FAQ 覆盖度补齐 | `已发布`（部分） | **12-11**：补「发货时效」与「发票」两条 FAQ（`ai_knowledge_config` FAQ 6→8）。**时效已生效**：沙箱「多久发货」回复命中新话术（「以平台显示的预计发货时间为准，订单里可查看进度」），反向样本「有度盘的吗」未误命中。**发票只做到不编造**：FAQ 只提供知识不决定准入，缺意图时语料不被使用；补 `invoice` 意图并放开接管后，模型把「人工核实」说成「可以开」（两次改文案仍复现），最终按无事实源原则把 `invoice.ai` 收回 `false`、转人工。**真正修复需商家给开票口径**，届时一条配置改动即可放开。依据 `docs/ops/2026-12-11-ai-config-alignment.md` §3.3 | 同上 · `docs/ops/2026-12-11-ai-config-alignment.md` |

### 1.4 P3 性能

| 编号 | 事项 | 状态 | 判定依据 / 还差什么 | 方案出处 |
|---|---|---|---|---|
| D1 | 提示词 token 瘦身 | `已发布` | **误标为未开始**：提交 `f684778b`(10-18) 已实现 `sanitizeItemDescription`（`ai_item_facts.go:58`）：平台 UI JSON 详情被过滤，人工描述原样保留。该提交早于运行镜像（11-21），已发布 | 升级计划 §12 |
| D2 | 多轮上下文裁剪 | `已发布` | 依赖 D1（已发布）。**12-11 已实现字符预算裁剪**：`trimConversationHistory` 从最旧轮次开始丢弃直到不超过预算，最新一轮即便单条超预算也保留；预算读 `XIANYU_CONVERSATION_HISTORY_RUNES`（默认 4000，0 不裁剪）；`ConversationHistory` 的 10 条上限不变。默认值只裁剪异常长会话，不改变既有评测样本行为。合并 `0075a105`；测试 `conversation_budget_test.go`。**已发布**：已随镜像 `f48b9fea` 发布（`/health` version `v1.0.62-local-20261211`，build_time `2026-12-10T17:30:56Z`）；真实 token 占用仍无实测数据，4000 是保守估计而非测量结果 | 同上 |

### 1.5 E 组：AI 默认开启与一键关闭（P0，方案见 `docs/customer-service-ai-default-on-plan.md`）

> 部署记录（2026-11-01）：镜像重建 `7eb796e3` → 运行镜像 `d870a64f`（`v1.0.40-local-20261023-30-gd870a64f`，`build_time 2026-11-01T15:37:20Z`），app-1 `Up 5d healthy`。
> 部署记录（2026-11-08 00:08 +0800）：镜像重建 `672a9310` → 运行镜像 `v1.0.40-local-20261023-44-g672a9310`（`build_time 2026-11-07T16:00:03Z`），app-1 `Recreated` 后 `healthy`，迁移版本 67（无新迁移），启动无 error/warn。
> 线上核验（2026-11-07 只读）：`ai_master_enabled=true`；两账号 `ai_reply_settings.ai_enabled=1`；`ai_decision_log` 录得 `taken`=4(接管,迄 11-07)、`no-intent`=14、`item-sync-requested/failed`=6；`ai_generation_log` 4 行，`grounding_source=card-channel` 占 3(75%)。→ **AI 默认开启已生效**。
> 线上核验（2026-11-08 00:10 只读，重启后）：`ai_master_enabled=true`、`ai_api_key` 在位（长度 91，不回传明文）、两账号 `ai_enabled` 仍为 1；`ai_generation_log` 仍 4 行（`llm`=3、`policy-min-price`=1），最新 11-04 → 新镜像尚无 AI 流量，守卫的线上信号待观察。
> `ai_reply_review_mode` 线上无行(从未启用,删除零影响),写入现返回 400。
> 部署记录（2026-12-06 01:08 +0800）：镜像 `v1.0.46-local-20261206-989-g2bccd77a`（`build_time 2026-12-05T17:08:13Z`）部署成功，`/health` ok，schema 迁移至 **70**，启动日志无 ERROR。此前两次尝试分别因 00069 迁移布尔类型错误、数据迁移布尔比较错误崩溃，已回滚并修复（详见 §5 同日补记）。

| 编号 | 事项 | 状态 | 判定依据 / 还差什么 |
|---|---|---|---|
| E1 | 语义反转：无行 = 跟随总闸（默认开），有 0 = 显式关 | `已发布` | `02132065`：`Get` 无行返回默认结构（`ai_reply.go`），`ai.go` 闸门改为总闸 + 账号显式值；`ListEnabledCookieIDs` 改 `COALESCE(ai_enabled,1)=1`，`evalharness` 裸 SQL 同步 |
| E2 | 全局总闸 `ai_master_enabled`（缺省为开，走普通读取不写审计） | `已发布` | `02132065`：`ai_master_enabled` 走 `Settings.Get` 普通读，未进敏感白名单（已断言不产生审计行）；缺省为开 |
| E3 | 契约与 UI：`effective_enabled` + `source`，设置页顶部总闸开关 | `已发布` | 后端 `02132065` 已返回 `effective_enabled` / `source`；前端总闸开关待前端提交 |
| E4 | 意图白名单放开：order → inquiry → consult（spec / usage 待 A2） | `已发布` | `b0160659`：`order`/`inquiry`/`consult` 三处 `allowAI=true`，`spec`/`usage` 仍 false；6 处「只标注」断言同批改正 |
| E5 | 自检与人工确认口径同步 | `已发布` | `02132065`：`Ready()` 改为「总闸开 && 无凭据问题」，「无启用行」不再是故障；`ai_reply_review_mode` 随 E6 整键删除，不再需要联动提示 |
| E6 | 移除人工确认模式（UI + 逻辑 + 契约） | `已发布` | `adf80b0d`：`reply_review.go` 与 213 行测试已删，`NewReplyService` 收敛为 8 参，设置校验改为拒写该键。**线上原值仍未核对（O9）** |
| E7 | AI 密钥 provider（TTL + single-flight + 写时失效） | `已发布` | 提交 `2cd7750e`(`ai_key_provider.go`,256 行)已随 2026-11-01 镜像发布；模型密钥改走带 TTL 与 single-flight 的缓存，消除每回复一行审计(日 300 条 ≈ 9000 行/月)，fail-closed 语义保留 |
| E8 | 准入层异步补齐缺失商品（方案 C） | `已发布` | `f762c353`：新增 `item_backfill.go`（去重 + 24h 负缓存 + 按账号限流 + single-flight），单商品详情走新窄接口不改 `mtop.Client`，`platform_unresolved` 永久短路已修；原因码 `item-sync-requested` / `item-sync-failed` |
| E9 | Agent 开关归并到统一开关（保留 preset 配置） | `已发布` | `c0008544`：`KeySupportEnabled`、`agent_enabled` 读取、4 个接口 enabled 字段已删；`ResolveSession` 恒 true；并修掉写档位顺带写 `ai_enabled=0` 的隐患 |
| E10 | `source` 只认「显式保存过开关」 | `已发布` | `808322f9`（合并 `d870a64f`）：定性为缺陷——契约规定 `source=account` 表示「账号显式设置」，实现却用「行存在」冒充。未提交开关时改落 NULL，两条写入通路统一；`AIEnabledExplicit` 改判列是否有值。**顺带修掉只在 PostgreSQL 暴露的 `ON CONFLICT DO UPDATE` 列名歧义（SQLSTATE 42702）**，SQLite 测不出。生产实测：只改护栏 PUT 返回 200 且 `ai_enabled` 原值保留 |

### 1.6 待决策（非工程待办，需产品/用户拍板）

这些不是「没写代码」，而是「等一个决定」，因此不占四态：

| 编号 | 待决策事项 | 卡点 | 出处 |
|---|---|---|---|
| O1 | 客服端是否需要「每会话转人工」按钮 | 产品决策 | `docs/architecture/agent-capability-kernel-plan.md` §13 |
| O2 | 第三方 MCP 连接参数放在租户级还是会话级 | 产品决策 | 同上 §13 |
| O3 | 连接器页「刷新」是否连带重载连接器草稿 | 体验决策 | `docs/architecture/connector-page-plan.md` §7 |
| O4 | QQ 渠道表单是否隐藏渠道级凭据 | 产品决策 | 同上 §7 |
| O5 | 颜色令牌是否做统一治理子项目 | 设计决策 | `docs/architecture/ai-agent-config-domain-plan.md` §11 |
| O6 | Agent 中心依赖行是否支持就地配置 | 架构边界决策（涉及「消费侧不编辑供给」） | 同上 §11 |
| O7 | 买家侧「是否收到」确认信号如何采集 | 产品 + 技术，闭环最高遗留风险 | `docs/attribution-queries.md` |
| O8 | 历史 `ai_enabled=0` 行如何解释（显式关 vs 继承默认开） | **已闭环**：随 O10 一并消解——线上无 0 值行，不存在「原先手工关掉被打开」的对象 | `docs/customer-service-ai-default-on-plan.md` §2 |
| O9 | 删人工确认前的线上原值确认（是否真有人用） | **已闭环**：11-29 只读 `system_settings` 中 `%review%` 0 行，该键从未写入 → 删前无人使用 | 同上 §5.2 |
| O10 | 存量 `ai_enabled=0` 的行有多少是旧版写档位误伤 | **已闭环**：11-29 只读 `ai_reply_settings` 仅 2 行且均为 `ai_enabled=1`，不存在 0 值行 → 无需迁移语义判定 | 同上 §2 |

### 1.7 F 组：Agent 控制台拆分（工作区实现中）

| 编号 | 事项 | 状态 | 判定依据 / 还差什么 |
|---|---|---|---|
| F1 | AI 设置 + Agent 中心重拆为系统设置 / 客服 Agent / 运营 Agent，并补运营 QQ 会话与客服接管历史 | `已发布` | 合并提交 `b17ca6e2`(11-20 00:34)；11-28 只读核对当前运行镜像 `ydisks-xianyu-helper:local`（`ac9735cd`，`v1.0.45-local-20261121`，构建 11-21 02:16）晚于该提交，`/health` 返回 `ok`，`/api/v1/agent/ops/conversations` 与 `/api/v1/agent/support/conversations` 均 200。构建晚于提交即维持 `已发布` | `docs/architecture/agent-console-split-plan.md` |

### 1.8 T 组：租户级集成资产（12-06 已部署）

| 编号 | 事项 | 状态 | 判定依据 / 还差什么 |
|---|---|---|---|
| T1 | 通知渠道归属本地用户，删除 `message_notifications`，账号级只保留静音 | `已发布` | 提交 `106da63b`、合并 `0ff3e566`。12-06 部署后只读确认：`message_notifications` **已删除**、`notification_channels.user_id` 列存在、`cookies.notifications_disabled` 列存在 |
| T2 | 用户级 QQ 与 SMTP 集成配置，迁移全局与渠道级凭据 | `已发布` | 提交 `106da63b`（00069 迁移）。**首次部署时 00069 在 PostgreSQL 上因布尔类型错误崩溃重启**（详见 §5 同日补记），由 `446b63ea` / `dad8b818` 修复并在真实 PG 验证后，12-06 部署成功，schema 版本 **70** |
| T3 | AI 模型与密钥按用户，保留实例级 AI 总闸 | `已发布` | 提交 `106da63b`；12-06 部署后 `system_settings` 中全局 `ai_model` 键已消失（改由用户级配置接管），`ai_master_enabled=true` 保留 |
| T4 | 运营 Agent QQ 网关、白名单与会话按用户隔离 | `已发布` | 提交 `106da63b`；12-06 部署后 `ops_conversations.user_id` 列存在，QQ 网关启动并收到 READY，启动日志无 ERROR。未做多用户并发隔离实测 |

### 1.9 N 组：系统通知隔离与站内通知中心（12-06 已部署）

| 编号 | 事项 | 状态 | 判定依据 / 还差什么 |
|---|---|---|---|
| N1 | 通知事件增加 tenant/system 作用域，系统事件改走管理员系统告警渠道 | `已发布` | 提交 `c565bcbe`、合并 `403db339`。12-06 部署后 `/api/v1/admin/notifications/system-events` 由 404 变为 401（已注册，需鉴权） |
| N2 | 新增 `notification_events` 站内事件表与租户/系统读写接口 | `已发布` | 00070 迁移提交 `fdfdf46a`/`7cf8410a`。12-06 部署后只读确认 `notification_events` 表**已创建** |
| N3 | 新增租户通知中心与管理员系统告警页 | `已发布` | 前端 `75efe903`、e2e `16f2d537`；已随后端同镜像部署。未逐个页面手工点检 |
| N4 | 系统告警渠道与租户渠道完全隔离 | `已发布` | 提交 `7cf8410a`、合并 `403db339`；已随镜像部署。**注意**：线上 `notification_channels` 0 行，隔离逻辑无法用真实数据验证 |

### 1.10 G 组：客服 Agent 融入在线聊天（12-07 部署，G1–G5 已发布）

| 编号 | 事项 | 状态 | 判定依据 / 还差什么 |
|---|---|---|---|
| G1 | 聊天内 AI 来源标记：`chat_messages.source`、引擎来源传播、内联 AI 徽标 | `已发布` | 镜像 `v1.0.47-local-20261207`（`9d4ed6ca`，构建 12-06 17:35Z）晚于合并 `9d4ed6ca`，`/health` 返回同版本；schema 73。12-09 只读核对：AI 接管决策 3 条 ↔ `source='ai'` 3 条**完全对齐**，`manual` 4 条。**未覆盖**：自动化发货/评价提醒仍落 `unknown`（12-07 以来 246 条文本），关键词图片回复未标来源 |
| G2 | 聊天内 AI 诊断：三态结论 + 决策/生成记录只读查询 | `已发布` | 同镜像；`GET /api/v1/chat/ai-diagnosis` 对真实会话返回 `rejected/no-intent` + 4 决策 1 生成，受 30 天保留约束 |
| G3 | 会话级暂停 AI 回复 | `已发布` | 工作树 `feat/customer-agent-p2`，迁移 `00073` 加 `chat_sessions.ai_paused_until`（0/‑1/正数三值）；闸门在 `canAutoReply` 商品归属之后，不写 `ai_decision_log`；`PUT /api/v1/chat/ai-control`；线上实测暂停写 `>0` → 恢复归 0；受影响核心链路文件覆盖率均 100% |
| G4 | 客服配置抽屉由应用壳注入 | `已发布` | 同镜像；`CustomerAgent` 新增 `embedded` 形态，壳以 prop 注入并 `Suspense` 懒加载；`Chat` 分片 31.91 kB，预算未破 |
| G5 | 试跑沙箱（模拟器） | `已发布` | 同镜像；线上实测一次 `takeover=true/intent=shipping/deepseek-flash/1030ms`，调用前后归因表行数不变，证实只读；`POST /api/v1/chat/ai-simulate`，复用 `ExportPromptSnapshot` + `ApplyReplyGuardsForEval`，全程只读；未接管时不调用模型。**偏离设计文档两处**：路由放 chat 组（归属校验）而非 `agent/support`，未加管理员门 |

### 1.11 M 组：MCP 工具契约

| 编号 | 事项 | 状态 | 判定依据 / 还差什么 | 方案出处 |
|---|---|---|---|---|
| M1 | MCP 数组入参元素类型错误（规则 `actions` / 批量 `rows`） | `已发布` | **缺陷**：`ArgArray` 未声明 `ItemType` 时默认元素 string，而服务端按对象数组解析，`rule_create`/`rule_preview`/`item_batch_*` 两条入参路径互相冲突；12-10 运营任务改走 HTTP API 才完成（10 条规则 rule_id 49~58）。**已修**：`9c9855a6` → `597b045d` → `b59edb2d`，合并 `ccc0b329`；契约测试 `registry_schema_test.go:48/71`、`tools_automation_test.go:873`、`tools_items_test.go:269`。**本机验证**：`go test ./internal/mcp -count=1` → ok；数组元素 schema 2 项 + 规则草稿解码/schema 7 项定向 `-v` 全 PASS。**已发布实证 12-11 00:46**：旧镜像 `/health` commit `952d525`、build_time `2026-12-10T00:08:12Z`；发布后 `version=v1.0.61-local-20261211`、commit `832dbb25bae2`、build_time `2026-12-10T16:43:34Z`，四修复提交均为其祖先；镜像 ID `f1ef801fbfd8`（构建 00:45:23），rollback tag `rollback-20261211-0005` 保留旧镜像 `7c4f179cd780`。发布流程：磁盘 60Gi 达标 → `make check` 全绿（清 golangci-lint 陈旧缓存后）→ 停用 3 账号 → 新 `APP_VERSION` + 宿主代理 7890 构建 → `docker compose -f compose.yml -f compose.override.yml up -d app`（postgres 未动）→ `/health` 健康。**端到端实调**：`rule_preview` 传对象 JSON 字符串数组（12-10 被服务端拒的同一组入参）返回 `dry_run:true` + 规范化预览，证新镜像生效；3 账号已恢复 enabled=true，双容器 healthy。**未闭环**：客户端 deferred 工具契约快照仍展示 `actions` 为 string[]，属客户端集成层缓存，非服务端缺陷 | `docs/mcp-array-arg-schema-diagnosis-20261210.md` |

### 1.12 S 组：市场情报（工作区实现中）

| 编号 | 事项 | 状态 | 判定依据 / 还差什么 | 方案出处 |
|---|---|---|---|---|
| S1 | 市场情报 M1：人工导入链接、详情回补、评分聚类、候选清单与设置 | `未开始` | 工作树 `feat/market-intel` 已完成九任务实现与本机门禁（`make check`、前端全量测试与构建），**尚未合并到 main**；按四态规则合并后改 `在树`，运行镜像部署后再评估 `已发布`。M1 不含关键词自动扫描、MCP 工具与任何交易动作 | `docs/superpowers/plans/2026-12-12-market-intel-m1.md` |

## 2. 索引：方案与设计文档

| 文档 | 作用 | 状态 |
|---|---|---|
| `docs/architecture/refactoring-master-plan.md` | 六阶段重构的唯一阶段状态源 | 六阶段全部完成，不再新增 |
| `docs/architecture/refactoring-progress.md` | 重构各阶段最终提交与验证证据 | 已完成，只读 |
| `docs/architecture/dependency-rules.md` | 包依赖门禁的权威规则 | 生效中 |
| `docs/architecture/comment-standard.md` | 中文注释标准 | 生效中 |
| `docs/customer-service-agent-upgrade-plan.md` | 客服 Agent 总体方案 + §12 看板 | 持续演进 |
| `docs/eval-harness-validity-diagnosis-20261101.md` | 评测口径 7 处缺陷与修复记录 | A1 依据 |
| `docs/mcp-array-arg-schema-diagnosis-20261210.md` | MCP 数组入参元素类型契约缺陷诊断与修复链 | M1 依据 |
| `docs/customer-service-ai-default-on-plan.md` | AI 默认开启与一键关闭的阻碍清单与整改方案 | E 组依据 |
| `docs/eval-replay-runbook.md` | 评测运行手册 | 生效中 |
| `docs/attribution-queries.md` | 三张归因表 SQL 手册 | 生效中 |
| `docs/architecture/agent-capability-kernel-plan.md` | 能力内核方案（含未决项） | 方案态 |
| `docs/architecture/connector-page-plan.md` | 连接器页设计 | 已落地，留 2 项待决策 |
| `docs/architecture/ai-agent-config-domain-plan.md` | AI 配置域设计 | 已落地，留 2 项待决策 |
| `docs/architecture/agent-console-split-plan.md` | Agent 控制台拆分与运营 Agent 对话模块设计 | 已落地（v1.0.42-local-20261120） |
| `docs/superpowers/specs/2026-12-06-ops-agent-chat-design.md` | 运营 Agent 后台对话、按日会话、多通道与写操作确认设计 | 方案态（规格已确认） |
| `docs/superpowers/plans/2026-12-06-ops-agent-chat-backend-foundation-plan.md` | 运营 Agent Plan 1：工具目录、实时 Hub 与 WS 多路复用 | 方案态（工作树 `feat/ops-agent-chat` 执行完成，未合并） |
| `docs/superpowers/plans/2026-12-06-ops-agent-chat-thread-kernel-plan.md` | 运营 Agent Plan 2A：按日会话内核与 Web API | 方案态（工作树 `feat/ops-agent-chat` 执行完成，未合并） |
| `docs/superpowers/plans/2026-12-06-ops-agent-chat-readonly-agent-plan.md` | 运营 Agent Plan 2B：只读 Agent 回合 | 方案态（工作树 `feat/ops-agent-chat` 执行完成，未合并） |
| `docs/superpowers/plans/2026-12-06-ops-agent-chat-write-actions-plan.md` | 运营 Agent Plan 2C：写操作确认、免授权与审计 | 方案态（工作树 `feat/ops-agent-chat` 执行完成，未合并） |
| `docs/superpowers/plans/2026-12-06-ops-agent-chat-frontend-plan.md` | 运营 Agent Plan 3：共享聊天套件与运营页 | 方案态（工作树 `feat/ops-agent-chat` 执行完成，未合并） |
| `docs/superpowers/specs/2026-12-06-customer-agent-in-chat-design.md` | 客服 Agent 融入在线聊天：标记、诊断、会话级暂停、配置宿主与试跑 | 方案态（规格已确认） |
| `docs/superpowers/plans/2026-12-07-customer-agent-chat-plan-1-marking-and-diagnosis.md` | 客服 Agent Plan 1：来源标记与诊断 | `在树`（工作树 `feat/customer-agent-p1` 执行完成，未合并） |
| `docs/architecture/tenant-integration-assets-plan.md` | 租户级集成资产归属与迁移方案 | `在树`（实现 `106da63b`，合并 `0ff3e566`；运行镜像未部署） |
| `docs/architecture/system-notification-isolation-plan.md` | 系统通知隔离与站内通知中心方案 | `在树`（合并 `403db339`；运行镜像未部署） |
| `docs/slider-captcha-frozen-spec.md` | 滑块验证码冻结规范 | 长期冻结，禁止改动 |
| `docs/superpowers/specs/2026-12-12-agent-skill-config-unification-design.md` | 双 Agent 统一配置与 Skill 动线层设计 | `在树`（源码与产物已提交，运行镜像未部署） |
| `docs/superpowers/plans/2026-12-12-agent-skill-config-unification.md` | 七任务实施计划与验收口径 | `在树`（与设计同期执行） |
| `docs/superpowers/specs/2026-12-12-market-intel-design.md` | 市场情报与虚拟资源选品设计（关键词/店铺采集、聚类去重、机会评分、利润测算、候选与通知） | 方案态（规格待需求方确认，M1 工作树实现完成） |
| `docs/superpowers/plans/2026-12-12-market-intel-m1.md` | 市场情报 M1 九任务实施计划与验收口径 | `未开始`（工作树 `feat/market-intel` 实现与门禁完成，未合并） |

## 3. 索引：证据与复盘（只读，不再产出同类新文档）

| 文档 | 时间窗 | 用途 |
|---|---|---|
| `docs/customer-service-weekly-review-20261017.md` | 2026-10-10~17 | 首轮周度复盘 |
| `docs/customer-service-weekly-review-20261024.md` | 2026-10-17~24 | 第二轮 |
| `docs/customer-service-weekly-review-20261031.md` | 2026-10-24~31 | 第三轮 |
| `docs/customer-service-roi-optimization-20261018.md` | 2026-10-11~18 | 117 条真实消息回测，接管率 23.9%→41.0% |
| `docs/customer-service-reply-effectiveness-review-20261101.md` | 累计 | 架构、接线点、问题分类 A–I、双层打分 |
| `docs/customer-service-ai-enablement-diagnosis-20261031.md` | 累计 | 启停四闸门 + 10-08 生产快照硬证据 |
| `docs/eval-harness-validity-diagnosis-20261101.md` | 累计 | 评测失真根因 |

**周度任务此后不再新建周报文档**，只在本文件更新状态列并追加当周记录（见 §0.1）。

## 4. 归档规则

1. 一项进入 `已生效` 后，在本文件保留一行摘要与日期，详细论证留在其方案文档。
2. 方案文档被完全取代时，在 §2 标注「已归档：由 X 取代」，不删除。
3. 本文件超过 300 行时，把 `已生效` 项移入 `docs/archive/sdd-done.md`，本文件只留未完成项。

## 5. 周度记录

### 2026-11-07

**数据可得性**：本次成功只读连接生产库（`docker exec` 进 `ydisks-xianyu-helper-postgres-1`，纯 SELECT，未触发迁移）。样本库 `data/evalexport/samples-all.jsonl` 仍为 10-11 导出，本周无新导出 → 规则层用旧快照，归因分布用线上实时（降级说明）。

**离线评测（dry-run）**：70 条消息；9 条可机检期望全部未通过（均为发货渠道回避话术「以商品详情/拍下后发货消息为准」，期望 百度网盘/夸克网盘）；6 条 decision 层通过（escalation）；其余 46 条为 dry-run 不可判定（无期望或无历史 AI 回复）。9/9 失败与 SDD 判定一致（A2/A4 仍在树未生效），无新增失败、无从失败变通过。

**「在树≠已发布」复核（单独成行）**：
- A1/A4 代码已随 2026-11-01 镜像发布（`d870a64f`,build 15:37Z），但缺真实跑分 / `policy-guard` 信号，仍判 `在树`。
- A6 镜像已发布且线上 `ai_decision_log` 录得 `taken`(迄 11-07) → 升 `已发布`(且已生效)。
- E7 实为提交 `2cd7750e` 已发布，原标 `未开始` 为误判 → 修正为 `已发布`。

**状态变化**：E7 未开始→已发布；A6 在树→已发布(且 AI 默认开启整体已生效,见 §1.5)；A2 补线上证据(card-channel 75%)；A4 补证据(无 policy-guard 行)。

**归因分布（线上实时,30 天窗口）**：

| 维度 | 分布 |
|---|---|
| grounding_source | card-channel 3/4(75%)、none 1 |
| answer_source | llm 3、policy-min-price 1 |
| 决策接管 | taken 4、no-intent 14、item-sync 6；接管率≈22%(小样本) |

**真实跑分（11-07 18:52，容器网络内，`deepseek-flash`，70 条 × 1 次）**：通过率 72.9%(51/70)，内容层 70.3%(45/64)，决策层 100%(6/6)，判定失败 0，门禁通过（基线 75%、容差 5pp、下限 70%）。按标签：`delivery` 7/7、`escalation` 6/6、`bargain` 5/5、`baseline` 2/2 全通过；`compliance` 2/7、`order` 1/3、`fulfillment` 2/4、`human-correction` 12/20 为失败集中区。19 条失败构成：回避/让看详情约 10 条、合规编造 3 条（包邮 / 正品 / 退款话术）、未达「额外判定要求」4 条。→ **发货渠道回避已由模型+提示词解决**，下一准确性焦点转为合规编造。

**合规守卫落地（11-07）**：提交 `0d7b055a` 新增 `guardCompliance`，按「枚举具体项 + 明确禁令 + 唯一默认话术」改写退款禁语（`不支持退款` 等）、无依据包邮承诺、显式正版否定（`不是正版/正品`）；新增 `answer_source=policy-compliance` 保留归因粒度，engine 包全绿、vet/commentlint 通过。残留：#42 违规是裸「不是」无法安全改写、#39 发票与 #41 时效属事实缺口，均不在确定性守卫能力内。

**优先级**：A1 已转入 `已生效`；未落地项仍按 准确性 > 通用性 > 热点 > 性能。准确性内部焦点由「发货回避」转向「合规编造（`compliance` 2/7）」，已由 A4 合规守卫部分承接；B/C/D 全组仍 `未开始`（本周无对应提交）。

#### 2026-11-07 续：守卫话题门控、评测接入守卫、发布

**测量缺口先补**：`internal/evalharness` 此前从不调用 `guardDeflection`/`applyAnswerGuards`，跑分测的是模型裸输出，`policy-guard` 结构上不可能出现——A4 的收益无法被测量。提交 `80be4ee7` 新增 `engine.ApplyReplyGuardsForEval` 与 `reconstructLiveFacts`（从快照系统提示重建最小事实集），评测链路自此复用与生产同源的守卫；`report.go` 增「确定性守卫改写：N 条」表头与逐条「兜底」行。

**跑分暴露守卫净收益为负**：接入后 17 条触发，逐条对比守卫前后同一样本，改善 3 条、回归 5 条；表观 +2 条提升全部来自采样噪声（6 条无人为改写的翻转）。回归形态一致——买家问发票/赠品/格式/设备兼容/发货进度，守卫把回复追加或替换成渠道结论。根因是作用域：`deliveryAnswerConstraint` 只在「买家问到网盘或发货方式」时承诺直答，守卫却无此门控。

**修复（提交 `2cc93e09`）**：`guardDeflection` 增加买家问句话题门控，判定词与提示词作用域对齐（单独「发货」不算渠道问句，避免误吞时效/履约）；规格事实改用属性组匹配（问「多少集」可用「1-4季」，问「PDF还是视频」不得用集数事实顶替），无同属性事实时放手；合规守卫的包邮分支改为分句级（整句替换曾把「在吗」的问候整段换成运费限定）。新增 17 条边界用例 + 3 条真实回归话术用例。

**门控后跑分（11-07 23:15 起，容器网络内，`deepseek-flash`，70 条 × 1 次）**：通过率 **77.1%(54/70)**，内容层 75.0%(48/64)，决策层 100%(6/6)，判定失败 0，门禁通过。守卫仅触发 4 条（全部 `policy-compliance`，全部通过），**守卫导致的回归 0 条**。按标签：`delivery` 7/7、`fulfillment` 4/4、`escalation` 6/6、`bargain` 5/5、`link-code` 8/9、`compliance` 5/7（较守卫前 2/7 提升）；`human-correction` 11/20 仍为最大失败池，且失败集中在发票/退款/时效/地址/物流类事实缺口，非守卫能力范围。

**发布（11-08 00:08 +0800）**：镜像重建 `672a9310`，`/health` 返回 `v1.0.40-local-20261023-44-g672a9310`、`build_time 2026-11-07T16:00:03Z`（晚于提交），app-1 重建后 healthy，迁移版本 67 无新迁移，启动日志无 error/warn。A4 由 `在树` 升 `已发布`。

**仍未生效的部分（单独成行）**：`ai_generation_log` 迄 11-04 仍只有 `llm`=3、`policy-min-price`=1，`policy-guard`/`policy-compliance` 尚无线上行 → A4 **不是** `已生效`，需真实流量出现对应 `answer_source` 才能转态。

**测量口径警示**：单样本 + 非零温度下，逐条通过与失败会随机翻转（本轮 6 条无人为改写翻转），因此**不接受单次跑分的逐条差分作为守卫归因**；归因只看「该条是否被守卫改写」（`GuardSource` 非空）。

### 2026-11-14

**数据可得性**：只读连接生产库成功（`docker exec` 进 `ydisks-xianyu-helper-postgres-1`，纯 SELECT，未触发迁移）。运行镜像仍为 `672a9310`（`build_time 2026-11-07T16:00:03Z`，`/health` 已核），自 11-07 起无新部署；HEAD 的 4 个提交（含 `e7750a55 docs(sdd)`）均不在运行镜像内，但无客服 AI 代码改动。`samples-all.jsonl` 仍为 10-11 导出，本周无新导出 → 规则层用旧快照（降级说明）。

**离线评测（dry-run）**：70 条；9 条可机检期望全部未通过（均为 10-11 样本历史回避话术「以商品详情/拍下后的发货消息为准」，期望 百度/夸克网盘）；6 条 decision 通过（escalation）；其余 55 条判定失败（dry-run 无历史 AI 回复可判）。9/9 失败与 11-07 一致，**无新增失败、无从失败变通过**（样本库未更新、规则层无代码改动）。

**「在树≠已发布」复核（单独成行）**：运行镜像仍 `672a9310`（11-07 构建）。A4（提交 `2cc93e09`）随该镜像已发布，但线上迄 11-04 仍无 `policy-guard`/`policy-compliance` 行 → **仍非已生效**。A2/A5 代码随镜像在树，但覆盖率缺口与 `decide` 纯 OR 未解 → 仍 `在树`。HEAD 4 提交（连接器/前端/文档）不在运行镜像，且不影响客服 AI 项。

**状态变化**：A3 `在树`→`已发布`（11-14 只读确认 `system_settings.ai_knowledge_config` 线上含发货 FAQ 降权条目，此前因本机无库未确认）；其余项状态不变。

**归因分布（线上实时,30 天窗口）**：

| 维度 | 分布 |
|---|---|
| grounding_source | card-channel 3/4(75%)、none 1（与 11-07 同） |
| answer_source | llm 3、policy-min-price 1（仍无 policy-guard/compliance） |
| 决策接管 | taken 4、no-intent 18、item-sync 6；接管率≈14%(4/28)，近期流量全部 no-intent（gen_log 最新 11-04） |

**优先级**：未落地项仍按 准确性>通用性>热点>性能。准确性焦点：A2（9/9 失败直接根因之一，覆盖率缺口）居首，A5（多意图 OR）次之；B/C/D 全组仍 `未开始`，本周无对应提交。

### 2026-11-28

**数据可得性**：只读连接生产库成功（`docker exec` 进 `ydisks-xianyu-helper-postgres-1`，纯 SELECT，未触发迁移）。`samples-all.jsonl` 仍为 10-11 导出，本周无新导出 → 规则层用旧快照（降级说明）；归因用线上实时。运行镜像 `v1.0.45-local-20261121`（11-21 02:16 构建，`/health` ok，build_time 未注入）。

**离线评测（dry-run）**：70 条、可机检期望 9 条（rule 自检层）全部未通过，6 条 decision 通过（escalation），55 条无期望判失败。9 条失败话术仍为「以商品详情和拍下后的发货消息为准」类回避（c21a488e/a3b52197/453b03cb/db9cb9858#0#3/c2647735e58d#0#3#5/360e24dc），期望 百度网盘/夸克网盘。**与 11-14 完全一致：无新增失败、无从失败变通过**（样本库与规则层代码无改动，本周无客服 AI 代码提交）。

**「在树≠已发布」复核（单独成行）**：本次发现 T 组(4 项)、N 组(4 项) 原标 `已发布` 与实证不符。运行镜像 11-21 02:16 构建，早于 T(`106da63b` 04:32 / 合并 `0ff3e566` 16:25)与 N(`403db339` 19:22)提交；线上只读确认 `notification_events` 表不存在、`notifications/events` 与 `system-events` 路由 404、`message_notifications` 表仍在、`ops_conversations.user_id` 与 `cookies.notifications_disabled` 列缺失，F 组路由 200 正常。故 T1–T4、N1–N4 **由 `已发布` 回退为 `在树`**，8 项改判属本周最大状态变化。A4（提交 `2cc93e09`）随镜像已发布但线上无 `policy-guard` 信号，**仍非已生效**。A1/A3/A6/E/F 组状态不变。

**归因分布（线上实时）**：

| 维度 | 分布 |
|---|---|
| answer_source × grounding_source | llm×card-channel 6、policy-min-price×card-channel 2、llm×none 1（共 9 行，较 11-14 增 5 行，最新 11-21） |
| grounding_source=card-channel | 8/9 = **88.9%**（11-14 为 3/4=75%）；**仍无 policy-guard/compliance** |
| 决策 | no-intent 32、taken 9、item-sync-requested 3、item-sync-failed 3（共 47）；接管率 9/47≈19.1%；最新 11-28，流量新鲜 |

**状态变化**：T1–T4、N1–N4 `已发布`→`在树`（运行镜像未部署，见上）；A2 证据更新(card-channel 88.9%)；A4 证据更新(9 行仍无 policy-guard)；§1.5 补 11-21 镜像记录。其余不变。

**优先级（仅重排未开始/在树项，尺度 准确性>通用性>热点>性能）**：
1. 准确性：A2（`在树`，覆盖率缺口 27/21） > A5（`在树`，`decide` 纯 OR 未修） > A4（`已发布`待生效，不再论证）。
2. 通用性：B1 > B2 > B3 > B4（全 `未开始`）；本周新增 T/N 八项 `在树` 属部署滞后，按通用性插入 B 组之后统一排期。
3. 热点 C1–C3、性能 D1–D2 全 `未开始`，顺序不变。

### 2026-11-29 深度复核（未完成项是否真有必要推进）

**方法**：不只读代码，直接用生产库只读数据（`item_info`/`cards`/`automation_rules`/`ai_decision_log`/`ai_generation_log`/`system_settings`）核对每条未完成项的原始假设。结论：**6 条假设已被数据推翻，2 条被低估，1 条漏登记**。

| 项 | 原假设 | 实测 | 结论 |
|---|---|---|---|
| A2 | 27 商品仅 21 映射，覆盖率缺口 | 在售 16；12 个数字商品全绑卡券；4 个未绑定全是实物（走 `postInfo`，不需 `card-channel`） | 假设过时 → **已生效** |
| D1 | 描述注入平台原始 JSON | `f684778b`(10-18) 已实现 `sanitizeItemDescription`，早于运行镜像 | **已发布**（非未开始） |
| C1 | 5 条砍价样本 2 条失败 | 该数是 10-11 基线；11-07 真实跑分 bargain 5/5 | **已生效** |
| C2 | 目录/库存前后矛盾 | 11-07 catalog 3/4，唯一失败是「编造 34 集」，属规格事实缺口非库存口径 | 假设不再复现，需重采样 |
| O9/O10 | 需生产库确认 | `%review%` 0 行；`ai_reply_settings` 2 行均 `ai_enabled=1`，无 0 值行 | **双项闭环** |
| A5 | 多意图 OR 造成损失 | 60 样本双命中 0 条；线上 47 条仅 1 条多命中且正常接管 | 无损失证据 → 降级 |

**被低估的两项（原定性偏轻）**：

1. **B3 实为「商品同步根本没有调度」**，不只是缺告警。`SyncAll` 仅手动 API + MCP 两入口，`time.NewTicker` 无 items 相关；`item_info`/`cards` 最后更新均停在 11-01，已 28 天。AI 报价读的是 28 天前的标价，`minimumAllowedPrice` 随之失真——这是准确性问题，不只是可用性。
2. **B4 不导出 → 回归线已冻结**。dry-run 重放样本历史回复，样本停在 10-11，那 9 条回复本身就是回避话术，**永远不可能通过**。每个周报都在重复「9/9 失败」，它已不含任何代码变化信息。这条是其余所有评测结论的前置。

**漏登记一项（新增 A7）**：线上 `ai_scope_config` 与代码基线**方向相反**——缺 `inquiry`（代码 allowAI=true），却把 `spec`/`usage` 打开（代码为 false，因无事实源）。实证：33 条 no-intent 中「那一共多少钱」「星空物语多钱？」判 chitchat，询价直接丢；而 `spec` 打开正好对应 11-07「编造 34 集」失败。**仅改配置、零代码**，是当前投入产出比最高的一项。

**真正必要且紧迫的顺序（重排后）**：
1. **A7**（准确性，零代码，立即做）：补 `inquiry` 意图，收敛 `spec`/`usage`。
2. **B3**（准确性，需代码）：补商品定时同步；否则 AI 用陈旧价格报价。
3. **B4**（测量前置，低成本）：恢复样本导出，否则后续评测全部无效。
4. **C3**（准确性，零代码）：补「发票」「时效」两条 FAQ。
5. **B1**（通用性）：漂移已实际发生，检测机制从「预防」变「止损」。
6. **B2**（通用性）：按实测流量重定阈值（均值 1.7 条/天，非 2 小时断流）。
7. 其余不再投入：A5（无损失证据）、C1/C2/D1（已闭环或已发布）、D2（无数据）。

### 2026-12-06

**数据可得性**：只读连生产库成功（`docker exec` 进 `ydisks-xianyu-helper-postgres-1`，纯 SELECT，未触发迁移）。运行镜像仍 `v1.0.45-local-20261121`（11-21 02:16 构建，`/health` ok、build_time `unknown`），自 11-28 无新部署。`samples-all.jsonl` 仍 10-11 导出（60 行），本周无新导出 → 规则层用旧快照（降级说明）。

**状态变化**：**无**。全部 40 项状态与 11-29 一致。仅 4 处判定依据更新（见下）。

**「在树≠已发布」复核（单独成行）**：运行镜像仍 11-21 构建，早于 T 组(04:32 起)与 N 组(19:20 起)提交 → T1–T4、N1–N4 **维持 `在树`**。线上只读再次确认 `notification_events` 表不存在、`message_notifications` 仍在、`cookies.notifications_disabled` 与 `ops_conversations.user_id` 列缺失、`notifications/events` 返回 404；F1 路由 `agent/ops/conversations` 需鉴权（401，非 404）→ 维持 `已发布`。A4 提交 `2cc93e09` 随镜像已发布但线上仍无 `policy-guard` 信号 → **仍非已生效**。

**离线评测（dry-run）**：70 条；可机检期望 9 条全部未通过，话术仍为「以商品详情和拍下后的发货消息为准」类回避（c21a488e/a3b52197/453b03cb/db9cb9858#0#3/c2647735e58d#0#3#5/360e24dc，期望 百度/夸克网盘）；6 条 decision 通过（escalation）；55 条无期望判失败。**与 11-28 完全一致：无新增失败、无从失败变通过**（样本库与规则层代码无改动）。9 条为冻结指标，非当前缺陷。

**归因分布（线上只读）**：

| 维度 | 分布 |
|---|---|
| answer_source × grounding_source | llm×card-channel 5、policy-min-price×card-channel 1（共 6 行，11-15~11-29；行数下降为 30 天保留清理，非质量变化） |
| grounding_source=card-channel | 6/6 = 100%；**仍无 policy-guard/compliance** → A4 维持已发布非已生效 |
| 决策 | no-intent 32、taken 6、item-sync-requested 1、item-sync-failed 1（共 40，11-05~11-30）；接管率 6/40=15%；最新 11-30，距今 6 天 |

**新增证据**：① B3「数据陈旧 28 天」假设被证伪——`item_info` 24 行中 17 行 updated_at=2026-12-05，仅 7 行为 10 月旧数据；但 `SyncAll` 仍无定时调度（`time.NewTicker` 仅见 batch recovery），紧迫性下调。② A7 线上 `ai_scope_config` 10 意图仍无 `inquiry`、`spec`/`usage` 仍 `ai:true`，配置未变。③ A2 商品绑定与 A3 FAQ 降权条目复核在位。

**优先级（仅重排未开始/在树项，尺度 准确性>通用性>热点>性能）**：
1. 准确性：A7（零代码、配置方向反了，最高 ROI）> B3（无定时调度，已从「数据陈旧」降级）> A2/A4（已生效/已发布，不再论证）。
2. 通用性：B4（样本冻结，是其余评测结论的前置）> B1（漂移已发生）> B2（阈值需按实测重定）；T/N 八项 `在树` 属部署滞后，排在 B 组之后统一排期。
3. 热点 C1–C3、性能 D1–D2 顺序不变；A5 无损失证据维持降级。

#### 2026-12-06 补：A8 WS 静默断链（新增 P0）

**发现（已按 UTC 校准）**：账号 213683525 的 WS 帧自 **12-01 18:24（北京）**停止，直到 **12-05 23:43** 才因 MTOP 检测到 `FAIL_SYS_SESSION_EXPIRED` 触发即时续期后恢复，**静默 4 天 5 小时**；12-02~12-04 该账号无任何日志（无重连尝试），说明主循环已退出而非单次读阻塞。期间买家 12-05 22:26 问「在吗」只得到闲鱼官方自动回复、22:27「拍了没发」无响应，卖家 23:41 人工补回；23:44 一次性补入 11-30 起的积压消息。出站正常（12-06 00:17 催评发送 `code:200`），即「能发不能收」。

**根因（已修）**：`internal/xianyu/ws/client.go` 的 `readPump` 直接用连接级 `readCtx` 调 `ws.Read`，无读超时、无 ping/pong；TCP 半开时 `Read` 永久阻塞，`readDone` 不关闭，上层既收不到消息也不重连。`lastMsgReceived` 只写不读（`account_transport.go:122`），看门狗未接线。

**修复**：提交 `0e9a5fd6`（合并 `87743e9c`），单帧读取加 90 秒空闲上限（平台心跳 15 秒、服务端逐次回帧，可容忍 6 个丢失周期），到期由 `coder/websocket` 关闭连接并走既有重连分支；新增 `TestReceiveLoop_SilentConnectionTimesOut`。本机门禁 `go vet` / `commentlint` / `go test ./internal/xianyu/... ./internal/engine/` 全通过。

**如实说明（未闭环，且本项并非该事故的根因）**：断流期间该账号**无任何心跳或重连日志**，12-02~12-04 完全静默——这不是读阻塞，而是凭证失效后账号主循环已退出、且无告警（`通知事件未找到已启用渠道` 反复出现）。A8 修的是一类**尚未被观测到**的静默阻塞风险，**不能宣称修复了 12-01 事故**；真正的缺口是「会话失效后自动恢复 + 告警」，应单列后续项。

**首次部署 T 组即崩溃（同日发现并修复）**：重建镜像后 `app-1` 进入重启循环，错误为 `00069_tenant_integration_assets.sql` 执行失败：`column "enabled" is of type integer but expression is of type boolean`。根因是 T 组迁移把 `notification_channels.enabled`、`users.is_admin` 当作布尔列与 `FALSE`/`TRUE` 比较，而两者自 `00001_init.sql` 起就是 `INTEGER`；`cookies.notifications_disabled` 在 PG 侧也被建成 `BOOLEAN`，与 Go 侧 `boolToInt` 写入、`COALESCE(...,0)` 读取冲突。SQLite 宽容地把 `FALSE` 当 0，所以本机测试全绿、直到真实 PG 才暴露——**这正是「在树≠可发布」的实证：代码合入 4 周，第一次部署就无法启动**。

**修复**：提交 `446b63ea`（合并 `0a80e281`）统一为整数布尔：迁移改 `0`/`1` 比较并把 `notifications_disabled` 定为 `INTEGER`，删除 `notifications.go` 两处方言分支。在 compose 网络内用一次性容器对真实 PostgreSQL 跑 `TestMultiDB_*` 全通过（`TestMultiDB_CookieCredentialScope`、`TestMultiDB_Notifications` 修复前均失败）。**发布中止记录**：首次构建镜像 `v1.0.46-local-20261206-985-g87743e9c` 部署失败，已回滚 `rollback-20261206-0050`（`v1.0.45-local-20261121`）恢复服务，再修后重建。

**二次崩溃与最终发布**：迁移 69/70 落库后，启动期数据迁移仍在 PG 上失败：`operator does not exist: integer = boolean`（`SQLSTATE 42883`）。同源问题——`is_admin`/`is_active` 实为 `INTEGER`，代码却按方言改用 `TRUE` 比较。提交 `dad8b818`（合并 `2bccd77a`）删除 `integration_scope_migration.go` 与 `qqbot_adapter.go` 两处方言分支，统一整数比较。最终镜像 `v1.0.46-local-20261206-989-g2bccd77a`（`build_time 2026-12-05T17:08:13Z`）部署成功：`/health` ok，schema 70，启动无 ERROR，两账号 WS 握手 + token 正常、心跳每 15 秒回 `code:200`、入站帧恢复。

**T/N 组状态转 `已发布`（12-06）**：部署后只读确认 `message_notifications` 已删除、`notification_events` 已创建、`notification_channels.user_id`、`cookies.notifications_disabled`、`ops_conversations.user_id` 三列存在；三个新路由全部由 404 变为 401（需鉴权）。**注意**：线上 `notification_channels` 为 0 行，N4 的渠道隔离逻辑无真实数据可验。

**纠正一处取证错误（时区）**：`ws_messages.created_at` 存的是 **UTC**，此前按北京时间解读导致「断流 7 小时」的错误表述。按 UTC+8 重算：账号 213683525 的 WS 帧自 **12-01 18:24** 停止、**12-05 23:43** 恢复，静默 **4 天 5 小时**；12-02~12-04 该账号零日志、零重连尝试。这说明该事故不是读阻塞，而是会话失效后主循环退出 + 无告警（`notification_channels` 0 行导致告警无处投递）。**A8 不修复该事故**，对应风险登记为 A9。
