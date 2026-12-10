# Wave 3 · 样本库周期自动导出（B4）

> **For agentic workers:** REQUIRED SUB-SKILL: 使用 superpowers:subagent-driven-development（推荐）或 superpowers:executing-plans 逐 Task 实施。

**Goal:** 把 `cmd/evalexport` 的一次性导出逻辑抽成可复用包，并以周期调度器接入应用生命周期，使样本库每隔固定周期自动刷新，让 `cmd/evalreplay` 的离线回归线重新能反映代码变化。

**Architecture:** 新增 `internal/evalexport` 包承接导出实现；`cmd/evalexport` 退化为参数解析加一次调用；新增 `Scheduler`（照 `internal/renewal/scheduler.go` 的 `Run`/`WaitContext` 模式）由组合根登记为生命周期组件。导出的数据连接复用进程内已有的 `*db.Store`，不再单独开连接池。

**Tech Stack:** Go 1.26 · `database/sql` 双方言 · `log/slog` · TDD。

**Spec:** `docs/SDD.md` B4 行；`cmd/evalexport/main.go`；`internal/renewal/scheduler.go`（调度器范式）。

## Global Constraints

- 导出产物含生产原文，默认目录必须是 `data/evalexport`（已被 `.gitignore` 的 `/data/` 覆盖），且任何产物不得提交。
- 调度周期读 `XIANYU_EVALEXPORT_INTERVAL_HOURS`，默认 `168`，`0` 表示关闭，非法或低于 `1` 回落默认。
- 输出目录读 `XIANYU_EVALEXPORT_DIR`，默认 `data/evalexport`。
- 周期为 0 时 `NewScheduler` 返回 nil，组合根不得登记组件。
- 导出对生产库只读：禁止触发迁移，禁止写任何表。
- 调度器失败只记日志并等待下个周期，不得向上抛错终止进程。
- `Run`/`WaitContext` 必须可 Join：`ctx` 取消后循环退出并关闭 `done`。
- 抽取过程中禁止改变样本 JSONL 字段与报告格式，避免离线基线失配。

## Review Focus

- **导出把生产原文写进仓库**：`data/` 已被忽略，但 `XIANYU_EVALEXPORT_DIR` 若被配成仓库内其他路径就会入库。Task 2 的测试断言默认目录与忽略规则，Task 4 的文档显式警示。
- **周期配置成 0 仍注册组件**：会在日志里出现"已启动但什么都不做"的假象。Task 3 断言 `interval=0` 时返回 nil 且不登记。
- **导出与生产读路径抢连接池**：样本导出含多条大查询。Task 1 要求沿用传入的 `store.DB`，不新开连接池；Task 2 的调度器默认只在启动后延迟执行，避免与启动期迁移/自检叠加。
- **抽取后 CLI 与调度行为分叉**：两份实现会各自漂移。Task 4 断言 `cmd` 不再包含导出实现，只调用包函数。

---

### Task 1: 抽出 `internal/evalexport` 包

**Files:**
- Create: `internal/evalexport/export.go`
- Create: `internal/evalexport/writers.go`
- Test: `internal/evalexport/writers_test.go`
- Modify: `cmd/evalexport/main.go`（改为调用包，Task 4 完成）

**Interfaces:**
- Consumes: `db.Store`（含 `DB *sql.DB`、`Dialect Dialect`）
- Produces:
  - `type Options struct { OutDir string; Limit int }`
  - `type Summary struct { Sessions int; Samples int; ReportPath string; SamplesPath string }`
  - `func Export(ctx context.Context, store *db.Store, opts Options) (Summary, error)`
  - `func writeSamples(path string, sessions []*exportedSession) error`（包内私有，测试同包）
  - `func writeReport(path, maskedDSN string, sessions []*exportedSession) error`

- [ ] **Step 1: 写失败测试（文件写出行为）**

```go
package evalexport

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestWriteSamplesKeepsOneLinePerSession 验证样本文件是每会话一行的 JSONL。
func TestWriteSamplesKeepsOneLinePerSession(t *testing.T) {
	// dir 是本用例的临时输出目录。
	dir := t.TempDir()
	// path 是样本文件路径。
	path := filepath.Join(dir, "samples.jsonl")
	// sessions 是两条最小会话，只需满足写出所需字段。
	sessions := []*exportedSession{{BuyerText: "在吗"}, {BuyerText: "有度盘吗"}}
	if err := writeSamples(path, sessions); err != nil {
		t.Fatalf("写样本失败: %v", err)
	}
	// raw 是写出的文件内容。
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读样本失败: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != len(sessions) {
		t.Fatalf("行数=%d，期望 %d", len(lines), len(sessions))
	}
	if !strings.Contains(lines[0], `"buyer_text"`) {
		t.Fatalf("样本行缺少 buyer_text 字段: %s", lines[0])
	}
}

// TestExportRequiresStore 验证未注入存储时立即报错，而不是继续执行到建目录。
func TestExportRequiresStore(t *testing.T) {
	if _, err := Export(context.Background(), nil, Options{OutDir: t.TempDir(), Limit: 1}); err == nil {
		t.Fatal("期望返回错误")
	}
}
```

- [ ] **Step 2: 跑测试确认失败**

```bash
go test ./internal/evalexport -run 'TestWriteSamples|TestExportRequiresStore' -v -count=1
```
Expected: 包不存在或 `undefined: writeSamples`。

- [ ] **Step 3: 迁移实现**

把 `cmd/evalexport/main.go` 中的 `run`、`collectSessions`、`loadAutoRuns`、`loadMessages`、`loadAITurns`、`selectIncidentBuyerText`、`containsAnyMarker`、`buildSnapshot`、`classify`、`writeReport`、`writeSessionReport`、`writeSamples`、`placeholder`、`maskDSN`、`orNone`、`indentQuote`、`formatMillis`、`exportedSession` 等声明原样移入 `internal/evalexport` 包（改为导出或保持包内私有）。`run` 改造为 `Export(ctx, store, opts)`：

1. `store == nil` → 返回 `errors.New("导出需要已初始化的存储")`。
2. `sql.DB` 取 `store.DB`，方言取 `store.Dialect`。
3. 其余流程保持不变。
4. 空会话时返回 `Summary{Sessions: 0}` 且不创建目录。

禁止在迁移中改样本字段名与报告文案；一旦改了，`samples.jsonl` 与离线基线会失配。

- [ ] **Step 4: 跑测试确认通过**

```bash
go test ./internal/evalexport -count=1
```
Expected: PASS。

- [ ] **Step 5: Commit**

```bash
go run ./tools/commentlint -mode check -root .
git add internal/evalexport cmd/evalexport/main.go
git commit -m "refactor(evalexport): 抽出可复用的样本导出包"
```

---

### Task 2: 调度器与周期解析

**Files:**
- Create: `internal/evalexport/scheduler.go`
- Test: `internal/evalexport/scheduler_test.go`

**Interfaces:**
- Consumes: Task 1 的 `Export`、`Options`、`Summary`
- Produces:
  - `func NewScheduler(store *db.Store, logger *slog.Logger) *Scheduler`
  - `func (s *Scheduler) Run(ctx context.Context)`
  - `func (s *Scheduler) WaitContext(ctx context.Context) error`
  - 环境变量：`XIANYU_EVALEXPORT_INTERVAL_HOURS`、`XIANYU_EVALEXPORT_DIR`

- [ ] **Step 1: 写失败测试**

```go
package evalexport

import "testing"

// TestResolveSchedulerInterval 覆盖周期配置的默认值、关闭与非法回落。
func TestResolveSchedulerInterval(t *testing.T) {
	cases := []struct {
		raw  string
		want int // 单位小时；0 表示关闭
	}{
		{raw: "", want: 168},
		{raw: "0", want: 0},
		{raw: "24", want: 24},
		{raw: "-1", want: 168},
		{raw: "abc", want: 168},
	}
	for _, tc := range cases {
		t.Setenv("XIANYU_EVALEXPORT_INTERVAL_HOURS", tc.raw)
		if got := resolveIntervalHours(); got != tc.want {
			t.Fatalf("raw=%q 得到 %d，期望 %d", tc.raw, got, tc.want)
		}
	}
}
```

- [ ] **Step 2: 跑测试确认失败**

```bash
go test ./internal/evalexport -run TestResolveSchedulerInterval -v -count=1
```
Expected: FAIL，`undefined: resolveIntervalHours`。

- [ ] **Step 3: 实现调度器**

实现要点：

1. `resolveIntervalHours()` 读环境变量，`strconv.Atoi` 失败或 `<0` 回落 168，`0` 保留为关闭。
2. `NewScheduler` 在 `interval == 0` 时返回 `nil`；`store == nil` 也返回 `nil`。
3. `Run(ctx)`：先等一个周期再执行（避免启动期与迁移、自检叠加），用 `time.NewTimer` + `select ctx.Done`；每轮 `Export(ctx, store, Options{OutDir: resolveOutDir(), Limit: 200})`，失败只 `logger.Warn`。
4. `WaitContext` 阻塞到 `done` 关闭或 ctx 取消，风格照 `internal/heartbeat/writer.go` 的 `WaitContext`。

- [ ] **Step 4: 跑测试确认通过**

```bash
go test ./internal/evalexport -count=1
```
Expected: PASS。

- [ ] **Step 5: Commit**

```bash
go run ./tools/commentlint -mode check -root .
git add internal/evalexport/scheduler.go internal/evalexport/scheduler_test.go
git commit -m "feat(evalexport): 增加周期导出调度器"
```

---

### Task 3: 注册生命周期组件

**Files:**
- Modify: `internal/composition/runtime/runtime.go`（在 `renewal-scheduler` 之后追加组件）
- Test: `internal/composition/runtime/evalexport_scheduler_test.go`

**Interfaces:**
- Consumes: Task 2 的 `NewScheduler`、`Run`、`WaitContext`
- Produces: 生命周期组件名 `evalexport-scheduler`

- [ ] **Step 1: 写失败测试**

```go
package runtime

import (
	"log/slog"
	"testing"
)

// TestEvalExportSchedulerDisabledWhenIntervalZero 验证周期为 0 时不构造组件。
func TestEvalExportSchedulerDisabledWhenIntervalZero(t *testing.T) {
	t.Setenv("XIANYU_EVALEXPORT_INTERVAL_HOURS", "0")
	if got := newEvalExportScheduler(nil, slog.New(slog.DiscardHandler)); got != nil {
		t.Fatal("周期为 0 时应返回 nil")
	}
}
```

- [ ] **Step 2: 跑测试确认失败**

```bash
go test ./internal/composition/runtime -run TestEvalExportSchedulerDisabled -v -count=1
```
Expected: FAIL，`undefined: newEvalExportScheduler`。

- [ ] **Step 3: 实现并注册**

1. 新增私有函数 `newEvalExportScheduler(store *db.Store, logger *slog.Logger) *evalexport.Scheduler` 作为构造 seam（测试可覆盖）。
2. 在主组件列表里追加：

```go
{Name: "evalexport-scheduler", Component: lifecycle.FuncComponent{
    StartFunc: func(ctx context.Context) error { go evalExportScheduler.Run(ctx); return nil },
    CloseFunc: evalExportScheduler.WaitContext,
}},
```

3. 登记前先 `if sched := newEvalExportScheduler(...); sched != nil { ... }`，nil 时不加入列表。
4. 与 `automation-scheduler`、`renewal-scheduler` 放在同一区段末尾，避免后续波次插入时冲突面变大。

- [ ] **Step 4: 跑测试确认通过**

```bash
go test ./internal/composition/runtime -run TestEvalExportScheduler -v -count=1
```
Expected: PASS。

- [ ] **Step 5: Commit**

```bash
git add internal/composition/runtime/runtime.go internal/composition/runtime/evalexport_scheduler_test.go
git commit -m "feat(runtime): 登记样本导出调度组件"
```

---

### Task 4: CLI 收敛与运行手册

**Files:**
- Modify: `cmd/evalexport/main.go`
- Modify: `docs/eval-replay-runbook.md`

**Interfaces:**
- Consumes: Task 1 的 `Export`
- Produces: `cmd/evalexport` 只保留 flag 解析、连接打开与一次调用

- [ ] **Step 1: 断言 CLI 不再含实现**

```bash
grep -c 'func writeSamples\|func collectSessions\|func classify' cmd/evalexport/main.go
```
Expected: `0`。若不为 0，说明迁移未完成，Task 1 需要补齐。

- [ ] **Step 2: 改写 `main.go`**

保留 `-dsn`、`-out`、`-limit` 与 `EVALEXPORT_DSN` 回落逻辑；用 `db.OpenReadOnly` 打开、`db.NewStore` 构造、调用 `evalexport.Export`，打印 `Summary` 摘要后退出。错误文本仍走 `logsafe.Error`。

- [ ] **Step 3: 验证 CLI 仍可用**

```bash
go build -o /tmp/evalexport ./cmd/evalexport && /tmp/evalexport 2>&1 | head -3
```
Expected: 打印用法提示并以 2 退出（未给 dsn 时），不 panic。

- [ ] **Step 4: 更新运行手册**

在 `docs/eval-replay-runbook.md` 增加一节「周期自动导出」：环境变量、默认目录、如何确认最近一次导出时间（看 `report.md` 的 mtime）、如何关闭（设为 0）、以及「产物含生产原文，禁止提交」。

- [ ] **Step 5: 全量回归并提交**

```bash
make check
go build ./cmd/...
git add cmd/evalexport/main.go docs/eval-replay-runbook.md
git commit -m "refactor(evalexport): CLI 收敛为包调用并补运行手册"
```

---

## 本波次的完成判定

- `internal/evalexport` 包通过测试；`cmd/evalexport` 只剩参数解析与一次调用。
- `XIANYU_EVALEXPORT_INTERVAL_HOURS=0` 时不登记组件；默认 168 小时。
- 调度器在 `Run` 中被取消能退出，`WaitContext` 可 Join。
- `data/evalexport/samples.jsonl` 与 `report.md` 按周期刷新，产物未被 git 跟踪。
- `docs/SDD.md` 的 B4 行转 `在树`，并写明「距 dry-run 复测还差一次真实导出与 `cmd/evalreplay` 重放」。
