# Wave 2 · 账号主循环守护重启（A9 代码部分）

> **For agentic workers:** REQUIRED SUB-SKILL: 使用 superpowers:subagent-driven-development（推荐）或 superpowers:executing-plans 逐 Task 实施。

**Goal:** 账号主循环因不可恢复错误退出后，由管理器按指数退避重建账号实例并重新从数据库读取最新 Cookie 启动，使"管理员更新登录信息后账号能自愈"，同时让每次退出与重启都有结构化日志可查。

**Architecture:** 账号内层的连接重连（`connectionCoordinator.run`）已经具备 Cookie 热加载与失败计数，缺口在外层：`Manager.Start` 的 goroutine 调一次 `acc.Run` 就结束，`serveWithRestart` 只有定义没有生产调用。本波次把"一次运行"升级为"守护循环"：退出 → 判定 → 退避 → 重建实例 → 再运行。判定逻辑抽成纯函数，独立测试；接线部分用可注入的运行体与凭证读取，避免测试依赖真实 DB 与平台。

**Tech Stack:** Go 1.26 · `internal/account`（`Manager`）· `internal/engine`（`Account`）· TDD。

**Spec:** `docs/SDD.md` A9 行；`internal/engine/account.go` 的 `notifyRecoveringOffline`/`markAuthExpired`；`internal/composition/runtime/restart_loop.go` 的退避参数。

## Global Constraints

- `Start` 不得让半构造对象对外可见；替换 `ma.acc` 必须在锁内完成。
- 守护循环的 Context 必须来自 `Manager.runCtx`，禁止 `context.Background`。
- `Stop`/`BeginStopping` 的 fencing 语义不得改变：进入停止流程后守护循环必须退出并关闭 `ma.done`。
- 账号被禁用后不得重启（禁用是管理员意图，不是故障）。
- 退避上限 5 分钟，单次运行超过 60 秒视为已稳定并重置退避（与 `restart_loop.go` 参数一致）。
- 关闭路径必须可 Join：`StopAllContext` 返回前所有守护 goroutine 已退出。
- 日志只写 `cookie_id` 与错误摘要，禁止出现 Cookie 明文。

## Review Focus

- **账号禁用后仍被拉起**：管理员点"停用"必须真的停。Task 1 的策略测试断言 `AccountDisabled=true` 时不重试。
- **`Stop` 与守护循环竞态导致 goroutine 泄漏**：`Stop` 后 `ma.done` 必须关闭。Task 2 的测试断言取消后 `done` 在 1 秒内关闭。
- **数据库读不到最新 Cookie 时无限重建**：会产生无终止的重试。Task 2 断言凭证读取失败即停止守护。
- **退避在稳定运行后不重置**：一次稳定运行后的小故障会直接等 5 分钟。Task 1 断言 `RanFor >= 60s` 后 delay 回到初始值。

---

### Task 1: 退避与重启判定（纯函数）

**Files:**
- Create: `internal/account/supervision.go`
- Test: `internal/account/supervision_test.go`

**Interfaces:**
- Consumes: 无
- Produces:
  - `type supervisionInput struct { CtxErr error; RunErr error; AccountDisabled bool; Stopping bool; RanFor time.Duration }`
  - `type supervisionState struct { Delay time.Duration }`
  - `type supervisionDecision struct { Retry bool; Delay time.Duration }`
  - `func nextSupervision(state supervisionState, in supervisionInput) (supervisionDecision, supervisionState)`
  - `const supervisionInitialDelay = 5 * time.Second`、`supervisionMaxDelay = 5 * time.Minute`、`supervisionHealthyRun = 60 * time.Second`

- [ ] **Step 1: 写失败测试**

```go
package account

import (
	"context"
	"errors"
	"testing"
	"time"
)

// TestNextSupervision 覆盖守护决策的停止条件与退避曲线。
func TestNextSupervision(t *testing.T) {
	// cases 是表驱动用例：输入一次运行结束的事实，断言是否重试与等待时长。
	cases := []struct {
		name      string
		state     supervisionState
		in        supervisionInput
		wantRetry bool
		wantDelay time.Duration
	}{
		{name: "上下文取消不重试", in: supervisionInput{CtxErr: context.Canceled}, wantRetry: false},
		{name: "停止流程不重试", in: supervisionInput{RunErr: errors.New("boom"), Stopping: true}, wantRetry: false},
		{name: "账号禁用不重试", in: supervisionInput{RunErr: errors.New("boom"), AccountDisabled: true}, wantRetry: false},
		{name: "正常收束不重试", in: supervisionInput{RanFor: time.Second}, wantRetry: false},
		{name: "首次失败等待初始值", state: supervisionState{}, in: supervisionInput{RunErr: errors.New("boom")}, wantRetry: true, wantDelay: supervisionInitialDelay},
		{name: "连续失败翻倍", state: supervisionState{Delay: 10 * time.Second}, in: supervisionInput{RunErr: errors.New("boom")}, wantRetry: true, wantDelay: 20 * time.Second},
		{name: "退避收敛到上限", state: supervisionState{Delay: 4 * time.Minute}, in: supervisionInput{RunErr: errors.New("boom")}, wantRetry: true, wantDelay: supervisionMaxDelay},
		{name: "稳定运行后重置", state: supervisionState{Delay: 2 * time.Minute}, in: supervisionInput{RunErr: errors.New("boom"), RanFor: supervisionHealthyRun}, wantRetry: true, wantDelay: supervisionInitialDelay},
	}
	for _, tc := range cases {
		// decision、next 是本次决策与下一次的状态。
		decision, next := nextSupervision(tc.state, tc.in)
		if decision.Retry != tc.wantRetry {
			t.Fatalf("%s: Retry=%v，期望 %v", tc.name, decision.Retry, tc.wantRetry)
		}
		if tc.wantRetry && decision.Delay != tc.wantDelay {
			t.Fatalf("%s: Delay=%v，期望 %v", tc.name, decision.Delay, tc.wantDelay)
		}
		if tc.wantRetry && next.Delay != tc.wantDelay {
			t.Fatalf("%s: 下一状态 Delay=%v，期望 %v", tc.name, next.Delay, tc.wantDelay)
		}
	}
}
```

- [ ] **Step 2: 跑测试确认失败**

```bash
go test ./internal/account -run TestNextSupervision -v -count=1
```
Expected: FAIL，`undefined: nextSupervision`。

- [ ] **Step 3: 实现 `supervision.go`**

判定顺序固定：`CtxErr != nil` → `Stopping` → `AccountDisabled` → `RunErr == nil` → 重试。重试时若 `RanFor >= supervisionHealthyRun` 或状态里没有 delay，取初始值；否则翻倍并收敛到上限。

- [ ] **Step 4: 跑测试确认通过**

```bash
go test ./internal/account -run TestNextSupervision -v -count=1
```
Expected: PASS。

- [ ] **Step 5: Commit**

```bash
go run ./tools/commentlint -mode check -root .
git add internal/account/supervision.go internal/account/supervision_test.go
git commit -m "feat(account): 增加账号守护的退避与重启判定"
```

---

### Task 2: 接线守护循环并按需重建实例

**Files:**
- Modify: `internal/account/manager.go`（`managedAccount` 增加 `run` 字段；`Start` 的 goroutine 改为调用守护；新增 `superviseAccount`、`rebuildAccountInstance`；`Manager` 增加三个可注入函数字段并在 `NewManager` 初始化）
- Test: `internal/account/manager_supervision_test.go`

**Interfaces:**
- Consumes: Task 1 的 `nextSupervision`、`supervisionInput`、`supervisionState`
- Produces:
  - `func (m *Manager) superviseAccount(ctx context.Context, cookieID string, ma *managedAccount)`
  - `func (m *Manager) rebuildAccountInstance(ctx context.Context, cookieID string, ma *managedAccount) bool`
  - `managedAccount.run func(context.Context) error`（生产为 `acc.Run`，测试注入假实现）
  - `Manager.reloadCredential func(context.Context, string) (string, error)`（生产读 `store.Cookies.GetValue`）
  - `Manager.accountDisabled func(context.Context, string) bool`（生产读 `store.Cookies.GetStatus` 并取反）
  - `Manager.supervisionSleep func(context.Context, time.Duration) bool`（生产为带 ctx 的 timer 等待，测试注入即时返回）

- [ ] **Step 1: 写失败测试**

```go
package account

import (
	"context"
	"errors"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"
)

// TestSuperviseAccountRebuildsUntilDisabled 验证退出后会重建实例并继续运行，账号禁用后停止。
func TestSuperviseAccountRebuildsUntilDisabled(t *testing.T) {
	// runs 统计守护循环实际调用的运行次数。
	var runs atomic.Int32
	// reloads 统计重建时读取凭证的次数。
	var reloads atomic.Int32
	// disabled 在第二次运行后切换为 true，模拟管理员中途停用账号。
	var disabled atomic.Bool
	m := &Manager{
		logger: slog.New(slog.DiscardHandler),
		store:  nil,
		accounts: map[string]*managedAccount{},
		stopping: map[string]struct{}{},
		reloadCredential: func(context.Context, string) (string, error) { reloads.Add(1); return "cookie", nil },
		accountDisabled:  func(context.Context, string) bool { return disabled.Load() },
	}
	ma := &managedAccount{cookieID: "acc1", done: make(chan struct{}), run: func(context.Context) error {
		if runs.Add(1) >= 2 {
			disabled.Store(true)
		}
		return errors.New("boom")
	}}
	m.supervisionSleep = func(context.Context, time.Duration) bool { return true }
	go m.superviseAccount(context.Background(), "acc1", ma)
	// 选择 2 秒是给守护循环两轮回退留出余量；用例不依赖真实等待时长。
	select {
	case <-ma.done:
	case <-time.After(2 * time.Second):
		t.Fatal("守护循环未在账号禁用后退出")
	}
	if got := runs.Load(); got != 2 {
		t.Fatalf("运行次数=%d，期望 2", got)
	}
	if got := reloads.Load(); got != 1 {
		t.Fatalf("重建次数=%d，期望 1", got)
	}
}

// TestSuperviseAccountStopsOnCancel 验证取消上下文后守护退出并关闭 done。
func TestSuperviseAccountStopsOnCancel(t *testing.T) {
	// ctx、cancel 是守护循环的生命周期上下文。
	ctx, cancel := context.WithCancel(context.Background())
	m := &Manager{logger: slog.New(slog.DiscardHandler), accounts: map[string]*managedAccount{}, stopping: map[string]struct{}{}}
	ma := &managedAccount{cookieID: "acc1", done: make(chan struct{}), run: func(runCtx context.Context) error {
		cancel()
		return runCtx.Err()
	}}
	go m.superviseAccount(ctx, "acc1", ma)
	select {
	case <-ma.done:
	case <-time.After(time.Second):
		t.Fatal("取消后守护循环未退出")
	}
}

// TestSuperviseAccountStopsWhenCredentialUnavailable 验证凭证读不到时停止守护，避免无终止重建。
func TestSuperviseAccountStopsWhenCredentialUnavailable(t *testing.T) {
	m := &Manager{
		logger: slog.New(slog.DiscardHandler), accounts: map[string]*managedAccount{}, stopping: map[string]struct{}{},
		reloadCredential: func(context.Context, string) (string, error) { return "", errors.New("no credential") },
		accountDisabled:  func(context.Context, string) bool { return false },
		supervisionSleep: func(context.Context, time.Duration) bool { return true },
	}
	ma := &managedAccount{cookieID: "acc1", done: make(chan struct{}), run: func(context.Context) error { return errors.New("boom") }}
	go m.superviseAccount(context.Background(), "acc1", ma)
	select {
	case <-ma.done:
	case <-time.After(time.Second):
		t.Fatal("凭证不可用时守护循环未退出")
	}
}
```

测试需要 `Manager` 上三个可注入字段：`reloadCredential`、`accountDisabled`、`supervisionSleep`。生产实现分别在 `NewManager` 里初始化为真实函数（读 `store.Cookies.GetValue`、读 `store.Cookies.GetStatus`、带 ctx 的 timer 等待），测试直接替换。

- [ ] **Step 2: 跑测试确认失败**

```bash
go test ./internal/account -run 'TestSuperviseAccount' -v -count=1
```
Expected: FAIL，`m.superviseAccount undefined` 或字段不存在。

- [ ] **Step 3: 实现守护循环与重建**

`superviseAccount` 的循环体顺序：

1. 记录 `startedAt`，调用 `ma.run(ctx)`。
2. 读 `accountDisabled`（读失败按禁用处理，fail-closed）。
3. 取 `ma.stopping`（锁内）。
4. 调 `nextSupervision`；不重试则跳出循环。
5. 调 `m.supervisionSleep(ctx, decision.Delay)`；返回 false 则跳出。
6. 调 `rebuildAccountInstance`；返回 false 则跳出。
7. 循环结束后锁内写 `ma.err`、`close(ma.done)`（与原 goroutine 职责一致，只能关一次）。

`rebuildAccountInstance` 的职责：调 `reloadCredential` 拿最新 Cookie → 用 `engine.New` 重建 → 锁内替换 `ma.acc` 与 `ma.run` → 返回 true。禁止在锁内做 IO：先读凭证，再持锁替换。

`Start` 的 goroutine 改为（并在 `Start` 内先给 `ma.run` 赋值为 `acc.Run`）：

```go
go m.superviseAccount(accCtx, cookieID, ma)
```

`Stop`/`BeginStopping` 不需要改动：它们只调 `ma.cancel()` 并置 `ma.stopping`，守护循环会据此退出。

- [ ] **Step 4: 跑测试确认通过**

```bash
go test ./internal/account -run 'TestSuperviseAccount|TestNextSupervision' -v -count=1
```
Expected: 三个测试全部 PASS。

- [ ] **Step 5: 回归账号包与组合根**

```bash
go test ./internal/account/... ./internal/composition/... ./internal/server/... -count=1
make check
```
Expected: 全绿。若 `internal/server` 的账号启停用例因语义变化失败，先读失败断言再决定是补测试还是修实现，禁止改断言迁就。

- [ ] **Step 6: Commit**

```bash
go run ./tools/commentlint -mode check -root .
git add internal/account/manager.go internal/account/manager_supervision_test.go
git commit -m "feat(account): 账号主循环退出后按退避自动重建"
```

---

### Task 3: 补可观测性与部署前置检查

**Files:**
- Modify: `internal/account/supervision.go`（日志辅助函数，或在 `manager.go` 内联）
- Modify: `docs/ops/2026-12-11-ai-config-alignment.md` 之外的独立文档：Create `docs/ops/2026-12-11-account-offline-alert-checklist.md`

**Interfaces:**
- Consumes: Task 2 的守护循环
- Produces: 每次退出与重启都有 `account`、`err`、`retry_in`、`attempt` 四个结构化日志字段；一份"告警必须真的能送达"的检查清单

- [ ] **Step 1: 写测试断言日志字段**

用 `slog.New(slog.NewJSONHandler(&buf, nil))` 注入 logger，跑一次带两次失败重试的守护，断言 `buf` 里每行都含 `"retry_in"` 与 `"attempt"`，且不含 Cookie 明文。

- [ ] **Step 2: 跑测试确认失败**

```bash
go test ./internal/account -run TestSupervisionLogsRetry  -v -count=1
```
Expected: FAIL，缺少 `retry_in`/`attempt` 字段。

- [ ] **Step 3: 实现日志与计数器**

在守护循环里维护 `attempt`（本次连续重试序号，稳定运行后归零），退出时 `logger.Warn("账号运行结束，准备重连", "account", cookieID, "err", err, "retry_in", delay.String(), "attempt", attempt)`。不复用 `restart_loop.go` 的 `logRestartAttempt`：它在 `internal/composition/runtime` 包，依赖方向不允许 `internal/account` 反向引用。

- [ ] **Step 4: 写部署前置检查清单**

`docs/ops/2026-12-11-account-offline-alert-checklist.md` 必须包含：

1. `notification_channels` 至少 1 行且 `enabled=1`，否则告警只落站内、不推送。
2. 验证方式：`docker exec -i ydisks-xianyu-helper-postgres-1 psql -U xianyu -d xianyu -tAc "SELECT count(*) FROM notification_channels WHERE enabled=1"`，期望 ≥ 1。
3. 事件订阅必须含 `account_offline`（`event_types` 列表或空表示全部）。
4. 用"停用一个非生产账号 → 观察是否收到告警 → 重新启用"完成一次演练；演练后核对生产容器未被重启。

- [ ] **Step 5: Commit**

```bash
git add internal/account/supervision.go internal/account/manager_supervision_test.go docs/ops/2026-12-11-account-offline-alert-checklist.md
git commit -m "feat(account): 记录守护重试日志并补离线告警检查清单"
```

---

## 本波次的完成判定

- `Account.Run` 返回非取消错误后，`Manager` 会重建实例并继续运行；账号禁用、停止流程、凭证读失败三种情况都不重启。
- `Stop`/`StopAllContext` 返回时所有守护 goroutine 已退出（`go test -race ./internal/account/...` 无泄漏报告）。
- 每次退出日志含 `retry_in` 与 `attempt`，无 Cookie 明文。
- 离线告警检查清单已产出；部署后按清单演练一次，`account_offline` 事件在站内与推送渠道都可达。
- `docs/SDD.md` 的 A9 行拆成两条：代码部分转 `在树`，通知渠道配置部分保留 `未开始` 并指向本清单。
