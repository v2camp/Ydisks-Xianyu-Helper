# 智能客服能力升级与自迭代闭环 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 建立以卡券为锚的货品档案与跟随货品的底价策略、独立知识库与向量检索、以及运营 Agent 的质量信号读取与维护提议工具，形成客服自迭代闭环。

**Architecture:** 三层依赖链。第一层在 `internal/db` 建 `product_profiles` / `product_item_bindings`，在 `internal/engine` 把货品事实与底价策略接入现有 `loadLiveKnowledge` 与 `minimumAllowedPrice`。第二层在 `internal/knowledge` 建知识库与 `VectorStore` 抽象（PG pgvector / SQLite 纯 Go 内存索引），在 `internal/engine` 做 FAQ 与向量结果的 RRF 融合注入。第三层在 `internal/mcp` 增加只读信号工具与 propose 写工具。每层独立可编译、可验证、可单独提交。

**Tech Stack:** Go 1.26 · SQLite `modernc.org/sqlite v1.53.0` + PG pgvector（Dockerfile 单独任务） · React + Vite · goose 双方言迁移 · MCP Go SDK

**Spec:** `docs/superpowers/specs/2026-12-10-customer-agent-capability-upgrade-design.md`

## Global Constraints

- 迁移文件编号双方言一致；布尔列写 `INTEGER`，Go 侧 `boolToInt` 写、整数读；迁移里禁止 `TRUE`/`FALSE` 字面量。
- 连生产库只用 `db.OpenReadOnly`；本机不得直连 PG，迁移验证在容器网络内跑 `go test ./internal/db -run TestMultiDB`。
- 核心链路文件（`internal/engine`、`internal/db`、`internal/adapter`、`internal/automation`、`internal/xianyu/ws`）改动后语句覆盖率回到 100%，新增代码与测试同批。
- 改 HTTP API 先改 `api/openapi.yaml` → `npm run api:generate --prefix frontend` → `make api-check`；新 DTO 具名，禁止匿名结构体与 map 契约。
- 改前端源码必须 `go run ./tools/architecturecheck`、`npm --prefix frontend run comments:check`、`make check`，并 `npm run build` 重建 `internal/webui/static`（单开 `build(webui)` 提交）。
- 前端 feature 禁止互相引用内部文件；网络访问只经本 feature `api.ts`；语义色只在 `shared/ui/tokens.ts`。
- 页面清单三处归一：`routes.ts`、`pageEntries.ts` 的 `pageEntryFiles`/`lazyPageNames`、`AuthenticatedShell`；新增页面必须同步并校准 chunk 预算。
- MCP 工具必须在 `internal/capability/tool_risk.go` 的 `PlatformToolRisks()` 登记风险等级，未登记不注册；写工具走框架 `confirm`。
- 实施在 `.worktree/<任务名>` 内；主工作区保持部署工作区。一任务一提交，中文首行类型+简述，测试与改动同批。
- 默认门禁 `make check`；合并后跑 `scripts/compose-functional.sh` Web UI 冒烟，跑前确认项目名不是生产项目。

## Review Focus

- 货架商品 `item_info` 被软删除或复制：货品档案事实仍可用，注入不依赖商品标题文本一直在。→ Task 2 的 `TestLoadProductFactsFromProfile` 覆盖"商品不在本地库但档案存在"。
- 底价等于下限：按既有语义放行，不误拦截。→ Task 2 的 `TestMinimumAllowedPriceAtBoundary`。
- 账号级 `max_discount_percent` 默认 10 的存量账号未回填：货品档案策略优先、无档案回落账号值，两者不叠加。→ Task 2 的 `TestMinimumAllowedPriceProfileOverridesAccount`。
- 向量 provider 未配置或请求失败：检索层不启用、回落关键词匹配，结果只增不减。→ Task 5 的 `TestKnowledgeFallbackWhenEmbedderUnavailable`。
- 运营 Agent 提议含个案承诺（人名、订单号、"仅此一次"）：过滤后不进入通用话术。→ Task 9 的 `TestProposeFiltersCaseSpecificPromises`。
- 知识库注入无话题门控：有确定事实时 FAQ/向量不得覆盖结论式回答。→ Task 5 的 `TestKnowledgeContextDefiniteFactPrecedesFAQ`。

---

## Phase 1：货品档案与底价

### Task 1: 货品档案数据模型与双方言迁移

**Files:**
- Create: `internal/db/migrations/sqlite/00078_product_profiles.sql`
- Create: `internal/db/migrations/postgres/00078_product_profiles.sql`
- Create: `internal/db/product_profiles.go`
- Create: `internal/db/product_profiles_test.go`
- Modify: `internal/db/store.go`（`Store` 结构 + `NewStore`）

**Interfaces:**
- Consumes: `db.Dialect`、`boolToInt`（既有）
- Produces:
  - `type ProductProfile struct { ID int64; UserID int64; Code string; Name string; CardID int64; SpecsJSON string; DeliveryJSON string; AfterSales string; MinPriceMode string; MinPriceValue int; Enabled bool; CreatedAt, UpdatedAt time.Time }`
  - `type ProductItemBinding struct { ProfileID int64; CookieID string; ItemID string; Enabled bool }`
  - `type ProductProfiles struct { DB *sql.DB; Dialect Dialect }`
  - 方法：`Create(ctx, profile *ProductProfile) error`；`Get(ctx, userID, profileID int64) (*ProductProfile, error)`；`List(ctx, userID int64) ([]*ProductProfile, error)`；`Update(ctx, profile *ProductProfile) error`；`Delete(ctx, userID, profileID int64) error`；`BindItem(ctx, binding *ProductItemBinding) error`；`UnbindItem(ctx, profileID int64, cookieID, itemID string) error`；`FindByItem(ctx, cookieID, itemID string) (*ProductProfile, error)`；`FindByCardID(ctx, cardID int64) (*ProductProfile, error)`。`ErrNotFound` 复用既有。
  - `Store.ProductProfiles *ProductProfiles`，`NewStore` 装配 `&ProductProfiles{DB: db, Dialect: dialect}`。

表结构要求：
- `product_profiles.id` 自增主键；`code` 非唯一但建普通索引（同一用户下可重复由业务校验）；`card_id` 建索引、nullable；`min_price_mode TEXT NOT NULL DEFAULT 'percent'`；`min_price_value INTEGER NOT NULL DEFAULT 20`；`enabled INTEGER NOT NULL DEFAULT 1`；`user_id` 外键 users。
- `product_item_bindings` 主键 `(cookie_id, item_id)`，`profile_id` 外键 `product_profiles(id) ON DELETE CASCADE`，`enabled INTEGER NOT NULL DEFAULT 1`。
- 布尔列一律 `INTEGER`，无 `TRUE`/`FALSE`。

- [x] **Step 1: 写失败的多方言迁移与仓储测试**

创建 `internal/db/product_profiles_test.go`，包含 `TestMultiDB_ProductProfilesCRUD` 与 `TestMultiDB_ProductProfileItemBinding`。沿用仓库现有 `TestMultiDB_*` 的建库助手与方言表驱动，断言：创建后 `FindByItem` 命中同一档案；`enabled` 读回为 `bool` 而库中为整数 0/1；默认 `min_price_mode='percent'`、`min_price_value=20`；`UnbindItem` 后再查返回 `ErrNotFound`；`Delete` 档案后绑定级联删除。

- [x] **Step 2: 运行测试确认失败**

Run: `go test ./internal/db -run 'TestMultiDB_ProductProfil' -v -count=1`
Expected: FAIL，编译错误为 `ProductProfiles` 未定义或迁移表不存在。

- [x] **Step 3: 写迁移文件**

两个方言目录各建 `00078_product_profiles.sql`，`-- +goose Up` / `-- +goose Down` 成对。SQLite 用 `INTEGER PRIMARY KEY AUTOINCREMENT`，PG 用 `BIGSERIAL PRIMARY KEY`；其余列定义一致。Down 顺序先 `product_item_bindings` 后 `product_profiles`。

- [x] **Step 4: 实现仓储**

在 `internal/db/product_profiles.go` 实现 Interfaces 中全部方法。SQL 用 `db.Dialect` 选占位符，扫描 `enabled` 为整数后转 `bool`。`FindByItem` 只返回 `enabled=1` 的绑定对应档案，档案自身 `enabled=0` 时视为未找到。

- [x] **Step 5: 装配 Store**

在 `internal/db/store.go` 的 `Store` 加 `ProductProfiles` 字段，`NewStore` 返回结构里加 `ProductProfiles: &ProductProfiles{DB: db, Dialect: dialect}`。

- [x] **Step 6: 运行测试确认通过**

Run: `go test ./internal/db -run 'TestMultiDB_ProductProfil' -v -count=1`
Expected: PASS

- [x] **Step 7: 提交**

```bash
git add internal/db/migrations internal/db/product_profiles.go internal/db/product_profiles_test.go internal/db/store.go
git commit -m "feat(product): 货品档案数据模型与双方言迁移"
```

### Task 2: 货品事实注入与底价策略跟随档案

**Files:**
- Create: `internal/engine/product_facts_test.go`
- Modify: `internal/engine/ai_live_context.go`
- Modify: `internal/engine/ai.go`
- Modify: `internal/engine/prompt_snapshot.go`（若快照字段需带档案来源）

**Interfaces:**
- Consumes: `db.Store.ProductProfiles`（Task 1）、`liveKnowledge`（既有）
- Produces:
  - `liveKnowledge` 新增字段：`ProductFacts []string`（"键：值"行）；`ProductPricePolicy *productPricePolicy`。
  - `type productPricePolicy struct { Mode string; Value int }`
  - `func minimumAllowedPrice(price float64, maxDiscountPercent, maxDiscountAmount int, allowDiscount bool, policy *productPricePolicy) float64`——新增末位参数；`policy != nil` 时按档案策略算，否则用账号两参数。
  - `func (a *AIReplierImpl) loadProductFacts(ctx context.Context, itemID string) ([]string, *productPricePolicy)`。

底价计算规则（写进测试断言）：
- `policy.Mode == "percent"`：下限 = `price × (1 − Value/100)`。
- `policy.Mode == "amount"`：下限 = `price − Value/100`（Value 单位分）。
- `policy.Mode == "fixed"`：下限 = `Value/100`。
- 三种模式都 `math.Max(0, …)` 后向上取整到分（`math.Ceil(x*100-1e-7)/100`）。
- `policy == nil`：完全沿用旧公式 `max(price×(1−pct/100), price−amount)`。
- `allowDiscount == false` 时一律返回 `price`（砍价轮次越界仍禁止降价，档案策略不绕过）。

- [x] **Step 1: 写失败测试**

创建 `internal/engine/product_facts_test.go`：
  - `TestMinimumAllowedPriceProfileModes`：表驱动，覆盖 percent=20 对 price=1.9 得 1.52、amount=100 得 0.90、fixed=150 得 1.50、三者的向上取整边界。
  - `TestMinimumAllowedPriceAtBoundary`：报价等于下限时不拦截（`unsafeOfferedPrice` 严格小于才报）。
  - `TestMinimumAllowedPriceProfileOverridesAccount`：policy 非 nil 时账号 pct/amount 不参与；policy nil 时旧行为不变。
  - `TestLoadProductFactsFromProfile`：内存库插入档案（CardID 绑定 + item 绑定），不插入 `item_info`，断言 `ProductFacts` 含"发货方式：百度网盘"等档案键、`ProductPricePolicy` 非 nil；再断言 `item_info` 不存在时仍命中。
  - `TestLoadProductFactsFallbackByCard`：只有 `card_id` 关联（走 `automation rules → cardID`）无 item 绑定时命中。

- [x] **Step 2: 运行测试确认失败**

Run: `go test ./internal/engine -run 'TestMinimumAllowedPrice|TestLoadProductFacts' -v -count=1`
Expected: FAIL，`minimumAllowedPrice` 参数个数不匹配、`loadProductFacts` 未定义。

- [x] **Step 3: 实现底价策略**

改 `internal/engine/ai.go` 的 `minimumAllowedPrice` 签名为 Interfaces 所述，按规则实现。`buildSystemPrompt` 的折扣文案改由调用方传入已算好的下限展示值，保持"最多优惠 X%"与"最低成交价 Y 元"两处文案一致；`applyAnswerGuards` 调用点把 `live.ProductPricePolicy` 传入。

- [x] **Step 4: 实现货品事实加载**

在 `internal/engine/ai_live_context.go` 加 `loadProductFacts`：先 `a.store.ProductProfiles.FindByItem(ctx, a.cookieID, itemID)`，未命中则用现有 `automation rules → cardID` 通路取第一个 cardID 调 `FindByCardID`。把 `SpecsJSON`/`DeliveryJSON` 解析为 JSON 对象后按键拼成"键：值"行；解析失败只记 Debug 并返回空。追加 `productFactInstruction` 常量，措辞参照 `liveItemFactInstruction`，显式声明"来自货品档案，优先于商品描述与店铺通用说明"。

- [x] **Step 5: 接入注入与快照**

`loadLiveKnowledge` 调用 `loadProductFacts` 并填两个新字段；`buildKnowledgeContext` 在 `live.ItemFacts` 段之后、`FAQ` 段之前插入 `ProductFacts` 段。若 `prompt_snapshot.go` 有 `KnowledgeContext` 之外的结构化字段，补 `ProductFacts` 与策略来源，保证 evalexport 重建一致。

- [x] **Step 6: 改账号级默认值为 20**

在 `internal/db/migrations/postgres/00001_init.sql` 不改历史迁移；新增迁移 `00079_default_discount_20.sql`（双方言），把 `ai_reply_settings.max_discount_percent` 的**列默认值**改为 20，并 `UPDATE` 仅 `max_discount_percent = 10 AND max_discount_amount = 100` 的存量行改为 20（用户拍板"存量兜底也改 20%"）；显式设置过其他值的行不动。Down 恢复默认 10 并回滚这批行（记录精确 WHERE 条件，Down 用同样条件改回）。

- [x] **Step 7: 运行测试与门禁**

Run: `go test ./internal/engine -run 'TestMinimumAllowedPrice|TestLoadProductFacts' -v -count=1 && go test ./internal/db -run TestMultiDB -count=1`
Expected: PASS

- [x] **Step 8: 提交**

```bash
git add internal/engine internal/db/migrations
git commit -m "feat(engine): 货品事实注入与底价策略跟随档案"
```

### Task 3: 货品档案管理页（前端 + API）

**Files:**
- Modify: `api/openapi.yaml`
- Create: `internal/server/product_profile_handlers.go`
- Create: `internal/application/productprofile/service.go`
- Create: `frontend/app/features/product-profiles/api.ts`
- Create: `frontend/app/features/product-profiles/models.ts`
- Create: `frontend/app/features/product-profiles/pages/ProductProfiles.tsx`
- Create: `frontend/app/features/product-profiles/pages/ProductProfiles.test.tsx`
- Modify: `frontend/app/router/routes.ts`
- Modify: `frontend/app/router/pageEntries.ts`
- Modify: `frontend/app/shell/AuthenticatedShell.tsx`
- Modify: `frontend/app/router/bundleBoundary.test.ts`

**Interfaces:**
- Consumes: `db.Store.ProductProfiles`（Task 1）
- Produces:
  - REST：`GET/POST /api/v1/product-profiles`，`GET/PUT/DELETE /api/v1/product-profiles/{id}`，`POST /api/v1/product-profiles/{id}/bindings`，`DELETE /api/v1/product-profiles/{id}/bindings/{cookie_id}/{item_id}`。
  - DTO：`ProductProfileDTO { id, code, name, card_id, specs_json, delivery_json, after_sales, min_price_mode, min_price_value, enabled }`；`ProductProfileListResponse { total, items }`；`ProductProfileUpsertRequest`（同可写字段）。
  - UI 模型：`ProductProfile` / `ProductProfileDraft`（`features/product-profiles/models.ts`）。

- [x] **Step 1: 写契约与失败测试**

在 `api/openapi.yaml` 增上述路径与具名 schema；在 `ProductProfiles.test.tsx` 写渲染与保存测试：列表展示档案名与底价策略、新增表单提交 `min_price_mode='percent'`、切换为 `amount` 时单位显示"分"、绑定 item 输入出现时校验非空。运行 `npm run api:generate --prefix frontend && make api-check` 确认契约通过。

- [x] **Step 2: 运行测试确认失败**

Run: `npm --prefix frontend test -- ProductProfiles -v`
Expected: FAIL，页面组件与 API 未实现。

- [x] **Step 3: 实现应用服务与处理器**

`internal/application/productprofile/service.go` 用构造函数注入 `*db.Store`，提供 `List/Create/Update/Delete/Bind/Unbind`，归属校验用 `userID`，禁止在处理器内直接 `BeginTx`。`internal/server/product_profile_handlers.go` 只做 DTO 映射与错误信封，返回统一 `ErrorResponse`。

- [x] **Step 4: 实现前端 feature**

按 `features/cards` 的目录范式建 `api.ts`（唯一网络出口）、`models.ts`、`pages/ProductProfiles.tsx`；组件禁止直接 `fetch`。`api.ts` 用生成的类型再转 UI 模型。

- [x] **Step 5: 同步路由三清单与预算**

`routes.ts` 的 `AppRoute`/`routeByPath` 加 `product-profiles`；`pageEntries.ts` 的 `pageEntryFiles` 与 `lazyPageNames` 加 `ProductProfiles`；`AuthenticatedShell` 加懒加载与 case 分支、导航项；按重建后实测调整 `bundleBoundary.test.ts` 的页面预算。

- [x] **Step 6: 运行前端与架构门禁**

Run: `go run ./tools/architecturecheck && npm --prefix frontend run comments:check && npm --prefix frontend test`
Expected: PASS

- [x] **Step 7: 重建嵌入产物并提交**

Run: `npm --prefix frontend run build`
Expected: PASS，`internal/webui/static` 更新。

分两条提交：
```bash
git commit -m "feat(webui): 货品档案管理页"
git commit -m "build(webui): 重建前端嵌入产物"
```

## Phase 2：知识库与向量检索

### Task 4: 知识库数据模型与向量检索抽象

**Files:**
- Create: `internal/db/migrations/sqlite/00080_knowledge_entries.sql`
- Create: `internal/db/migrations/postgres/00080_knowledge_entries.sql`
- Create: `internal/db/knowledge_entries.go`
- Create: `internal/db/knowledge_entries_test.go`
- Create: `internal/knowledge/vectorstore.go`
- Create: `internal/knowledge/vectorstore_memory.go`
- Create: `internal/knowledge/vectorstore_memory_test.go`
- Modify: `internal/db/store.go`

**Interfaces:**
- Consumes: `db.Dialect`、`db.Store`（既有）
- Produces:
  - `type KnowledgeEntry struct { ID int64; UserID int64; Scope string; ScopeID string; Kind string; Title string; Content string; Enabled bool; Source string; CreatedAt, UpdatedAt time.Time }`；`Scope ∈ {global, account, product}`，`Kind ∈ {policy, answer, sop, method}`，`Source ∈ {human, agent_proposed}`。
  - `type KnowledgeEntries struct { DB *sql.DB; Dialect Dialect }`，方法 `Create/Get/List/Update/Delete/SearchByScope`，`List` 按 `scope, scope_id` 过滤，`userID` 归属校验只作用于 `global`/`product`，`account` 的 `scope_id` 为 `cookie_id` 且归属由 `Cookies.GetOwnerID` 校验。
  - `type VectorStore interface { EnsureIndex(dim int) error; Put(id int64, embedding []float32) error; Delete(id int64) error; Knn(embedding []float32, k int) ([]ScoredID, error); Clear() error; Rebuild(entries []KnowledgeEntry, embed Embedder) error }`；`type ScoredID struct { ID int64; Score float32 }`。
  - `type Embedder interface { Embed(ctx context.Context, texts []string) ([][]float32, error); Dim() int }`。
  - `NewMemoryVectorStore() VectorStore`：纯 Go 暴力余弦相似度，按 `id` 稳定排序保证同分可复现；并发读写用 `sync.RWMutex`。
  - `Store.KnowledgeEntries *KnowledgeEntries`。

- [x] **Step 1: 写失败测试**

`internal/db/knowledge_entries_test.go`：`TestMultiDB_KnowledgeEntriesCRUD` 覆盖 scope 三值读写、`enabled` 整数读回、`SearchByScope` 过滤、`userID` 不匹配返回 `ErrNotFound`。`internal/knowledge/vectorstore_memory_test.go`：`TestMemoryVectorStoreKnn` 用 3 个固定向量断言 KNN 顺序与同分稳定性；`TestMemoryVectorStoreRebuild` 断言换维度重建后旧向量被清掉。

- [x] **Step 2: 运行测试确认失败**

Run: `go test ./internal/db -run TestMultiDB_KnowledgeEntries -v -count=1 && go test ./internal/knowledge -v -count=1`
Expected: FAIL，类型与包未定义。

- [x] **Step 3: 写迁移与仓储**

`00080_knowledge_entries.sql` 双方言建表，`enabled INTEGER NOT NULL DEFAULT 1`，`scope_id TEXT NOT NULL DEFAULT ''`，索引 `(user_id, scope, scope_id)`、`(kind)`。实现 `internal/db/knowledge_entries.go` 并在 `store.go` 装配。

- [x] **Step 4: 实现内存向量存储**

`internal/knowledge/vectorstore_memory.go` 实现 `VectorStore`，余弦相似度分母为 0 时得分 0；`Knn` 的 `k<=0` 返回空；`EnsureIndex` 只记录维度，维度变化时清空索引。

- [x] **Step 5: 运行测试确认通过**

Run: `go test ./internal/db -run TestMultiDB_KnowledgeEntries -v -count=1 && go test ./internal/knowledge -v -count=1`
Expected: PASS

- [x] **Step 6: 提交**

```bash
git add internal/db/migrations internal/db/knowledge_entries.go internal/db/knowledge_entries_test.go internal/db/store.go internal/knowledge
git commit -m "feat(knowledge): 知识库数据模型与向量检索抽象"
```

### Task 5: Embedding provider 与 FAQ/向量融合注入

**Files:**
- Create: `internal/knowledge/embedder.go`
- Create: `internal/knowledge/embedder_test.go`
- Create: `internal/engine/knowledge_fusion.go`
- Create: `internal/engine/knowledge_fusion_test.go`
- Modify: `internal/engine/ai.go`
- Modify: `internal/engine/ai_scope.go`
- Modify: `frontend/app/features/settings/constants.ts`（系统设置白名单加 embedding 键与开关）

**Interfaces:**
- Consumes: `knowledge.Embedder` / `knowledge.VectorStore`（Task 4）、`knowledge.buildKnowledgeContext`（既有）
- Produces:
  - `type OpenAIEmbedder struct { BaseURL, APIKey, Model string; Client *http.Client }`，实现 `Embedder`；`Dim()` 返回 1024。
  - `func NewOpenAIEmbedder(baseURL, apiKey, model string) *OpenAIEmbedder`。
  - `func fuseRRF(keywordIDs []int64, vectorIDs []ScoredID, k int) []int64`——RRF 分数 `1/(60+rank)`，keyword 已有序。
  - `func (a *AIReplierImpl) loadKnowledgeHits(ctx, text string, cookieID string) []*db.KnowledgeEntry`。

- [x] **Step 1: 写失败测试**

`internal/knowledge/embedder_test.go`：`TestOpenAIEmbedderRequest` 用 `httptest` 断言 POST 路径 `/embeddings`、模型字段与返回向量解析；`TestOpenAIEmbedderError` 断言非 2xx 返回 error 且不含密钥。`internal/engine/knowledge_fusion_test.go`：`TestFuseRRF` 断言两路结果合并顺序、去重、k 截断；`TestKnowledgeFallbackWhenEmbedderUnavailable` 断言 embedder 返回 error 时只返回关键词命中；`TestKnowledgeContextDefiniteFactPrecedesFAQ` 断言有 `ProductFacts` 时知识段排在其后并带"优先于通用说明"字样。

- [x] **Step 2: 运行测试确认失败**

Run: `go test ./internal/knowledge -run TestOpenAIEmbedder -v -count=1 && go test ./internal/engine -run 'TestFuseRRF|TestKnowledge' -v -count=1`
Expected: FAIL，函数未定义。

- [x] **Step 3: 实现 Embedder**

按 OpenAI-compatible `/v1/embeddings` 契约实现 `embedder.go`，密钥只从参数传入、不进日志；`baseURL` 为空时 `Embed` 直接返回 error。

- [x] **Step 4: 实现融合与注入**

`knowledge_fusion.go` 实现 `fuseRRF` 与 `loadKnowledgeHits`：未配置端点时跳过向量路，只查关键词；`ai.go` 把命中条目按 `product > account > global` 排序后拼进 `knowledgeCtx`，插入位置在 `ProductFacts` 段之后、FAQ 段之前。话题门控沿用 `fabricationGuard` 的"有确定事实先放手"。

- [x] **Step 5: 运行门禁**

Run: `go test ./internal/knowledge ./internal/engine -count=1 && go run ./tools/architecturecheck`
Expected: PASS

- [x] **Step 6: 提交**

```bash
git add internal/knowledge internal/engine frontend/app/features/settings/constants.ts
git commit -m "feat(engine): FAQ 与向量检索融合注入"
```

### Task 6: 知识库管理页（前端 + API）

**Files:**
- Modify: `api/openapi.yaml`
- Create: `internal/server/knowledge_handlers.go`
- Create: `internal/application/knowledge/service.go`
- Create: `frontend/app/features/knowledge/api.ts`
- Create: `frontend/app/features/knowledge/pages/Knowledge.tsx`
- Create: `frontend/app/features/knowledge/pages/Knowledge.test.tsx`
- Modify: `frontend/app/router/routes.ts`、`pageEntries.ts`、`AuthenticatedShell.tsx`、`bundleBoundary.test.ts`

**Interfaces:**
- Consumes: `db.Store.KnowledgeEntries`（Task 4）
- Produces: REST `/api/v1/knowledge-entries`（GET/POST/PUT/DELETE）、`POST /api/v1/knowledge-entries/rebuild`；DTO `KnowledgeEntryDTO { id, scope, scope_id, kind, title, content, enabled, source }`、UI 模型 `KnowledgeEntryDraft`。

- [x] **Step 1: 写契约与失败测试**：OpenAPI 加具名 schema；`Knowledge.test.tsx` 断言列表按 scope 分组、scope 切换过滤、重建按钮二次确认。Run `npm run api:generate --prefix frontend && make api-check` 通过。
- [x] **Step 2: 运行测试确认失败**：Run `npm --prefix frontend test -- Knowledge -v`；Expected: FAIL。
- [x] **Step 3: 实现服务与处理器**：构造函数注入 `*db.Store`，归属校验集中；处理器只做 DTO 映射。
- [x] **Step 4: 实现前端 feature**：按 `features/cards` 范式建 `api.ts`/`models.ts`/页面；重建按钮走确认态。
- [x] **Step 5: 同步路由三清单与预算**：同 Task 3 Step 5。
- [x] **Step 6: 门禁与重建**：Run `go run ./tools/architecturecheck && npm --prefix frontend run comments:check && npm --prefix frontend test && npm --prefix frontend run build`；Expected: PASS。
- [x] **Step 7: 提交**：`feat(webui): 知识库管理页` 与 `build(webui): 重建前端嵌入产物` 两条。

### Task 7: 安装 pgvector（独立提交、独立确认）

**Files:**
- Modify: `compose.yml`、`docker-compose.debian13-postgres17.yml`、`docker-compose.functional.yml`
- Create: `internal/db/migrations/postgres/00081_pgvector.sql`

**关键门禁**：生产 postgres 是官方镜像 `postgres:17-trixie`（`compose.yml:21`），不是应用 Dockerfile 构建；实测 `pg_available_extensions` 无 `vector`。AGENTS.md §2.3 要求改 compose 前先问——本任务**开工前必须再次向用户确认**，用户此前授权的是"改 Dockerfile 装 pgvector"，与实际的 compose 镜像变更不是同一处。

**Interfaces:**
- Consumes: 无
- Produces: `VectorStore` 的 PG 实现 `internal/knowledge/vectorstore_pg.go`（依赖 Task 7 完成后启用）。

- [x] **Step 1: 向用户确认改 compose 的镜像方案**：给出两个选项——换 `pgvector/pgvector:pg17` 镜像，或用 `postgres:17-trixie` + 初始化脚本编译扩展。记录用户选择。
- [x] **Step 2: 写失败测试**：`internal/knowledge/vectorstore_pg_test.go` 需要真实 PG 连接，用 `TEST_POSTGRES_URL` 环境变量；断言建 `vector` 扩展、vec 表 KNN 与 `Rebuild`。
- [x] **Step 3: 改 compose 镜像并写迁移**：`00081_pgvector.sql` 的 `-- +goose Up` 为 `CREATE EXTENSION IF NOT EXISTS vector;`，Down 为 DROP（仅当无依赖）。SQLite 侧无对应迁移文件——这是**有意的方言差异**，需在迁移测试里跳过该编号的 SQLite 断言并写明理由。
- [x] **Step 4: 实现 PG 向量存储**：`vectorstore_pg.go`，用 `pgvector` 的 `vector` 类型与 `<=>` 距离；`Store` 装配时按 dialect 选内存或 PG 实现。
- [x] **Step 5: 容器验证**：Run `sh scripts/compose-functional.sh build seed-sqlite && sh scripts/compose-functional.sh build webui-e2e-test && sh scripts/compose-functional.sh run --rm webui-e2e-test`；跑前 `docker compose ls` 确认项目名。
- [x] **Step 6: 提交**：`build(infra): 安装 pgvector 并启用 PG 向量存储`，独立提交。

## Phase 3：运营 Agent 工具与闭环

### Task 8: 质量信号抽取服务与只读工具

**Files:**
- Create: `internal/quality/signals.go`
- Create: `internal/quality/signals_test.go`
- Create: `internal/mcp/tools_quality.go`
- Create: `internal/mcp/tools_quality_test.go`
- Modify: `internal/capability/tool_risk.go`

**Interfaces:**
- Consumes: `cmd/evalexport` 的 verdict 逻辑（抽成共享包）、`db.Store`（既有）
- Produces:
  - `type Signal struct { ChatID string; CookieID string; Verdict string; BuyerText string; SellerText string; SentAt time.Time }`
  - `func CollectSignals(ctx context.Context, store *db.Store, userID int64, days int, page, pageSize int) ([]Signal, int, error)`；主 verdict 按 `auto-failed > human-correction > delivery-deflection > repeat-ask > baseline` 取最高者。
  - 工具：`list_conversation_signals`、`get_conversation_detail`、`list_product_profiles`、`get_product_profile`、`list_knowledge_entries`、`search_knowledge`、`get_ai_quality_metrics`。

- [x] **Step 1: 写失败测试**：`signals_test.go` 用内存库插入带 `source` 的 `chat_messages` 与 `ai_decision_log`，断言主 verdict 优先级、`days=7` 过滤、分页；`tools_quality_test.go` 断言工具在风险表登记后才注册、未登记被跳过。
- [x] **Step 2: 运行测试确认失败**：Run `go test ./internal/quality ./internal/mcp -run 'Signal|Quality' -v -count=1`；Expected: FAIL。
- [x] **Step 3: 抽信号逻辑**：把 `cmd/evalexport/classify` 的判定搬进 `internal/quality/signals.go`，`cmd/evalexport` 改为调用共享包（保持 verdict 语义与优先级不变）。
- [x] **Step 4: 注册只读工具**：`tools_quality.go` 按 `tools_cards.go` 范式写 `ToolDef` + `ArgSpec` + `Handler`；在 `PlatformToolRisks()` 为每个工具加 `ToolRiskSpec{Name: …, Risk: RiskRead}`。
- [x] **Step 5: 门禁**：Run `make check && go test ./internal/quality ./internal/mcp -count=1`；Expected: PASS。
- [x] **Step 6: 提交**：`feat(mcp): 运营 Agent 质量信号读取工具`。

### Task 9: 维护提议工具与个案承诺过滤

**Files:**
- Create: `internal/quality/promise_filter.go`
- Create: `internal/quality/promise_filter_test.go`
- Create: `internal/mcp/tools_proposals.go`
- Create: `internal/mcp/tools_proposals_test.go`
- Modify: `internal/capability/tool_risk.go`

**Interfaces:**
- Consumes: `knowledge.Entries`、`db.Store.ProductProfiles`（Task 1/4）
- Produces:
  - `func SanitizeProposal(text string) (string, []string)`——返回清洗后文本与被移除片段的说明列表；过滤人名、订单号、`仅此一次`/`这次特殊`/`给你留`、`¥数字+便宜/少收` 类个案让利表述。
  - 工具：`propose_knowledge_entry`、`propose_product_profile_update`（均 `Destructive: true`，走框架 `confirm`）。

- [x] **Step 1: 写失败测试**：`TestProposeFiltersCaseSpecificPromises` 断言含"张三"、订单号 `"订单12345"`、"仅此一次给你便宜 5 元" 的文本被过滤且说明非空；`TestProposeKeepsGeneralPolicy` 断言通用政策"发货时效 48 小时"原样保留。
- [x] **Step 2: 运行测试确认失败**：Run `go test ./internal/quality -run TestPropose -v -count=1`；Expected: FAIL。
- [x] **Step 3: 实现过滤器**：用正则表，规则集中定义；不修改原文之外的存储。
- [x] **Step 4: 注册提议工具**：Handler 先 `SanitizeProposal` 再走应用层写入，风险表登记 `RiskWrite`，`ToolDef.Destructive=true`。
- [x] **Step 5: 门禁**：Run `make check && go test ./internal/quality ./internal/mcp -count=1`；Expected: PASS。
- [x] **Step 6: 提交**：`feat(mcp): 运营 Agent 维护提议工具`。

### Task 10: 端到端闭环验收

**Files:**
- Modify: `internal/webui/static`（由 build 产出）
- Modify: `docs/eval-replay-runbook.md`（补闭环验收步骤）

**Interfaces:**
- Consumes: Task 1–9 全部产出。
- Produces: 一份验收记录（写入 runbook 的操作段，不入库生产原文）。

- [x] **Step 1: 回归**：Run `evalreplay -dry-run -per-message`，Expected: 无新增失败用例；通过率不视为分数。
- [x] **Step 2: 生产只读核查**：用 `db.OpenReadOnly` 查 `ai_generation_log` 的 `answer_source`/`grounding_source` 分布、`ai_decision_log` 的 `reason`，确认货品档案来源的回复被正确归因。
- [x] **Step 3: Web UI 冒烟**：Run `docker compose ls` 确认项目名 → `sh scripts/compose-functional.sh build seed-sqlite` → `build webui-e2e-test` → `run --rm webui-e2e-test`。
- [x] **Step 4: 提交**：`test(e2e): 同步新增页面落点断言`；`build(webui): 重建前端嵌入产物`（若前序任务未含）。

## 执行顺序与门

1. Phase 1 三个任务全部通过 `make check` 与前端门禁，单独跑一次 core-chain 覆盖率回归后才进入 Phase 2。
2. Task 7（pgvector）开工前**必须**就 compose 镜像变更再次取得用户确认——这是对设计阶段授权的细化确认，不是重复询问。
3. 每 Phase 结束跑 `scripts/compose-functional.sh` 的 Web UI 冒烟，跑前用 `docker compose ls` 确认项目名不是生产项目。
4. 生产库重新部署只在 Task 7 完成后由用户明确触发，不由实施流程自动执行。

## 交付与部署记录（2026-12-11）

| 项 | 状态 |
|---|---|
| 代码 | 已合入 main `b4f06026`，已推送 origin；tag `v1.0.64-local-20261211-1340` / `v1.0.65-local-20261211-1402` |
| 生产 app | 已更新：`v1.0.67-local-20261211-1437`，commit `1701dc0a`，build_time `2026-12-11T06:39:56Z` |
| 生产 postgres | 未重建（容器 ID 与启动时间保持不变），迁移版本已到 **80** |
| 新增表 | `product_profiles`、`product_item_bindings`、`knowledge_entries` 均已存在 |
| pgvector 扩展 | **已安装** `vector 1.0.0`（镜像换为 `pgvector/pgvector:pg17`，数据卷复用未丢数据） |
| embedding 配置 | **已配置**：`BAAI/bge-m3` @ SiliconFlow，1024 维，专用端点与专用密钥 |
| Web UI 冒烟 | 通过（含货品档案与知识库页面落点） |
| 离线回归 | `evalreplay -dry-run -per-message` 与部署前一致（22 条，0/22，判定失败 13） |

### 启用向量检索的三步顺序（缺一步会静默失效）

1. **装 pgvector**：`.env` 设 `POSTGRES_IMAGE=pgvector/pgvector:pg17` 后重建 postgres 容器（会停机）。
2. **配 embedding**：用户设置写 `ai_embedding_model`（模型名）与可选 `ai_embedding_dimension`（默认 1024），
   端点复用 `ai_api_url`，密钥复用 `ai_api_key`。
3. **重建索引**：`POST /api/v1/knowledge-entries/rebuild`，返回已向量化条数。

### 启用实测（2026-12-11 14:45）

- 重建接口返回 `rebuilt: 1`，`knowledge_embeddings` 落 1 行、`vector_dims=1024`，
  `embedding <=> embedding` 余弦距离查询可用。
- 随后删除自检条目并重建，索引与条目均回到 0 行；生产知识库仍为空，等待运营录入语料。
- 配置与密钥分两个键位：`ai_embedding_api_url` / `ai_embedding_api_key`，
  与 chat 的 `ai_api_url` / `ai_api_key`（DeepSeek）互不覆盖。

**为什么顺序不能反**：回复链路遇到 `ErrVectorExtensionMissing` 会静默降级为关键词检索（只在 Debug 日志留痕），
所以「配了 embedding 但没装 pgvector」表现为「一切正常但向量没生效」。
重建接口不会假成功：扩展缺失时它直接返回错误，可用来确认第 1 步是否真的完成。

## 历史会话追溯：需要沉淀的内容（2026-12-11）

### 数据口径

生产 `chat_messages` 买家消息 569 条 / 110 个会话（2026-01-21 至 2026-12-11）。
近 30 天主题分布：网盘渠道 21、目录库存 13、版本更新 8、交付形态 8、退款售后 5、砍价 3、找不到/没收到 2。

### 三层缺口（按修复成本从低到高）

1. **语料缺口**：有意图能命中，但没有对应口径。例："双盘是哪双"、"需要下载什么吗"。
2. **匹配词缺口**：语义清楚但没有词能命中意图。例："不是影印拍照的那种吧"（`product_qa` 只认「扫描」）、
   "有国际学院5吗"（`stock` 只认「全集/多少集」）。**这一类最隐蔽：知识条目写得再好也永远不会被用到**。
3. **意图关闭**：命中也不接管。`spec`（版本/新版）与 `usage`（使用/有效期）当前 `ai=false`。

### 已落地

| 类型 | 内容 |
|---|---|
| 知识条目 ×3 | 交付形态（电子文件非影印非拍照）、网盘类型（百度/夸克，不用迅雷阿里）、链接找不到与内容不符的处置 |
| FAQ 改写 ×1 | 发货渠道：由「以实际发货为准」改为「用百度或夸克，发货消息直接给链接，双盘两条都发」 |
| 匹配词 ×2 | `product_qa` 补 影印/拍照/纸质/实体书/电子版/电子书/要下载/什么格式/清晰度；`stock` 补 有没有/还有吗/有货/`"有[^，。？！发票优惠]{1,12}吗"` |

`stock` 那条正则刻意用字符类排除「发票」「优惠」：否则「有发票吗」会被 stock 抢走（invoice 是人工意图），
「有优惠吗」会被抢走（bargain 优先级更高但语料不同）。

### 模拟验证（生产接口，商品 1108185980698）

| 问法 | 结果 |
|---|---|
| 是用哪个网盘发？ | delivery 接管，「这款发百度网盘。」 |
| 不是影印拍照的那种吧 | product_qa 接管，「不是影印拍照的，这款是 MP3 电子音频全集…」 |
| 有国际学院5吗 | stock 接管，「有的，这款包含国际学院5…」 |
| 有发票吗 | invoice 命中但 `ai=false`，不接管（符合设计） |
| 有优惠吗 | bargain 接管并给价，未串到 stock |

### 明确不做

- **不打开 `spec` / `usage`**：版本与使用限制答错代价高，且货品档案尚无语料；保持人工。
- **好评/互评不建意图**：属于售后流程，现有规则链处理更稳。
- **目录类问题（"还有他脱口秀工作手册吗"）不写全局条目**：属商品专属，应进货品档案。
