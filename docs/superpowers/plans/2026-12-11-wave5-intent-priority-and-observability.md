# Wave 5 · 意图优先级、归因断流、上下文预算与 C2 复采样（A5 + B2 + D2 + C2）

> **For agentic workers:** REQUIRED SUB-SKILL: 使用 superpowers:subagent-driven-development（推荐）或 superpowers:executing-plans 逐 Task 实施。

**Goal:** 让多意图命中时的接管结论由明确优先级决定而不是"任一允许即接管"；让归因表断流从"没人知道"变成"周期日志里明确报警"；给多轮上下文加可配置的字符预算；并重新采样判定 C2 是否仍是独立问题。

**Architecture:** A5 只改 `internal/engine/ai_scope.go` 的 `decide` 与编译结构，不新增后台组件；B2 新增 db 只读查询与一个周期探针（照 `AIReadinessProbe` 的生命周期范式）；D2 在 `internal/engine/ai.go` 构造 `historyTurns` 之后加一个纯函数裁剪；C2 是只读采样与文档结论，不改代码。

**Tech Stack:** Go 1.26 · `internal/engine` · `internal/db` · 双方言 SQL · TDD。

**Spec:** `docs/SDD.md` A5、B2、C2、D2 行；`internal/engine/ai_scope.go` 的 `decide`；`internal/engine/ai.go:181-196`；`internal/db/ai_reply.go` 的 `ai_decision_log` 写入。

## Global Constraints

- 优先级表必须写成代码里的唯一常量，测试锁定它；不得在两处维护同一张表。
- `hitIDs` 的返回内容不得因优先级改造而变化（归因口径不变），只改 `takeover` 的取值来源。
- 归因探针只读，禁止写 `ai_decision_log`/`ai_generation_log`。
- 探针周期读 `XIANYU_ATTRIBUTION_PROBE_INTERVAL_HOURS`，默认 `24`，`0` 关闭。
- 上下文预算读 `XIANYU_CONVERSATION_HISTORY_RUNES`，默认 `4000`，`0` 表示不裁剪。
- C2 采样只读生产库，结论必须附样本原文（脱敏后）。
- 新增 SQL 必须双方言可跑；时间列语义按 `docs/SDD.md` §5 的时区说明处理（`ai_decision_log.created_at` 存 UTC）。

## Review Focus

- **优先级让规格题重新被接管**：`spec`/`usage` 必须排在 `consult` 之前，否则"第几册 + 讲什么"会走 AI 编造。Task 1 的测试锁定该顺序。
- **`hitIDs` 被顺带删减**：归因表依赖完整命中集合。Task 1 断言多命中时 `hitIDs` 仍返回全部。
- **断流探针在大表上做全表扫描**：`ai_decision_log` 保留 30 天，行数不大，但仍要走 `created_at` 索引或按时间范围过滤。Task 2 的查询必须带时间下界。
- **死账号让探针永久报警**：探针按"两类表都 0 行"判定断流，单表为 0 只提示不报警。Task 3 覆盖两种组合。
- **上下文裁剪把最新一轮裁掉**：裁剪必须从最旧开始。Task 4 断言最新一轮永远保留。

---

### Task 1: 意图优先级改造

**Files:**
- Modify: `internal/engine/ai_scope.go`（`aiCompiledIntent` 增加 `priority`；新增 `intentPriority` 表；`decide` 改取最高优先级）
- Test: `internal/engine/ai_scope_priority_test.go`

**Interfaces:**
- Consumes: `IntentSpec`、`IntentUsage`、`IntentRefund`、`IntentBargain`、`IntentShipping`、`IntentOrder`、`IntentStock`、`IntentInquiry`、`IntentConsult`
- Produces: 每个编译后意图的 `priority int`；`decide` 语义变为"最高优先级意图决定接管"

- [ ] **Step 1: 写失败测试**

```go
package engine

import "testing"

// TestDecideUsesHighestPriorityIntent 验证多意图命中时由优先级决定接管，命中集合不裁剪。
func TestDecideUsesHighestPriorityIntent(t *testing.T) {
	cases := []struct {
		name         string
		text         string
		wantTakeover bool
		wantHits     []string
	}{
		{name: "规格题优先于内容咨询", text: "这是第几册，讲的什么", wantTakeover: false, wantHits: []string{IntentSpec, IntentConsult}},
		{name: "议价优先于运费", text: "包邮吗，能便宜点吗", wantTakeover: true, wantHits: []string{IntentBargain, IntentShipping}},
		{name: "单独规格题不接管", text: "一共几本", wantTakeover: false, wantHits: []string{IntentSpec}},
		{name: "退款咨询仍接管", text: "能退款吗", wantTakeover: true, wantHits: []string{IntentRefund}},
	}
	for _, tc := range cases {
		// takeover、hits 是本次判定结论与完整命中集合。
		takeover, hits := defaultScope.decide(tc.text)
		if takeover != tc.wantTakeover {
			t.Fatalf("%s: takeover=%v，期望 %v", tc.name, takeover, tc.wantTakeover)
		}
		if len(hits) != len(tc.wantHits) {
			t.Fatalf("%s: hits=%v，期望 %v", tc.name, hits, tc.wantHits)
		}
	}
}

// TestIntentPriorityCoversAllBuiltinIntents 验证每个内置意图都有显式优先级。
func TestIntentPriorityCoversAllBuiltinIntents(t *testing.T) {
	for _, intent := range defaultScope.intents {
		if _, ok := intentPriority[intent.id]; !ok {
			t.Fatalf("意图 %s 缺少优先级", intent.id)
		}
	}
}
```

`hits` 顺序按编译顺序，测试断言用集合比较更稳；实施时按 `len` 与逐项包含断言，避免顺序耦合。

- [ ] **Step 2: 跑测试确认失败**

```bash
go test ./internal/engine -run 'TestDecideUsesHighestPriorityIntent|TestIntentPriorityCoversAllBuiltinIntents' -v -count=1
```
Expected: FAIL（`undefined: intentPriority`，且规格题当前会被 `consult` 拉起）。

- [ ] **Step 3: 实现优先级**

优先级常量表（数值越小越优先，数值即唯一真相）：

| 意图 | 优先级 | 理由 |
|---|---|---|
| `spec` | 10 | 无规格事实源，优先禁答，防编造 |
| `usage` | 10 | 有效期/会员承诺无事实源 |
| `refund` | 20 | 售后边界，需按售前口径谨慎答复 |
| `bargain` | 30 | 有价格守卫兜底 |
| `shipping` | 40 | 运费归属有平台标注 |
| `order` | 50 | 发货渠道有卡密事实 |
| `stock` | 60 | 完整性有 FAQ |
| `inquiry` | 70 | 价格问法，有价格守卫 |
| `consult` | 80 | 内容咨询，兜底 |

编译时把 `intentPriority[id]` 写入 `aiCompiledIntent.priority`；未登记的意图（配置里自定义的）默认 `100`。`decide` 遍历全部意图收集 `hitIDs`，同时记录优先级最高的已命中意图，最后返回该意图的 `allowAI`。

- [ ] **Step 4: 跑测试确认通过**

```bash
go test ./internal/engine -run 'TestDecideUsesHighestPriorityIntent|TestIntentPriorityCoversAllBuiltinIntents' -v -count=1
```
Expected: PASS。

- [ ] **Step 5: 全量回归引擎包**

```bash
go test ./internal/engine -count=1
```
Expected: 全绿。既有 `ai_scope_test.go` 若因优先级变化失败，逐条读断言：确实属于"旧语义"，改断言并在提交信息里写明语义变化；不属于的说明实现错了，修实现。

- [ ] **Step 6: Commit**

```bash
go run ./tools/commentlint -mode check -root .
git add internal/engine/ai_scope.go internal/engine/ai_scope_priority_test.go
git commit -m "feat(engine): 多意图命中改由优先级决定接管"
```

---

### Task 2: 归因表新鲜度查询

**Files:**
- Create: `internal/db/ai_attribution.go`
- Test: `internal/db/ai_attribution_test.go`

**Interfaces:**
- Consumes: 表 `ai_decision_log`、`ai_generation_log`
- Produces:
  - `type AttributionFreshness struct { DecisionLatest time.Time; GenerationLatest time.Time; DecisionRows7d int; GenerationRows7d int }`
  - `func (r *AIReply) AttributionFreshness(ctx context.Context, now time.Time) (AttributionFreshness, error)`

- [ ] **Step 1: 写失败测试**

内存 SQLite 插入三类行：`now-1h` 两条决策、`now-10d` 一条决策（应落在 7 天窗口外）、`now-1d` 一条生成。断言 `DecisionLatest` 是 `now-1h` 附近、`DecisionRows7d==2`、`GenerationRows7d==1`。

- [ ] **Step 2: 跑测试确认失败**

```bash
go test ./internal/db -run TestAttributionFreshness -v -count=1
```
Expected: FAIL。

- [ ] **Step 3: 实现查询**

两条独立查询，均带时间下界，避免全表扫描：

```sql
SELECT MAX(created_at), COUNT(*) FILTER (WHERE created_at >= ?) FROM ai_decision_log
```

`COUNT(*) FILTER` 是 SQL 标准但 SQLite 需 3.30+；为避免方言差异，改用两条查询：`SELECT MAX(created_at)` 与 `SELECT COUNT(*) FROM ... WHERE created_at >= ?`。

时间列按 UTC 处理：`created_at >= ?` 的入参用 `now.Add(-7*24*time.Hour).UTC()`。

- [ ] **Step 4: 跑测试确认通过**

```bash
go test ./internal/db -run TestAttributionFreshness -v -count=1
```
Expected: PASS。

- [ ] **Step 5: Commit**

```bash
go run ./tools/commentlint -mode check -root .
git add internal/db/ai_attribution.go internal/db/ai_attribution_test.go
git commit -m "feat(db): 增加归因表新鲜度查询"
```

---

### Task 3: 归因断流探针

**Files:**
- Create: `internal/engine/attribution_probe.go`
- Test: `internal/engine/attribution_probe_test.go`
- Modify: `internal/composition/runtime/runtime.go`（登记组件，位于 `evalexport-scheduler` 与 `itemsync-scheduler` 之后）

**Interfaces:**
- Consumes: Task 2 的 `AttributionFreshness`
- Produces:
  - `func NewAttributionProbe(store *db.Store, logger *slog.Logger) *AttributionProbe`
  - `func (p *AttributionProbe) Run(ctx context.Context)`、`func (p *AttributionProbe) WaitContext(ctx context.Context) error`
  - 生命周期组件名 `attribution-probe`

- [ ] **Step 1: 写失败测试（判定逻辑纯函数）**

```go
// TestEvaluateAttributionFreshness 覆盖断流与单表为空两种组合。
func TestEvaluateAttributionFreshness(t *testing.T) {
	// now 是判定基准时刻。
	now := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		name       string
		in         db.AttributionFreshness
		wantStale  bool
		wantReason string
	}{
		{name: "两表都断流即报警", in: db.AttributionFreshness{}, wantStale: true, wantReason: "两张归因表近 7 天都没有新行"},
		{name: "仅生成表为空只提示", in: db.AttributionFreshness{DecisionRows7d: 3}, wantStale: false, wantReason: "ai_generation_log 近 7 天没有新行"},
		{name: "两表都有行不报警", in: db.AttributionFreshness{DecisionRows7d: 1, GenerationRows7d: 2}, wantStale: false},
	}
	for _, tc := range cases {
		// stale、reason 是判定结论与说明。
		stale, reason := evaluateAttributionFreshness(now, tc.in)
		if stale != tc.wantStale || reason != tc.wantReason {
			t.Fatalf("%s: stale=%v reason=%q，期望 %v %q", tc.name, stale, reason, tc.wantStale, tc.wantReason)
		}
	}
}
```

- [ ] **Step 2: 跑测试确认失败**

```bash
go test ./internal/engine -run TestEvaluateAttributionFreshness -v -count=1
```
Expected: FAIL。

- [ ] **Step 3: 实现探针**

1. `resolveProbeInterval()` 读 `XIANYU_ATTRIBUTION_PROBE_INTERVAL_HOURS`，默认 24，0 关闭，负值与非法回落默认。
2. `Run` 先等一个周期再执行（避免启动期叠加），每轮调 `store.AIReply.AttributionFreshness`，`stale=true` 时 `logger.Warn("归因表断流", "reason", reason, "decision_rows_7d", ..., "generation_rows_7d", ...)`；非 stale 但有 reason 时 `logger.Info`。
3. `WaitContext` 照 `AIReadinessProbe` 的写法。

- [ ] **Step 4: 注册组件**

在 `runtime.go` 的 `evalexport-scheduler` 与 `itemsync-scheduler` 之后追加：

```go
{Name: "attribution-probe", Component: lifecycle.FuncComponent{
    StartFunc: func(ctx context.Context) error { go attributionProbe.Run(ctx); return nil },
    CloseFunc: attributionProbe.WaitContext,
}},
```

构造前判 nil（周期 0 时）。

- [ ] **Step 5: 跑测试与回归**

```bash
go test ./internal/engine -run 'TestEvaluateAttributionFreshness' -v -count=1
go test ./internal/composition/runtime -count=1
make check
```
Expected: 全绿。

- [ ] **Step 6: Commit**

```bash
git add internal/engine/attribution_probe.go internal/engine/attribution_probe_test.go internal/composition/runtime/runtime.go
git commit -m "feat(engine): 增加归因表断流探针"
```

---

### Task 4: 多轮上下文预算裁剪

**Files:**
- Modify: `internal/engine/ai.go`（`historyTurns` 构造后调用裁剪）
- Create: `internal/engine/conversation_budget.go`
- Test: `internal/engine/conversation_budget_test.go`

**Interfaces:**
- Consumes: `ConversationTurn{ Role, Content }`
- Produces:
  - `func trimConversationHistory(turns []ConversationTurn, runeBudget int) []ConversationTurn`
  - `func resolveHistoryRuneBudget() int`

- [ ] **Step 1: 写失败测试**

```go
// TestTrimConversationHistoryKeepsNewest 验证超预算时从最旧开始丢弃且最新一轮保留。
func TestTrimConversationHistoryKeepsNewest(t *testing.T) {
	// turns 是四轮历史，每轮 10 个字符。
	turns := []ConversationTurn{
		{Role: "user", Content: "0123456789"},
		{Role: "assistant", Content: "0123456789"},
		{Role: "user", Content: "0123456789"},
		{Role: "assistant", Content: "0123456789"},
	}
	if got := trimConversationHistory(turns, 25); len(got) != 2 {
		t.Fatalf("保留轮数=%d，期望 2", len(got))
	}
	if got := trimConversationHistory(turns, 0); len(got) != 4 {
		t.Fatalf("预算为 0 时不裁剪，得到 %d 轮", len(got))
	}
	// 单轮就超预算时必须保留该轮，不能裁成空历史。
	single := []ConversationTurn{{Role: "user", Content: "0123456789"}}
	if got := trimConversationHistory(single, 3); len(got) != 1 {
		t.Fatalf("单轮超预算仍应保留，得到 %d 轮", len(got))
	}
}
```

- [ ] **Step 2: 跑测试确认失败**

```bash
go test ./internal/engine -run TestTrimConversationHistoryKeepsNewest -v -count=1
```
Expected: FAIL。

- [ ] **Step 3: 实现裁剪**

从尾部向前累加 `len([]rune(Content))`，超过预算即停止；至少保留最后一轮。`resolveHistoryRuneBudget()` 读 `XIANYU_CONVERSATION_HISTORY_RUNES`，默认 4000，0 表示不裁剪，非法回落默认。

- [ ] **Step 4: 接入 `ai.go`**

在 `historyTurns` 组装完成后：`historyTurns = trimConversationHistory(historyTurns, resolveHistoryRuneBudget())`。`ConversationHistory(..., 10)` 的条数上限保持不变，裁剪只是在其之上加预算。

- [ ] **Step 5: 跑测试与回归**

```bash
go test ./internal/engine -run 'TestTrimConversationHistory|TestConversation' -count=1
go test ./internal/engine -count=1
make check
```
Expected: 全绿。

- [ ] **Step 6: Commit**

```bash
git add internal/engine/conversation_budget.go internal/engine/conversation_budget_test.go internal/engine/ai.go
git commit -m "feat(engine): 多轮上下文按字符预算裁剪"
```

---

### Task 5: C2 复采样与结论

**Files:**
- Create: `docs/ops/2026-12-11-catalog-stock-resample.md`

**Interfaces:**
- Consumes: 生产库只读查询
- Produces: C2 的三选一结论（独立问题 / 并入 C3 / 不再复现可关闭），供 `docs/SDD.md` 回写

- [ ] **Step 1: 采样**

```bash
docker exec -i ydisks-xianyu-helper-postgres-1 psql -U xianyu -d xianyu -c \
"SELECT d.created_at, d.reason, left(m.content, 200) AS buyer_text
   FROM ai_decision_log d
   JOIN chat_messages m ON m.chat_id = d.chat_id
  WHERE d.created_at >= now() - interval '30 days'
    AND (m.content LIKE '%集%' OR m.content LIKE '%库存%' OR m.content LIKE '%多少%' OR m.content LIKE '%有没有%')
  ORDER BY d.created_at DESC
  LIMIT 60"
```
Expected: 拿到最近 30 天含数量/库存问法的样本。若不足 10 条，说明流量过低，本次结论只能是"无法证伪"，不能关项。

- [ ] **Step 2: 逐条判定**

对每条样本标注：`买家问的是什么`、`AI 是否回复了与商品页不一致的数量/库存`、`归类`（编造集数 / 库存口径矛盾 / 无问题）。

- [ ] **Step 3: 写结论**

`docs/ops/2026-12-11-catalog-stock-resample.md` 必须包含采样 SQL、样本条数、三类计数、每条异常样本的原文（买家文本可脱敏，AI 回复保留）、以及三选一结论。

- [ ] **Step 4: 回写台账**

按结论更新 `docs/SDD.md` 的 C2 行：
- 全部归类为"编造集数" → C2 关闭，并入 C3/A7。
- 出现真实库存口径矛盾 → 保留 `未开始` 并附新证据。
- 样本不足 10 条 → 保留 `未开始`，写明"需更多流量后再采样"。

- [ ] **Step 5: Commit**

```bash
git add docs/ops/2026-12-11-catalog-stock-resample.md docs/SDD.md
git commit -m "docs(ops): 复采样目录库存矛盾并回写台账"
```

---

## 本波次的完成判定

- 多意图命中时 `takeover` 由优先级表决定；`spec` + `consult` 组合不接管；`hitIDs` 仍返回全部命中。
- `ai_decision_log` 与 `ai_generation_log` 近 7 天都为 0 时，周期日志出现"归因表断流"告警。
- 多轮上下文超过 `XIANYU_CONVERSATION_HISTORY_RUNES` 时从最旧开始裁剪，最新一轮保留。
- C2 结论文档已产出，台账 C2 行按结论更新。
- `docs/SDD.md` 的 A5、B2、D2、C2 行状态与判定依据同步更新。
