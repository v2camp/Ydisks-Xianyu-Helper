# 求评价真相源补采 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 让「买家是否已评价卖家」以 `merchant.rate.list` 为主动真相源，在求评价发出前补采并回写，消除「已评价仍收到邀请」。

**Architecture:** 修复 `mtop.FetchPendingRateOrders` 的筛选枚举与嵌套解析，让它返回买家评价时间；在 `accountTaskCoordinator` 增加补采方法，复用现成的凭证会话、Token 重试和 `MarkOrderEventTime` 幂等写回；在 `Scheduler.scan` 求评价扫描前调用补采，5 分钟节流。不新增表、不新增定时器、不改 adapter 层（`mtop.ClientImpl` 已是默认 `AccountTaskClient`）。

**Tech Stack:** Go 1.26.4 · golangci-lint v2.12.2 · SQLite/PostgreSQL 双方言 · `merchant.rate.list` MTOP 私有接口

**Spec:** `docs/customer-service-agent-upgrade-plan.md`（台账）、`docs/superpowers/plans/2026-12-11-wave5-intent-priority-and-observability.md`（相关可观测性）、抓包明细 `/tmp/rate-list-semantics-20261211.csv`

## Global Constraints

- 按 AGENTS.md §0.6，所有代码改动在 worktree 内完成，主工作区只用于构建镜像与 compose。
- 一条提交只做一件事，中文首行，测试与改动同批。
- 本机禁止并发跑多个 go 命令；`make check` 为提交前门禁。
- 新增或修改的声明必须有中文语义注释，`go run ./tools/commentlint -mode check -root .` 必须通过。
- 核心链路文件 `internal/automation/*` 改动后该文件语句覆盖率需回到 100%。
- 不得输出 Cookie、Token、签名到日志或测试输出；平台凭证必须通过既有 `openAccountTaskCredentialSession` 获取。
- 回写评价时间必须走 `db.MarkOrderEventTime`（幂等，只写空值），禁止裸 SQL 覆盖已有值。
- 只同步近 7 天内的买家评价；更早的评价由已上线的 `max_age_days=7` 账龄闸排除。

## Review Focus

- `rateItemVOList` 同时含 `seller=true`（卖家评买家）与 `seller=false`（买家评卖家）时，只认 `seller=false` 的记录；测试断言混合列表只回写买家评价。
- 同一订单出现多条 `seller=false` 评价时，必须幂等：第二次补采不得改写已有 `buyer_reviewed_at`；测试断言二次调用后库内值不变。
- 平台返回 `totalCount=158` 且分页时，必须翻完所有页；测试断言第二页订单也被回写。
- Token 过期时复用既有刷新重试链路，不得新增第二次请求逻辑；测试断言 `rate_calls=2, token_calls=1`。
- 补采接口失败时必须只记 Warn 并继续求评价扫描，不得阻断现有发货/催评链路；测试断言失败时 `DueReviewRequestOrdersAfter` 仍被调用。

---

## File Structure

| 文件 | 职责 |
|---|---|
| `internal/xianyu/mtop/account_tasks.go` | 修复筛选枚举与嵌套解析，让 `FetchPendingRateOrders` 返回买家评价时间 |
| `internal/xianyu/mtop/account_tasks_test.go` | 用抓包样本片段验证解析、分页、Token 重试 |
| `internal/automation/account_task_repository.go` | 给窄仓储加 `MarkOrderEventTime` 能力 |
| `internal/automation/account_tasks_review_sync.go` | 新增：补采协调逻辑（新文件，避免继续膨胀 `account_tasks.go`） |
| `internal/automation/account_tasks_review_sync_test.go` | 补采单元测试 |
| `internal/automation/account_tasks.go` | `AccountTaskClient` 接口加 `FetchPendingRateOrders`；测试假对象补方法 |
| `internal/automation/scheduler.go` | `scan` 中求评价扫描前调用补采，加 5 分钟节流字段 |
| `internal/automation/scheduler_review_quiet_test.go` | 补采与扫描顺序、节流测试 |

`internal/adapter` 无需修改：`mtop.ClientImpl` 已直接实现 `AccountTaskClient`，默认装配路径已打通。

---

### Task 1: 修复评价列表接口的筛选与解析

**Files:**
- Modify: `internal/xianyu/mtop/account_tasks.go`
- Test: `internal/xianyu/mtop/account_tasks_test.go`

**Interfaces:**
- Consumes: `client.accountTaskRequest(ctx, cookiesStr, endpoint, api, version, data, referer)`（同包未导出方法）
- Produces: `PendingRateOrder` 增加字段 `BuyerReviewedAt string`（平台 `gmtCreate` 原文）；`FetchPendingRateOrders(ctx, cookiesStr, page, pageSize) (*PendingRateResult, error)` 行为变更——不再写死 `sellerRateStatus=5`，且能解析嵌套结构

- [ ] **Step 1: 写失败测试——嵌套解析**

在 `internal/xianyu/mtop/account_tasks_test.go` 新增 `TestFetchPendingRateOrdersParsesNestedBuyerReview`，用 `httptest.NewServer` 返回抓包样本节选：

```json
{"ret":["SUCCESS::调用成功"],"data":{"module":{"items":[{"merchantCommonData":{"orderId":"3316607295064015682","sellerRateStatus":"4"},"merchantBuyerVO":{"userNick":"作妖的菠萝"},"merchantItemVO":{"title":"李诞工作手册"},"rateItemVOList":[{"seller":"false","gmtCreate":"2026-12-11 12:38:50"},{"seller":"true","gmtCreate":"2026-12-11 12:38:38"}]}]}}}}
```

断言：`result.Orders` 长度为 1，`TradeID == "3316607295064015682"`，`BuyerReviewedAt == "2026-12-11 12:38:50"`（不得取 `seller=true` 那条）。

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/xianyu/mtop -run TestFetchPendingRateOrdersParsesNestedBuyerReview -v -count=1`
Expected: FAIL（`BuyerReviewedAt` 字段不存在或值为空）

- [ ] **Step 3: 修改 `FetchPendingRateOrders`**

- `data` 中的 `rateSearchParam` 改为空对象 `{}`（抓包实证：`sellerRateStatus=5` 返回 0 条，空筛选返回已评价订单 158 条）。
- 解析时从 `item["merchantCommonData"]["orderId"]` 取订单号（保留 `findStringField` 对顶层字段的兼容回退）。
- 遍历 `item["rateItemVOList"]`，只取 `seller` 字段为 `"false"` 的记录，把其 `gmtCreate` 写入 `BuyerReviewedAt`。
- 新增 `PendingRateOrder.BuyerReviewedAt string` 字段及中文注释。

- [ ] **Step 4: 运行测试确认通过**

Run: `go test ./internal/xianyu/mtop -run TestFetchPendingRateOrdersParsesNestedBuyerReview -v -count=1`
Expected: PASS

- [ ] **Step 5: 写失败测试——分页**

新增 `TestFetchPendingRateOrdersReturnsAllPages`，模拟第 1 页 1 条、第 2 页 1 条、第 3 页空，断言调用方拿到的合并结果包含两个订单。若分页由调用方负责（当前签名是单页），则改为断言 `page` 参数被正确写入请求 data 的 `pageNumber`。

- [ ] **Step 6: 运行测试确认失败并实现**

Run: `go test ./internal/xianyu/mtop -run TestFetchPendingRateOrdersReturnsAllPages -v -count=1`
Expected: 先 FAIL，实现后 PASS

- [ ] **Step 7: 回归现有 Token 测试**

Run: `go test ./internal/xianyu/mtop -run 'TestFetchPendingRateOrdersRefreshesMissingSignToken|TestAccountTaskRequestRejectsTokenSuccessWithoutSigningCookieRotation' -v -count=1`
Expected: PASS，且 Token 刷新次数不变

- [ ] **Step 8: 提交**

```bash
git add internal/xianyu/mtop/account_tasks.go internal/xianyu/mtop/account_tasks_test.go
git commit -m "fix(mtop): 修复评价列表筛选枚举与买家评价解析"
```

---

### Task 2: 补采协调器

**Files:**
- Modify: `internal/automation/account_task_repository.go`
- Create: `internal/automation/account_tasks_review_sync.go`
- Test: `internal/automation/account_tasks_review_sync_test.go`
- Modify: `internal/automation/account_tasks.go`（接口与测试假对象）

**Interfaces:**
- Consumes: `AccountTaskClient.FetchPendingRateOrders(ctx, cookiesStr, page, pageSize) (*mtop.PendingRateResult, error)`（Task 1 产出）；`openAccountTaskCredentialSession`；`finishAccountTaskRun`
- Produces: `AccountTaskClient` 接口新方法 `FetchPendingRateOrders`；`(*accountTaskCoordinator).syncReviewedOrders(ctx context.Context, cookieID string, now time.Time) (int, error)` 返回本轮回写条数。`now` 由调用方传入（用 `beijingNow()`），7 天过滤按 `now` 与平台 `gmtCreate` 字符串比较；`gmtCreate` 格式为 `YYYY-MM-DD HH:MM:SS`（北京时间），解析失败时跳过该条并记 Warn，不回写。

- [ ] **Step 1: 给窄仓储加写回能力**

在 `AccountTaskRepository` 接口加：

```go
// MarkOrderEventTime 在字段为空时写入订单事件时间，已存在值保持不变。
MarkOrderEventTime(ctx context.Context, orderID, field string) error
```

在 `storeAccountTaskRepository` 加同名方法，委托 `r.store.Automation.MarkOrderEventTime(ctx, orderID, field)`。运行 `go build ./internal/automation`，确认所有测试假仓储编译错误被逐一补齐（这是预期的失败点）。

- [ ] **Step 2: 写失败测试——补采回写**

新建 `internal/automation/account_tasks_review_sync_test.go`，复用 `newAutomationTestStore(t)` 与 `fakeAccountTaskClient`，预置一条 `merchant.rate.list` 返回的买家评价订单，调用 `syncReviewedOrders(ctx, "cid", now)`，断言：

- 返回的回写条数为 1
- `store.Orders.Get(ctx, orderID)` 的 `BuyerReviewedAt` 非空

- [ ] **Step 3: 运行测试确认失败**

Run: `go test ./internal/automation -run TestSyncReviewedOrdersWritesBuyerReview -v -count=1`
Expected: FAIL（`syncReviewedOrders` 未定义）

- [ ] **Step 4: 实现 `syncReviewedOrders`**

按 `runAutoRate` 的结构实现：打开凭证会话 → 用 `mtop.WithFlatCookieSession`/快照上下文调用 `FetchPendingRateOrders` → 翻页至空页或达到上限（20 页）→ 对每个 `BuyerReviewedAt` 非空且距今不超过 7 天的订单调用 `MarkOrderEventTime(ctx, orderID, "buyer_reviewed_at")` → 用 `finishAccountTaskRun` 之外的轻量日志收口（本方法不创建运行记录，避免与现有账号任务运行统计混淆）。补采失败只返回 error，由调用方记 Warn。

- [ ] **Step 5: 运行测试确认通过**

Run: `go test ./internal/automation -run TestSyncReviewedOrdersWritesBuyerReview -v -count=1`
Expected: PASS

- [ ] **Step 6: 写失败测试——幂等与近 7 天过滤**

新增 `TestSyncReviewedOrdersSkipsStaleAndPreservesExisting`：预置一条 8 天前的买家评价、一条已标记 `buyer_reviewed_at` 的订单，断言两者都不被改写（回写条数 0）。

- [ ] **Step 7: 运行测试确认失败并实现**

Run: `go test ./internal/automation -run TestSyncReviewedOrdersSkipsStaleAndPreservesExisting -v -count=1`
Expected: 先 FAIL，实现后 PASS

- [ ] **Step 8: 全量回归与提交**

Run: `go test ./internal/automation -count=1`
Expected: PASS
Run: `go run ./tools/commentlint -mode check -root .`
Expected: PASS

```bash
git add internal/automation/account_task_repository.go internal/automation/account_tasks_review_sync.go internal/automation/account_tasks_review_sync_test.go internal/automation/account_tasks.go
git commit -m "feat(automation): 增加买家评价补采协调器"
```

---

### Task 3: 接入调度扫描并节流

**Files:**
- Modify: `internal/automation/scheduler.go`
- Test: `internal/automation/scheduler_review_quiet_test.go`

**Interfaces:**
- Consumes: `(*accountTaskCoordinator).syncReviewedOrders(ctx, cookieID, now) (int, error)`（Task 2 产出）
- Produces: `Scheduler` 内部 5 分钟节流字段；`scan` 中补采先于求评价扫描的顺序保证

- [ ] **Step 1: 写失败测试——补采先于求评价**

在 `scheduler_review_quiet_test.go` 新增 `TestSchedulerSyncsReviewsBeforeReviewScan`：用假 client 返回一条买家评价订单，构造一条已发货 25 小时的订单，调用 `sched.scan(ctx)`，断言该订单 `BuyerReviewedAt` 非空且 `automation_runs` 中没有 `review_missing_timeout` 记录。

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/automation -run TestSchedulerSyncsReviewsBeforeReviewScan -v -count=1`
Expected: FAIL（订单仍被催评或未回写）

- [ ] **Step 3: 实现接入**

在 `Scheduler` 增加 `reviewSyncMu`、`lastReviewSync time.Time` 两个字段（照抄 `pendingShipMu`/`pendingShipCooldown` 的写法）。在 `scan(ctx)` 的 `s.center.scanAccountTasks(ctx)` 之后、求评价扫描之前调用 `s.syncReviews(ctx)`：遍历有 `review_missing_timeout` 启用规则的账号，5 分钟内已同步过则跳过，调用 `center.taskRunner.syncReviewedOrders`，失败只记 Warn。

- [ ] **Step 4: 运行测试确认通过**

Run: `go test ./internal/automation -run TestSchedulerSyncsReviewsBeforeReviewScan -v -count=1`
Expected: PASS

- [ ] **Step 5: 写失败测试——节流与失败不阻断**

新增 `TestSchedulerReviewSyncThrottledAndFailureDoesNotBlockScan`：连续两次 `scan`，断言 client 调用次数为 1；让 client 第二次调用返回错误，断言求评价扫描仍执行（用另一条已催评订单的运行记录证明）。

- [ ] **Step 6: 运行测试确认失败并实现**

Run: `go test ./internal/automation -run TestSchedulerReviewSyncThrottledAndFailureDoesNotBlockScan -v -count=1`
Expected: 先 FAIL，实现后 PASS

- [ ] **Step 7: 全量回归、覆盖率与提交**

Run: `go test -count=1 -covermode=set -coverprofile=/tmp/cover-core.out ./internal/automation`
Expected: PASS，`scheduler.go` 与新增文件语句覆盖率 100%
Run: `make check`
Expected: PASS

```bash
git add internal/automation/scheduler.go internal/automation/scheduler_review_quiet_test.go
git commit -m "feat(automation): 求评价扫描前补采买家评价并加节流"
```

---

### Task 4: 存量回写与上线验证

**Files:** 无代码改动（数据操作）

- [ ] **Step 1: 合并并构建**

```bash
git merge --no-ff fix/review-invite-truth-source
docker tag ydisks-xianyu-helper:local ydisks-xianyu-helper:rollback-20261211-<时间>
docker build -f Dockerfile.debian13 -t ydisks-xianyu-helper:local --progress=plain \
  --build-arg APP_VERSION=v1.0.64-local-20261211 \
  --build-arg VCS_REF=$(git rev-parse --short HEAD) \
  --build-arg BUILD_TIME=$(date -u +%Y-%m-%dT%H:%M:%SZ) \
  --build-arg HTTP_PROXY=http://host.docker.internal:7890 \
  --build-arg HTTPS_PROXY=http://host.docker.internal:7890 \
  --build-arg http_proxy=http://host.docker.internal:7890 \
  --build-arg https_proxy=http://host.docker.internal:7890 \
  --build-arg NO_PROXY="localhost,127.0.0.1,host.docker.internal,::1" .
```

- [ ] **Step 2: 部署前备份**

按已有备份流程导出 `cards`、`orders`、`automation_rules`、`automation_rule_actions`、`automation_action_template_bindings` 到 `/tmp/xianyu-regularize/`。

- [ ] **Step 3: 部署并验证健康**

```bash
docker compose -f compose.yml -f compose.override.yml up -d app
curl -s --noproxy '*' http://127.0.0.1:59188/health
```

Expected: `status=ok`、`version=v1.0.64-local-20261211`、双容器 healthy。

- [ ] **Step 4: 等待一次补采并检查回写量**

观察日志出现补采完成记录后，执行 SQL：

```sql
SELECT count(*) FROM orders
WHERE coalesce(buyer_reviewed_at,'') <> ''
  AND buyer_reviewed_at >= to_char((now() at time zone 'UTC') - interval '10 minutes', 'YYYY-MM-DD"T"HH24:MI:SS');
```

Expected: 大于 0（至少有新回写）。

- [ ] **Step 5: 验证误邀消失**

检查 `automation_runs` 中 `trigger_type='review_missing_timeout'` 的新记录，逐条确认对应订单 `buyer_reviewed_at` 为空。Expected: 0 条已评价订单被催评。

- [ ] **Step 6: 清理临时产物并打 tag**

```bash
git tag -a v1.0.64-local-20261211 -m "求评价真相源补采上线"
```
