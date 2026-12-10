# 台账剩余工程项 · 多波并行修复总控

> **For agentic workers:** 本文件只做波次划分、文件所有权与并行纪律。每个波次有独立计划文件，执行时按该波次文件的 Task 逐条落地。REQUIRED SUB-SKILL: 使用 superpowers:subagent-driven-development（推荐）或 superpowers:executing-plans。

**Goal:** 把 `docs/SDD.md` 待办总表中仍未落地的 9 项工程待办，拆成 5 个可独立开工、按文件所有权隔离的波次，为多 worktree 并行推进做准备。

**Architecture:** 每个波次一个 worktree、一个独立计划文件、一条特性分支。波次之间通过「文件所有权矩阵」判定能否并行；共享文件（`internal/composition/runtime/runtime.go`、`internal/engine/ai_scope.go`）在矩阵里显式标注为串行点，合并顺序固定。

**Tech Stack:** Go 1.26 · React + Vite（仅 Wave 2 涉及一行前端状态文案时才会用到）· SQLite 与 PostgreSQL 双方言 · TDD。

**Spec:** `docs/SDD.md` §1 待办总表（A7/A9/B1/B2/B3/B4/C2/C3/D2/A5）；证据补充 `docs/mcp-array-arg-schema-diagnosis-20261210.md`、`.workbuddy/memory/2026-12-11.md`。

## Global Constraints

- 每个任务先写失败测试再实现；修缺陷的测试永久保留，禁止 `t.Skip` 或缩小断言。
- 新增或修改的声明必须带中文语义注释，`go run ./tools/commentlint -mode check -root .` 与 `npm --prefix frontend run comments:check` 必须通过。
- 提交前跑 `make check`，本机 golangci-lint 版本须与 `ci.yml` 一致；lint 报已删除 worktree 的陈旧文件时先 `golangci-lint cache clean`，那是缓存污染不是代码问题。
- 一任务一提交，提交信息首行中文类型加简述，正文写改动点、原因、验证方式。
- 任务合并用 `git merge --no-ff`，之后 `git push origin main`。
- 后台协程必须有文档化的归属、Context 来源、取消路径与等待路径；`Start` 不得让半构造对象对外可见。
- 定时任务周期一律读环境变量，`0` 表示显式关闭；关闭时不注册生命周期组件。
- 日志、通知、错误文本禁止出现 Cookie、Token、密钥明文；账号标识用 `cookie_id`。
- 涉及线上数据库的操作只读用 `db.OpenReadOnly`；写配置只能走 `PUT /api/v1/settings/system/{key}`，禁止直连生产库写表。
- 本机 `curl` 访问 59188 端口必须加 `--noproxy '*'`。
- 前端不得新增调色板类；语义色只在 `shared/ui/tokens.ts`。

## 波次与并行矩阵

| 波次 | 计划文件 | 覆盖待办 | 改动文件 | 可并行 |
|---|---|---|---|---|
| W1 | `2026-12-11-wave1-ai-config-alignment.md` | A7、C3 | 线上配置 + `docs/ops/*` + 新增 `internal/engine/ai_scope_baseline_test.go` | 是（不碰生产源码） |
| W2 | `2026-12-11-wave2-account-supervision.md` | A9 | `internal/account/manager.go`、新增 `internal/account/supervision.go` 与两个测试文件 | 是（独立包） |
| W3 | `2026-12-11-wave3-evalexport-scheduler.md` | B4 | 新建 `internal/evalexport/*`、改 `cmd/evalexport/main.go`、`internal/composition/runtime/runtime.go`（注册） | 是（与 W4 共用 runtime.go，按 W3→W4 合并） |
| W4 | `2026-12-11-wave4-item-sync-and-scope-drift.md` | B3、B1 | 新建 `internal/application/items/sync_scheduler.go`、改 `internal/engine/ai_readiness.go`、`internal/engine/ai_scope.go`（仅新增导出函数）、`runtime.go`（注册） | 部分（B3 子任务可与 W3 并行；B1 与 W5 串行） |
| W5 | `2026-12-11-wave5-intent-priority-and-observability.md` | A5、B2、D2、C2 | `internal/engine/ai_scope.go`（`decide`）、新增 `internal/engine/attribution_probe.go` 与 `internal/db/ai_attribution.go`、`internal/engine/ai.go` | 部分（B2 可与 W4 并行；A5/D2 必须等 W4 合并） |

**可并行开工组（第一轮）**：W1、W2、W3 三条线同时开 worktree。

**第二轮的并行**：W3 合并后开 W4；W4 合并后开 W5。原因是：
- `internal/composition/runtime/runtime.go` 是 W3 与 W4 的共同热点（相邻行插注册），同分支改同一区段必冲突。
- `internal/engine/ai_scope.go` 是 W4（新增 `BuiltinIntentDefaults`）与 W5（改 `decide`）的共同热点。

**合并顺序（不可打乱）**：W1 → W2 → W3 → W4 → W5。每条分支从最新 `main` 分叉；前一条合并后，后一条先 `git rebase main` 再跑门禁。

## Review Focus

以下五类输入或条件没有任务测试直接覆盖，但对使用者最可能造成伤害，按可能性排序，每条都已在负责它的任务里补了测试：

1. **线上边界配置被改成非法 JSON 或漏掉 `negative` 字段** —— 配置解析失败会整段回落内置边界，表现为"AI 突然开始答规格题"（无事实源）。W1 Task 1.2 的测试断言回读后的配置能被 `engine` 解析且 `negative` 非空。
2. **账号被管理员禁用后仍被守护循环拉起** —— 会让"停用账号"变成假的。W2 Task 2.1 的测试断言 `accountDisabled=true` 时 `retry=false`。
3. **自动导出把生产原文写进会被提交的目录** —— 样本含买家原文与商品信息。W3 Task 3.1 的测试断言默认输出目录是 `data/evalexport`，且该路径已被 `.gitignore` 覆盖。
4. **商品定时同步在账号 Cookie 失效时反复触发平台风控** —— 5 分钟内多次全量同步会被风控拦截。W4 Task 4.1 的测试断言单账号同步失败不重试、且本轮不再二次调用该账号。
5. **意图优先级改造让"规格题"重新被 AI 接管** —— 这是 11-07 编造集数事故的复现路径。W5 Task 5.1 的测试断言 `spec` 命中时即便同时命中 `consult`，结论仍是不接管。

---
