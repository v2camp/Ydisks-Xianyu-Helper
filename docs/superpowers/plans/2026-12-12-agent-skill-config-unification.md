# 双 Agent 统一配置与 Skill 动线层实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 把客服与运营 Agent 的知识来源收敛为单一事实源，新增声明式 Skill 动线层与渐进式披露，并接入客服改价/售后能力。

**Architecture:** 五个阶段按依赖顺序推进：知识事实源收敛 → Skill 注册表与 `skill_load` 能力 → 客服改价/售后能力 → 运营动线迁移 → 前端 Agent 中心配置归拢。每阶段单独产出可测试、可编译的增量；`capability.Evaluate` 保持唯一策略入口，Skill 只声明与加载、不判权限、不执行用例。

**Tech Stack:** Go 1.26 · React + Vite · SQLite/PostgreSQL 双方言 · OpenAI-compatible chat/completions + function calling

**Spec:** `docs/superpowers/specs/2026-12-12-agent-skill-config-unification-design.md`

## Global Constraints

- 实施在 `.worktree/agent-skill-config-unification` 内，主工作区保持部署工作区；本机禁止并发跑多个 go 命令。
- `make check` 为默认门禁（fmt、架构、契约、vet、lint、单测、注释），合并到 main 以本机门禁为准。
- 核心链路改动显式列出包清单：`./internal/automation ./internal/engine ./internal/adapter ./internal/db ./internal/xianyu/ws`，覆盖率回到 100%。
- `internal/capability` 是能力与访问策略唯一实现点；消费方必须先取 `Evaluate` 决策再执行用例；禁止在 Skill 层或传输层复制权限判断。
- 依赖方向 `agent -> engine`，engine 不反向依赖 agent（`docs/architecture/dependency-rules.md:200`）；Skill 的 Procedure 在组合层装配，不在 engine 内查注册表。
- 中文语义注释覆盖新增/修改声明的参数、字段、返回值；生成代码与 webui 静态产物豁免。
- 双方言迁移编号与 schema 一致；布尔列 `INTEGER` + `boolToInt`；迁移里禁止 `TRUE`/`FALSE`；连生产库只用 `db.OpenReadOnly`。
- API 契约源 `api/openapi.yaml` → `npm run api:generate --prefix frontend` → `make api-check`；新 DTO 具名。
- 前端依赖方向 app → features → shared；网络访问只经本 feature `api.ts`；语义色只在 `shared/ui/tokens.ts`；改源码后 `go run ./tools/architecturecheck` 并 `npm run build` 重建 `internal/webui/static`（单开 `build(webui)` 提交）。
- 一任务一提交，中文首行类型+简述，测试与改动同批；禁止弱化/跳过/删除测试。
- 改前端路由/页面渲染必须跑 `sh scripts/compose-functional.sh` 的 Web UI 冒烟，在 worktree 内执行，跑前 `docker compose ls` 确认项目名非生产。
- **合规硬约束（客服链路不得外露执行过程）**：买家可见的任何界面、消息与通知都不得出现工具名、参数、`skill_load` 加载动作、Procedure 正文、报价计算下限或内部审计字段。客服侧 `Loop` 必须用 `agent.NewLoop`（Observer 为 nil），禁止改用 `NewLoopWithObserver`；新增工具的结果文本只回灌模型，不回传买家。运营侧的时间线投影（`turnObserverAdapter`）只允许出现在管理端，不得复用进客服路径。

## Review Focus

- **知识双注入冲突**：同一问题同时命中旧 FAQ 与新 `knowledge_entries` 时，迁移后只允许一个来源产生注入段——Task 1 加测试断言 system prompt 中只有一条知识段。
- **`skill_load` 越权披露**：未登记或档位不可见的 skill 名被请求时，必须返回明确错误且不泄露 Procedure——Task 3 加测试断言错误文本与空正文。
- **披露知识不等于授予权限**：Skill 正文写明的 `advanced` 能力在 `readonly` 会话里调用仍须被 `Evaluate` 拒绝——Task 3 加测试断言拒绝且无副作用。
- **改价低于下限**：生成后守卫必须拦截严格小于 `minimumAllowedPrice` 的报价、等于下限放行——Task 4 复用已有断言并补 `CapAdjustPrice` 路径。
- **`AutoAdjustPriceEnabled` 总闸**：即便账号在 `advanced` 档，开关关闭时不得把报价应用到订单——Task 4 加测试断言无自动化改价调用。
- **FAQ 迁移幂等**：重复执行迁移不得产生重复知识条目——Task 2 加测试断言两次执行后条目数不变。
- **Skill 正文不跨回合残留**：本回合加载的 Procedure 不得进入下一回合上下文——Task 3 加测试断言新 `Loop.Run` 不含旧正文。
- **对象数组入参 schema**：新增 `ArgArray` 且元素为对象时漏写 `ItemType`/`ItemSchema` 会重演 12-10 契约缺陷——Task 5 加断言所有新增数组工具声明元素类型。
- **客服执行过程泄露到买家侧**：`skill_load`、改价工具、Procedure 正文均可能经工具结果或通知外泄——Task 3 与 Task 4 各加一条断言：客服路径的 `Replier` / `Loop` 无 Observer、买家可见文本不含工具名与 Procedure 片段。

---

### Task 1: 知识注入链路单源化

**Files:**
- Modify: `internal/engine/ai.go:172-183`
- Modify: `internal/engine/ai_scope.go:357-394`（`loadKnowledge`/`matchedFAQ` 保留但不再在 `Reply` 注入）
- Test: `internal/engine/knowledge_fusion_test.go`
- Test: `internal/engine/ai_scope_test.go`

**Interfaces:**
- Consumes: `AIReplierImpl.loadKnowledge(ctx) (*aiKnowledgeConfig, error)`、`aiKnowledgeConfig.matchedFAQ(text, limit) []aiFAQItem`、`AIReplierImpl.knowledgeEntryPrompt(ctx, m ChatMessage) string`
- Produces: `Reply` 的 system prompt 仅含一个知识注入段；`buildKnowledgeContext` 的内部拼装函数（供 Task 2 投影复用），签名 `buildKnowledgeContext(text string, live liveKnowledge) string` 保持不变。

- [ ] **Step 1: 写失败测试——双源命中时只有一个注入段**

在 `internal/engine/knowledge_fusion_test.go` 新增 `TestReplyKnowledgeSingleSource`：构造一条命中同一 buyer text 的 FAQ（写入 `ai_knowledge_config`）与一条 `knowledge_entries`（`scope=global`, content 与 FAQ answer 不同），调用 `Reply`，断言返回的系统提示词快照中第一个知识段的 content 只出现一次、另一个 content 不出现。使用 `engine/prompt_snapshot.go` 已有的 `PromptSnapshot` 采集路径取 system prompt。

- [ ] **Step 2: 跑测试确认失败**

Run: `go test ./internal/engine -run TestReplyKnowledgeSingleSource -v -count=1`
Expected: FAIL，断言两个 content 都出现在 system prompt 中。

- [ ] **Step 3: 修改 `Reply` 去掉 `loadKnowledge` 的直接注入**

`internal/engine/ai.go:172-181`：删除 `knowledge, err := a.loadKnowledge(ctx)` 与 `knowledgeCtx := knowledge.buildKnowledgeContext(...)` 的注入块；保留 `loadKnowledge` 与 `matchedFAQ` 函数供 Task 2 的投影层调用。`ai.go:183` 的 `systemPrompt += a.knowledgeEntryPrompt(ctx, m)` 保留为唯一知识注入点。`buildKnowledgeContext` 的算法原样保留（含发货推断置顶与话题门控），仅改为包内可调用的独立函数，不删除。

- [ ] **Step 4: 跑测试确认通过**

Run: `go test ./internal/engine -run TestReplyKnowledgeSingleSource -v -count=1`
Expected: PASS

- [ ] **Step 5: 回归 engine 包并确认覆盖率**

Run: `go test -count=1 -covermode=set -coverprofile=/tmp/cover-engine-task1.out ./internal/engine`
Expected: PASS，且 `ai.go` 改动行被覆盖；未达标则在同测试内补充断言路径。

- [ ] **Step 6: 提交**

```bash
git add internal/engine/ai.go internal/engine/knowledge_fusion_test.go internal/engine/ai_scope_test.go
git commit -m "fix(engine): 知识注入收敛为知识条目单一来源"
```

### Task 2: FAQ 迁移与兼容投影

**Files:**
- Modify: `internal/db/migrations/sqlite/00080_knowledge_entries.sql`（不新增迁移：用命令工具做数据迁移，schema 不变）
- Create: `internal/engine/knowledge_legacy.go`
- Test: `internal/engine/knowledge_legacy_test.go`

**Interfaces:**
- Consumes: `db.KnowledgeEntry{UserID, Scope, ScopeID, Kind, Title, Content, Enabled, Source}`（`internal/db/knowledge_entries.go:11`）、`aiKnowledgeConfig.FAQ []aiFAQItem{Category, Match, Answer}`（`internal/engine/ai_scope.go:50-57`）
- Produces: `MigrateLegacyFAQ(ctx context.Context, store *db.Store, userID int64) (int, error)` —— 把旧 FAQ 转成 `kind=answer, scope=global, source=human` 的知识条目，`Title` 取 `Category + "|" + Match`（超长截断 200 rune），`Content` 取 `Answer`；返回新增条数。幂等键：`scope=global + kind=answer + source=human + Title + Content` 已存在则跳过。
  `ProjectLegacyKnowledge(ctx context.Context, text string, cfg *aiKnowledgeConfig, live liveKnowledge) string` —— 投影旧 FAQ 命中结果为 `buildKnowledgeContext` 的入参形态，返回可注入文本；仅兼容期使用。

- [ ] **Step 1: 写失败测试——迁移幂等**

在 `internal/engine/knowledge_legacy_test.go` 新增 `TestMigrateLegacyFAQIdempotent`：建内存库，写 2 条 FAQ（含一条空 Answer 应被跳过），调用 `MigrateLegacyFAQ` 两次，断言第一次返回 1、第二次返回 0、`KnowledgeEntries.SearchByScope(ctx, userID, "global", "")` 只返回 1 条，字段值与 FAQ 对应。

- [ ] **Step 2: 跑测试确认失败**

Run: `go test ./internal/engine -run TestMigrateLegacyFAQIdempotent -v -count=1`
Expected: FAIL with "function not defined"

- [ ] **Step 3: 实现 `MigrateLegacyFAQ`**

新增 `internal/engine/knowledge_legacy.go`。读 `store.Settings.Get(ctx, settingAIKnowledgeKey)` 解析 `aiKnowledgeConfig`，逐条转换并调用 `store.KnowledgeEntries.Create`。空 `Answer` 跳过；`Title` 用 `[]rune` 截断到 200；重复检测先 `SearchByScope` 比对 `Title`+`Content`。所有错误用中文包装。写迁移脚本 `scripts/migrate-legacy-faq.go`（或按项目惯例的一次性命令），实现命令行调用 `MigrateLegacyFAQ`，供升级时对每个有配置的用户执行一次。

- [ ] **Step 4: 跑测试确认通过**

Run: `go test ./internal/engine -run TestMigrateLegacyFAQIdempotent -v -count=1`
Expected: PASS

- [ ] **Step 5: 写兼容投影测试并实现**

新增 `TestProjectLegacyKnowledgeKeepsFAQBehavior`：构造命中 FAQ 与 `liveKnowledge`，断言 `ProjectLegacyKnowledge` 输出含 FAQ 的 Answer 文本且发货推断段位置不后于 FAQ（沿用 `ai_scope_test.go` 既有的顺序断言写法）。实现 `ProjectLegacyKnowledge`：把 `cfg.matchedFAQ(text, N)` 的结果转成 `buildKnowledgeContext` 的等价拼装，不复制算法——直接调用 Task 1 保留的 `buildKnowledgeContext`，通过临时 `aiKnowledgeConfig` 传参。

- [ ] **Step 6: 提交**

```bash
git add internal/engine/knowledge_legacy.go internal/engine/knowledge_legacy_test.go scripts/migrate-legacy-faq.go
git commit -m "feat(knowledge): FAQ 迁移知识条目与兼容投影"
```

### Task 3: Skill 注册表与渐进式披露

**Files:**
- Create: `internal/skill/doc.go`
- Create: `internal/skill/skill.go`
- Create: `internal/skill/registry.go`
- Create: `internal/skill/catalog.go`
- Create: `internal/skill/skill_test.go`
- Create: `internal/skill/registry_test.go`
- Create: `internal/skill/tool_test.go`
- Modify: `internal/capability/catalog_platform.go`（新增 `CapSkillLoad`）
- Modify: `internal/capability/tool_risk.go`（登记 `skill_load` 风险）
- Modify: `internal/toolkit/registry.go` 或新文件 `internal/skill/tool.go`（实现 `skill_load` 工具）
- Modify: `internal/agent/ports.go`（`ToolSource` 不变，`Session` 增 `VisibleSkillNames []string` 可选字段）

**Interfaces:**
- Consumes: `capability.Spec{Name, Risk, Scope, MinPreset}`、`capability.Catalog.Lookup(name) (Spec, bool)`、`toolkit.ToolDef{Name, Description, Args, Handler}`、`toolkit.ArgSpec{Name, Type, Description, Required}`
- Produces:
  - `skill.Skill{Name, Description, Procedure, Capabilities []string, KnowledgeScope, ConfirmPolicy, Budget}` —— `Procedure` 是中文流程文本，`Capabilities` 引用 capability 名。
  - `skill.NewCatalog(skills ...Skill) (*Catalog, error)` —— 未登记能力名或重复 Skill 名时报错。
  - `(*Catalog).Summaries() []Summary` —— `Summary{Name, Description}`，仅含 L1 元数据，不含 `Procedure`。
  - `(*Catalog).Procedure(name string) (string, error)` —— 返回 L2 正文；未登记返回明确错误。
  - `capability.CapSkillLoad = "skill_load"`。
  - `toolkit` 侧 `RegisterSkillLoadTool(r Registrar, catalog *skill.Catalog)` 注册只读工具，入参 `skill_name`（string, required），返回 Procedure 文本。
  - `agent.Session.VisibleSkillNames []string` —— 本会话可见的 Skill 名集合，空表示全部可见。

- [ ] **Step 1: 写失败测试——注册表校验与 L1/L2 分离**

`internal/skill/registry_test.go` 新增 `TestCatalogRejectsUnknownCapability`：构造引用未登记能力的 Skill，断言 `NewCatalog` 返回错误。
新增 `TestCatalogSummariesExcludeProcedure`：构造含 Procedure 的 Skill，断言 `Summaries()` 结果不含 Procedure 文本。

- [ ] **Step 2: 跑测试确认失败**

Run: `go test ./internal/skill -run 'TestCatalog' -v -count=1`
Expected: FAIL，包或函数不存在。

- [ ] **Step 3: 实现领域模型与注册表**

按 Interfaces 实现 `internal/skill/skill.go`、`registry.go`、`catalog.go`、`doc.go`。所有声明带中文语义注释。注册期校验：`Name` 非空且格式 `^[a-z][a-z0-9._-]*$`、`Capabilities` 每项在 `capability.PlatformCatalog()` 中存在、`ConfirmPolicy` 取 `none|propose|async-confirm` 之一。`Summaries` 按 Name 字典序稳定输出。

- [ ] **Step 4: 跑测试确认通过**

Run: `go test ./internal/skill -run 'TestCatalog' -v -count=1`
Expected: PASS

- [ ] **Step 5: 写 `skill_load` 三类返回测试**

`internal/skill/tool_test.go` 新增 `TestSkillLoadTool`：`skill_name` 命中 → 返回 Procedure 正文；未登记名 → 返回错误且错误文本含该名；`VisibleSkillNames` 不含该名 → 返回错误且不含 Procedure 片段。断言错误路径下 Handler 的返回值正文为空。

- [ ] **Step 6: 跑测试确认失败**

Run: `go test ./internal/skill -run TestSkillLoadTool -v -count=1`
Expected: FAIL with "function not defined"

- [ ] **Step 7: 实现 `skill_load` 工具与能力登记**

在 `capability/catalog_platform.go` 的 `PlatformCatalog()` 加 `Spec{Name: CapSkillLoad, Risk: RiskRead, Scope: ScopeGlobal}`；在 `tool_risk.go` 的 `selfQualityProposalRiskSpecs()` 加 `ToolRiskSpec{Name: CapSkillLoad, Risk: RiskRead}`（或按该文件惯例归入对应分组）；实现 `RegisterSkillLoadTool`，Handler 先查 `Session.VisibleSkillNames`（通过 `toolkit.CallIdentity` 或显式入参传递，按组合层可用信息决定），再调 `catalog.Procedure(name)`，错误原样返回给调用方转成工具结果。`ArgArray` 若新增必须显式 `ItemType`（见 Review Focus）。

- [ ] **Step 8: 跑测试确认通过**

Run: `go test ./internal/skill ./internal/capability ./internal/toolkit -run 'TestSkillLoadTool|TestCatalog|TestPlatform' -v -count=1`
Expected: PASS

- [ ] **Step 9: 写披露不授权、不跨回合与客服不外露测试**

`internal/skill/tool_test.go` 新增 `TestSkillLoadDoesNotGrantCapability`：构造 `advanced` 能力的 Skill 正文，用 `PresetReadonly` 会话经 `capability.Evaluate` 求值该能力，断言仍为拒绝。
新增 `TestProcedureNotPersistedAcrossRounds`：同一 `agent.Loop` 连续两次 `Run`，第一次加载 Skill，第二次 messages 不含第一次的 Procedure 文本（通过注入的 `ModelClient` 捕获 `StepRequest`，不依赖 Observer）。
新增 `TestSupportReplierHasNoObserver`（放 `internal/composition/runtime/support_agent_adapter_test.go`）：断言客服侧构造的 `Loop` 未挂 Observer——用 spy `ModelClient` 确认 `StepStream` 不被调用（无 Observer 时循环走非流式 `Step`），且过程事件不产生。这条锁住合规硬约束：客服链路执行过程不外露。

- [ ] **Step 10: 跑测试确认通过**

Run: `go test ./internal/skill ./internal/composition/runtime -run 'TestSkillLoadDoesNotGrant|TestProcedureNotPersisted|TestSupportReplierHasNoObserver' -v -count=1`
Expected: PASS

- [ ] **Step 11: 提交**

```bash
git add internal/skill internal/capability/catalog_platform.go internal/capability/tool_risk.go internal/agent/ports.go
git commit -m "feat(agent): Skill 声明式注册表与渐进式披露能力"
```

### Task 4: 客服改价与售后能力

**Files:**
- Modify: `internal/capability/catalog_platform.go`（新增 `CapQuote`/`CapAdjustPrice`）
- Modify: `internal/capability/tool_risk.go`（登记风险）
- Modify: `internal/agent/tools.go`（schemas + dispatch）
- Modify: `internal/engine/ai.go`（复用 `minimumAllowedPrice`/`unsafeOfferedPrice` 的入口可见性）
- Test: `internal/agent/tools_test.go`（若不存在则创建）
- Test: `internal/engine/ai_test.go`

**Interfaces:**
- Consumes: `engine.minimumAllowedPrice(price float64, maxDiscountPercent, maxDiscountAmount int, allowDiscount bool, policy *productPricePolicy) float64`（`ai_price_policy.go:41`，`policy` 为包内未导出类型，经 `loadLiveKnowledge` 得到的 `live.ProductPricePolicy` 传入）、`engine.unsafeOfferedPrice(reply string, minimum float64) (float64, bool)`（`ai.go:721`，返回Parsed价格与是否不安全）、`engine.extractExecutableOffer(content string) (string, float64, bool)`（`ai.go:686`）、`engine.AIPriceQuoteProposal{PriceCents int64}`、`engine.applyAnswerGuards`。因 `productPricePolicy` 未导出，Task 4 的价格计算须经由 engine 包内新增导出helper `QuoteFloorCents(price float64, pct, amount int, allow bool, live *PromptLiveFacts) int64` 暴露给 `agent` 包，不得在 agent 包内自行重算下限。
- Produces: `capability.CapQuote`、`capability.CapAdjustPrice` 常量；`agent.Tools.dispatch` 新增这两个能力分支；改价工具返回绑定会话的 `AIPriceQuoteProposal` 文本表示，不直接调订单改价。

- [ ] **Step 1: 写失败测试——档位与价格守卫**

`internal/agent/tools_test.go` 新增 `TestQuoteCapabilitiesPresetGate`：构造 catalog、`PresetReadonly`/`PresetStandard`/`PresetAdvanced` 三个 session，断言 `CapQuote` 在 standard 及以上 `Schemas` 可见、`CapAdjustPrice` 仅 advanced 可见，且 `Call` 对未放行名称返回错误。
新增 `TestAdjustPriceReusesPriceGuard`：构造低于下限与等于下限的报价文本，经 dispatch 走 `unsafeOfferedPrice`，断言前者被拒、后者通过且产出 `AIPriceQuoteProposal` 金额正确。
新增 `TestAdjustPriceDisabledByAutoAdjustSwitch`：构造 `AutoAdjustPriceEnabled=false` 的账号配置，断言工具产出报价记录但不触发自动化改价端口调用（用 spy 端口断言零调用）。
新增 `TestQuoteToolResultNeverLeaksInternals`：调用 `CapQuote`/`CapAdjustPrice` 的 `Call`，断言返回给模型的文本不含 `minimum_allowed_price`、下限金额、`CapAdjustPrice` 等内部标识；并由 engine 侧断言最终买家可见正文（经 `applyAnswerGuards` 后）不含工具名与下限数值。这条对应合规硬约束。

- [ ] **Step 2: 跑测试确认失败**

Run: `go test ./internal/agent -run 'TestQuoteCapabilities|TestAdjustPrice' -v -count=1`
Expected: FAIL with "能力未登记" 或函数不存在。

- [ ] **Step 3: 新增 engine 导出 helper 并写其测试**

在 `internal/engine/ai_price_policy.go` 新增 `QuoteFloorCents(price float64, maxDiscountPercent, maxDiscountAmount int, allowDiscount bool, live *PromptLiveFacts) int64`：内部取 `live.ProductPricePolicy`（nil 时回落账号配置），调 `minimumAllowedPrice` 并向上取整到分。在 `internal/engine/ai_test.go` 新增 `TestQuoteFloorCents`：断言有档案策略时取档案、无档案时取账号配置、不允许折扣时返回标价。Run: `go test ./internal/engine -run TestQuoteFloorCents -v -count=1`，Expected: PASS。理由：`productPricePolicy` 是 engine 包内未导出类型，`agent` 包无法直接调用 `minimumAllowedPrice`，helper 是唯一合法出口。

- [ ] **Step 4: 登记能力并接入 dispatch**

`catalog_platform.go` 加 `Spec{Name: CapQuote, Risk: RiskQuote, Scope: ScopeAccount, MinPreset: PresetStandard}` 与 `Spec{Name: CapAdjustPrice, Risk: RiskWrite, Scope: ScopeAccount, MinPreset: PresetAdvanced}`；`tool_risk.go` 同步登记。`tools.go` 的 `schemas` 加两个工具的 JSON Schema（`item_id`、报价金额字段），`dispatch` 加分支：解析报价金额 → 调 `engine.QuoteFloorCents`（优先货品档案策略，回落账号折扣）→ `engine.unsafeOfferedPrice` 校验 → 产出 `AIPriceQuoteProposal` 的马歇尔文本。`AutoAdjustPriceEnabled` 读取账号配置只决定"是否进入自动化改价执行链"，工具本身只产出报价记录。

- [ ] **Step 5: 跑测试确认通过**

Run: `go test ./internal/agent ./internal/engine -run 'TestQuoteCapabilities|TestAdjustPrice|TestQuoteFloorCents' -v -count=1`
Expected: PASS

- [ ] **Step 6: 写客服售后与议价 Skill 并验证**

`internal/skill/catalog.go` 加 `support.aftersales`（查订单 → 判售后 → 报价/改价 → 发货状态同步）与 `support.bargain`（询价与议价）两条 Skill，`Capabilities` 引用 `CapOrderList`/`CapOrderGet`/`CapQuote`/`CapAdjustPrice`。新增 `TestSupportSkillsReferenceRegisteredCapabilities` 断言注册成功且 L1 摘要不含流程步骤。

- [ ] **Step 7: 跑全量门禁**

Run: `make check`
Expected: PASS

- [ ] **Step 8: 提交**

```bash
git add internal/capability internal/agent internal/skill internal/engine/ai_test.go
git commit -m "feat(customer-agent): 接入报价改价能力与售后议价 Skill"
```

### Task 5: 运营动线迁入 Skill 注册表

**Files:**
- Modify: `internal/composition/runtime/ops_agent_runner.go`（移除 `opsSystemPrompt`/`opsReadToolNames` 硬编码，改为从 Skill 注册表装配）
- Modify: `internal/skill/catalog.go`（新增六条运营动线 Skill）
- Test: `internal/composition/runtime/ops_agent_runner_test.go`

**Interfaces:**
- Consumes: `skill.Catalog.Summaries() []Summary`、`skill.Catalog.Procedure(name) (string, error)`、`toolkit.Registry.Lookup(name) (ToolDef, bool)`、`newOpsTurnToolSource`
- Produces: `opsSkillCatalog() (*skill.Catalog, error)` —— 装配期为运营 Agent 构造六条动线 Skill；`opsAgentRunner` 的 `Run` 必须从注册表生成 L1 摘要 + 注册 `skill_load` 工具，不再内联整段 `opsSystemPrompt`。

- [ ] **Step 1: 写失败测试——运营提示词来自 Skill 元数据**

`internal/composition/runtime/ops_agent_runner_test.go` 新增 `TestOpsRunnerUsesSkillSummaries`：注入 spy `ModelClient` 捕获 `StepRequest.Messages`，断言 system 消息含各动线的 L1 用途描述、不含任何 Skill 的 `Procedure` 正文、且工具列表含 `skill_load`。

- [ ] **Step 2: 跑测试确认失败**

Run: `go test ./internal/composition/runtime -run TestOpsRunnerUsesSkillSummaries -v -count=1`
Expected: FAIL，断言 system 消息仍含完整 `opsSystemPrompt` 文本。

- [ ] **Step 3: 实现六条动线 Skill 与装配替换**

在 `internal/skill/catalog.go` 新增六条 Skill：`ops.sales-forecast`（查销量做预测）、`ops.shelf`（铺货架）、`ops.card-stock`（维护卡密）、`ops.delivery-template`（维护发货模板）、`ops.automation-rule`（维护自动化发货规则）、`ops.customer-agent-tuning`（优化客服 Agent）。每条 `Capabilities` 只引用 `PlatformCatalog` 已登记能力。`ops_agent_runner.go`：删除 `opsSystemPrompt` 函数与 `opsReadToolNames` 变量，新增 `opsSkillCatalog`；`Run` 里把 `System` 改为"基础身份约束 + Skill L1 摘要 + 按需加载指令"，并把 `skill_load` 注册进 `opsToolSource`。保留 `propose_` 写工具映射与确认机制不动。

- [ ] **Step 4: 跑测试确认通过**

Run: `go test ./internal/composition/runtime -run TestOpsRunnerUsesSkillSummaries -v -count=1`
Expected: PASS

- [ ] **Step 5: 写对象数组 schema 回归断言**

新增 `TestOpsSkillToolsDeclareObjectArrayItems`：遍历运营注册表中所有 `ArgArray` 工具声明，断言元素为对象的入参（`actions`、`rows`）均显式声明 `ItemType=ArgObject` 与 `ItemSchema`（防止重演 12-10 缺陷，见 Review Focus）。

- [ ] **Step 6: 跑测试并回归全包**

Run: `go test ./internal/composition/runtime ./internal/skill -count=1`
Expected: PASS

- [ ] **Step 7: 提交**

```bash
git add internal/composition/runtime/ops_agent_runner.go internal/composition/runtime/ops_agent_runner_test.go internal/skill/catalog.go
git commit -m "refactor(ops-agent): 运营动线迁入 Skill 注册表"
```

### Task 6: Skill 摘要端点与前端 Agent 中心配置归拢

**Files:**
- Modify: `api/openapi.yaml`（新增 `GET /api/v1/agent/skills` 契约）
- Modify: `internal/server/agent_conversation_handlers.go` 或新增 `internal/server/skill_handlers.go`（端点实现）
- Modify: `frontend/app/features/settings/components/CustomerAgentPanel.tsx`
- Modify: `frontend/app/features/settings/api.ts`（新增 `listSkillSummaries()` 适配器，唯一传输出口）
- Modify: `frontend/app/router/routes.ts`
- Modify: `frontend/app/router/pageEntries.ts`
- Modify: `frontend/app/components/AuthenticatedShell.tsx`（或实际导航组件）
- Test: `frontend/app/features/settings/components/CustomerAgentPanel.test.tsx`
- Test: `frontend/routing.test.ts`
- Test: `frontend/bundleBoundary.test.ts`

**Interfaces:**
- Consumes: `useSettings('ai')` 配置白名单、`useMCPService`、`SaveBar`/`AsyncSection`/`StatusBadge` 原语（P1 已交付）
- Produces: Agent 中心页新增"技能与动线"区块，展示 Skill L1 摘要（只读）；知识事实区跳转知识库管理页；边界与策略区保留 AI 设置页原位置。

- [ ] **Step 1: 定义 API 契约并生成类型**

在 `api/openapi.yaml` 新增 `GET /api/v1/agent/skills`，响应为具名 DTO `SkillSummaryList{skills: []SkillSummary}`、`SkillSummary{name: string, description: string}`，禁止返回 `procedure` 字段（L2 正文不经此端点泄露）。Run: `npm run api:generate --prefix frontend && make api-check`，Expected: PASS。

- [ ] **Step 2: 实现端点并写契约测试**

新增端点 handler：从装配好的 `skill.Catalog.Summaries()` 取数据，仅返回 `{name, description}`。在 `internal/server/agent_conversation_contract_test.go` 或新增 `skill_handlers_test.go` 加断言：响应体不含 `procedure` 字段、未认证请求返回 401。

- [ ] **Step 3: 写失败测试——三区块呈现与依赖态**

`CustomerAgentPanel.test.tsx` 新增 `describe('Agent 中心配置归拢', ...)`，内含 `it('展示知识事实、边界与策略、Agent 运行配置三个区块')`、`it('依赖读取中显示读取中而非未配置')`、`it('Skill 摘要只显示名称与用途不显示流程正文')`。渲染 Agent 中心，断言三个区块标题、依赖态文案与 Skill 摘要内容范围。

- [ ] **Step 4: 跑测试确认失败**

Run: `npm --prefix frontend test -- --runInBand CustomerAgentPanel`
Expected: FAIL，断言区块标题不存在。

- [ ] **Step 5: 实现 Agent 中心三区块**

`CustomerAgentPanel.tsx` 引入 `AsyncSection`/`SaveBar`/`StatusBadge`；按 Interfaces 添加三区块与 Skill 摘要只读列表。Skill 摘要数据经本 feature 的 `api.ts` 新增 `listSkillSummaries()` 读取（遵循 feature 边界门禁）；接口缺失时区块显示"读取中"不闪"未配置"。依赖读取沿用 `commitIfLatest` + `AbortController`。

- [ ] **Step 6: 同步路由三清单与预算**

`routes.ts` 新增 `AppRoute.AgentCenter`（若已存在则跳过）、`pageEntries.ts` 的 `pageEntryFiles`/`lazyPageNames` 同步；`bundleBoundary.test.ts` 的 `PAGE_CHUNK_BUDGETS` 加入实测字节条目（构建后回填）。新增页面落点断言到 `internal/webui/static` 冒烟用例（按 AGENTS.md §2.5 在 worktree 内执行 functional 门禁）。

- [ ] **Step 7: 跑前后端门禁**

Run: `npm --prefix frontend run typecheck && npm --prefix frontend run comments:check && npm --prefix frontend test && make api-check`
Expected: PASS

- [ ] **Step 8: 提交源码**

```bash
git add api/openapi.yaml internal/server frontend/app frontend/routing.test.ts frontend/bundleBoundary.test.ts
git commit -m "feat(webui): Agent 中心配置归拢与 Skill 摘要端点"
```

- [ ] **Step 9: 重建前端嵌入产物**

Run: `npm --prefix frontend run build`
提交：`git add internal/webui/static && git commit -m "build(webui): 重建前端嵌入产物"`。按实测字节回填 chunk 预算，若预算变更则并入同一提交。

### Task 7: 闭环验证与台账

**Files:**
- Test: `docs/SDD.md`（更新台账四态）
- Test: `docs/superpowers/specs/2026-12-12-agent-skill-config-unification-design.md`（补"实施后核对"段落）

**Interfaces:**
- Consumes: 全部前序 Task 的产出
- Produces: 可审计的验证记录；不新增功能代码。

- [ ] **Step 1: 跑完整门禁**

Run: `bash scripts/guard-local-dev-env.sh && make check`
Expected: 全部 PASS，磁盘余量 ≥10Gi。

- [ ] **Step 2: 跑核心链路覆盖率**

Run: `go test -count=1 -covermode=set -coverprofile=/tmp/cover-core-agent-skill.out ./internal/automation ./internal/engine ./internal/adapter ./internal/db ./internal/xianyu/ws`
Expected: PASS，受影响文件语句覆盖率 100%。

- [ ] **Step 3: 端到端离线回归**

Run: `go run ./cmd/evalreplay -dry-run -per-message`（按 `docs/eval-replay-runbook.md`，样本库在容器网络内）
Expected: 通过率不低于改动前基线（记录数值，不把通过率当质量分数）。

- [ ] **Step 4: Web UI 冒烟**

Run: `sh scripts/compose-functional.sh build seed-sqlite && sh scripts/compose-functional.sh build webui-e2e-test && sh scripts/compose-functional.sh run --rm webui-e2e-test`
Expected: PASS，执行前 `docker compose ls` 确认项目名非 `ydisks-xianyu-helper`。

- [ ] **Step 5: 更新台账并归档设计**

在 `docs/SDD.md` 把相关台账项从"在树"更新为实际状态；在 spec 末尾补实施后核对记录（执行时间、commit、覆盖率、冒烟结果、未验证项）。提交：`git commit -m "docs: 记录 Skill 统一架构实施验证结果"`
