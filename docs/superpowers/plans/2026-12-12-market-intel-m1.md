# 市场情报 M1 实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 管理员人工喂入竞品链接后，得到带市场价对比、机会分、虚拟资源利润测算与风险标记的选品候选清单。

**Architecture:** 新增七张 `market_*` 表与独立应用包；评分、聚类、利润为确定性纯函数；应用服务通过窄端口调用详情与凭证；HTTP 走 `/api/v1/market/*` 并登记 OpenAPI；前端新增独立 feature 页面。M1 不做关键词自动扫描、不做 MCP 工具、不做任何交易动作。

**Tech Stack:** Go 1.26 · chi · SQLite/PostgreSQL 双方言 · React 19 · Vite · Vitest · openapi-typescript

**Spec:** `docs/superpowers/specs/2026-12-12-market-intel-design.md`

## Global Constraints

- 迁移编号固定 `00081`，SQLite 与 PostgreSQL 各一份，最终 schema 一致；`internal/db/migrate_test.go` 的期望版本从 80 改为 81。
- `internal/db` 与 `internal/adapter` 属核心链路包：本计划新增文件语句覆盖率必须 100%，测试与实现同批提交。
- 金额一律 `int64` 分，解析复用 `internal/money.ParseYuanToCents`；禁止浮点参与金额运算。
- 本机禁止并发跑多个 `go` 命令；测试命令加 `-count=1`。
- 新增声明一律中文语义注释；注释写业务含义、单位、归属与敏感性约束。
- 新 HTTP 接口使用 `/api/v1` 前缀、具名 DTO、统一错误信封；`api/openapi.yaml` 是唯一契约源。
- 前端依赖方向 app → features → shared；组件不得直接调用 fetch，只能走 `shared/api-contract/client`。
- M1 不注册 capability 与 MCP 工具：`PlatformCatalog` 只登记已接入消费方的能力，MCP 在 M2 与工具同批登记。
- M1 不实现关键词扫描、店铺监控、每日摘要与自动通知；`POST /market/scan` 仅刷新已导入商品的过期详情。
- **评分降级说明（重要）**：现有 `ItemDetailSnapshot` 不含想要数、上架时间与卖家类型，M1 的 `velocity` 与 `freshness` 恒为 0，卖家质量按 `unknown` 计 4 分；界面必须显示“热度与上架时间待接入”。M2 接入真实字段后再启用这两个维度。
- **样本不足保护**：簇规模小于 3 时价差维度记 0，候选标注“样本不足”，禁止用单条商品自身价格充当市场中位价。

## Review Focus

1. 链接带追踪参数或同时带多个查询参数时，仍必须提取出正确的 `item_id`；提取失败要逐条报错，不能整批失败。
2. 同一商品重复导入时，必须更新商品并追加快照，不新增重复候选。
3. 单条详情拉取失败时，其余链接继续处理，失败项返回可读错误码。
4. 簇规模小于 3 时不得输出价差得分，界面显示“样本不足”。
5. 采集账号未绑定、不属于当前用户或凭证缺失时，必须拒绝且不触达平台。

---

### Task 1: 迁移与设置持久化

**Files:**
- Create: `internal/db/migrations/sqlite/00081_market_intel.sql`
- Create: `internal/db/migrations/postgres/00081_market_intel.sql`
- Modify: `internal/db/migrate_test.go:325`（`want 80` 改为 `want 81`）
- Create: `internal/db/market_settings.go`
- Create: `internal/db/market_settings_test.go`

**Interfaces:**
- Consumes: `Dialect`、`Store` 的既有构造方式（参照 `internal/db/product_profiles.go`）。
- Produces:
  - `type MarketSettings struct { UserID int64; SourceCookieID, SourceSellerID string; Enabled bool; DailyRequestDate string; DailyRequestCount, DailyRequestBudget int; BlockedUntil int64; BlockedReason, DigestTime string; FeeRateBP, RefundRateBP, BargainRateBP, TargetDiscountBP int64; CreatedAt, UpdatedAt int64 }`
  - `type MarketSettingsStore struct`；`func NewMarketSettingsStore(db *sql.DB, dialect Dialect) *MarketSettingsStore`
  - `func (s *MarketSettingsStore) Get(ctx context.Context, userID int64) (MarketSettings, bool, error)`
  - `func (s *MarketSettingsStore) Upsert(ctx context.Context, settings MarketSettings) error`
  - `func (s *MarketSettingsStore) IncrementDailyRequests(ctx context.Context, userID int64, today string, delta, budget int) (used int, ok bool, err error)`

- [ ] **Step 1: 写迁移文件（双方言）**

SQLite 版本按以下 DDL 编写；PostgreSQL 版本把 `INTEGER PRIMARY KEY AUTOINCREMENT` 改为 `BIGSERIAL PRIMARY KEY`、其余 `INTEGER` 改为 `BIGINT`，`INTEGER NOT NULL DEFAULT 0/1` 的布尔列改为 `BOOLEAN NOT NULL DEFAULT FALSE/TRUE`，两版表名、列名、唯一约束完全一致。文件以 `-- +goose Up` / `-- +goose Down` 包裹。

```sql
CREATE TABLE IF NOT EXISTS market_settings (
    user_id INTEGER PRIMARY KEY REFERENCES users(id),
    source_cookie_id TEXT NOT NULL DEFAULT '',
    source_seller_id TEXT NOT NULL DEFAULT '',
    enabled INTEGER NOT NULL DEFAULT 1,
    daily_request_date TEXT NOT NULL DEFAULT '',
    daily_request_count INTEGER NOT NULL DEFAULT 0,
    daily_request_budget INTEGER NOT NULL DEFAULT 200,
    blocked_until INTEGER NOT NULL DEFAULT 0,
    blocked_reason TEXT NOT NULL DEFAULT '',
    digest_time TEXT NOT NULL DEFAULT '09:00',
    fee_rate_bp INTEGER NOT NULL DEFAULT 160,
    refund_rate_bp INTEGER NOT NULL DEFAULT 500,
    bargain_rate_bp INTEGER NOT NULL DEFAULT 800,
    target_discount_bp INTEGER NOT NULL DEFAULT 9500,
    created_at INTEGER NOT NULL DEFAULT 0,
    updated_at INTEGER NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_market_settings_source_cookie
    ON market_settings(source_cookie_id) WHERE source_cookie_id <> '';

CREATE TABLE IF NOT EXISTS market_keywords (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER NOT NULL REFERENCES users(id),
    keyword TEXT NOT NULL,
    price_min_cents INTEGER NOT NULL DEFAULT 0,
    price_max_cents INTEGER NOT NULL DEFAULT 0,
    region TEXT NOT NULL DEFAULT '',
    category_id TEXT NOT NULL DEFAULT '',
    exclude_words TEXT NOT NULL DEFAULT '',
    scan_interval_minutes INTEGER NOT NULL DEFAULT 60,
    enabled INTEGER NOT NULL DEFAULT 1,
    last_scanned_at INTEGER NOT NULL DEFAULT 0,
    created_at INTEGER NOT NULL DEFAULT 0,
    updated_at INTEGER NOT NULL DEFAULT 0,
    UNIQUE(user_id, keyword)
);

CREATE TABLE IF NOT EXISTS market_watch_shops (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER NOT NULL REFERENCES users(id),
    seller_id TEXT NOT NULL,
    seller_nick TEXT NOT NULL DEFAULT '',
    label TEXT NOT NULL DEFAULT '',
    enabled INTEGER NOT NULL DEFAULT 1,
    last_scanned_at INTEGER NOT NULL DEFAULT 0,
    created_at INTEGER NOT NULL DEFAULT 0,
    updated_at INTEGER NOT NULL DEFAULT 0,
    UNIQUE(user_id, seller_id)
);

CREATE TABLE IF NOT EXISTS market_listings (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER NOT NULL REFERENCES users(id),
    source_cookie_id TEXT NOT NULL,
    item_id TEXT NOT NULL,
    title TEXT NOT NULL DEFAULT '',
    price_cents INTEGER NOT NULL DEFAULT 0,
    category_id TEXT NOT NULL DEFAULT '',
    region TEXT NOT NULL DEFAULT '',
    seller_id TEXT NOT NULL DEFAULT '',
    seller_nick TEXT NOT NULL DEFAULT '',
    seller_kind TEXT NOT NULL DEFAULT 'unknown',
    want_count INTEGER NOT NULL DEFAULT 0,
    published_at INTEGER NOT NULL DEFAULT 0,
    first_seen_at INTEGER NOT NULL DEFAULT 0,
    last_seen_at INTEGER NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'active',
    fingerprint TEXT NOT NULL DEFAULT '',
    risk_flags_json TEXT NOT NULL DEFAULT '[]',
    detail_json TEXT NOT NULL DEFAULT '',
    UNIQUE(user_id, source_cookie_id, item_id)
);
CREATE INDEX IF NOT EXISTS idx_market_listings_user_fingerprint ON market_listings(user_id, fingerprint);
CREATE INDEX IF NOT EXISTS idx_market_listings_user_category ON market_listings(user_id, category_id);

CREATE TABLE IF NOT EXISTS market_listing_snapshots (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    listing_id INTEGER NOT NULL REFERENCES market_listings(id) ON DELETE CASCADE,
    observed_at INTEGER NOT NULL,
    price_cents INTEGER NOT NULL DEFAULT 0,
    want_count INTEGER NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'active'
);
CREATE INDEX IF NOT EXISTS idx_market_listing_snapshots_listing ON market_listing_snapshots(listing_id, observed_at);

CREATE TABLE IF NOT EXISTS market_candidates (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER NOT NULL REFERENCES users(id),
    listing_id INTEGER NOT NULL REFERENCES market_listings(id) ON DELETE CASCADE,
    cluster_key TEXT NOT NULL DEFAULT '',
    cluster_median_cents INTEGER NOT NULL DEFAULT 0,
    cluster_size INTEGER NOT NULL DEFAULT 0,
    score INTEGER NOT NULL DEFAULT 0,
    score_breakdown_json TEXT NOT NULL DEFAULT '{}',
    est_revenue_cents INTEGER NOT NULL DEFAULT 0,
    est_cost_cents INTEGER NOT NULL DEFAULT 0,
    est_margin_cents INTEGER NOT NULL DEFAULT 0,
    est_roi_bp INTEGER NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'new',
    note TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL DEFAULT 0,
    updated_at INTEGER NOT NULL DEFAULT 0,
    UNIQUE(user_id, listing_id)
);
CREATE INDEX IF NOT EXISTS idx_market_candidates_user_score ON market_candidates(user_id, status, score DESC);

CREATE TABLE IF NOT EXISTS market_scan_runs (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER NOT NULL REFERENCES users(id),
    source_cookie_id TEXT NOT NULL DEFAULT '',
    kind TEXT NOT NULL,
    target TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL,
    scanned_count INTEGER NOT NULL DEFAULT 0,
    new_count INTEGER NOT NULL DEFAULT 0,
    candidate_count INTEGER NOT NULL DEFAULT 0,
    stop_reason TEXT NOT NULL DEFAULT '',
    error_kind TEXT NOT NULL DEFAULT '',
    started_at INTEGER NOT NULL DEFAULT 0,
    finished_at INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_market_scan_runs_user ON market_scan_runs(user_id, started_at DESC);
```

- [ ] **Step 2: 更新迁移版本断言并运行迁移测试**

把 `internal/db/migrate_test.go:325` 的 `want 80` 改为 `want 81`。

Run: `go test ./internal/db -run 'TestMigration' -v -count=1`
Expected: PASS，最终版本为 81。

- [ ] **Step 3: 写设置仓储的失败测试**

在 `internal/db/market_settings_test.go` 覆盖：

- `TestMarketSettingsStoreRoundTrip`：Upsert 后 Get 返回全部字段，`CreatedAt` 非零。
- `TestMarketSettingsStoreUpsertKeepsCreatedAt`：第二次 Upsert 修改费率后 `CreatedAt` 不变、`UpdatedAt` 变大。
- `TestMarketSettingsStoreIncrementDailyRequestsResetsOnNewDate`：昨天计数 199、今天 `today` 不同 → 返回 1。
- `TestMarketSettingsStoreIncrementDailyRequestsRejectsOverBudget`：计数 200、预算 200 → `ok=false`，计数仍为 200。

- [ ] **Step 4: 运行测试确认失败**

Run: `go test ./internal/db -run 'TestMarketSettingsStore' -v -count=1`
Expected: FAIL，`undefined: MarketSettingsStore`。

- [ ] **Step 5: 实现 `market_settings.go`**

Upsert 用 `INSERT ... ON CONFLICT(user_id) DO UPDATE`，`created_at` 只在插入时赋值；`IncrementDailyRequests` 用单条条件 UPDATE：日期不同则重置为 `delta`，同日且 `count + delta <= budget` 才自增，受影响行数为 0 返回 `ok=false`，随后再读一次当前计数返回。两种方言的占位符差异用既有 `Dialect` 辅助处理。

- [ ] **Step 6: 运行测试确认通过**

Run: `go test ./internal/db -run 'TestMarketSettingsStore' -v -count=1`
Expected: PASS。

- [ ] **Step 7: 提交**

```bash
git add internal/db/migrations/sqlite/00081_market_intel.sql internal/db/migrations/postgres/00081_market_intel.sql internal/db/migrate_test.go internal/db/market_settings.go internal/db/market_settings_test.go
git commit -m "feat(db): 新增市场情报七张表与设置仓储"
```

---

### Task 2: 商品、快照、候选与运行持久化

**Files:**
- Create: `internal/db/market_listings.go`
- Create: `internal/db/market_candidates.go`
- Create: `internal/db/market_runs.go`
- Create: `internal/db/market_repository_test.go`

**Interfaces:**
- Consumes: Task 1 的迁移与 `MarketSettingsStore` 的构造方式。
- Produces:
  - `type MarketListing struct { ID, UserID int64; SourceCookieID, ItemID, Title, CategoryID string; PriceCents int64; Region, SellerID, SellerNick, SellerKind string; WantCount int; PublishedAt, FirstSeenAt, LastSeenAt int64; Status, Fingerprint, RiskFlagsJSON, DetailJSON string }`
  - `type MarketListingStore struct`；`func NewMarketListingStore(db *sql.DB, dialect Dialect) *MarketListingStore`
  - `func (s *MarketListingStore) Upsert(ctx, listing MarketListing) (id int64, created bool, err error)`
  - `func (s *MarketListingStore) GetByItem(ctx, userID int64, sourceCookieID, itemID string) (MarketListing, bool, error)`
  - `func (s *MarketListingStore) ListActive(ctx, userID int64, limit int) ([]MarketListing, error)`
  - `func (s *MarketListingStore) InsertSnapshot(ctx, listingID, observedAt, priceCents int64, wantCount int, status string) error`
  - `type MarketCandidate struct { ID, UserID, ListingID int64; ClusterKey string; ClusterMedianCents int64; ClusterSize, Score int; ScoreBreakdownJSON string; EstRevenueCents, EstCostCents, EstMarginCents, EstROIBP int64; Status, Note string; CreatedAt, UpdatedAt int64 }`
  - `type MarketCandidateFilter struct { Status string; MinScore, Page, PageSize int }`
  - `type MarketCandidatePage struct { Total, Page, PageSize int; Items []MarketCandidate }`
  - `type MarketCandidateStore struct`；`func NewMarketCandidateStore(db *sql.DB, dialect Dialect) *MarketCandidateStore`
  - `func (s *MarketCandidateStore) Upsert(ctx, candidate MarketCandidate) (int64, error)`
  - `func (s *MarketCandidateStore) List(ctx, userID int64, filter MarketCandidateFilter) (MarketCandidatePage, error)`
  - `func (s *MarketCandidateStore) Get(ctx, userID, id int64) (MarketCandidate, error)`
  - `func (s *MarketCandidateStore) UpdateStatus(ctx, userID, id int64, status, note string) error`
  - `func (s *MarketCandidateStore) ListByCluster(ctx, userID int64, clusterKey string) ([]MarketCandidate, error)`
  - `type MarketScanRun struct { ID, UserID int64; SourceCookieID, Kind, Target, Status string; ScannedCount, NewCount, CandidateCount int; StopReason, ErrorKind string; StartedAt, FinishedAt int64 }`
  - `type MarketScanRunStore struct`；`func NewMarketScanRunStore(db *sql.DB, dialect Dialect) *MarketScanRunStore`
  - `func (s *MarketScanRunStore) Start(ctx, run MarketScanRun) (int64, error)`
  - `func (s *MarketScanRunStore) Finish(ctx, id int64, status, stopReason, errorKind string, scannedCount, newCount, candidateCount int) error`
  - `func (s *MarketScanRunStore) List(ctx, userID int64, limit int) ([]MarketScanRun, error)`

- [ ] **Step 1: 写仓储失败测试**

`internal/db/market_repository_test.go` 覆盖：

- `TestMarketListingUpsertCreatesThenUpdates`：首次 `created=true`，同键二次 Upsert `created=false` 且价格更新，`FirstSeenAt` 保留。
- `TestMarketListingGetByItemIsUserScoped`：另一用户查同商品返回 `found=false`。
- `TestMarketListingInsertSnapshotAppendsRows`：连续两条快照后计数为 2。
- `TestMarketCandidateUpsertIsUniquePerListing`：同商品二次 Upsert 返回同一 ID，不新增行。
- `TestMarketCandidateListFiltersAndPaginates`：按状态与最低分过滤，`Total` 正确。
- `TestMarketCandidateUpdateStatusRejectsOtherUser`：跨用户更新返回 `ErrMarketCandidateNotFound`。
- `TestMarketScanRunStartFinishAndList`：结束后状态与计数可读回。

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/db -run 'TestMarket(Listing|Candidate|ScanRun)' -v -count=1`
Expected: FAIL，类型未定义。

- [ ] **Step 3: 实现三个仓储文件**

列表查询统一按 `user_id` 过滤；候选分页用 `COUNT(*)` + `LIMIT/OFFSET`；`Upsert` 冲突时更新可变字段但保留 `first_seen_at` 与 `created_at`；跨用户访问返回具名错误 `ErrMarketCandidateNotFound` 与 `ErrMarketListingNotFound`。SQL 占位符差异走既有方言辅助。

- [ ] **Step 4: 运行测试确认通过**

Run: `go test ./internal/db -run 'TestMarket(Listing|Candidate|ScanRun)' -v -count=1`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/db/market_listings.go internal/db/market_candidates.go internal/db/market_runs.go internal/db/market_repository_test.go
git commit -m "feat(db): 新增市场商品、候选与扫描运行仓储"
```

---

### Task 3: 聚类、评分、风险与利润纯函数

**Files:**
- Create: `internal/application/market/cluster.go`
- Create: `internal/application/market/scoring.go`
- Create: `internal/application/market/profit.go`
- Create: `internal/application/market/risk.go`
- Create: `internal/application/market/cluster_test.go`
- Create: `internal/application/market/scoring_test.go`
- Create: `internal/application/market/profit_test.go`

**Interfaces:**
- Consumes: 标准库、`internal/money`（如需要）。
- Produces:
  - `type ClusterItem struct { ItemID, CategoryID, Title string; PriceCents int64 }`
  - `type Cluster struct { Key string; MedianCents int64; ItemIDs []string }`
  - `func NormalizeTitle(raw string) string`
  - `func TitleFingerprint(normalized string) string`
  - `func TokenSimilarity(a, b string) float64`
  - `func ClusterListings(items []ClusterItem) []Cluster`
  - `type ListingFacts struct { ItemID, Title, CategoryID, SellerKind string; PriceCents int64; WantDeltaPerHour float64; PublishedAt int64; DescriptionLength int; RiskFlags []RiskFlag }`
  - `type ClusterFacts struct { Key string; MedianCents int64; Size int }`
  - `type ScoreBreakdown struct { PriceGap, Velocity, Freshness, SellerQuality, ContentQuality, CrowdingPenalty, RiskPenalty, Total int }`
  - `func ScoreOpportunity(facts ListingFacts, cluster ClusterFacts, now time.Time) ScoreBreakdown`
  - `type RiskFlag string`；六个常量 `RiskCopyrightSuspected`、`RiskOffsiteContact`、`RiskLowPriceBait`、`RiskCategoryMismatch`、`RiskNewSeller`、`RiskMissingDescription`
  - `func DetectRiskFlags(title, description string, priceCents int64) []RiskFlag`
  - `type ProfitParams struct { FeeRateBP, RefundRateBP, BargainRateBP, TargetDiscountBP, DeliveryCostCents int64 }`
  - `type ProfitEstimate struct { RevenueCents, FeeCents, RefundBufferCents, BargainBufferCents, CostCents, MarginCents, ROIBP int64 }`
  - `func EstimateProfit(procurementCents, medianCents int64, params ProfitParams) ProfitEstimate`

- [ ] **Step 1: 写聚类失败测试**

`cluster_test.go`：

- `TestNormalizeTitleRemovesNoiseAndPunctuation`：`"【秒发】全新 某课程 包更新！"` → `"某课程"`。
- `TestTitleFingerprintStableAcrossNoise`：两条仅噪音不同的标题指纹相同；不同核心词指纹不同。
- `TestTokenSimilarityIdenticalIsOne`：同一标题相似度为 1，完全不同为 0。
- `TestClusterListingsMergesSimilarTitlesWithinCategory`：`"2025考研数学全程班课程资料"` 与 `"2025考研数学全程班网课资料"` 同簇，簇规模 2，中位价为两者中位数。
- `TestClusterListingsKeepsCategoriesSeparate`：相同标题不同类目分属两簇。

- [ ] **Step 2: 运行聚类测试确认失败**

Run: `go test ./internal/application/market -run 'TestNormalizeTitle|TestTitleFingerprint|TestTokenSimilarity|TestClusterListings' -v -count=1`
Expected: FAIL，类型未定义。

- [ ] **Step 3: 实现 `cluster.go`**

归一化：转小写 → 逐个 `ReplaceAll` 去掉噪音词（`全新`、`秒发`、`包更新`、`永久有效`、`自动发货`、`现货`、`特价`、`低价`）→ 非字母数字与 CJK 字符替换为空格 → 压缩空白 → Trim。指纹取 `sha256(归一化标题)` 前 16 位十六进制。相似度用字符二元组集合的 Jaccard。聚类先按 `fingerprint` 精确分组，再在同一 `CategoryID` 内把相似度 ≥ 0.7 的组并查集合并；簇键取 `categoryID + ":" + 组内字典序最小的指纹`；中位数对奇数取中间值、偶数取两中间值和的一半（整数分）。

- [ ] **Step 4: 运行聚类测试确认通过**

Run: `go test ./internal/application/market -run 'TestNormalizeTitle|TestTitleFingerprint|TestTokenSimilarity|TestClusterListings' -v -count=1`
Expected: PASS。

- [ ] **Step 5: 写评分失败测试**

`scoring_test.go`：

- `TestScoreOpportunityPriceGap`：中位价 10000、标价 2500、簇规模 5、卖家 `shop`、描述长度 60、标题长度 12、无风险、`WantDeltaPerHour=0`、`PublishedAt=0` → `PriceGap=30`、`Velocity=0`、`Freshness=0`、`SellerQuality=10`、`ContentQuality=5`、`CrowdingPenalty=6`、`Total=39`。
- `TestScoreOpportunityInsufficientCluster`：簇规模 2、标价 2500、卖家 `unknown`、标题与描述为空 → `PriceGap=0`、`CrowdingPenalty=2`、`SellerQuality=4`、`Total=2`。
- `TestScoreOpportunityCrowdingPenalty`：簇规模 11 → `CrowdingPenalty=15`。
- `TestScoreOpportunityRiskPenaltyCappedAt60`：同时命中多个风险 → `RiskPenalty=60`。
- `TestScoreOpportunityNeverNegative`：高价、簇规模大、风险拉满 → `Total=0`。
- `TestScoreOpportunityFreshnessNeedsPublishedAt`：`PublishedAt=0` 时 `Freshness=0`；设为 24 小时前且 now 固定 → `Freshness=6`。

- [ ] **Step 6: 运行评分测试确认失败**

Run: `go test ./internal/application/market -run 'TestScoreOpportunity' -v -count=1`
Expected: FAIL。

- [ ] **Step 7: 实现 `scoring.go` 与 `risk.go`**

权重常量：价差 40、热度 20、新鲜度 15、卖家 10、内容 5、拥挤惩罚 15、风险封顶 60。卖家质量：`shop=10`、`personal=7`、`unknown=4`。内容质量：标题 ≥ 10 且描述 ≥ 50 字符记 5；仅满足其一记 3；都不满足记 0。价差与热度用 `clamp(...,0,1)` 后乘上限并四舍五入；新鲜度用 `math.Exp(-hours/24)*15`，`PublishedAt<=0` 直接 0。总分 `max(0, 正向和 - 拥挤 - 风险)`。

风险关键字固定列表：侵权类（`影视`、`课程`、`破解`、`账号共享`、`永久会员`）、站外引导（`微信`、`QQ`、`加V`、`支付宝`）、低价诱导（价格 < 990 分）、描述过短（去空白后 < 20 字符）。类目错放与卖家新号由调用方通过 `ListingFacts` 传入，不在文本检测内。

- [ ] **Step 8: 写利润失败测试**

`profit_test.go`：

- `TestEstimateProfitDefaults`：中位价 10000、采购价 3000、默认参数 → `RevenueCents=9500`、`FeeCents=152`、`RefundBufferCents=475`、`BargainBufferCents=760`、`MarginCents=5113`、`ROIBP=17043`。
- `TestEstimateProfitZeroProcurement`：采购价 0 → `ROIBP=0`，`MarginCents` 正常计算。
- `TestEstimateProfitNegativeMargin`：采购价高于预估收入 → `MarginCents<0` 且 `ROIBP<0`。

- [ ] **Step 9: 运行利润测试确认失败**

Run: `go test ./internal/application/market -run 'TestEstimateProfit' -v -count=1`
Expected: FAIL。

- [ ] **Step 10: 实现 `profit.go`**

`revenue = round(median * targetDiscountBP / 10000)`；费率、退款、议价按同一 `roundBasisPoints` 计算；`margin = revenue - fee - refund - bargain - cost - delivery`；`ROI = round(margin*10000/procurement)`，采购价 ≤ 0 时 ROI 记 0。

- [ ] **Step 11: 运行本包全部测试并提交**

Run: `go test ./internal/application/market -v -count=1`
Expected: PASS。

```bash
git add internal/application/market/cluster.go internal/application/market/scoring.go internal/application/market/profit.go internal/application/market/risk.go internal/application/market/cluster_test.go internal/application/market/scoring_test.go internal/application/market/profit_test.go
git commit -m "feat(market): 新增标题聚类、机会评分与虚拟资源利润测算"
```

---

### Task 4: 导入与刷新应用服务

**Files:**
- Create: `internal/application/market/service.go`
- Create: `internal/application/market/import.go`
- Create: `internal/application/market/refresh.go`
- Create: `internal/application/market/import_test.go`
- Create: `internal/application/market/refresh_test.go`

**Interfaces:**
- Consumes: Task 1 的 `MarketSettings`、Task 2 的 `MarketListing`/`MarketCandidate`、Task 3 的聚类与评分函数。
- Produces:
  - 应用层模型（不依赖 `internal/db`）：`type Settings struct`（字段同 `db.MarketSettings`）、`type Listing struct`（字段同 `db.MarketListing`，含 `CategoryID`）、`type Candidate struct`（字段同 `db.MarketCandidate`）、`type ScanRun struct`（字段同 `db.MarketScanRun`）、`type CandidateFilter struct { Status string; MinScore, Page, PageSize int }`、`type CandidatePage struct { Total, Page, PageSize int; Items []Candidate }`
  - `type DetailFacts struct { ItemID, Title, Description, CategoryID, SellerID string; PriceCents int64 }`
  - `type DetailSource interface { FetchDetail(ctx context.Context, cookieValue, itemID string) (DetailFacts, error) }`
  - `type OwnedCredentialSource interface { LoadOwnedValue(ctx context.Context, userID int64, cookieID string) (value string, owned bool, err error) }`（归属与凭证一次取回；`owned=false` 表示账号不存在或不属于该用户）
  - `type SettingsRepository interface { Get(ctx, userID int64) (Settings, bool, error); Upsert(ctx, Settings) error; IncrementDailyRequests(ctx, userID int64, today string, delta, budget int) (int, bool, error) }`
  - `type ListingRepository interface { Upsert(ctx, Listing) (int64, bool, error); GetByItem(ctx, userID int64, sourceCookieID, itemID string) (Listing, bool, error); ListActive(ctx, userID int64, limit int) ([]Listing, error); InsertSnapshot(ctx, listingID, observedAt, priceCents int64, wantCount int, status string) error }`
  - `type CandidateRepository interface { Upsert(ctx, Candidate) (int64, error); List(ctx, userID int64, filter CandidateFilter) (CandidatePage, error); Get(ctx, userID, id int64) (Candidate, error); UpdateStatus(ctx, userID, id int64, status, note string) error; ListByCluster(ctx, userID int64, clusterKey string) ([]Candidate, error) }`（后续 Task 5/7 复用）
  - `type RunRepository interface { Start(ctx, ScanRun) (int64, error); Finish(ctx, id int64, status, stopReason, errorKind string, scannedCount, newCount, candidateCount int) error; List(ctx, userID int64, limit int) ([]ScanRun, error) }`
  - `var ErrSourceAccountRequired = errors.New("尚未绑定市场采集账号")`
  - `var ErrSourceAccountNotOwned = errors.New("市场采集账号不属于当前用户")`
  - `var ErrCredentialUnavailable = errors.New("市场采集账号凭证不可用")`
  - `type ImportItemResult struct { Link, ItemID, Status, ErrorCode, Message string }`；`Status` 取 `imported|updated|failed`
  - `type ImportResult struct { Results []ImportItemResult }`
  - `type ImportService struct`；`func NewImportService(settings SettingsRepository, listings ListingRepository, candidates CandidateRepository, runs RunRepository, details DetailSource, credentials OwnedCredentialSource) (*ImportService, error)`
  - `func (s *ImportService) ImportLinks(ctx context.Context, userID int64, links []string) (ImportResult, error)`
  - `func (s *ImportService) ListScanRuns(ctx context.Context, userID int64, limit int) ([]ScanRun, error)`
  - `type RefreshResult struct { Refreshed, Failed int }`
  - `type RefreshService struct`；`func NewRefreshService(settings SettingsRepository, listings ListingRepository, candidates CandidateRepository, runs RunRepository, details DetailSource, credentials OwnedCredentialSource) (*RefreshService, error)`
  - `func (s *RefreshService) RefreshStale(ctx context.Context, userID int64, limit int) (RefreshResult, error)`

- [ ] **Step 1: 写导入失败测试**

`import_test.go` 用内存 fake 覆盖：

- `TestImportLinksRequiresSourceAccount`：设置不存在 → 返回 `ErrSourceAccountRequired`，详情端口零调用。
- `TestImportLinksRejectsUnownedAccount`：凭证端口返回 `owned=false` → 返回 `ErrSourceAccountNotOwned`，详情端口零调用。
- `TestImportLinksContinuesAfterSingleFailure`：三条链接中第二条详情报错 → 结果 `imported/failed/imported`，失败项 `ErrorCode="detail_failed"`。
- `TestImportLinksExtractsIDFromURLWithQuery`：`https://www.goofish.com/item?id=123456&spm=a1` → 记录 `ItemID="123456"`。
- `TestImportLinksRejectsInvalidLink`：`"not-a-link"` → `failed`、`ErrorCode="invalid_link"`。
- `TestImportLinksMarksExistingAsUpdated`：同一商品第二次导入 → `Status="updated"`，快照新增一条，候选不重复。
- `TestImportLinksRecomputesInsufficientCluster`：只导入一条 → 候选 `ScoreBreakdown.PriceGap=0`，备注含“样本不足”。

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/application/market -run 'TestImportLinks' -v -count=1`
Expected: FAIL，`undefined: ImportService`。

- [ ] **Step 3: 实现 `service.go` 与 `import.go`**

`service.go` 只放端口定义、错误值与校验构造器（任一必需端口为空返回错误）。`import.go` 流程：读设置 → `LoadOwnedValue` 一次取回归属与凭证（`owned=false` 返回 `ErrSourceAccountNotOwned`，空凭证返回 `ErrCredentialUnavailable`）→ 逐条解析链接并拉详情 → `Upsert` 商品并写快照 → 全部处理完后 `ListActive` 重新聚类，对受影响簇内的商品重算候选（`ScoreOpportunity` + `EstimateProfit`，采购价取商品当前标价）→ 写扫描运行。跨用户、凭证缺失与预算超限都在触达平台前返回错误。

链接解析接受裸数字 ID（≥ 6 位）与含 `id` 查询参数的 URL；其余返回 `invalid_link`。详情错误统一映射为 `detail_failed`，不把平台错误文本直接透出。

- [ ] **Step 4: 运行导入测试确认通过**

Run: `go test ./internal/application/market -run 'TestImportLinks' -v -count=1`
Expected: PASS。

- [ ] **Step 5: 写刷新失败测试并实现**

`refresh_test.go` 覆盖：

- `TestRefreshStaleOnlyRefreshesOldListings`：`LastSeenAt` 在 24 小时内不刷新，超过则刷新一次。
- `TestRefreshStaleStopsOnCredentialUnavailable`：凭证端口报错 → 返回 `ErrCredentialUnavailable`，不逐个失败。
- `TestRefreshStaleSkipsWhenNoSourceAccount`：同导入的前置校验。

Run: `go test ./internal/application/market -run 'TestRefreshStale' -v -count=1`，先 FAIL 后实现 `refresh.go` 再 PASS。

- [ ] **Step 6: 运行本包全部测试并提交**

Run: `go test ./internal/application/market -v -count=1`
Expected: PASS。

```bash
git add internal/application/market/service.go internal/application/market/import.go internal/application/market/refresh.go internal/application/market/import_test.go internal/application/market/refresh_test.go
git commit -m "feat(market): 新增链接导入与过期商品刷新用例"
```

---

### Task 5: 候选与设置应用服务

**Files:**
- Create: `internal/application/market/candidate.go`
- Create: `internal/application/market/settings.go`
- Create: `internal/application/market/candidate_test.go`
- Create: `internal/application/market/settings_test.go`

**Interfaces:**
- Consumes: Task 4 的应用模型与仓储端口、Task 3 的评分拆解。
- Produces:
  - `type CandidateView struct { ID, ListingID int64; ItemID, Title string; PriceCents, MarketMedianCents int64; Score int; ScoreBreakdown ScoreBreakdown; EstRevenueCents, EstCostCents, EstMarginCents, EstROIBP int64; RiskFlags []RiskFlag; Status, Note string; UpdatedAt int64 }`
  - `type CandidateDetail struct { Candidate CandidateView; Peers []CandidateView }`
  - `type CandidatePageView struct { Total, Page, PageSize int; Items []CandidateView }`
  - `func NewCandidateService(candidates CandidateRepository, listings ListingRepository) (*CandidateService, error)`
  - `func (s *CandidateService) List(ctx, userID int64, filter CandidateFilter) (CandidatePageView, error)`
  - `func (s *CandidateService) Get(ctx, userID, id int64) (CandidateDetail, error)`
  - `func (s *CandidateService) UpdateStatus(ctx, userID, id int64, status, note string) error`
  - `type AccountOwnership interface { OwnsAccount(ctx context.Context, userID int64, cookieID string) (bool, error) }`（只判归属，不读取凭证）
  - `func NewSettingsService(settings SettingsRepository, ownership AccountOwnership) (*SettingsService, error)`
  - `func (s *SettingsService) Get(ctx, userID int64) (Settings, error)`（无行返回默认值，`UserID` 为入参）
  - `func (s *SettingsService) Update(ctx, userID int64, input Settings) (Settings, error)`

- [ ] **Step 1: 写候选服务失败测试**

`candidate_test.go`：

- `TestCandidateListMapsScoreBreakdown`：仓储返回一条拆解 JSON → 视图字段逐项匹配。
- `TestCandidateListRejectsInvalidPage`：页码 0 或页大小 > 200 → 归一化为默认值。
- `TestCandidateGetReturnsClusterPeers`：同簇两条候选 → `Peers` 含另一条且不含自己。
- `TestCandidateUpdateStatusRejectsUnknownStatus`：`status="weird"` → 错误，仓储零写入。
- `TestCandidateUpdateStatusAcceptsFourStates`：`new/starred/ignored/purchased` 全部通过。

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/application/market -run 'TestCandidate' -v -count=1`
Expected: FAIL。

- [ ] **Step 3: 实现 `candidate.go`**

状态白名单、分页归一化（默认 20、上限 200）、拆解 JSON 解析失败时返回错误而不是静默零值。`Get` 先取候选再按 `cluster_key` 取同簇。

- [ ] **Step 4: 写设置服务失败测试**

`settings_test.go`：

- `TestSettingsGetReturnsDefaultsWhenMissing`：无行 → 费率 160/500/800、折扣 9500、预算 200、摘要时间 `09:00`。
- `TestSettingsUpdateValidatesRanges`：费率 5000bp、折扣 4000bp、预算 0 → 返回错误。
- `TestSettingsUpdateRejectsUnownedSourceAccount`：非空账号但 `OwnsAccount` 返回 false → `ErrSourceAccountNotOwned`，且凭证端口零调用。
- `TestSettingsUpdateKeepsExistingWhenFieldsEmpty`：来源账号留空 → 保留旧值，不清空。

- [ ] **Step 5: 运行设置测试并实现**

Run: `go test ./internal/application/market -run 'TestSettings' -v -count=1`，先 FAIL，实现 `settings.go` 后 PASS。校验范围：费率 0–3000bp、退款 0–5000bp、议价 0–5000bp、折扣 5000–10000bp、日预算 1–2000、摘要时间匹配 `^([01]\d|2[0-3]):[0-5]\d$`。

- [ ] **Step 6: 运行本包全部测试并提交**

Run: `go test ./internal/application/market -v -count=1`
Expected: PASS。

```bash
git add internal/application/market/candidate.go internal/application/market/settings.go internal/application/market/candidate_test.go internal/application/market/settings_test.go
git commit -m "feat(market): 新增候选查询与市场设置用例"
```

---

### Task 6: 平台详情适配器与组合层接线

**Files:**
- Create: `internal/adapter/market_detail_source.go`
- Create: `internal/adapter/market_detail_source_test.go`
- Create: `internal/adapter/market_credential_source.go`
- Create: `internal/adapter/market_credential_source_test.go`
- Create: `internal/adapter/market_repository.go`
- Create: `internal/adapter/market_repository_test.go`
- Create: `internal/db/cookies_owns_test.go`
- Modify: `internal/db/cookies.go`（新增只查归属的 `Owns` 窄方法）
- Modify: `internal/adapter/transport_application_services.go`（新增 market 服务字段）
- Modify: `internal/adapter/transport_application_services_test.go`（如构造校验要求）
- Modify: `internal/composition/application_services.go`（构造 market 服务）
- Modify: `internal/composition/application_services_items.go`（如接线位置更合适）

**Interfaces:**
- Consumes: `mtop.ItemDetailSource.FetchItemDetailSnapshot`、`accountapp.PlatformCredentialService.LoadOwnedValue`、`db.Cookies`、Task 4 的 `DetailFacts`、Task 1/2 的仓储。
- Produces:
  - `type MarketDetailSource struct`；`func NewMarketDetailSource(client MarketItemDetailClient) *MarketDetailSource`
  - `type MarketItemDetailClient interface { FetchItemDetailSnapshot(ctx context.Context, cookies, itemID string) (mtop.ItemDetailSnapshot, error) }`
  - `func (s *MarketDetailSource) FetchDetail(ctx context.Context, cookieValue, itemID string) (marketapp.DetailFacts, error)`
  - `type MarketCredentialSource struct`；`func NewMarketCredentialSource(service *accountapp.PlatformCredentialService) *MarketCredentialSource`
  - `func (s *MarketCredentialSource) LoadOwnedValue(ctx context.Context, userID int64, cookieID string) (string, bool, error)`：`ErrCredentialNotFound`/`ErrForbidden` 映射为 `("", false, nil)`，其余错误原样返回
  - `type MarketAccountOwnership struct`；`func NewMarketAccountOwnership(cookies *db.Cookies) *MarketAccountOwnership`，实现 `OwnsAccount`，只查归属不读凭证
  - `db.Cookies.Owns(ctx context.Context, cookieID string, userID int64) (bool, error)`：`SELECT 1 FROM cookies WHERE id=? AND user_id=? LIMIT 1`
  - `type MarketRepository struct`；`func NewMarketRepository(settings *db.MarketSettingsStore, listings *db.MarketListingStore, candidates *db.MarketCandidateStore, runs *db.MarketScanRunStore) *MarketRepository`
  - `MarketRepository` 实现 `marketapp.SettingsRepository`、`ListingRepository`、`CandidateRepository`、`RunRepository`，负责 `db.*` 与应用模型互转；文件内加四条编译期断言 `var _ marketapp.SettingsRepository = (*MarketRepository)(nil)`
  - `adapter.TransportApplicationServices` 新增 `MarketImport *marketapp.ImportService`、`MarketCandidates *marketapp.CandidateService`、`MarketSettings *marketapp.SettingsService`

- [ ] **Step 1: 写适配器失败测试**

`market_detail_source_test.go`：

- `TestMarketDetailSourceMapsSnapshotToFacts`：快照 `Price="19.90"` → `PriceCents=1990`，标题、描述、类目、卖家透传。
- `TestMarketDetailSourceRejectsInvalidPrice`：价格为空或 `"abc"` → 返回错误，不返回部分事实。
- `TestMarketCredentialSourceMapsOwnershipErrors`：不存在或无权 → `owned=false` 且无错误；其他错误原样返回。
- `TestMarketAccountOwnershipDoesNotReadCredential`：账号存在且归属正确 → true；账户存在但属于他人 → false；查询不返回 Cookie 值。
- `TestCookiesOwnsIsUserScoped`：同账号对不同 `userID` 返回 false。
- `TestMarketRepositoryConvertsSettingsRoundTrip`：应用模型写入后读回字段一致，布尔与时间单位不漂移。
- `TestMarketRepositoryMapsNotFound`：仓储返回未找到时，应用端口返回 `found=false` 或具名错误，不返回零值成功。

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/adapter ./internal/db -run 'TestMarketDetailSource|TestMarketCredentialSource|TestMarketAccountOwnership|TestMarketRepository|TestCookiesOwns' -v -count=1`
Expected: FAIL。

- [ ] **Step 3: 实现适配器与归属窄方法**

只做类型映射与错误归类，不加业务判断；错误文本不得包含凭证；价格解析用 `money.ParseYuanToCents`。`MarketCredentialSource` 包装 `accountapp.PlatformCredentialService`，把 `ErrCredentialNotFound` 与 `ErrForbidden` 归一为 `owned=false`。`db.Cookies.Owns` 只执行 `SELECT 1 FROM cookies WHERE id=? AND user_id=? LIMIT 1`，不读取、不解密 `value` 列；`MarketAccountOwnership` 仅调用该方法。

- [ ] **Step 4: 运行测试确认通过**

Run: `go test ./internal/adapter ./internal/db -run 'TestMarketDetailSource|TestMarketCredentialSource|TestMarketAccountOwnership|TestMarketRepository|TestCookiesOwns' -v -count=1`
Expected: PASS。

- [ ] **Step 5: 接入组合层**

在 `internal/composition/application_services.go` 构造四个 db 仓储、`MarketRepository`、`MarketDetailSource`、`MarketCredentialSource`、`MarketAccountOwnership`，再构造三个 market 应用服务并填入 `TransportApplicationServices`；构造失败必须返回错误，不得静默跳过。参照 `itemCatalog` 的接线方式。

- [ ] **Step 6: 编译并提交**

Run: `go build ./...`
Expected: 通过。

```bash
git add internal/adapter/market_detail_source.go internal/adapter/market_detail_source_test.go internal/adapter/market_credential_source.go internal/adapter/market_credential_source_test.go internal/adapter/market_repository.go internal/adapter/market_repository_test.go internal/db/cookies.go internal/db/cookies_owns_test.go internal/adapter/transport_application_services.go internal/composition/application_services.go
git commit -m "feat(market): 接入市场详情适配器与组合层服务"
```

---

### Task 7: HTTP 契约与处理器

**Files:**
- Create: `internal/server/versioned_market_routes.go`
- Create: `internal/server/market_handlers.go`
- Create: `internal/server/market_models.go`
- Create: `internal/server/market_handlers_test.go`
- Create: `internal/server/openapi_market_contract_test.go`
- Modify: `internal/server/versioned_session_routes.go`（挂载 market 路由）
- Modify: `internal/server/application_ports.go`（新增三个 Port 与注入）
- Modify: `api/openapi.yaml`

**Interfaces:**
- Consumes: Task 4/5 的 `ImportService`、`RefreshService`、`CandidateService`、`SettingsService`；既有 `writeJSON`、`writeErr`、`writeErrCode`、`cookieForCurrentUser`。
- Produces:
  - `func (s *Server) mountVersionedMarket(r chi.Router)`
  - `type MarketImportRequest struct { Links []string `json:"links"` }`
  - `type MarketImportItemDTO struct { Link, ItemID, Status, ErrorCode, Message string }`
  - `type MarketImportResponse struct { Results []MarketImportItemDTO `json:"results"` }`
  - `type MarketCandidateDTO struct`（字段同 `CandidateView`，`risk_flags` 为字符串数组）
  - `type MarketCandidateListResponse struct { Total, Page, PageSize int; Candidates []MarketCandidateDTO }`
  - `type MarketSettingsDTO struct` 与 `type MarketSettingsUpdateRequest struct`
  - 路由：`GET /api/v1/market/candidates`、`GET /api/v1/market/candidates/{id}`、`PATCH /api/v1/market/candidates/{id}`、`GET/PUT /api/v1/market/settings`、`POST /api/v1/market/import`、`POST /api/v1/market/scan`、`GET /api/v1/market/scan-runs`

- [ ] **Step 1: 写处理器失败测试**

`market_handlers_test.go` 用现有测试服务器夹具：

- `TestMarketImportRequiresAuth`：未登录 → 401。
- `TestMarketImportReturnsPerLinkResults`：两条链接 → 200 且 `results` 长度 2。
- `TestMarketImportMapsSourceAccountRequired`：服务返回 `ErrSourceAccountRequired` → 400，错误码 `market_source_account_required`。
- `TestMarketCandidateListClampsPageSize`：`page_size=999` → 200 且 `page_size=200`。
- `TestMarketSettingsUpdateRejectsInvalidRange`：非法费率 → 400。
- `TestMarketRoutesAreRegistered`：逐条请求路由，确认不是 404。

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/server -run 'TestMarket' -v -count=1`
Expected: FAIL，路由 404 或类型未定义。

- [ ] **Step 3: 实现 DTO、处理器与路由**

请求体解析失败返回 400；应用错误按具名错误映射到稳定错误码；成功响应只写 `writeJSON`，不新增 `detail/msg/error` 别名。`POST /market/import` 限制 `links` 长度 1–20，超出返回 400 `market_import_limit`。`POST /market/scan` 调用 `RefreshStale(ctx, userID, 20)`，不触达关键词。

- [ ] **Step 4: 登记 OpenAPI**

在 `api/openapi.yaml` 增加上述路径、请求体与响应 schema，错误响应复用既有信封定义；运行 `npm run api:generate --prefix frontend` 重新生成 `frontend/shared/api-contract/generated/schema.ts`。

- [ ] **Step 5: 跑契约门禁**

Run: `make api-check`
Expected: PASS，`TestOpenAPIRoutesMatchRouter` 不报未登记路由。

- [ ] **Step 6: 运行处理器测试并提交**

Run: `go test ./internal/server -run 'TestMarket' -v -count=1`
Expected: PASS。

```bash
git add internal/server/versioned_market_routes.go internal/server/market_handlers.go internal/server/market_models.go internal/server/market_handlers_test.go internal/server/openapi_market_contract_test.go internal/server/versioned_session_routes.go internal/server/application_ports.go api/openapi.yaml frontend/shared/api-contract/generated/schema.ts
git commit -m "feat(market): 新增市场情报 HTTP 接口与 OpenAPI 契约"
```

---

### Task 8: 前端选品页

**Files:**
- Create: `frontend/app/features/market/api.ts`
- Create: `frontend/app/features/market/models.ts`
- Create: `frontend/app/features/market/hooks.ts`
- Create: `frontend/app/features/market/hooks.test.tsx`
- Create: `frontend/app/features/market/pages/Market.tsx`
- Create: `frontend/app/features/market/pages/Market.test.tsx`
- Create: `frontend/app/features/market/components/CandidateTable.tsx`
- Create: `frontend/app/features/market/components/CandidateDetailDrawer.tsx`
- Create: `frontend/app/features/market/components/ImportDialog.tsx`
- Create: `frontend/app/features/market/components/MarketSettingsDrawer.tsx`
- Modify: `frontend/app/router/routes.ts`
- Modify: `frontend/app/router/pageEntries.ts`
- Modify: `frontend/shared/ui/Sidebar.tsx`
- Modify: `frontend/routing.test.ts`（新增路由断言）

**Interfaces:**
- Consumes: Task 7 生成的 `contractClient` 类型、`shared/http/client` 的 `ApiError`、`shared/ui` 的表格与抽屉组件。
- Produces:
  - `AppRoute` 新增 `'market'`；`/app/market` 映射
  - `useMarketCandidates(options)` 返回列表、加载、错误、刷新与状态更新
  - `useMarketSettings()` 返回设置、保存与校验错误
  - `useMarketImport()` 返回导入动作与逐条结果

- [ ] **Step 1: 写 hook 失败测试**

`hooks.test.tsx` 覆盖：

- 成功：候选列表渲染为 UI 模型，分数与金额字段映射正确。
- 失败：API 抛 `ApiError` → 返回可读错误，不覆盖旧列表。
- 空列表：返回空数组而不是 `undefined`。
- 过期响应：先发请求 A 再发 B，A 后返回时被丢弃（用可控 Promise 验证）。
- 状态更新：调用 `updateStatus` 后本地行状态更新，不整页重载。

- [ ] **Step 2: 运行测试确认失败**

Run: `npm --prefix frontend run test -- app/features/market`
Expected: FAIL，模块不存在。

- [ ] **Step 3: 实现 api 与 hooks**

`api.ts` 只调用 `contractClient` 的生成端点并转成 feature 模型；请求接受 `signal` 并透传取消。`hooks.ts` 用代次引用防过期响应，服务端数据与瞬态 UI 状态分离；错误按 `ApiError.code` 映射为中文提示（`market_source_account_required`、`market_import_limit`、`invalid_link` 至少三条）。

- [ ] **Step 4: 实现页面与组件**

页面包含：顶部提示“热度为代理指标，不等于成交；授权与侵权风险需自行核实”、筛选栏（状态、最低分）、候选表格、详情抽屉（评分拆解、同簇对比、价格走势）、导入弹窗（每行一个链接，逐条结果）、设置抽屉（采集账号、费率、缓冲、日预算）。样本不足时显示“样本不足”徽标；`want` 与上架时间显示“待接入”。

- [ ] **Step 5: 注册路由与导航**

在 `routes.ts` 的 `AppRoute` 与 `routeByPath` 增加 `/app/market`；`pageEntries.ts` 增加懒加载条目；`Sidebar.tsx` 放在商品分组；`routing.test.ts` 增加解析与回退断言。

- [ ] **Step 6: 运行前端测试与类型检查**

Run: `npm --prefix frontend run test -- app/features/market && npm --prefix frontend run typecheck`
Expected: PASS。

- [ ] **Step 7: 构建并提交（含嵌入产物）**

Run: `npm --prefix frontend run build`
Expected: 构建成功，`internal/webui/static` 更新。

```bash
git add frontend/app/features/market frontend/app/router/routes.ts frontend/app/router/pageEntries.ts frontend/shared/ui/Sidebar.tsx frontend/routing.test.ts internal/webui/static
git commit -m "feat(market): 新增选品情报页面与导入动线"
```

---

### Task 9: 整体验证与登记

**Files:**
- Modify: `docs/SDD.md`（§2 索引登记设计文档与计划，新增一条未完成项）
- Modify: `docs/architecture/core-chain-coverage.md`（如新增 adapter/db 文件需要登记）

**Interfaces:**
- Consumes: 前八个任务的全部产物。
- Produces: 可复现的验证证据。

- [ ] **Step 1: 跑受影响的 Go 包测试与覆盖率**

Run:
```bash
go test -count=1 -coverprofile=/tmp/cover-market.out ./internal/application/market ./internal/adapter ./internal/db ./internal/server
go tool cover -func=/tmp/cover-market.out | tail -1
```
Expected: 全部 PASS；`internal/db` 与 `internal/adapter` 的新增文件语句覆盖率为 100%。

- [ ] **Step 2: 跑仓库默认门禁**

Run: `make check`
Expected: PASS（fmt、架构、契约、vet、lint、单测、注释）。

- [ ] **Step 3: 跑前端全量测试与构建**

Run:
```bash
npm --prefix frontend run test
npm --prefix frontend run typecheck
npm --prefix frontend run build
```
Expected: 全部 PASS，构建产物已写入 `internal/webui/static`。

- [ ] **Step 4: 更新 SDD 与覆盖率登记**

在 `docs/SDD.md` §2 追加上表两行文档索引，并在 §1 新增一条 `未开始` 项“市场情报 M1”，判定依据写“工作树 `feat/market-intel` 实现完成，未合并”；按 SDD 规则，合并后再改 `在树`。若 `core-chain-coverage.md` 要求登记新增核心链路文件，同步追加。

- [ ] **Step 5: 提交**

```bash
git add docs/SDD.md docs/architecture/core-chain-coverage.md
git commit -m "docs(market): 登记市场情报 M1 方案与待办"
```

---

## Self-Review

- **Spec coverage**：M1 的七张表、设置绑定、导入、详情回补、聚类、评分、利润、候选列表与详情、手动刷新、页面与契约均有对应任务；M2/M3 能力明确不在本计划。
- **Known deviation**：设计文档 §9.1 的 capability 与 MCP 工具按仓库规则推迟到 M2，与“只登记已接入消费方的能力”一致；设计文档 §8.2 的热度与新鲜度因详情字段缺失在 M1 记 0，界面已标注。
- **Type consistency**：`MarketSettings`、`MarketListing`、`MarketCandidate` 在 Task 1/2 定义，后续任务只引用；`DetailFacts` 在 Task 4 定义，Task 6 实现。
- **Review Focus 落点**：链接解析、重复导入、单条失败、样本不足、未绑定账号分别由 Task 4 的五个导入测试与 Task 5 的设置测试覆盖。
