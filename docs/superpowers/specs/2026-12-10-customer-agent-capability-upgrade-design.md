# 智能客服能力升级与自迭代闭环设计（2026-12-10）

## 意图与动因

用户要升级智能客服能力与"自动迭代"能力，目标是逐步把运营 Agent 提升为"全能掌柜"——它能读懂真实问答、定位客服缺口、协同人工维护客服依赖的知识与事实，而不是只会执行只读查询。

三件事共用一个闭环：**货品与知识事实 → 客服 Agent 回答 → 真实问答信号 → 运营 Agent 诊断与提议 → 人工确认后回写事实与知识 → 客服 Agent 下一轮回答更准**。三者不是三个独立项目，是一个分层的闭环，按依赖顺序推进。

## 目标

1. **货品事实稳定化（第一层）**：把"货"的构成、属性、发货、售后、底价从会上下架、会被复制的货架商品（`item_info`）迁移到以卡券为锚的货品档案；货架商品退化为入口映射，档案本身不随上下架丢失。
2. **底价策略跟随货品（第一层内）**：底价策略挂在货品档案上，默认"最多优惠售价的 20%"（最低成交价 = 售价 × 80%），可手动改；无档案配置时回落账号级配置。账号级兜底默认值同步改为 20%（用户 2026-12-10 拍板"存量兜底也改成 20%"），即 `ai_reply_settings.max_discount_percent` 默认由 10 改 20；两个存量账号的现有显式值是否回填由实施者按"不擅自改线上已保存值"决定，默认值变更只影响新建账号与未显式设置的路径。
3. **独立知识库与语义检索（第二层）**：通用政策、个性化回答、沟通方法/SOP 进入独立知识库，支持向量化存储与检索，与现有 FAQ 关键词匹配融合，失败时降级为关键词匹配。
4. **自迭代与运营 Agent 赋能（第三层）**：向运营 Agent 开放会话信号、货品档案、知识库、质量指标的读取接口，以及带人工确认的维护工具；用真实问答驱动语料整理优化。

## 非目标

- 不改五级短路链（API → 关键词 → 插件 → AI → 默认回复）的优先级与准入层（`canAutoReply`、`ItemBelongsToAccount`）。
- 不删除或替换现有 `ai_knowledge_config` 的 FAQ/catalog 关键词匹配；向量检索是增量，不是替代。
- 不实现全自动写入：运营 Agent 的所有写操作都产出"提议"，经人工确认后才生效。
- 不改平台协议、登录、Cookie 续期、订单同步。
- SQLite 侧不引入 CGO 或外部动态库；只用纯 Go 方案。PG 侧已获授权改造 Dockerfile 安装 pgvector，但生产库重新部署属高风险动作，须单独提交、单独确认，不与业务代码混批。
- 不做多轮槽位抽取、纠纷自动处理、投诉自动赔付。

## 反目标（即使技术通过也算失败）

- 让货品事实重新依赖 `item_info` 的标题/详情文本作为唯一来源——那正是"跟随货架商品不稳定性"的根因，会让问题回到原点。
- 把个案承诺（人名、订单号、"仅此一次"的让利）抽成通用话术写入知识库。运营 Agent 的提议必须过滤这类内容，否则 AI 会对所有买家复述并叠加折扣，实际让利失控。
- 默认开启向量检索并把语料发往未授权的 embedding 端点——这是隐私授权问题，必须显式配置后才启用。
- 知识注入不做话题门控：把无关知识塞进 prompt 会稀释确定事实，重新触发"以商品详情为准"式的回避回答。

## 约束

- **架构门禁**：依赖方向 app → features → shared；feature 禁止互相引用内部文件（`featureArchitecture.test.ts`），共享原语在 `shared/ui/`，语义色只在 `shared/ui/tokens.ts`。改前端源码必须 `go run ./tools/architecturecheck` 并 `npm run build` 重建 `internal/webui/static`（单开 `build(webui)` 提交）。
- **数据库门禁**：双方言迁移编号与最终 schema 一致；布尔列写 `INTEGER`、Go 侧 `boolToInt`，迁移里禁止 `TRUE`/`FALSE` 字面量；核心链路文件改动后语句覆盖率回到 100%，新增代码与测试同批提交。连生产库只用 `db.OpenReadOnly`。
- **API 门禁**：改接口先改 `api/openapi.yaml` → `npm run api:generate --prefix frontend` → `make api-check`；新 DTO 具名，禁止匿名结构体与 map 契约；禁止 `success:false` 配 200。
- **MCP 门禁**：每个工具必须在危险等级表里登记，未登记不注册；破坏性工具由框架统一加 `confirm` 参数；调用走固定管理员身份并记审计。
- **评测门禁**：信号优先级 `auto-failed > human-correction > delivery-deflection > repeat-ask > baseline`；失败计入分母；归因只看 `GuardSource` 是否非空，不看通过率差值；`-dry-run -per-message` 是唯一离线回归线，通过率不可当分数。
- **工作区**：实施在 `.worktree/<任务名>` 内，主工作区保持部署工作区；一任务一提交，中文首行类型+简述。
- **默认门禁**：`make check`（fmt、架构、契约、vet、lint、单测、注释）；合并后跑 `scripts/compose-functional.sh` 的 Web UI 冒烟，跑前确认项目名不是生产项目。

## 现状事实（代码核查）

- `cards` 表：`id, name, type(api/text/data/image), api_config, text_content, data_content, image_url, description, enabled, delay_seconds, is_multi_spec, spec_name, spec_value, user_id`。一卡券组 = 一行；线上 21 组全是 `text`（发货话术模板），无 `data` 组。
- `item_info`：同步自平台，有 `cookie_id, item_id, item_title, item_description, item_category, item_price, item_detail`，软删除，会随上下架变化。
- `cards` 与 `item_info` 的关联是间接的：`itemID → automation rules → action.CardID / template binding CardID → cards`。`appendDeliveryConfigClues`（`ai_live_context.go:376`）已实现这条通路，`cards.DeliveryChannelsByIDs` 读卡券正文确认的权威渠道（`card-channel`）。
- 底价：`minimumAllowedPrice(price, pct, amount, allowDiscount)`（`ai.go:696`）= `max(标价×(1−pct/100), 标价−amount)`，向上取整到分；`pct`/`amount`/`allowDiscount` 任一非正即返回标价（禁止降价）。当前账号默认 `pct=10`、`amount=100`（¥1）、`bargain_rounds=3`，存在 `ai_reply_settings`。`unsafeOfferedPrice` 仅在严格小于下限时拦截，等于下限放行。
- 生产库扩展：实测 `pg_extension` 只有 `plpgsql`，`pg_available_extensions` 无 `vector`——现有 PG 镜像不带 pgvector，需改 Dockerfile 安装后才能用。
- 知识库：`ai_knowledge_config` 是 FAQ + 手工 catalog 的 JSON，`matchedFAQ`（`ai_scope.go`）做正则/关键词匹配，`buildKnowledgeContext` 拼上下文；无任何向量检索实现。
- 动态事实注入：`loadLiveKnowledge`（`ai_live_context.go:136`）已注入在售清单、卡密库存、商品规格事实、运费口径、订单履约、发货推断，每段失败各自降级，不阻断回复。这是货品档案注入要接入的位置。
- 数据源：`chat_messages.source`（迁移 00072）区分 AI 与人工回复；`evalexport`（`cmd/evalexport`）已实现 verdict 分类与 `human-correction` 判定；`ai_decision_log`/`ai_generation_log` 留痕决策与生成归因。
- SQLite 驱动：`modernc.org/sqlite v1.53.0`，纯 Go 零 CGO。`modernc.org/sqlite/vec` 打包 sqlite-vec，社区实测在 `CGO_ENABLED=0` 下 vec0 建表、KNN、`vec_distance_l2` 均可用。PG 侧用 pgvector。
- 运营 Agent 现状：通过对外 MCP 服务访问，工具多为只读运营查询；`propose_ai_reply_set` 写 `custom_prompts` 的链路已通且需人工确认。无聊天记录、会话日志读取工具。
- 前端客服配置落点：当前**没有** `/app/customer-agent` 独立页面（`routes.ts` 无此路由）。三层配置实际是聊天抽屉内的 `CustomerAgentPanel`（`features/settings/components/`），由 `AuthenticatedShell` 懒加载；`pageEntries.ts` 的 `lazyPageNames` 明确它是面板不是页面。货品档案与知识库是列表型 CRUD，不适合塞进这个面板，需新增独立页面与路由，并同步 `routes.ts`、`pageEntries.ts`、`AuthenticatedShell` 导航与 chunk 预算。计划按此修正。

## 方案对比

| 方案 | 做法 | 优 | 缺 |
|---|---|---|---|
| **A（选定）** | 数据层优先：货品档案+底价 → 知识库向量检索 → 运营 Agent 接口与工具 | 先解最痛的事实稳定性与底价归属；每层独立可验证、可上线；符合依赖顺序 | 前期看不到"自迭代"的可见价值，要到第三层才闭环 |
| B | 闭环优先：先开接口与工具让运营 Agent 用起来，缺口驱动补事实源 | 最快看到"全能掌柜"效果 | 运营 Agent 会基于不稳定的 `item_info` 优化，返工风险高；底价归属问题未解 |
| C | 统一知识实体：货品档案与政策共用一张表 | 检索层一套 | 货品档案（结构化、有底价、归属卡券）与通用政策（非结构化、全局）语义差异过大，撞"行结构/领域模型不得合并"门禁，且拖累底价重构 |

选 A。决定性理由：用户最痛的两件事——货架商品不稳定、底价来源不明——都是数据归属问题，必须在第一层解决；B 在流沙上建优化，C 违反既有架构约束。

## 实施分解（供 builder 规划）

### 第一层：货品档案与底价策略

1. **数据模型**（新包 `internal/product`，仓储在 `internal/db`）
   - 新建 `product_profiles` 表：`id, user_id, code, name, card_id, specs_json, delivery_json, after_sales, min_price_mode, min_price_value, enabled, created_at, updated_at`。`code` 是运营维护的稳定货品编码；`card_id` 关联一张卡券（一卡一档，nullable）；`min_price_mode ∈ {percent, amount, fixed}`，默认 `percent` + `20`。
   - 新建 `product_item_bindings` 表：`profile_id, cookie_id, item_id, enabled`。一个档案可绑定多个 `item_id`（覆盖被复制的商品），一个 `item_id` 只指向一个启用档案。商品下架只删绑定，档案保留。
   - 迁移双方言编号一致，布尔列 `INTEGER`，无 `TRUE`/`FALSE` 字面量；补 `TestMultiDB_*` 断言读回整数。
2. **注入链路**（`internal/engine/ai_live_context.go`）
   - `loadLiveKnowledge` 增加 `productFacts`：先按 `itemID` 查 `product_item_bindings` 得档案；查不到则走现有 `automation rules → cardID → product_profiles.card_id` 通路兜底。
   - 把档案的构成、属性、发货、售后拼成确定事实段，指令文案显式声明"可直接回答，优先于商品描述与店铺通用说明"（沿用 `liveItemFactInstruction` 的写法与理由）。
   - 话题门控：只有买家问题命中对应属性组时才注入对应段，避免无关事实稀释。
3. **底价重构**（`internal/engine/ai.go`）
   - `minimumAllowedPrice` 增加"策略来源"入参：优先用档案的 `min_price_mode/value` 算下限，无档案回落账号 `maxDiscountPercent/amount`。
   - 默认从 10%/¥1 改为 percent=20；在 prompt 中注入"最多优惠 20%，最低成交价 X 元"；`unsafeOfferedPrice` 保持严格小于拦截，等于下限放行（这是已知行为，不改）。
   - 补聚焦测试：默认值、档案覆盖、无档案回落、等于下限放行、小于下限拦截。
4. **管理界面**：新增独立页面（建议 `/app/product-profiles`），不走 `CustomerAgentPanel` 抽屉面板。同步 `routes.ts` 的 `AppRoute`/`routeByPath`、`pageEntries.ts` 的 `pageEntryFiles`/`lazyPageNames`、`AuthenticatedShell` 导航入口与 chunk 预算；走该 feature 的 `api.ts`，遵守架构门禁。

### 第二层：知识库与向量检索

5. **数据模型**（新包 `internal/knowledge`）
   - 新建 `knowledge_entries` 表：`id, user_id, scope(global/account/product), scope_id, kind(policy/answer/sop/method), title, content, enabled, source(human/agent_proposed), created_at, updated_at`。
   - 抽象 `VectorStore` 接口：`EnsureIndex(dim)`, `Put`, `Delete`, `Knn`, `Clear`, `Rebuild`。PG 实现用 pgvector，SQLite 实现用 `modernc.org/sqlite/vec` 的 vec0；方言差异只在实现层，接口统一。
   - 向量是可重建的派生缓存：SQLite 主库是唯一事实源，换 embedding 模型/维度即 drop + 重建；dim 记在自管 meta 表。
6. **Embedding provider**：复用 OpenAI-compatible `/v1/embeddings` 契约（现有 AI base_url/api_key 体系，或指向本地 Ollama）。默认关闭，显式配置端点后才启用；失败一律降级为现有关键词匹配，绝不减少结果。
7. **检索融合**：`matchedFAQ` 关键词结果与 `Knn` 向量结果用 RRF 融合，写入 `buildKnowledgeContext`；加话题门控（沿用 `fabricationGuard` 的分句级经验），有确定事实时先放手。
8. **管理界面**：新增独立页面（建议 `/app/knowledge`），与货品档案页同级；同步路由三清单、导航与 chunk 预算，走该 feature 的 `api.ts`。

### 第三层：自迭代与运营 Agent

9. **信号抽取服务化**：把 `cmd/evalexport` 的 `classify` 与 verdict 逻辑抽成内部包 `internal/quality`，供工具复用；保持信号优先级与"启发式初筛、人工确认"语义不变。
10. **只读 MCP 工具/资源**（登记危险等级，走审计）：
    - `list_conversation_signals`：按 verdict 优先级列出待优化信号。
    - `get_conversation_detail`：单会话全文（含 `source` 区分 AI/人工）。
    - `list_product_profiles` / `get_product_profile`：货品档案。
    - `list_knowledge_entries` / `search_knowledge`：知识库（含向量检索结果，需 provider 已配）。
    - `get_ai_quality_metrics`：接管率、命中率趋势。
11. **维护工具（写，全部 propose + 人工确认）**：
    - `propose_knowledge_entry`：新增/修改知识条目。
    - `propose_product_profile_update`：更新货品档案（含底价策略）。
    - 复用现有 `propose_ai_reply_set`。
    - 提议内容强制过滤个案承诺（人名、订单号、"仅此一次"类），过滤规则集中在一处并测试。
12. **闭环验证**：提议生效后走 `evalreplay -dry-run -per-message` 回归；线上追踪 `ai_decision_log` 接管率与 `ai_generation_log` 的 `answer_source`/`grounding_source`。

## 设计者决定（builder 审查后补充）

builder 审查提出 9 个问题。逐一判定如下，其中 2 项已由用户拍板，其余由本设计定调或由代码既有约定回答。

1. **20% 默认范围**（用户拍板）：账号级兜底默认值改为 20%，不只新档案。见目标第 2 条。线上两个账号的显式保存值不擅自回填，由实施者按"不覆盖用户已保存值"处理；如需统一线上口径，另起一次明确的回填动作。
2. **策略单位与约束叠加**：`min_price_value` 用整数，`percent` 为百分比（20 = 20%），`amount`/`fixed` 为分（与 `max_discount_amount` 一致）。货品档案策略与账号级策略不叠加，优先级为"档案 > 账号"，取到即停；砍价轮数上限（`withinBargainLimit`）独立保留，不因档案策略而绕过。
3. **PG 向量存储**（用户拍板）：授权改 Dockerfile 安装 pgvector。Dockerfile 变更、镜像构建与生产库重新部署是高风险动作，必须独立提交、独立确认，不得与业务代码混在同一批；实施顺序上排在业务代码之后、上线之前。
4. **Embedding 配置层级**：配在系统设置（`system_settings`），不配在账号级。理由：embedding 是知识库索引的基础设施，与账号的客服模型 key 不是一回事；放系统级便于统一控制成本与隐私边界。端点必须显式配置，未配置时检索层不启用、回落关键词匹配。
5. **知识条目隔离**：`global` 跨用户共享（全店通用政策/SOP），`account` 的 `scope_id` = `cookie_id`，`product` 的 `scope_id` = `product_profiles.id`。检索优先级 `product > account > global`，同层命中多条按相似度排序。
6. **`specs_json`/`delivery_json` 字段**：不预设固定 schema，存 JSON 对象，由货品档案页的表单契约定义；"构成/属性"归 `specs_json`，"发货/售后"归 `delivery_json`，`after_sales` 列保留为自由文本供运营直接编辑。注入时按 JSON 键逐项拼成"键：值"行，避免塞整段 JSON 给模型。
7. **确定事实与 FAQ 的优先级**：由既有约定回答——确定事实段排在 FAQ 之前，并声明优先于通用说明（`deliveryHintAuthoritativeFormat`、`TestBuildKnowledgeContextDeliveryHintPrecedesFAQ`）。因此不做"完全跳过"，而是"排序优先 + 显式声明优先级"，与现有发货段一致。
8. **信号计算口径**：会话信号实时计算，不新增落表；`list_conversation_signals` 用现有 `chat_messages`/`ai_decision_log`/`evalexport` 逻辑在查询时判定，时间窗默认 7 天、分页沿用 MCP 的 `defaultPageSize=20`/`maxPageSize=200`。主 verdict 按既有优先级取最高者：`auto-failed > human-correction > delivery-deflection > repeat-ask > baseline`。
9. **指标口径**：接管率分母 = AI 准入通过的消息数（即 `canAutoReply` 为真且进入 AI 通道的消息），分子 = 其中 `answer_source=llm` 且未被守卫替换的记录；命中率分母 = 注入了知识上下文（FAQ 或向量）的消息数，分子 = 其中 `grounding_source != none` 的记录。口径写进 `get_ai_quality_metrics` 的工具描述，避免运营 Agent 误读。

## 提交边界建议

1. `feat(product): 货品档案数据模型与双方言迁移`——表、仓储、迁移、多方言测试。
2. `feat(engine): 货品事实注入与底价策略跟随档案`——注入链路、底价重构、聚焦测试。
3. `feat(webui): 货品档案管理页`——新 feature 页面、路由三清单与导航同步、API 契约。
4. `feat(knowledge): 知识库数据模型与向量检索抽象`——表、VectorStore 两实现（PG pgvector 的实现待 Dockerfile 授权落地后补，未落地前 PG 走内存索引降级）、provider 与降级。
4b. `build(infra): 安装 pgvector 并重新部署生产库`——独立提交、独立确认，不与业务代码混批（用户已授权改 Dockerfile）。
5. `feat(engine): FAQ 与向量检索融合注入`——RRF 融合、话题门控、测试。
6. `feat(webui): 知识库管理页`——新 feature 页面、路由三清单与导航同步、API 契约。
7. `feat(mcp): 运营 Agent 质量信号读取工具`——只读工具与审计。
8. `feat(mcp): 运营 Agent 维护提议工具`——propose_* 工具与个案承诺过滤。
9. `build(webui): 重建前端嵌入产物`——含 chunk 预算校准。
10. `test(e2e): 同步新增页面落点断言`——冒烟断言更新。

## 留给实施者

- `product_profiles.code` 的编码规则由运营约定；设计只要求"稳定、可人工维护、不随商品上下架变化"，具体格式不在此定。
- 货品档案与卡券是一对一还是一对多：默认一卡一档；若出现一卡多货，实施者可按 `card_id + code` 复合定位，但需保证 `itemID → profile` 的解析唯一，否则拒绝注入并记 WARN。
- 向量维度与 embedding 模型版本由配置决定；重建索引的触发时机（手动 vs 配置变更自动）由实施者按最小改动决定。
- 运营 Agent 提议的审核 UI 落在运营端还是复用 MCP `confirm` 机制，由实施者按现有 `propose_ai_reply_set` 的模式决定；本设计要求"人工确认后才生效"这一点不变。
