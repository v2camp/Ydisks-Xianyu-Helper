# Wave 4 · 商品定时同步与配置漂移检测（B3 + B1）

> **For agentic workers:** REQUIRED SUB-SKILL: 使用 superpowers:subagent-driven-development（推荐）或 superpowers:executing-plans 逐 Task 实施。

**Goal:** 让商品数据按周期自动全量同步，不再依赖人工点按钮；让线上 `ai_scope_config` 与代码内置基线的差异在周期自检里被显式报出，避免再次出现"A7 那种只能靠人肉比对才发现"的漂移。

**Architecture:** B3 在 `internal/application/items` 新增调度器，依赖一个只含"列出启用账号 + 全量同步"两方法的窄接口，由组合根装配；B1 在 `internal/engine` 的既有小时级自检探针里增加漂移段落，漂移结论进报告与日志，不新增后台协程。

**Tech Stack:** Go 1.26 · `internal/application/items` · `internal/engine`（`ai_readiness.go`、`ai_scope.go`）· 双方言 SQL · TDD。

**Spec:** `docs/SDD.md` B1、B3 行；`internal/engine/ai_readiness.go`；`internal/engine/ai_scope.go` 的 `defaultScope`；`internal/application/items/sync.go` 的 `SyncQuery`。

## Global Constraints

- 同步调度周期读 `XIANYU_ITEM_SYNC_INTERVAL_HOURS`，默认 `24`，`0` 关闭，非法或负值回落默认。
- 调度器禁止持有或读取 Cookie 明文：目标列表只取 `user_id` 与 `cookie_id`。
- 单账号同步失败只记日志，本轮不再重试该账号，继续下一个。
- 漂移检测只读，不自动修改线上配置；发现漂移写日志与站内提示，由人决定是否对齐。
- `BuiltinIntentDefaults` 是内置边界的唯一导出入口，不得复制第二份期望表。
- 新增 db 查询必须双方言可跑，禁止使用方言特有函数。
- 周期为 0 时不注册生命周期组件。

## Review Focus

- **同步把失效账号反复拉进平台风控**：`FAIL_SYS_USER_VALIDATE` 之后仍重试会导致账号被进一步限制。Task 1 断言单账号失败后本轮不再调用，Task 2 断言调度器不重试。
- **同步任务与订单刷新抢平台配额**：同一账号短时间多次全量同步会触发限流。Task 2 的默认周期 24 小时与"启动后先等一个周期"是刻意的，测试锁定该行为。
- **漂移检测误报**：线上配置本来允许多写意图，只要覆盖基线即可。Task 3 只对基线里存在的意图比较开关，多余意图不报。
- **漂移检测读到非法 JSON 时崩溃**：解析失败必须转成一条漂移说明，而不是 panic 或静默。Task 3 覆盖该用例。

---

### Task 1: 同步目标查询与调度器

**Files:**
- Modify: `internal/db/cookie_scope.go`（新增 `SyncTarget` 与 `ListEnabledSyncTargets`）
- Create: `internal/application/items/sync_scheduler.go`
- Test: `internal/db/cookie_scope_sync_targets_test.go`
- Test: `internal/application/items/sync_scheduler_test.go`

**Interfaces:**
- Consumes: `items.SyncQuery`、`items.SyncAllResult`、`items.SyncService.SyncAll`
- Produces:
  - `db.SyncTarget struct { UserID int64; CookieID string }`
  - `func (c *Cookies) ListEnabledSyncTargets(ctx context.Context) ([]SyncTarget, error)`
  - `type SyncSchedulerPort interface { ListSyncTargets(ctx context.Context) ([]db.SyncTarget, error); SyncAll(ctx context.Context, query SyncQuery) (SyncAllResult, error) }`
  - `func NewSyncScheduler(port SyncSchedulerPort, logger *slog.Logger) *SyncScheduler`
  - `func (s *SyncScheduler) Run(ctx context.Context)`、`func (s *SyncScheduler) WaitContext(ctx context.Context) error`

- [ ] **Step 1: 写 db 查询测试**

用内存 SQLite 建 `cookies` 与 `cookie_status` 两表，插入三行：启用账号、禁用账号、无状态行账号（`COALESCE(enabled,1)` 视为启用）。断言返回两条且不含被禁用账号。

```go
// TestListEnabledSyncTargetsFiltersDisabled 验证只返回启用账号且不含凭证。
func TestListEnabledSyncTargetsFiltersDisabled(t *testing.T) {
	// 建表与插入按 internal/db 既有测试的 sqlite 辅助函数完成。
	// 断言 len(targets)==2，且 targets 元素只有 UserID 与 CookieID 两个字段值。
}
```

- [ ] **Step 2: 跑测试确认失败**

```bash
go test ./internal/db -run TestListEnabledSyncTargets -v -count=1
```
Expected: FAIL，`undefined: SyncTarget`。

- [ ] **Step 3: 实现查询**

SQL 与 `ListEnabledRuntimeCredentials` 同源过滤，但只选 `c.id, c.user_id`，不解密任何字段：

```sql
SELECT c.id, c.user_id
FROM cookies c
LEFT JOIN cookie_status cs ON cs.cookie_id = c.id
WHERE COALESCE(cs.enabled, 1) <> 0
ORDER BY c.id
```

- [ ] **Step 4: 写调度器测试**

```go
// TestSyncSchedulerIteratesAllTargetsAndIsolatesFailures 验证逐账号同步且单账号失败不影响后续。
func TestSyncSchedulerIteratesAllTargetsAndIsolatesFailures(t *testing.T) {
	// port 是记录调用的假实现：acc1 失败、acc2 成功。
	// 断言 SyncAll 被调 2 次，第 2 次仍发生，且两次的 CookieID 不同。
}
```

- [ ] **Step 5: 实现调度器**

`Run(ctx)` 逻辑：启动先等一个周期（`time.NewTimer` + `select ctx.Done`）→ 调 `ListSyncTargets` → 逐个 `SyncAll(SyncQuery{UserID, CookieID})` → 失败 `logger.Warn` 并 `continue` → 等下一个周期。`WaitContext` 阻塞到 `done` 或 ctx 取消。

- [ ] **Step 6: 跑测试并提交**

```bash
go test ./internal/db -run TestListEnabledSyncTargets -v -count=1
go test ./internal/application/items -run TestSyncScheduler -v -count=1
go run ./tools/commentlint -mode check -root .
git add internal/db/cookie_scope.go internal/db/cookie_scope_sync_targets_test.go internal/application/items/sync_scheduler.go internal/application/items/sync_scheduler_test.go
git commit -m "feat(items): 增加商品周期同步调度器与启用账号查询"
```

---

### Task 2: 周期解析与生命周期注册

**Files:**
- Modify: `internal/application/items/sync_scheduler.go`（周期解析）
- Modify: `internal/composition/runtime/runtime.go`（装配与登记）
- Test: `internal/application/items/sync_scheduler_test.go`
- Test: `internal/composition/runtime/itemsync_scheduler_test.go`

**Interfaces:**
- Consumes: Task 1 的 `NewSyncScheduler`
- Produces:
  - `func resolveSyncIntervalHours() int`
  - 生命周期组件名 `itemsync-scheduler`

- [ ] **Step 1: 写周期解析测试**

表驱动：`""`→24、`"0"`→0、`"6"`→6、`"-2"`→24、`"abc"`→24。

- [ ] **Step 2: 跑测试确认失败**

```bash
go test ./internal/application/items -run TestResolveSyncIntervalHours -v -count=1
```
Expected: FAIL。

- [ ] **Step 3: 实现解析与 nil 语义**

`NewSyncScheduler` 在 `port == nil` 或周期为 0 时返回 nil。

- [ ] **Step 4: 写注册测试**

```go
// TestItemSyncSchedulerDisabledWhenIntervalZero 验证周期为 0 时不构造组件。
func TestItemSyncSchedulerDisabledWhenIntervalZero(t *testing.T) {
	t.Setenv("XIANYU_ITEM_SYNC_INTERVAL_HOURS", "0")
	if got := newItemSyncScheduler(nil, slog.New(slog.DiscardHandler)); got != nil {
		t.Fatal("周期为 0 时应返回 nil")
	}
}
```

- [ ] **Step 5: 装配并登记**

在 `runtime.go` 里构造一个同时实现 `ListSyncTargets` 与 `SyncAll` 的小适配结构（复用 `infrastructure.Store.Cookies` 与已装配的 items 同步服务），以 `itemsync-scheduler` 为名登记；紧跟在 `evalexport-scheduler` 之后插入，减小与 Wave 3 的冲突面。

- [ ] **Step 6: 回归并提交**

```bash
go test ./internal/application/items ./internal/composition/runtime -count=1
make check
git add internal/application/items/sync_scheduler.go internal/composition/runtime/runtime.go internal/composition/runtime/itemsync_scheduler_test.go
git commit -m "feat(runtime): 装配商品周期同步组件"
```

---

### Task 3: 内置边界期望导出

**Files:**
- Modify: `internal/engine/ai_scope.go`
- Test: `internal/engine/ai_scope_defaults_test.go`

**Interfaces:**
- Consumes: `defaultScope`
- Produces:
  - `type IntentDefault struct { ID string; AllowAI bool }`
  - `func BuiltinIntentDefaults() []IntentDefault`

- [ ] **Step 1: 写失败测试**

```go
// TestBuiltinIntentDefaultsMatchesDefaultScope 验证导出值与内置边界一一对应。
func TestBuiltinIntentDefaultsMatchesDefaultScope(t *testing.T) {
	// defaults 是导出快照。
	defaults := BuiltinIntentDefaults()
	if len(defaults) != len(defaultScope.intents) {
		t.Fatalf("条目数=%d，期望 %d", len(defaults), len(defaultScope.intents))
	}
	for index, item := range defaults {
		if item.ID != defaultScope.intents[index].id || item.AllowAI != defaultScope.intents[index].allowAI {
			t.Fatalf("第 %d 项不一致: %+v", index, item)
		}
	}
}
```

- [ ] **Step 2: 跑测试确认失败**

```bash
go test ./internal/engine -run TestBuiltinIntentDefaults -v -count=1
```
Expected: FAIL，`undefined: BuiltinIntentDefaults`。

- [ ] **Step 3: 实现导出函数**

返回新切片，顺序与 `defaultScope.intents` 一致；禁止返回内部切片的别名。

- [ ] **Step 4: 跑测试与 Wave 1 守卫测试**

```bash
go test ./internal/engine -run 'TestBuiltinIntentDefaults|TestDefaultScopeIntentSwitches' -v -count=1
```
Expected: PASS。两条测试必须同时通过，说明"基线"只有一个真相。

- [ ] **Step 5: Commit**

```bash
git add internal/engine/ai_scope.go internal/engine/ai_scope_defaults_test.go
git commit -m "feat(engine): 导出内置边界意图开关快照"
```

---

### Task 4: 自检报告加入漂移段落

**Files:**
- Modify: `internal/engine/ai_readiness.go`
- Test: `internal/engine/ai_readiness_drift_test.go`

**Interfaces:**
- Consumes: Task 3 的 `BuiltinIntentDefaults`、`IntentDefault`
- Produces:
  - `AIReadinessReport.ScopeDrift []string`
  - `func checkScopeDrift(raw string) []string`

- [ ] **Step 1: 写失败测试**

表驱动覆盖五种输入：

| 输入 | 期望 |
|---|---|
| 空字符串 | 无漂移（未配置边界走内置，不算漂移） |
| 非法 JSON | 一条说明，文本含"无法解析" |
| 基线完整且开关一致 | 无漂移 |
| 缺 `inquiry` | 一条，文本含 `inquiry` 与"缺失" |
| `spec.ai=true` | 一条，文本含 `spec` 与"允许接管" |

- [ ] **Step 2: 跑测试确认失败**

```bash
go test ./internal/engine -run TestCheckScopeDrift -v -count=1
```
Expected: FAIL。

- [ ] **Step 3: 实现 `checkScopeDrift`**

规则：

1. `strings.TrimSpace(raw) == ""` → 返回 nil。
2. 解析失败 → `[]string{"边界配置无法解析，当前按内置边界运行"}`。
3. 对每个 `BuiltinIntentDefaults()`：线上缺失 → 追加"缺少意图 `X`"；线上 `ai` 与 `AllowAI` 不同 → 追加"意图 `X` 线上允许/不允许接管，与基线不一致"。
4. 线上多出的意图不报（允许自定义扩展）。

- [ ] **Step 4: 接入报告与探针**

`CheckAIReadinessWithProvider` 里在读取 `ai_scope_config` 之后调 `checkScopeDrift(raw)` 并写入 `report.ScopeDrift`；`AIReadinessProbe` 的周期日志在有漂移时 `logger.Warn("AI 边界配置与内置基线不一致", "drift", report.ScopeDrift)`。

- [ ] **Step 5: 跑测试与回归**

```bash
go test ./internal/engine -run 'TestCheckScopeDrift|TestAIReadiness|TestBuiltinIntentDefaults' -count=1
go test ./internal/engine -count=1
make check
```
Expected: 全绿。

- [ ] **Step 6: Commit**

```bash
git add internal/engine/ai_readiness.go internal/engine/ai_readiness_drift_test.go
git commit -m "feat(engine): 自检报告增加边界配置漂移检测"
```

---

## 本波次的完成判定

- `XIANYU_ITEM_SYNC_INTERVAL_HOURS` 未配置时每 24 小时同步一次所有启用账号；设为 0 不登记组件。
- 单账号同步失败不影响后续账号，本轮不重试。
- 自检报告含 `ScopeDrift`；线上缺 `inquiry` 或 `spec.ai=true` 时周期日志出现明确漂移文本。
- 漂移检测不修改任何配置（只读）。
- `docs/SDD.md` 的 B1、B3 行转 `在树`，并写明「还差一次真实周期触发与日志取证」。
