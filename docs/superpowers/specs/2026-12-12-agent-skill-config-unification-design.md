# 双 Agent 统一配置与 Skill 动线层设计（2026-12-12）

## 意图与动因

用户要客服 Agent 与运营 Agent 在已共享内核之上进一步统一：一是统一 Agent 配置与知识事实源，二是新增供内部 Agent 使用的 Skill 动线体系。用户明确以下口径：

- **Skill 指内部 Agent 用的动线**，不是 `docs/skills/xianyu-obs-skill`（那是给外部 AI 看的 MCP 接入手册）。
- **改价能力要接入客服 Agent**，但受配置控制权限；用户确认"改价约束没有问题"，即采用既有口径：账号 `advanced` 档 + 货品档案底价策略 > 账号级折扣上限 + 生成后价格守卫，不新造权限模型。
- 客服能力需继续扩展，不止售前，也含售后。
- 用户不预设优先级，要求从架构层面系统规划；在方案 A（声明式 Skill 注册表）与方案 B（确定性工作流引擎）中**选定 A**。

## 目标

1. **消除知识的双事实源**：客服注入链路里的 `ai_knowledge_config`（FAQ/catalog JSON）与 `knowledge_entries`（表，三级作用域 + RRF 检索）收敛为单一事实源 `knowledge_entries`，旧键降为兼容投影并最终移除。
2. **建立 Skill 动线层**：把当前硬编码在提示词与白名单里的"运营动线"和"客服处置流程"抽成声明式 Skill 注册表，供两类 Agent Loop 加载。
3. **定义统一配置加载接口**：三类配置（知识事实 / 边界与策略 / Agent 运行配置）按归属分层，接口统一、存储不合并。
4. **补齐客服改价与售后能力**：以 capability 能力 + 档位放行方式接入，复用既有价格守卫与货品档案底价策略。

## 非目标

- 不新增第三个 Agent 消费方，不改外部 Harness 的 MCP 契约。
- 不把 `ai_scope_config`（意图路由）与 `ai_policy_config`（兜底话术）并入知识库——它们不是事实，见 §约束。
- 不实现确定性工作流引擎（方案 B）；本设计只做声明式 Skill。
- 不改变 `capability.Evaluate` 的唯一策略入口地位，不在 Skill 层复制权限判断。
- 不改五级短路链、准入层、滑块验证码冻结项、平台协议与登录。

## 反目标（即使技术通过也算失败）

- Skill 层直接调用应用层用例或触碰数据库——那会让"是否允许"的职责从 capability 漏出，重演权限判断分散。
- 两套知识源继续同时注入 systemPrompt 且无仲裁——`engine/ai.go:178-183` 当前就是这个状态，会让运营维护的口径与旧 FAQ 相互覆盖。
- 把个案承诺（价格特例、订单号、人名）写进知识条目或 Skill 模板，导致对所有买家复述。
- 用 Skill 绕过账号作用域：`scope=account` 的能力必须由 Principal 锁定 cookie_id，模型入参不参与归属判定。

## 约束

- **架构门禁**：`internal/capability` 是能力与访问策略的唯一实现点；消费方先取放行决策再执行用例；`internal/agent.Loop` 是唯一回合循环；依赖方向 app → features → shared，语义色只在 `shared/ui/tokens.ts`。改前端源码后跑 `go run ./tools/architecturecheck` 并 `npm run build` 重建 `internal/webui/static`，单开 `build(webui)` 提交。
- **注释门禁**：新增或修改的声明都要中文语义注释，覆盖参数、字段与返回值。
- **数据库门禁**：双方言迁移编号与最终 schema 一致；布尔列 `INTEGER` + `boolToInt`，迁移里禁止 `TRUE`/`FALSE`；核心链路文件改动后语句覆盖率回到 100%，新增代码与测试同批；连生产库只用 `db.OpenReadOnly`。
- **API 门禁**：`api/openapi.yaml` 唯一契约源 → `npm run api:generate --prefix frontend` → `make api-check`；新 DTO 具名，禁止匿名结构体与 map 契约。
- **工作区**：实施在 `.worktree/<任务名>` 内，主工作区保持部署工作区；一任务一提交，中文首行类型+简述。
- **默认门禁**：`make check`；核心链路回归显式列出包清单；涉及页面渲染走 `scripts/compose-functional.sh` 的 Web UI 冒烟，跑前确认项目名非生产。

## 现状事实（代码核查）

### 已共享的部分

- `internal/agent/loop.go`：`Loop.Run` 是客服与运营共用的工具回合循环，只编排不判定，`availableTools` 由 `ToolSource.Schemas` 决定。
- `internal/capability/`：`Evaluate(catalog, Request{Principal, Capability, Confirmed})` 唯一策略入口，`ResolveAccountScope` 做账号断言；`Preset` 三档 readonly/standard/advanced（`preset.go:11-19`），写能力仅 advanced 放行。
- `internal/toolkit/defs.go`：`ToolDef{Name, Description, Destructive, Risk, Args, Handler}` 是协议无关的工具声明，`ArgSpec` 支持 string/boolean/integer/number/array/object 与 `ItemType`/`ItemSchema`。MCP 与运营 Agent 共用同一份定义。
- `capability/tool_tiers.go`：139 个 MCP 工具的暴露档位表（core/publish/optional/restricted），是传输层可见性过滤，不参与业务求值。
- `capability/catalog_platform.go`：`PlatformCatalog()` 已登记 `order_list/get`、`item_list/get`（客服只读）、`ops_sales_snapshot`、`ops_health_snapshot`、`ops_chat_digest` 与 4 个规则能力；规则写能力 `RiskWrite` 由运营 Web 确认后放行。

### 两个"隐式 Skill"

- 运营侧：`internal/composition/runtime/ops_agent_runner.go` 的 `opsSystemPrompt`（一段流程文本）+ `opsReadToolNames`（25 个只读工具名，第 30-40 行）+ `newOpsTurnToolSource`（写工具只以 `propose_` 前缀出现，第 323-346 行）。三者拼起来就是一个未登记、不可复用的 skill。
- 客服侧：`internal/engine/ai.go` 的 `buildSystemPrompt` + `internal/agent/tools.go` 的 `schemas`（4 个只读能力）+ 三层配置。这是另一个隐式 skill。
- 结论：本设计不是从零造 Skill，而是把这两份硬编码抽成注册表中的条目。

### 知识的双事实源（必须先解决）

- `ai_knowledge_config`（`engine/ai_scope.go:24`）：FAQ + 手工 catalog 的 JSON，`loadKnowledge` 读取，`buildKnowledgeContext` 拼装，`ai.go:173-181` 注入。
- `knowledge_entries`（迁移 00080）：`scope ∈ {global, account, product}`、`kind ∈ {policy, answer, sop, method}`、`source ∈ {human, agent_proposed}`；`engine/knowledge_fusion.go` 的 `loadKnowledgeHits` 按作用域取候选（global + account/cookie_id + product/档案 id），关键词双字切分与向量 KNN 用 RRF 融合，`ai.go:183` 追加注入。
- `ai.go:182-183` 的注释写"知识条目排在确定事实之后"，但两条注入之间没有任何冲突仲裁：同一问题若 FAQ 与知识条目都有答案，两段同时进 prompt，先后即优先级，且 FAQ 先于知识条目，与 `knowledgeEntryInstruction` 声明的"优先于店铺通用说明"存在张力。

### 配置载体盘点

| 层 | 键/表 | 归属 | 性质 |
|---|---|---|---|
| 知识事实 | `knowledge_entries`、`ai_knowledge_config` | 用户（global/account/product） | 事实，可检索 |
| 边界 | `ai_scope_config` | 全局 system_settings | 路由规则：哪些意图允许接管 |
| 策略 | `ai_policy_config` | 全局 system_settings | 兜底话术：最低价/拒绝报价 |
| 账号运行 | `ai_reply_settings.agent_enabled/agent_preset` | 账号 cookie_id | 是否跑 Agent、跑到哪一档 |
| 租户运行 | `user_settings` 的 `agent.support.*` | 用户 | 默认档位与开关 |
| 通道运行 | `user_settings` 的 `qqbot.*` | 用户 | 运营 Agent 开关与白名单 |

### 改价的事实基础

- `engine/ai.go:696` 的 `minimumAllowedPrice(price, pct, amount, allowDiscount, policy)` = `max(标价×(1−pct/100), 标价−amount)`，向上取整到分；`pct`/`amount`/`allowDiscount` 任一非正即返回标价。
- `unsafeOfferedPrice` 仅严格小于下限时拦截，等于下限放行（已知行为，不改）；`ai_generation_log.answer_source/guarded` 可证是否 LLM 生成与是否被守卫改写。
- 货品档案 `product_profiles.min_price_mode/value`（默认 `percent`/`20`）已落地并测试（`db/product_profiles.go`、`product_profiles_test.go`）；策略优先级档案 > 账号，见 2026-12-10 设计 §设计者决定第 2 条。
- 账号级 `max_discount_percent` / `max_discount_amount` / `max_bargain_rounds` 在 `ai_reply_settings`；砍价轮数上限 `withinBargainLimit` 独立保留，不因档案策略绕过。

## 方案对比

| 方案 | 做法 | 优 | 缺 |
|---|---|---|---|
| **A（选定）** | 声明式 Skill 注册表：`{流程提示词, 能力白名单, 知识作用域, 确认策略, 预算}`；模型仍在 Skill 内编排工具 | 现有两个隐式 Skill 直接成为前两条记录，改造量最小；同时承载运营多步骤动线与客服单轮插调用 | 可靠性依赖模型，同一动线每次路径可能不同 |
| B | 确定性工作流引擎：Skill 是代码定义的有向步骤图，模型只填参数 | 铺货架、卡密补货这类固定动线可审计、可重放 | 客服开放式对话不适配；每个动线要写流程代码；与现有 propose_ 确认状态机功能重叠 |
| C | Skill = capability 分组标签 | 最小改动 | 装不下流程描述、知识作用域与确认策略差异，等于没解决"动线"问题 |

选 A。决定性理由：两份隐式 Skill 已是事实上的声明式结构（提示词 + 白名单 + 确认），抽出为注册表是归拢而非重写；B 的高频固定动线收益可在 A 之上局部叠加，不必作为整体架构。

## 实施分解

### 阶段 1：知识事实源收敛（先做，Skill 要引用知识）

1. **统一知识读取接口**：新建 `internal/knowledge` 的读取端口（若已有 `VectorStore` 则复用其所在包），定义"按当前账号与货品档案取有效知识条目"的单一方法；返回值带 `scope`、`kind`、`source` 与命中依据。
2. **FAQ 迁入 `knowledge_entries`**：把 `ai_knowledge_config.faq` 的每条目映射成 `kind=answer`、`scope=global`、`source=human` 的条目，迁移脚本双方言一致、可在已有数据上重复执行（按标题+正文去重）。catalog 手工清单保留为 `kind=policy` 条目或随旧键一同退场，由实施者按线上实际内容决定。
3. **注入链路改为单源**：`engine/ai.go` 移除 `loadKnowledge` 的注入段，`buildKnowledgeContext` 的内部逻辑平移到知识条目的拼装函数；保留话题门控与"确定事实段在前"的既有顺序约定（`TestBuildKnowledgeContextDeliveryHintPrecedesFAQ` 的等价断言改挂到新函数）。
4. **兼容投影（一个发行版）**：`ai_knowledge_config` 仍可读，读取时经投影层转成知识条目参与融合，不再单独注入；写入口给废弃提示。下一版删除该键与投影代码。
5. **测试**：单源注入的顺序与门控、投影兼容、重复迁移幂等、双方言读回。

### 阶段 2：Skill 注册表与运行时

6. **领域模型**（新包 `internal/skill` 或并入 `internal/capability`，由实施者按包边界判定）：
   - `Skill{Name, Description, Procedure, Capabilities []string, KnowledgeScope, ConfirmPolicy, Budget}`。
   - `Procedure` 是中文流程提示词，不是代码；`Capabilities` 引用 capability 目录中的能力名，未登记的能力在装配期校验拒绝。
   - `ConfirmPolicy ∈ {none, propose, async-confirm}`：客服 read 类为 `none`；运营写类沿用 `propose_`；不可逆写类保留 `async-confirm` 扩展位（本期不实现状态机）。
7. **注册表**：`PlatformSkills()` 返回两条初始记录——`support.standard`（售前咨询 + 订单查询）、`ops.daily`（销量/健康/会话快照 + 规则预览）。声明非法或引用未登记能力时装配失败，不静默跳过。
8. **渐进式披露装配**：
   - 在 `capability/catalog_platform.go` 登记 `CapSkillLoad`（`Risk=read`, `Scope=global`），`toolkit` 侧实现 `skill_load` 工具，入参只有 `skill_name`，返回指定 Skill 的 L2 `Procedure` 正文；未登记或不可见的名字返回明确错误。
   - 组合层装配提示词时生成 L1 摘要段（技能名 + 一句话用途 + "需要时先调用 skill_load"指令），注入客服与运营两处 system 提示词；摘要不含步骤。
   - `opsAgentRunner` 的 `opsToolSource` 与客服 `Tools` 均注册 `skill_load`，两类 Agent 不需要新的工具循环逻辑，沿用 `agent.Loop` 现有多轮预算。
   - 工具加载的 Skill 正文只影响本回合上下文，不持久化、不跨会话继承；下一回合需要时重新加载。
9. **权限不复制**：Skill 只声明能力名，放行仍走 `capability.Evaluate`；`opsToolSource` 的只读断言（`def.Risk != RiskRead` 拒绝）与客服 `Tools.Call` 的作用域断言保持不动。`skill_load` 只返回文本，不授予能力——正文里列出的能力若被档位拒绝，调用时仍会被 `Evaluate` 拦下。
9a. **测试**：L1 摘要只含用途不含步骤、`skill_load` 命中/未命中/不可见三种返回、加载后能力仍受档位约束、正文不跨回合残留。

### 阶段 3：客服改价与售后能力

10. **能力登记**：在 `capability/catalog_platform.go` 新增 `CapQuote`、`CapAdjustPrice`（或按实施粒度合并为一个报价能力），`Risk` 分别为 `quote` / `write`，`Scope=account`，`MinPreset` 分别为 `standard` / `advanced`。
11. **工具声明与执行**：`internal/agent/tools.go` 的 `schemas` 与 `dispatch` 同步登记；改价执行必须复用 `minimumAllowedPrice` 与 `unsafeOfferedPrice`，价格来源优先货品档案策略、回落账号级折扣上限；砍价轮数独立校验。
12. **Skill 扩展**：`support.aftersales` 覆盖查订单 → 判售后 → 报价/改价 → 发货状态同步；`support.bargain` 覆盖询价与议价。两条 Skill 引用新增能力，档位不足时能力不下发，Skill 不降级放行。
13. **测试**：档位放行矩阵、等于下限放行/低于下限拦截、档案 > 账号策略优先级、超轮次禁止降价。

### 阶段 4：运营动线迁移

14. 把用户列出的六类动线逐个转成 Skill：查销量做预测、铺货架、维护卡密、维护发货模板、维护自动化发货规则、优化客服 Agent。每条 Skill 只列已登记能力；能力缺失时先补 capability 与工具，不得在 Skill 内直接调用应用层。
15. 删除 `opsReadToolNames` 与 `opsSystemPrompt` 的硬编码，运营侧只保留 Skill 名到加载接口的映射。
16. 写操作继续走 `propose_` 提议与人工确认；异步确认状态机本期不实现（沿用 2026-12-10 设计的推迟理由）。

### 阶段 5：配置入口归拢（纯前端，最后）

17. Agent 中心统一呈现三类配置：知识事实（跳转知识库管理页）、边界与策略（保留 AI 设置页原位置）、Agent 运行配置（客服档位与开关、运营通道开关）。
18. 依赖状态读取沿用 `commitIfLatest` 与 `AbortController`；数据未到达显示"读取中"，不闪"未配置"。
19. 同步 `routes.ts` / `pageEntries.ts` / `AuthenticatedShell` 导航与 chunk 预算；跑 Web UI 冒烟并核对新增页面落点断言。

## Builder 审查后的补充决定

独立评审者提出三个会改变计划的问题，逐项处置如下。第 1 项需用户拍板，其余由代码事实或本设计定调。

### 1. 改价链路与既有结构化报价机制的关系（设计定调，非新建并行链路）

代码核查发现改价并非空白：`engine/reply.go` 的 `AIPriceQuoteProposal`（以分为单位的单件报价，回复发送成功后绑定会话，有效期 30 分钟）+ `[[AUTO_PRICE:金额]]` 标记 + `applyAnswerGuards` 价格校验 + `AutoAdjustPriceEnabled`（AI 有效报价是否自动应用到买家新拍订单）已构成完整链路，自动化侧 `adjust_price_action` 执行真实改价，并有充分测试。

因此阶段 3 的定性修正为：**接入是把这条既有链路纳入 capability 能力面并受档位控制，不是新建第二条改价链路。**

- `CapAdjustPrice` 的能力实现复用 `extractExecutableOffer` / `minimumAllowedPrice` / `unsafeOfferedPrice`，产出 `AIPriceQuoteProposal`，由既有 `applyAnswerGuards` 与自动化执行链落地；工具本身不直接改订单价格。
- 单一事实源是生成后价格守卫：无论模型以标记还是工具参数给出报价，都走同一套下限校验与报价绑定，不存在"工具报价 vs 正文报价"的双轨仲裁。
- `AutoAdjustPriceEnabled` 与 `agent_preset=advanced` 是**两个独立且都要满足**的开关：前者控制"是否把有效报价应用到新拍订单"（资金动作的总闸，账号显式开启），后者控制"客服 Agent 能否获得报价/改价能力"（能力面门禁）。不以档位取代总闸。
- `Risk=quote` 的能力（如询价后报出价格）在 `standard` 档可用，但同样受价格守卫；`Risk=write` 的自动改价应用到订单仍由 `AutoAdjustPriceEnabled` 与自动化链控制。

### 2. Skill 的运行时选择方式（用户拍板：渐进式披露）

评审指出：一条消息如何选 Skill，决定注册表是运行时装配还是静态字典。用户拍板**按 Agent Skills 规范走渐进式披露**，不采用按意图映射或全部加载。三级结构：

| 级别 | 内容 | 何时进入上下文 | 载体 |
|---|---|---|---|
| L1 元数据 | `Skill{Name, Description, Capabilities 摘要}` | 常驻 system prompt，注册了多少就列多少（仅摘要） | Skill 注册表 |
| L2 正文 | `Procedure` 完整流程说明 + 注意事项 | 模型判断当前请求命中该 Skill 时，通过工具按需加载 | 新增只读能力 `skill_load` |
| L3 资源 | Skill 引用的知识条目、工具结果 | 执行流程时再按需查，不随 L2 一起注入 | 既有 knowledge 读取端口 + capability 工具 |

运行时机制：

1. `capability/catalog_platform.go` 登记只读能力 `CapSkillLoad`（`Risk=read`, `Scope=global`），两类 Agent 的工具源都暴露它；工具入参只有 `skill_name`，返回值是该 Skill 的 L2 正文。
2. L1 摘要在组合层装配提示词时生成，明确告诉模型"需要执行某类动线时先调用 `skill_load` 获取完整流程"；摘要只含技能名与一句话用途，不含步骤。
3. `skill_load` 未登记或不属于当前 Principal 可见范围时返回明确错误，不返回空正文，让模型可纠正。
4. Skill 正文加载后成为本回合的上下文，模型按其步骤调用已有 capability 工具；`agent.Loop` 的多轮预算保持不变，加载动作计入工具调用次数。
5. L1/L2 的裁剪按主体现有规则：客服按 `agent_preset` 与账号启用状态，运营按现有 `opsReadToolNames` 的等价集合（迁移后由 Skill 的 `Capabilities` 声明决定）。

为什么不用另两种：按意图映射会把全局路由规则（`ai_scope_config`）与可配置动线耦合，改意图即改动线；模型自选需要额外一轮且可能选错。渐进式披露把"有哪些能力"常驻、"怎么做"按需，token 成本与提示词结构都可控，且是用户指定的规范路径。

### 3. Procedure 注入位置与统一配置接口（设计定调）

- `Procedure` 段在**组合层装配 Loop 时注入**，不进 engine：`dependency-rules.md:200` 明确 `agent -> engine`、engine 不反向依赖 agent。现有 `opsSystemPrompt` 已在组合层（`ops_agent_runner.go:234`）生成，客服侧 `buildSystemPrompt` 在 engine 内生成但只接受参数；Skill 的 Procedure 作为新参数传入，不在 engine 内查注册表。
- 排序沿用 `ai.go:160-189` 的既有约定：确定事实段 → FAQ/知识 → 知识条目 → Skill Procedure → 各回答约束 → 策略兜底。Procedure 不覆盖确定事实，见反目标第 3 条。
- 统一配置加载接口的签名与归属由实施者按三类配置分别定义（知识走知识读取端口、边界与策略走 `Settings.Get`、运行配置走既有 `agentadmin` / `SessionResolver`），本设计只要求"Skill 运行时不感知存储位置"，不新建包罗万象的配置门面——那会违反 AGENTS.md §1.1 的"禁止万能仓储接口"。

## 设计者决定

1. **统一接口、不统一存储**：知识事实、边界策略、运行配置三类归属不同（AGENTS.md §1.5），合并成一张表会让"谁的答案唯一"失效。Skill 只通过加载接口消费三类配置，不关心其存储位置。
2. **知识收敛方向**：`knowledge_entries` 胜出。它已有三级作用域、RRF 检索、source 溯源与 `propose_knowledge_entry` 提议写入，是更完整的事实模型；`ai_knowledge_config` 的 FAQ 是更早的关键词方案。反向合并（把 entries 塞回 JSON）会丢失检索与溯源。
3. **Skill 与 capability 的职责边界**：Skill 描述"先做什么、后做什么、用哪些能力、以什么知识为据"，capability 回答"是否允许、需要何种确认"。Skill 不持有 `Evaluate` 的副本，也不执行用例。
4. **改价约束（用户确认）**：账号 `advanced` 档 + 货品档案底价策略 > 账号级折扣上限 + 生成后守卫；等于下限放行是既有语义，不改。`custom_prompts` 里让利的自然语言描述仍受价格守卫收口。
5. **健康检查与销量能力已登记**：`ops_sales_snapshot` / `ops_health_snapshot` 已在 `PlatformCatalog`，运营动线可直接复用，不重复造工具。
6. **方案 A 的可靠性代价被接受**：同一动线每次路径可能不同；本设计不做执行轨迹的确定性重放。若未来某条动线出现反复偏差，按"局部升级为确定性流程"处理，不改变整体架构。

## 提交边界建议

1. `feat(knowledge): 知识事实源收敛与 FAQ 迁移投影`——统一读取接口、迁移、注入链路单源化、兼容投影与测试。
2. `feat(agent): Skill 声明式注册表与加载接口`——领域模型、注册表、Loop 装配点、两条初始 Skill。
3. `feat(capability): 改价能力登记与档位放行`——能力声明、工具、价格守卫复用、聚焦测试。
4. `feat(agent): 客服售后与议价 Skill`——流程和能力引用、档位测试。
5. `refactor(ops-agent): 运营动线迁入 Skill 注册表`——六类动线、删除硬编码白名单。
6. `feat(webui): Agent 中心配置归拢`——页面与依赖状态、路由三清单、API 契约。
7. `build(webui): 重建前端嵌入产物`——含 chunk 预算校准。
8. `test(e2e): 同步新增页面落点断言`——冒烟断言更新。

## 留给实施者

- `internal/skill` 独立成包还是并入 `internal/capability`：按 `architecturecheck` 的包依赖规则判定，以不产生新违规为准；本设计不预设。
- FAQ 迁移的具体映射与去重键：按线上 `ai_knowledge_config` 实际内容决定，原则是迁移后 FAQ 回答行为不变。
- Skill 的 `Procedure` 文案是否支持账号级覆盖：本设计只定义平台级 Skill，租户自定义留待后续；实施时不要把文案塞进 `user_settings`，会重新制造配置分裂。
- 六类运营动线的能力缺口：实施前逐条核对 `PlatformCatalog` 与 139 个 MCP 工具，缺哪个补哪个，不允许在 Skill 内绕过 capability 直连应用层。
- 异步确认状态机与每会话转人工按钮：沿用既有推迟结论，不含在本设计。
