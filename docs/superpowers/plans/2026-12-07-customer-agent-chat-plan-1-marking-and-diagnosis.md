# 客服 Agent 融入在线聊天 · Plan 1：来源标记与诊断

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 让 AI 自动回复在聊天流里可辨认，并让运营在聊天内看到「这一轮为什么接管 / 为什么没接管 / 依据是什么」。本 Plan 只交付设计文档的 P1 期：来源标记 + 只读诊断页，不改任何准入判定。

**Architecture:** `chat_messages` 增加 `source` 列，来源从 `engine.ReplyResult.Source` 经发送上下文传到出站旁路，由 `internal/adapter` 映射为持久化码；新增只读诊断查询（`ai_decision_log` / `ai_generation_log` + `chat_sessions.role_source`）与一个 HTTP 接口；聊天页右侧新增抽屉，本期内只有「诊断」一页。

**Tech Stack:** Go 1.26、SQLite 与 PostgreSQL 双方言、React 19 + Vite + TypeScript、Vitest、Testing Library、`openapi-fetch` 生成客户端。

---

## 前置约定

- 工作目录：新建 worktree，不要在部署主工作区开发。

```bash
git worktree add ".worktree/customer-agent-p1" -b "feat/customer-agent-p1"
cd ".worktree/customer-agent-p1"
```

- 前端依赖不在 worktree 内，执行前端命令前先软链：

```bash
ln -sfn /Users/wanghui/Code/Ydisks-Xianyu-Helper/frontend/node_modules frontend/node_modules
```

- 设计依据：`docs/superpowers/specs/2026-12-06-customer-agent-in-chat-design.md`。本 Plan 与该文档的已知差异只有一处，且已收敛：文档 §8.1 写「抽屉内容由壳注入」，但那一句针对的是**配置页**（P3）。本期抽屉容器与诊断页都归 `features/chat`，**不修改 `AuthenticatedShell`**；壳注入与 `React.lazy` 留到 P3 做配置页时再引入。这样 P1 不触碰架构门禁的敏感面。
- 本 Plan **不**改 `canAutoReply`、不改任何 AI 决策判定、不写 `ai_decision_log`。
- 存量 `chat_messages` 行的 `source` 一律为 `unknown`，不可回填。前端把 `unknown` 当「未标注」。
- 所有新增 Go 声明与 React 状态值、setter、ref、Hook、Props 必须有中文语义注释，否则 `commentlint` / `comments:check` 会失败。
- 迁移编号：现有最新为 `00071`，本 Plan 取 `00072`。SQLite 与 PostgreSQL 两份文件名、编号、最终 schema 必须一致。

## 文件结构

```text
internal/db/migrations/sqlite/00072_chat_message_source.sql       新增 source 列
internal/db/migrations/postgres/00072_chat_message_source.sql     同内容
internal/db/chat.go                                               ChatMessage.Source + 1 处 INSERT + 2 处 SELECT
internal/db/chat_source_test.go                                   持久化与默认值测试
internal/db/migrate_test.go                                       列存在断言
internal/db/multidb_test.go                                       双方言列清单

internal/engine/reply_source_context.go                           回复来源的发送上下文
internal/engine/reply_source_context_test.go
internal/engine/reply.go                                          发送前注入来源
internal/engine/account.go                                        OutgoingChatMessage.Source
internal/engine/outgoing_message_coordinator.go                   从上下文取来源并传给旁路
internal/engine/outgoing_source_test.go

internal/adapter/chat_message_source.go                           引擎取值 → 持久化码映射
internal/adapter/chat_message_source_test.go
internal/adapter/adapter_outgoing_chat.go                         传递来源
internal/adapter/chat_sending.go                                  CreateOutgoingMedia 调用适配
internal/adapter/chat_reply_delivery.go                           AI 图片回复的来源

internal/chat/service.go                                          RecordOutgoingMessageSent / CreateOutgoingMedia 带来源
internal/chat/outgoing.go                                         RecordOutgoingSent 传 manual
internal/chat/outgoing_source_test.go

internal/db/ai_diagnosis.go                                       两张归因表的只读查询
internal/db/ai_diagnosis_test.go
internal/application/chat/diagnosis.go                            诊断端口、三态判定与用例
internal/application/chat/diagnosis_test.go
internal/adapter/chat_diagnosis.go                                诊断端口实现

api/openapi.yaml                                                  ai-diagnosis 路径与 schema；ChatMessage.source
internal/server/chat_handlers.go                                  ai-diagnosis handler
internal/server/versioned_chat_task_routes.go                     v1 路由注册

frontend/shared/ui/tokens.ts                                      AI 气泡语义色
frontend/shared/chat/MessageBubble.tsx                            气泡支持 ai 语气
frontend/shared/chat/MessageBubble.test.tsx
frontend/app/features/chat/models.ts                              ChatMessage.source
frontend/app/features/chat/api.ts                                 source 可选守卫 + 诊断适配
frontend/app/features/chat/pages/Chat.tsx                         徽标渲染 + 抽屉入口 + 容器
frontend/app/features/chat/components/AIDiagnosisPanel.tsx        诊断页
frontend/app/features/chat/components/AIDiagnosisPanel.test.tsx
frontend/app/features/chat/components/ChatHeaderAgentButton.tsx   入口按钮（带状态点）

frontend/shared/api-contract/generated/schema.ts                  api:generate 产物
internal/webui/static/*                                           vite build 产物
docs/SDD.md                                                       P1 登记
```

---

### Task 1: 迁移与持久化字段

**Files:**
- Create: `internal/db/migrations/sqlite/00072_chat_message_source.sql`
- Create: `internal/db/migrations/postgres/00072_chat_message_source.sql`
- Create: `internal/db/chat_source_test.go`
- Modify: `internal/db/chat.go`
- Modify: `internal/db/migrate_test.go`
- Modify: `internal/db/multidb_test.go`

- [ ] **Step 1: 写失败测试**

`internal/db/chat_source_test.go`：

```go
package db

import (
	"context"
	"path/filepath"
	"testing"
)

// newSourceTestStore 建立已应用全部迁移的临时 SQLite 存储，供来源字段测试复用。
func newSourceTestStore(t *testing.T) *Store {
	t.Helper()
	// database 是临时 sqlite 数据库；Open 会自动应用全部迁移。
	database, _, err := Open(context.Background(), filepath.Join(t.TempDir(), "source.db"))
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	return NewStore(database, DialectSQLite)
}

// TestChatMessageSourcePersisted 断言显式来源按原值落库并读回。
func TestChatMessageSourcePersisted(t *testing.T) {
	store := newSourceTestStore(t)
	// session 是测试用的最小会话摘要。
	session := ChatSession{CookieID: "acc-1", ChatID: "chat-1", BuyerID: "buyer-1"}
	// message 是待写入的出站 AI 消息。
	message := ChatMessage{MessageKey: "key-ai", Direction: "outgoing", SenderID: "acc-1",
		SenderName: "我", MessageType: "text", Content: "在的", Status: "sent", Source: "ai", SentAt: 1}

	// saved 和 err 保存写入结果与错误。
	saved, _, err := store.Chats.SaveMessage(context.Background(), session, message, false)
	if err != nil {
		t.Fatalf("写入消息失败: %v", err)
	}
	if saved.Source != "ai" {
		t.Fatalf("source 读回 %q，期望 ai", saved.Source)
	}
}

// TestChatMessageSourceDefaultsToUnknown 断言未设置来源时落 unknown，而不是猜成人工。
func TestChatMessageSourceDefaultsToUnknown(t *testing.T) {
	store := newSourceTestStore(t)
	// session 是测试用的最小会话摘要。
	session := ChatSession{CookieID: "acc-2", ChatID: "chat-2", BuyerID: "buyer-2"}
	// message 是未显式设置来源的出站消息。
	message := ChatMessage{MessageKey: "key-raw", Direction: "outgoing", SenderID: "acc-2",
		SenderName: "我", MessageType: "text", Content: "你好", Status: "sent", SentAt: 1}

	// saved 和 err 保存写入结果与错误。
	saved, _, err := store.Chats.SaveMessage(context.Background(), session, message, false)
	if err != nil {
		t.Fatalf("写入消息失败: %v", err)
	}
	if saved.Source != "unknown" {
		t.Fatalf("source 读回 %q，期望 unknown", saved.Source)
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

```bash
go test ./internal/db -run 'TestChatMessageSource' -count=1 -v
```

Expected: FAIL，`ChatMessage` 没有 `Source` 字段。

- [ ] **Step 3: 写迁移**

两个方言文件内容相同（列类型是 `TEXT`，无需方言分支）：

```sql
-- +goose Up
-- 区分 AI 自动回复与人工回复：unknown 表示历史存量或无法判定来源。
ALTER TABLE chat_messages ADD COLUMN source TEXT NOT NULL DEFAULT 'unknown';

-- +goose Down
ALTER TABLE chat_messages DROP COLUMN source;
```

- [ ] **Step 4: 改 `internal/db/chat.go`**

四处改动，缺一处就会出现「写得进、读不出」或「读得出、写得丢」。

1. `ChatMessage` 加字段（放在 `Status` 之前，保持与 SQL 列序一致）：

```go
	// Source 是消息来源：manual/ai/keyword/plugin/api/default/unknown，见 internal/adapter 的映射表。
	Source string `json:"source"`
```

2. `SaveMessage` 的 INSERT 列表与参数：

```go
	query := prefix + ` INTO chat_messages
		(cookie_id,chat_id,message_key,direction,sender_id,sender_name,message_type,content,media_duration,status,read_status,read_at,sent_at,created_at,source)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)` + dialectInsertIgnore(s.Dialect, []string{"cookie_id", "message_key"})
```

参数追加 `normalizedSource(message.Source)`；同函数开头补一个归一化闭包（空串 → `unknown`，非法值 → `unknown`）：

```go
// normalizedSource 把空串与未知取值归一到 unknown，避免非法字符串进入持久化层。
func normalizedSource(source string) string {
	switch strings.TrimSpace(source) {
	case "manual", "ai", "keyword", "plugin", "api", "default":
		return strings.TrimSpace(source)
	default:
		return "unknown"
	}
}
```

3. 单条消息查询（`SELECT id,cookie_id,...,sent_at`）与扫描：列尾追加 `,source`，`rows.Scan` 末尾追加 `&message.Source`。

4. 列表查询（`SELECT m.id,m.cookie_id,...,m.sent_at`）同样追加 `,m.source` 与对应 Scan 目标。

- [ ] **Step 5: 运行测试确认通过**

```bash
go test ./internal/db -run 'TestChatMessageSource' -count=1 -v
```

Expected: PASS。

- [ ] **Step 6: 补迁移与双方言断言**

- `internal/db/migrate_test.go` 里两处列清单追加 `{"chat_messages", "source"}`（`columnExists` 断言与列表式断言各一处）。
- `internal/db/multidb_test.go` 的列清单同样追加。

```bash
go test ./internal/db -run 'TestMigrate|TestMultiDB' -count=1
```

Expected: PASS（无 `TEST_POSTGRES_URL` 时 PostgreSQL 用例跳过，属正常）。

- [ ] **Step 7: 提交**

```bash
git add internal/db
git commit -m "feat(db): chat_messages 增加 source 列以区分 AI 与人工回复"
```

---

### Task 2: 来源映射与传播

**Files:**
- Create: `internal/engine/reply_source_context.go`
- Create: `internal/engine/reply_source_context_test.go`
- Create: `internal/engine/outgoing_source_test.go`
- Modify: `internal/engine/reply.go`
- Modify: `internal/engine/account.go`
- Modify: `internal/engine/outgoing_message_coordinator.go`
- Create: `internal/adapter/chat_message_source.go`
- Create: `internal/adapter/chat_message_source_test.go`
- Modify: `internal/adapter/adapter_outgoing_chat.go`
- Modify: `internal/chat/service.go`
- Modify: `internal/chat/outgoing.go`
- Create: `internal/chat/outgoing_source_test.go`

- [ ] **Step 1: 写失败测试（引擎侧）**

`internal/engine/reply_source_context_test.go`：

```go
package engine

import (
	"context"
	"testing"
)

// TestReplySourceContextRoundTrip 断言写入的来源能被读回。
func TestReplySourceContextRoundTrip(t *testing.T) {
	// ctx 保存写入来源后的上下文。
	ctx := WithReplySource(context.Background(), "AI")
	if got := ReplySourceFromContext(ctx); got != "AI" {
		t.Fatalf("读回来源 %q，期望 AI", got)
	}
}

// TestReplySourceContextMissingReturnsEmpty 断言缺失来源时返回空串，调用方不得据此猜测。
func TestReplySourceContextMissingReturnsEmpty(t *testing.T) {
	if got := ReplySourceFromContext(context.Background()); got != "" {
		t.Fatalf("缺失来源时读回 %q，期望空串", got)
	}
}
```

`internal/engine/outgoing_source_test.go`：新增 `TestSendTextCarriesReplySource`，用已有的 `outgoingObserverHandler` 风格假实现捕获旁路消息，断言 `SendText` 经由协调器时把来源带进 `OutgoingChatMessage.Source`；未注入来源时断言为 `""`。

- [ ] **Step 2: 运行测试确认失败**

```bash
go test ./internal/engine -run 'TestReplySourceContext|TestSendTextCarriesSource' -count=1 -v
```

Expected: FAIL，符号不存在。

- [ ] **Step 3: 实现引擎侧**

新增 `internal/engine/reply_source_context.go`：

```go
package engine

import (
	"context"
	"strings"
)

// replySourceContextKey 是回复来源在出站发送上下文中的私有键，避免与其它 context 值冲突。
type replySourceContextKey struct{}

// WithReplySource 把引擎侧回复来源写入发送上下文，供出站旁路标注消息来源。
// source 沿用 ReplyResult.Source 的取值（API/关键词/PLUGIN/AI/默认），空串表示未声明。
func WithReplySource(ctx context.Context, source string) context.Context {
	return context.WithValue(ctx, replySourceContextKey{}, strings.TrimSpace(source))
}

// ReplySourceFromContext 读取发送上下文里的回复来源；缺失时返回空串。
// 调用方必须把空串当作「无法判定」，不得回落到人工来源。
func ReplySourceFromContext(ctx context.Context) string {
	// source 和 _ 保存上下文中的来源值与类型断言结果。
	source, _ := ctx.Value(replySourceContextKey{}).(string)
	return source
}
```

`internal/engine/reply.go` 的 `Handle`：只改**文本分支**——图片分支走 `ReplyImageDelivery`，不经过 `sender.SendText`，由 Task 3 单独覆盖。

```go
		if err := r.sender.SendText(WithReplySource(ctx, res.Source), m.ChatID, m.SenderUserID, res.Text); err != nil {
```

`internal/engine/account.go` 的 `OutgoingChatMessage` 加字段：

```go
	// Source 是引擎侧回复来源；空值表示本次发送不由回复链路发起。
	Source string
```

`internal/engine/outgoing_message_coordinator.go` 的 `sendText`：构造旁路消息时填入 `Source: ReplySourceFromContext(ctx)`。

- [ ] **Step 4: 写失败测试（持久化侧）**

`internal/chat/outgoing_source_test.go`：

1. `RecordOutgoingMessageSent` 传 `source="ai"` → 落库 `ai`。
2. `CreateOutgoing` 不传来源 → 落库 `manual`（人工 UI 发送路径）。
3. `RecordOutgoingSent` 不传来源 → 落库 `manual`。

- [ ] **Step 5: 实现持久化侧**

`internal/chat/service.go` 与 `internal/chat/outgoing.go`：

```go
// CreateOutgoingMedia 创建状态为 sending 的媒体消息；source 为空时按人工发送记为 manual。
func (s *Service) CreateOutgoingMedia(ctx context.Context, session db.ChatSession, messageType, content, source string) (*db.ChatMessage, error) {
```

`CreateOutgoing` 调用处传 `"manual"`；`RecordOutgoingSent` 调用 `RecordOutgoingMessageSent` 时传 `"manual"`。

`RecordOutgoingMessageSent` 签名追加显式 `source string`，放在 `content` 之后、变参之前：

```go
func (s *Service) RecordOutgoingMessageSent(ctx context.Context, session db.ChatSession, key, messageType, content, source string, observedValues ...int64) (*db.ChatMessage, error) {
```

注意 `SetOutgoingStatus` 分支：本地已存在待发送行时只更新状态，**不回写来源**。因此人工发送的来源必须在 `CreateOutgoingMedia` 就写对（这正是上面第 2 条测试的意义）。

- [ ] **Step 6: 实现映射与适配器**

新增 `internal/adapter/chat_message_source.go`（唯一映射点，引擎取值不在这里改）：

```go
package adapter

import "strings"

// engineReplySourceToPersisted 把引擎侧回复来源映射为 chat_messages.source 的持久化取值。
// 空串与未知取值一律映射为 unknown：猜成 manual 会让 AI 回复伪装成人工回复。
func engineReplySourceToPersisted(source string) string {
	switch strings.TrimSpace(source) {
	case "API":
		return "api"
	case "关键词":
		return "keyword"
	case "PLUGIN":
		return "plugin"
	case "AI":
		return "ai"
	case "默认":
		return "default"
	default:
		return "unknown"
	}
}
```

`internal/adapter/adapter_outgoing_chat.go` 把映射结果传给 `RecordOutgoingMessageSent`。

`internal/adapter/chat_sending.go` 的 `CreateOutgoingMedia` 实现补 `"manual"` 实参。

- [ ] **Step 7: 跑测试**

```bash
go test ./internal/engine ./internal/chat ./internal/adapter -count=1
```

Expected: PASS（含既有用例全部回归）。

- [ ] **Step 8: 提交**

```bash
git add internal/engine internal/chat internal/adapter
git commit -m "feat(chat): 出站消息按引擎回复来源标注来源"
```

---

### Task 3: AI 图片回复的来源

`ReplyService` 的图片分支走的是 `ReplyImageDelivery`（`chatReplyDelivery.SendReplyImage` → `application.SendImageURL`），不经过 `sendText`，因此 Task 2 的上下文覆盖不到它。不补这一项，AI 发的图会被记成人工。

**Files:**
- Modify: `internal/application/chat/send.go`
- Modify: `internal/application/chat/send_test.go`
- Modify: `internal/adapter/chat_reply_delivery.go`
- Modify: `internal/adapter/chat_sending.go`
- Modify: `internal/chat/service.go`

- [ ] **Step 1: 写失败测试**

`internal/application/chat/send_test.go` 增加一条：`SendImageURL` 传入 `Source: "ai"` 时，交给 `CreateOutgoingMedia` 的来源为 `ai`；不传时为 `manual`。

- [ ] **Step 2: 实现**

```go
// ImageURLInput 描述一条按 URL 发送的图片消息。
type ImageURLInput struct {
	// Session 保存已完成账号归属校验的会话摘要，不包含登录凭证。
	Session Session
	// ImageURL 保存待发送的原始图片地址；应用层负责下载、上传后按平台回传尺寸发送。
	ImageURL string
	// Source 是消息来源，空值按人工发送记为 manual；AI 图片回复传 ai。
	Source string
}
```

`OutgoingRepository.CreateOutgoingMedia` 接口声明与实现同步加 `source string`；`chatReplyDelivery.SendReplyImage` 传 `Source: "ai"`；人工图片路径（`SendImage`）不传。

- [ ] **Step 3: 跑测试**

```bash
go test ./internal/application/chat ./internal/adapter ./internal/chat -count=1
```

- [ ] **Step 4: 提交**

```bash
git commit -m "feat(chat): AI 图片回复同样标注 ai 来源"
```

---

### Task 4: 诊断查询与三态判定

**Files:**
- Create: `internal/db/ai_diagnosis.go`
- Create: `internal/db/ai_diagnosis_test.go`
- Create: `internal/application/chat/diagnosis.go`
- Create: `internal/application/chat/diagnosis_test.go`
- Create: `internal/adapter/chat_diagnosis.go`

- [ ] **Step 1: 写失败测试（三态纯函数）**

`internal/application/chat/diagnosis_test.go` 表驱动覆盖四行：

| 输入 | 期望 `State` |
|---|---|
| 会话商品非空、决策记录非空 | `rejected`（有记录被拦）或 `taken`，由最后一条 `Reason` 决定 |
| 会话商品非空、决策记录空、`role_source=platform_unresolved` | `no-decision-trace` |
| 会话商品为空 | `no-item` |
| 会话商品非空、决策记录空、`role_source` 为空 | `no-decision-trace`（带「无任何记录」说明） |

- [ ] **Step 2: 运行测试确认失败**

```bash
go test ./internal/application/chat -run TestDiagnosisState -count=1 -v
```

- [ ] **Step 3: 实现只读查询**

`internal/db/ai_diagnosis.go` 两个方法，均按 `cookies.user_id` 过滤归属（对齐 `ListTakeoverSessions` 的 JOIN 写法），不读取任何凭证列。

时间列必须用方言分支取 Unix 秒——`ai_decision_log.created_at` 与 `ai_generation_log.created_at` 在两个方言下都是 `TIMESTAMP WITHOUT TIME ZONE` 且按 UTC 存储，直接 Scan 到 `int64` 会失败，跨方言还会差 8 小时：

```go
// createdEpochExpr 返回把归因表时间列转换为 Unix 秒的方言表达式。
// 两个方言的列都是 timestamp without time zone 且存 UTC，因此必须显式按 UTC 换算。
func createdEpochExpr(dialect Dialect, column string) string {
	if dialect == DialectSQLite {
		return "CAST(strftime('%s', " + column + ") AS INTEGER)"
	}
	return "CAST(EXTRACT(EPOCH FROM " + column + ") AS BIGINT)"
}
```

- [ ] **Step 4: 实现用例与端口**

`internal/application/chat/diagnosis.go` 定义：

```go
// DiagnosisState 是「为什么没回」的三态结论，用于避免把「查不到」说成「没发生」。
type DiagnosisState string

const (
	// DiagnosisTaken 表示最近一轮 AI 已接管。
	DiagnosisTaken DiagnosisState = "taken"
	// DiagnosisRejected 表示最近一轮有决策记录但被拦下。
	DiagnosisRejected DiagnosisState = "rejected"
	// DiagnosisNoDecisionTrace 表示有会话痕迹但没有决策记录（准入层直接拦下）。
	DiagnosisNoDecisionTrace DiagnosisState = "no-decision-trace"
	// DiagnosisNoItem 表示会话未关联商品，AI 在准入层即被跳过且不产生任何记录。
	DiagnosisNoItem DiagnosisState = "no-item"
)
```

`Service.ListAIDiagnosis(ctx, userID, accountID, chatID, limit)` 返回结构化结果，包含 `State`、`Reason`、`Decisions`、`Generations`、`RetentionDays`（固定 30）。

- [ ] **Step 5: 端口实现**

`internal/adapter/chat_diagnosis.go` 把 `db.ChatStore` 的两个查询接到应用层端口，并对 `limit` 做默认 50 / 上限 200 的收敛。

- [ ] **Step 6: 跑测试**

```bash
go test ./internal/db ./internal/application/chat ./internal/adapter -run 'Diagnosis' -count=1 -v
```

- [ ] **Step 7: 提交**

```bash
git commit -m "feat(chat): 新增 AI 诊断查询与三态判定"
```

---

### Task 5: HTTP 契约与生成类型

**Files:**
- Modify: `api/openapi.yaml`
- Modify: `internal/server/chat_handlers.go`
- Modify: `internal/server/versioned_chat_task_routes.go`
- Regenerate: `frontend/shared/api-contract/generated/schema.ts`

- [ ] **Step 1: 改规范**

- `ChatMessage` schema 增加 `source`，**不放进 `required`**（兼容旧响应）。
- 新增 `GET /api/v1/chat/ai-diagnosis`，query：`account_id`（必填）、`chat_id`（必填）、`limit`（1–200，默认 50）。响应 schema `AIDiagnosisResponse`，字段：`state`、`reason`、`retention_days`、`decisions`、`generations`。
- 具名 DTO，禁止匿名结构体与 map 契约；错误走统一信封。

- [ ] **Step 2: 重生成与契约检查**

```bash
npm run api:generate --prefix frontend && make api-check
```

Expected: `schema.ts` 更新；`api-check` 通过。

- [ ] **Step 3: 实现 handler**

`internal/server/chat_handlers.go` 新增 `getChatAIDiagnosis`，只做参数解析、调用 `chat.Service.ListAIDiagnosis`、映射为 DTO；业务逻辑不得写在此处。`versioned_chat_task_routes.go` 注册 v1 路由。

- [ ] **Step 4: 测试**

```bash
go test ./internal/server -run 'Diagnosis' -count=1 -v
```

覆盖：缺 `chat_id` → 400；非所有者 → 403；正常 → 200 且 `state` 合法。

- [ ] **Step 5: 提交**

```bash
git add api internal/server frontend/shared/api-contract
git commit -m "feat(api): 新增聊天内 AI 诊断接口"
```

---

### Task 6: 前端消息标记

**Files:**
- Modify: `frontend/shared/ui/tokens.ts`
- Modify: `frontend/shared/chat/MessageBubble.tsx`
- Modify: `frontend/shared/chat/MessageBubble.test.tsx`
- Modify: `frontend/app/features/chat/models.ts`
- Modify: `frontend/app/features/chat/api.ts`
- Modify: `frontend/app/features/chat/pages/Chat.tsx`

- [ ] **Step 1: 语义色**

在 `tokens.ts` 增加 AI 气泡的浅底样式，复用既有 `accent` 族（与 `CHIP_TONE_STYLES.ai` 同族，已有先例）：

```ts
// AI_MESSAGE_BUBBLE_STYLE 是 AI 回复气泡的浅底样式：与 CHIP_TONE_STYLES.ai 同族，
// 保证「AI 生成」在全站是同一个语义色。
export const AI_MESSAGE_BUBBLE_STYLE = 'bg-accent-100 text-accent-900 border border-accent-200';
```

禁止直接写 `blue-*` / `purple-*`：调色板类名门禁为绝对禁止。

- [ ] **Step 2: 写失败测试（气泡）**

`MessageBubble.test.tsx` 增加：`tone="ai"` 时根节点带 `AI_MESSAGE_BUBBLE_STYLE`，且不改变左右对齐与状态行渲染；`tone` 缺省时与现状完全一致。

- [ ] **Step 3: 实现气泡**

`MessageBubbleProps` 增加可选 `tone?: 'default' | 'ai'`，只在 `role === 'outgoing' && tone === 'ai'` 时替换气泡底色。

- [ ] **Step 4: 模型与守卫**

`models.ts` 的 `ChatMessage` 增加：

```ts
	/** 消息来源；旧响应缺失时按未标注处理。 */
	source?: 'manual' | 'ai' | 'keyword' | 'plugin' | 'api' | 'default' | 'unknown';
```

`api.ts` 的 `isChatMessage` **不校验** `source`：它是新增可选字段，一旦加入必填校验，旧响应与错误详情里的 `outgoing_message` 都会被判非法。

- [ ] **Step 5: 聊天页渲染**

`Chat.tsx` 文本气泡分支：`source === 'ai'` 时给 `MessageBubble` 传 `tone="ai"`、头像换机器人节点、`author` 后追加 `<span className={CHIP_TONE_STYLES.ai}>AI</span>`。`source === 'unknown'` 或缺失时不渲染徽标。

回合级收敛：连续多条相邻的 `ai` 消息只在第一条渲染徽标。

- [ ] **Step 6: 跑测试**

```bash
npm --prefix frontend run test -- shared/chat/MessageBubble app/features/chat
```

- [ ] **Step 7: 提交**

```bash
git commit -m "feat(chat): AI 回复使用内联徽标与独立气泡底色"
```

---

### Task 7: 抽屉与诊断页

**Files:**
- Create: `frontend/app/features/chat/components/ChatHeaderAgentButton.tsx`
- Create: `frontend/app/features/chat/components/AIDiagnosisPanel.tsx`
- Create: `frontend/app/features/chat/components/AIDiagnosisPanel.test.tsx`
- Modify: `frontend/app/features/chat/pages/Chat.tsx`
- Modify: `frontend/app/features/chat/api.ts`

- [ ] **Step 1: 写失败测试**

覆盖：

1. 点击头部机器人按钮打开抽屉，再次点击关闭。
2. `state=taken` 渲染「已接管」与回复预览。
3. `state=rejected` 渲染中文结论与「去补 intents」动作。
4. `state=no-item` 渲染「会话未关联商品…不产生决策记录」。
5. 接口失败时只显示诊断区错误与重试，不影响其他区域。
6. 脚注「仅展示近 30 天」常驻。

- [ ] **Step 2: 实现**

- 抽屉：右侧全高，宽 `w-[480px]`；`< 1024px` 用 `fixed inset-y-0 right-0 w-full` 覆盖层。
- `ChatHeaderAgentButton`：`aria-label="客服 Agent"`，带状态点（未暂停 / 已暂停）。
- `AIDiagnosisPanel`：结论卡 → 本会话 AI 开关位（本期**只占位不实现**，P2 落地）→ 记录列表（可折叠）。
- `api.ts` 增加 `getChatAIDiagnosis`，走 `contractClient.GET('/api/v1/chat/ai-diagnosis', ...)`，并对 `state` 做白名单收敛。

- [ ] **Step 3: 跑测试**

```bash
npm --prefix frontend run test -- app/features/chat
```

- [ ] **Step 4: 提交**

```bash
git commit -m "feat(chat): 聊天内新增客服 Agent 抽屉与诊断页"
```

---

### Task 8: 门禁、产物与登记

- [ ] **Step 1: 全量门禁**

```bash
make check
```

- [ ] **Step 2: 核心链路回归**

```bash
go test -count=1 -covermode=set -coverprofile=/tmp/cover-core.out \
  ./internal/automation ./internal/engine ./internal/adapter ./internal/db ./internal/xianyu/ws
go tool cover -func=/tmp/cover-core.out | tail -1
```

本 Plan 改动了 `internal/engine/reply.go`、`internal/engine/outgoing_message_coordinator.go`、`internal/chat/*`、`internal/db/chat.go`，必须确认核心链路覆盖率未回落。

- [ ] **Step 3: 前端门禁与预算**

```bash
npm --prefix frontend run test:coverage
```

`bundleBoundary.test.ts` 必须绿；`chat` 入口分片不得突破 100KiB。当本 Plan 只新增 chat 内的诊断组件、未引入 settings 组件时，分片增量应远低于上限；若超限，先拆 `AIDiagnosisPanel` 的记录列表为独立分片再评估。

- [ ] **Step 4: 重建前端产物**

```bash
npm --prefix frontend run build
```

`internal/webui/static` 是入库产物，必须单独一条提交：

```bash
git add internal/webui/static
git commit -m "build(webui): 重建前端嵌入产物"
```

- [ ] **Step 5: 登记**

`docs/SDD.md` 登记 P1 状态（与既有 Plan 条目格式一致）。

---

## 验证清单

| 检查项 | 命令 | 期望 |
|---|---|---|
| 来源落库 | `go test ./internal/db -run TestChatMessageSource -count=1` | PASS |
| 来源传播 | `go test ./internal/engine ./internal/chat ./internal/adapter -count=1` | PASS |
| 诊断三态 | `go test ./internal/application/chat -run Diagnosis -count=1` | PASS |
| 接口契约 | `npm run api:generate --prefix frontend && make api-check` | PASS |
| 前端 | `npm --prefix frontend run test:coverage` | PASS，预算未超 |
| 全量门禁 | `make check` | PASS |
| 核心链路 | 见 Task 8 Step 2 | 覆盖率未回落 |

## 不变量

- `ReplyResult.Source` 的字面量取值不变；`AutoPriceQuote` 的 `res.Source == "AI"` 绑定不受影响。
- 来源缺失时落 `unknown`，永远不猜 `manual`。
- 人工发送的来源在 `CreateOutgoingMedia` 写入；不依赖旁路回写。
- 诊断只读：不写 `ai_decision_log` / `ai_generation_log` / `ai_conversations`。
- 本期不改 `canAutoReply`、不改任何 AI 准入判定、不改 `AuthenticatedShell`。
- 迁移编号 `00072` 在双方言中一致；存量行一律 `unknown`。

## 后续 Plan 骨架（P2–P4）

在 P1 合入并验证后，再按同一模板逐份展开；此处只锁边界，避免 P1 期间口径漂移。

**Plan 2（会话级暂停）**
- 迁移 `00073_chat_session_ai_pause.sql`：`ai_paused_until`（0 / -1 / 正数）、`ai_pause_reason`。
- 闸门：`messageDispatcher.canAutoReply` 末位判定，复用已有的 `ChatSessionRole` 查询。
- 接口：`PUT /api/v1/chat/ai-control`；`ChatSession` DTO 增加 `ai_paused_until`。
- 前端：会话列表暂停标记、抽屉内的开关位从占位改为真实控件。
- 风险：唯一动核心准入链的一期，需单独提交并跑核心链路覆盖率至 100%。

**Plan 3（配置页宿主迁移）**
- 由 `AuthenticatedShell` 以 props 注入 `features/settings` 的配置组件，壳内 `React.lazy`。
- 风险：`featureArchitecture.test.ts`（路径式、无公开入口豁免）与 `bundleBoundary.test.ts` 分片预算。

**Plan 4（试跑沙箱）**
- 接口 `POST /api/v1/agent/support/simulate`，仅管理员。
- 执行走 `engine.ApplyReplyGuardsForEval` + `reconstructLiveFacts`，禁止走 `ReplyService.Handle`。
- 全程只读，不写任何归因表；输出四段并常驻「没跑的部分」提示。
