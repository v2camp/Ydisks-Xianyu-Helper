# 市场情报与虚拟资源选品 · 设计文档

- 日期：2026-12-12
- 状态：待需求方确认
- 范围：关键词与标杆店铺采集、商品快照、聚类去重、机会评分、虚拟资源利润测算、候选清单与通知
- 归属：本文件只描述方案与设计，不维护待办；待办与状态以 `docs/SDD.md` 为准
- 需求方已确认：标的以**虚拟资源**为主；自动发现采用**账号态直连**

## 1. 背景与问题

目标是持续发现“值得采购再转卖”的闲鱼商品。当前系统只掌握自有商品与订单，没有任何市场侧数据：看不到同款资源的市场价、供给密度、上新速度和卖家质量，因此选品只能靠人工刷。

已核实的两条硬事实决定了方案形状：

1. **官方开放平台没有市场搜索能力。** 闲鱼 ISV / 闲管家接口只覆盖自有店铺的商品、订单、发货与评价；`alibaba.idle.coin.*` 是交易抵扣，不是推广或搜索。因此不存在“走官方接口找新品”的路径。
2. **仓库已有可复用的协议与凭证能力。** 单件商品详情（`internal/xianyu/mtop/item_detail.go`）、MTOP 签名（`internal/xianyu/protocol/sign.go`）、令牌刷新与 Cookie 轮换（`tokenFlight`、`cookieSession`）均已具备；缺口是市场搜索端点适配、风控熔断、聚类去重与评分模型。

虚拟资源与实物的关键差异，必须在模型里体现：

- 没有运费和成色，但有**同款重复铺货**（同一资源被大量卖家反复上架），价格离散度本身就是信号；
- 主要风险不是物流，而是**侵权与违规下架**（影视、课程、破解软件、账号共享）；
- “想要数”只是热度代理，**不等于成交量**，不能作为销量汇报。

## 2. 目标、非目标与反目标

### 2.1 目标

- 按关键词与标杆店铺持续采集公开在售商品，沉淀价格与热度时间序列。
- 把同一资源的重复铺货聚成一簇，用簇内价格中位数衡量“是否低于市场”。
- 输出带评分拆解、利润测算与风险标记的候选清单，支持人工标记与忽略。
- 采集行为可限流、可熔断、可审计、可一键停止。

### 2.2 非目标

- 不自动下单、不自动付款、不自动私信卖家、不自动关注或点赞。
- 不做验证码绕过、滑块破解、多账号轮换刷采集。
- 不采集买家信息、聊天内容或卖家非公开资料。
- 不承诺判定真伪或授权状态；系统只提示风险，最终由人工核实。
- 不做图片指纹聚类（v1 只做标题指纹，图片哈希留待后续）。

### 2.3 反目标（做到也算失败）

- 产出大量重复、已下架或早已过期的条目，让人工筛选成本高于自己刷。
- 采集导致绑定账号触发风控验证或掉线。
- 把“想要数”当成销量写进结论或通知。
- 推荐明显侵权的资源而不加风险标记。

## 3. 约束

### 3.1 平台与合规

- 账号态搜索只能使用**显式绑定的专用账号**（`market.source_cookie_id`）；未绑定即拒绝扫描，禁止回落到主营账号。
- 单账号、低频、带抖动；命中风控验证或会话失效立即停止，不重试、不自动登录。
- 只保存裁剪后的公开商品字段；不落原始响应，裁剪数据保留 30 天后清理。
- 采集结果仅作线索，界面与通知固定展示“热度非成交、授权需自行核实”。

### 3.2 仓库门禁

- 新增迁移必须 SQLite 与 PostgreSQL 双份、编号一致（当前最新为 `00080`，本次为 `00081`）。
- `internal/db` 与 `internal/adapter` 属核心链路包：新增文件语句覆盖率必须 100%，测试与实现同批提交；`internal/xianyu/mtop` 不在该清单内，但解析与错误分支仍需聚焦测试。
- 新能力必须登记 `capability.PlatformCatalog` 与 `capability.ToolRiskTable`，未登记的工具不注册。
- 新 HTTP 接口用具名 DTO、统一错误信封，并登记 `api/openapi.yaml`。
- 金额一律 `int64` 分，复用 `internal/money`，禁止浮点。
- 前端依赖方向 app → features → shared，语义色只在 `shared/ui/tokens.ts` 定义。

## 4. 方案对比与选择

| 方案 | 取数方式 | 优势 | 代价与风险 |
|---|---|---|---|
| A 账号态搜索直连 | 复用已登录 Cookie 调市场搜索端点，复用现有签名与令牌刷新 | 数据最新、字段最全、零外部成本、可直接回补详情 | 由真实账号承担流量，必须配专用账号、强限流与熔断；端点参数可能变化 |
| B 第三方数据服务 | 接外部采集 API | 不碰自有账号，落地快 | 按条计费、时效与覆盖不可控、多一套外部依赖与密钥 |
| C 人工喂入 + 本地评分 | 人工贴链接或导入 CSV，系统只做详情回补与评分 | 采集风险接近零，可先验证模型是否可信 | 没有自动发现能力 |
| D 官方开放平台 | 闲管家 / 淘宝开放平台 | 合规最稳 | 已核实无市场搜索，个人卖家不可用，排除 |

**选择：C 打底、A 接管。** 先把评分与利润模型用人少量样本跑对，再把同一个数据源端口切换为账号态自动发现。理由：

- 评分模型不准时，自动采集只会更快地产生垃圾清单；先验证模型是成本最低的顺序。
- 两个阶段共用同一套数据模型、评分与页面，切换只发生在 `ListingSource` 端口的实现上，不返工。
- B 保留为端口的备用实现，等 A 被证明不稳定时再启用，不进入首版范围。

## 5. 总体架构与复用边界

```text
市场扫描调度器（新增，按分钟 tick）
        │
        ├─> 市场应用服务 internal/application/market
        │        ├─> ListingSource（端口）──> 账号态实现：internal/xianyu/mtop/market_search.go
        │        ├─> 仓储端口 ──> internal/db/market_*.go（新增）
        │        └─> 评分/聚类/利润（纯函数，可单测）
        │
        ├─> 通知：复用 internal/notify 事件与渠道
        └─> 出口：HTTP /api/v1/market/*、MCP 工具、Web 页面
```

| 层 | 复用方式 | 说明 |
|---|---|---|
| 凭证与签名 | 直接复用 `mtop.ClientImpl` 的 Token 重试、`cookieSession` 与 `protocol.GenerateSign` | 不新增第二套签名或第二套凭证读取 |
| 单件详情 | 复用 `ItemDetailSource.FetchItemDetailSnapshot` | 用于候选商品回补标题、描述、卖家与类目 |
| 调度 | 参照 `internal/renewal` 与 `internal/automation` 的 tick + 单飞 + 预算写法 | 不引入新调度框架 |
| 通知 | 复用 `internal/notify` 的事件、渠道与站内通知中心 | 新增事件类型，不另建投递通道 |
| MCP | 复用 `internal/toolkit` 的工具声明与 `internal/mcp` 的协议投影 | 只投影，不复制 Handler |
| 前端 | 复用现有页面壳、表格与抽屉组件 | 新 feature，不引用其他 feature 内部文件 |

新增包：

- `internal/xianyu/mtop/market_search.go`：市场搜索端点常量、请求与响应解析，返回强类型 `MarketItemPage`，不暴露原始 map。
- `internal/application/market/`：用例编排、评分、聚类、利润测算、候选查询。
- `internal/db/market_*.go`：七张表的仓储与查询。
- `internal/composition/runtime/market_scheduler.go`：扫描调度与熔断状态机。
- `internal/adapter/market_*.go`：端口到 mtop 与仓储的桥接。
- `frontend/app/features/market/`：候选页与配置。

关键取舍：

- 市场数据按 `user_id` 隔离，账号归属校验复用现有 `requireAccount` 语义。
- 采集源账号是用户的普通账号，但在市场中必须显式绑定为“采集账号”，避免误用主营账号。
- 评分与利润是确定性的纯函数，便于表驱动测试；模型不参与打分，避免不可复现。

## 6. 数据模型（迁移 `00081_market_intel.sql`）

两种方言编号与最终 schema 必须一致。

```text
market_keywords
  id, user_id, keyword,
  price_min_cents, price_max_cents, region, category_id,
  exclude_words, scan_interval_minutes, enabled,
  last_scanned_at, created_at, updated_at
  UNIQUE(user_id, keyword)

market_watch_shops
  id, user_id, seller_id, seller_nick, label, enabled,
  last_scanned_at, created_at, updated_at
  UNIQUE(user_id, seller_id)

market_settings
  user_id(PK), source_cookie_id, source_seller_id,
  enabled, daily_request_date, daily_request_count, daily_request_budget,
  blocked_until, blocked_reason, digest_time,
  fee_rate_bp, refund_rate_bp, bargain_rate_bp, target_discount_bp,
  created_at, updated_at

market_listings
  id, user_id, source_cookie_id, item_id,
  title, price_cents, category_id, region, seller_id, seller_nick,
  seller_kind(personal|shop|unknown), want_count, published_at,
  first_seen_at, last_seen_at, status(active|gone|unknown),
  fingerprint, risk_flags_json, detail_json,
  UNIQUE(user_id, source_cookie_id, item_id)

market_listing_snapshots
  id, listing_id, observed_at, price_cents, want_count, status
  INDEX(listing_id, observed_at)

market_candidates
  id, user_id, listing_id, cluster_key, cluster_median_cents, cluster_size,
  score, score_breakdown_json,
  est_revenue_cents, est_cost_cents, est_margin_cents, est_roi_bp,
  status(new|starred|ignored|purchased), note, created_at, updated_at
  UNIQUE(user_id, listing_id)

market_scan_runs
  id, user_id, source_cookie_id, kind(keyword|shop|manual), target,
  status(running|succeeded|failed|blocked),
  scanned_count, new_count, candidate_count,
  stop_reason, error_kind, started_at, finished_at
```

语义与保留：

- 时间统一 Unix 毫秒，与聊天域一致。
- `market_settings` 一行一用户，是采集账号、日预算、熔断状态与费率参数的唯一存放点；`source_cookie_id` 非空且指向归属校验通过的账号时才允许导入与扫描，禁止默认取任意账号。
- `daily_request_count` 以 `daily_request_date` 为界做条件自增，跨天重置；熔断与预算状态必须落库，保证进程重启后仍然生效。
- `risk_flags_json` 只存标记编码与中文说明，不存原始响应。
- `detail_json` 存裁剪后的公开字段，禁止写入 Cookie、Token 或卖家私有信息。
- 保留策略纳入 `CleanupRetention`：先删快照（30 天）与扫描运行（30 天），再删已被忽略且无变化的候选（90 天），最后删无候选且无快照的商品。
- 候选与商品分离：候选是“一次判断”，商品是“持续观测”；同一商品价格变化会更新商品并重算候选，不新增重复候选。

## 7. 采集链路

### 7.1 扫描

```text
调度器每分钟 tick
  → 取到期关键词与店铺（enabled 且 last_scanned_at + interval <= now）
  → 全局单飞：已有扫描在跑则跳过本轮
  → 逐目标执行：关键词搜索 / 店铺在售列表
  → 解析为 MarketItemPage（强类型）
  → 按 (user, cookie, item_id) upsert 商品，写一条快照
  → 新商品或价格变化 → 进入聚类与评分
  → 写候选、发布通知事件
  → 写一条 market_scan_runs
```

### 7.2 限流与预算

- 每用户最多 20 个关键词、10 个店铺；扫描间隔不小于 30 分钟。
- 每个关键词每轮最多 2 页；每个店铺每轮最多 3 页。
- 请求之间插入 1.5–4 秒抖动；每用户每日扫描请求上限默认 200 次，可配置。
- 全局同时只允许一个市场扫描任务，避免并发叠加流量。

### 7.3 熔断

触发条件：`IsRiskVerificationErr`、`IsSessionExpiredErr`、连续 3 次网络失败、平台返回风控验证页。

处理：

- 立即终止本轮与后续所有目标，不再重试；
- 写入 `market.blocked_until`（默认 6 小时）与 `stop_reason`；
- 发布 `market_scan_blocked` 通知，提示检查账号状态；
- 冷却期内调度器直接跳过，不发起任何请求；
- 禁止自动登录、禁止切换其他账号继续采集。

### 7.4 审计

每次扫描记录目标、页数、抓取条数、新增条数、候选数、耗时、停止原因与错误分类；不记录 Cookie、签名与响应正文。

## 8. 评分与利润模型

### 8.1 聚类与去重

1. 标题归一化：转小写、去表情与标点、压缩空白、剔除噪音词（“全新”“秒发”“包更新”“永久有效”等）。
2. 指纹：对归一化标题的核心词集合取 SHA-256 前 16 位，作为 `fingerprint`。
3. 聚类：同 `category_id` 下指纹相同，或核心词 Jaccard 相似度 ≥ 0.7，归入同一 `cluster_key`。
4. 簇内价格中位数即“市场价参考”；簇规模越大，说明同款供给越拥挤。
5. 重算范围：每轮扫描结束后，只对受影响的 `cluster_key` 重算中位价与簇规模，并更新该簇内候选；查询走 `(user_id, fingerprint)` 与 `(user_id, category_id)` 索引，避免全量重算。中位价与评分仍是纯函数，输入为簇内商品列表，可表驱动测试。

### 8.2 机会分（0–100，确定性）

| 维度 | 上限 | 计算 |
|---|---|---|
| 价差 | 40 | `clamp((中位价 - 标价) / 中位价, 0, 1) × 40` |
| 热度增速 | 20 | `clamp(每小时想要增量 / 5, 0, 1) × 20` |
| 新鲜度 | 15 | `exp(-上架小时数 / 24) × 15` |
| 卖家质量 | 10 | 信用与鱼小铺类型归一化后 × 10 |
| 内容完整度 | 5 | 标题关键词覆盖 + 描述完整性 |
| 供给拥挤惩罚 | −15 | `clamp((簇规模 - 1) / 10, 0, 1) × 15` |
| 风险惩罚 | −60 | 命中风险标记逐项扣分，封顶 60 |

风险标记至少覆盖：疑似侵权关键词、站外引导、低价诱导（< 9.9 元）、类目错放、卖家新号、缺少有效描述。

分数与拆解一并落库；`score_breakdown_json` 保存每个维度的原始值与得分，便于解释“为什么推荐它”。

### 8.3 虚拟资源利润测算

```text
预估收入 = 簇内中位价 × 目标折扣（默认 95%）
平台服务费 = 预估收入 × 费率（默认 160bp，可按账号类型配置）
退款缓冲 = 预估收入 × 退款率（默认 5%）
议价缓冲 = 预估收入 × 议价率（默认 8%）
交付成本 = 按类目配置，默认 0
预估毛利 = 预估收入 - 服务费 - 退款缓冲 - 议价缓冲 - 采购价 - 交付成本
预估 ROI = 预估毛利 × 10000 / 采购价
```

全部使用 `int64` 分与四舍五入到分；参数存 `user_settings`，提供默认值与范围校验。ROI 与毛利必须在界面标注“估算，不含人工时间与侵权风险”。

### 8.4 明确的口径声明

- `want_count` 是热度代理，**不是销量**；通知与页面固定展示该声明。
- 同一资源的成交可能发生在线下或私聊，系统无法观测，因此不输出“预计销量”，只输出“热度增速”。

## 9. 传输层

### 9.1 capability

新增只读能力：`market_keyword_list`、`market_candidate_list`、`market_candidate_get`、`market_watch_shop_list`、`market_scan_status`。

新增写能力：`market_keyword_set`、`market_keyword_delete`、`market_watch_shop_set`、`market_watch_shop_delete`、`market_candidate_update`、`market_scan_run`。

全部 `MinPreset` 留空，表示客服 Agent 不可调用；`market_scan_run` 为写等级并需显式确认。

作用域统一声明为 `ScopeGlobal`：市场数据按用户隔离，不绑定单一账号；采集账号的归属校验在应用层复用 `requireAccount` 语义，与 `item_publish_single` 的既有做法一致。这样接口 DTO 不需要在每个请求上重复携带账号参数，账号只出现在设置与扫描用例中。

### 9.2 HTTP API（均登记 `api/openapi.yaml`）

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/market/candidates` | 候选分页，支持状态、关键词、最低分过滤 |
| GET | `/api/v1/market/candidates/{id}` | 候选详情与评分拆解 |
| PATCH | `/api/v1/market/candidates/{id}` | 更新状态与备注 |
| GET/POST/PUT/DELETE | `/api/v1/market/keywords` | 关键词配置 |
| GET/POST/PUT/DELETE | `/api/v1/market/watch-shops` | 标杆店铺配置 |
| POST | `/api/v1/market/import` | M1 人工喂入链接或 CSV，单次最多 20 条，同步返回逐条处理结果 |
| POST | `/api/v1/market/scan` | 手动触发一次扫描（`confirm=true` 语义） |
| GET | `/api/v1/market/scan-runs` | 扫描记录与熔断状态 |
| GET/PUT | `/api/v1/market/settings` | 采集账号、预算、费率与缓冲参数 |

### 9.3 MCP 工具

只投影上述用例，命名与 HTTP 能力一致；`market_scan_run` 标记 `Destructive` 并要求 `confirm=true`；其余读工具只读。工具结果进入模型前做大小截断与脱敏。

### 9.4 通知

新增事件：`market_new_candidates`（每日摘要，含 Top N 与分数）、`market_scan_blocked`（熔断告警）。每日摘要由市场调度器的每日 tick 生成，本地时间默认 09:00，可在 `market_settings.digest_time` 配置，聚合最近 24 小时新增候选的 Top N。复用现有通知渠道与站内通知中心，不新建投递链路。

## 10. 前端

新增 `frontend/app/features/market/`：

```text
pages/Market.tsx
components/CandidateTable / CandidateDetailDrawer / KeywordManager / WatchShopManager / ScanStatusBar
hooks.ts / api.ts / models.ts
```

- 路由 `/app/market`，导航放在商品分组下。
- 列表列：商品、标价、市场价、预估毛利、ROI、机会分、热度增速、上架时长、风险标记、状态。
- 详情抽屉：评分拆解、价格走势、同簇商品对比、风险说明、原文链接。
- 配置抽屉：关键词、店铺、采集账号、预算与费率。
- 顶部固定提示：“热度为代理指标，不等于成交；授权与侵权风险需自行核实”。
- 新用户流程覆盖成功、失败、空列表、熔断与过期响应；请求带取消与代次保护。

## 11. 分阶段交付

**M1（首个可交付切片）**：迁移、`market_settings` 与采集账号绑定、`/market/import` 人工喂入链接或 CSV、详情回补、聚类、评分、利润测算、候选列表与详情、手动扫描。M1 与 M2 使用同一套账号前置：必须先显式绑定采集账号，否则设置页显示依赖行并拒绝导入；不允许借用或回落主营账号。此阶段不自动扫词，请求量由人工触发决定，用于验证模型是否可信。

**M2**：关键词自动扫描、限流与熔断、每日摘要通知、MCP 只读工具与写配置工具。

**M3**：标杆店铺监控、店铺维度对比、运营 Agent 接入。

每个阶段独立提交、独立可验证；M1 未验证通过前不进入 M2。

## 12. 验证

- 解析层：用本地 `httptest` 固定响应形状，覆盖缺字段、空页、令牌过期与风控错误；不提交真实凭证。
- 评分与利润：表驱动测试覆盖边界（零价、负毛利、簇规模 1、风险封顶）。
- 仓储：SQLite 聚焦测试；有 `TEST_POSTGRES_URL` 时补 PostgreSQL 回归。
- 调度：单飞、预算、抖动、熔断冷却与恢复的确定性测试。
- 契约：HTTP 与 MCP 的具名 DTO、错误信封与 OpenAPI 登记测试。
- 覆盖率：`internal/db` 与 `internal/xianyu/mtop` 新增文件语句覆盖率 100%。
- 前端：hook 测试覆盖成功、失败、取消、切换与过期响应；涉及路由时跑 `webui-e2e-test`。
- 真实端点验证：提供 `TEST_MARKET_COOKIE` 的 opt-in 集成测试，默认不运行，属于“仅真实平台账号”例外，需在核心链路清单登记。

## 13. 风险与运维

| 风险 | 处置 |
|---|---|
| 搜索端点参数或版本变化 | 端点与解析集中在单文件；契约测试固定响应形状；失败只降级为“采集不可用”，不影响交易链路 |
| 账号触发风控 | 专用账号 + 低频 + 抖动 + 熔断 + 冷却；告警到管理员渠道 |
| 同款聚类不准 | 先只做标题指纹与 Jaccard；误聚时人工可拆分，指标上观察簇规模分布 |
| 推荐侵权资源 | 风险关键词表 + 分数惩罚 + 界面强制声明；不做“可购买”结论 |
| 数据膨胀 | 快照 30 天、扫描记录 30 天、候选 90 天保留；纳入 `CleanupRetention` |
| 多用户争抢同一采集账号 | `market_settings` 以 `user_id` 为主键、`source_cookie_id` 唯一；已知 `source_seller_id` 时跨用户重复绑定直接拒绝，未知时允许保存但在扫描记录中告警 |

## 14. 留给构建者的开放问题

以下问题不改变目标与架构，但会影响实现细节，可在实现期通过实号抓包或小规模试验确定：

1. 市场搜索端点的真实参数、版本与分页上限（不得把 Cookie 写入仓库）。
2. 搜索结果是否直接返回 `want_count`、地区与卖家类型，还是需要逐条详情回补。
3. 虚拟资源常用类目 ID 的映射，以及“个人闲置”和“鱼小铺”在响应中的可区分字段。
4. 平台服务费率的实际口径是否随账号类型变化，默认 160bp 是否为合理起点。

以上问题若在 M1 期间无法用真实账号确认，则以固定 fixture 与可配置参数先跑通，不阻塞交付。

## 15. 评审后定案（构建者可按此执行）

以下为设计评审提出的歧义点及本文件的定案，构建者不再另行猜测：

1. **配置与熔断状态独立建表**：新增 `market_settings`，不塞进 `user_settings`，因为日请求计数与冷却时间需要原子自增和重启保持；迁移因此为七张表。
2. **M1 同样要求绑定采集账号**：人工导入也要回补详情，没有凭证就无法工作；设置页未绑定时拒绝导入，与 M2 的前置一致。
3. **M1 有独立导入入口**：`POST /api/v1/market/import`，单次最多 20 条，逐条返回成功或失败原因，不静默跳过。
4. **作用域统一 `ScopeGlobal`**：市场数据按用户隔离，不按账号；采集账号只在设置与扫描用例中校验归属，沿用 `item_publish_single` 的先例。
5. **聚类按受影响簇增量重算**：不新增 `market_clusters` 表，避免又多一份可能与商品不一致的派生状态；中位价与簇规模存于候选行。
6. **不落原始响应**：只存裁剪后的公开字段，降低凭证与隐私泄漏面，也让清理策略只需覆盖快照、运行与候选。
7. **每日摘要由市场调度器负责**：用一个每日 tick 聚合，不改造 `internal/notify` 的事件驱动模型。
8. **重复绑定判定**：优先用 `source_cookie_id`；拿到 `source_seller_id` 后按卖家身份补判，避免同一平台账号重新登录产生新行后重复绑定。
9. **门禁口径修正**：迁移编号为 `00081`；核心链路覆盖率为 `internal/db` 与 `internal/adapter` 的新增文件，`internal/xianyu/mtop` 不在清单内但仍需聚焦测试。
