# 客服 Agent 融入在线聊天 · 设计文档

- 日期：2026-12-06
- 状态：已与需求方逐节确认，待规格审阅
- 范围：聊天内 AI 来源标记、会话级 AI 诊断、会话级暂停、客服配置抽屉宿主、试跑沙箱
- 归属：本文件只描述方案与设计，不维护待办清单；待办与状态以 `docs/SDD.md` 为准

## 1. 背景与目标

客服 Agent 已经能自动接管买家会话，但它和「在线聊天」在数据上是断开的：运营看得见买家问了什么，看不见 AI 答了什么、为什么答、为什么不答。当前有四处实测缺口：

1. `chat_messages` 没有来源字段，AI 自动回复与人工回复落库后**完全不可区分**。
2. 引擎 `ReplyResult.Source` 已有 `API / 关键词 / PLUGIN / AI / 默认` 五级取值，但这条信息在落库时被丢弃。
3. 账号级「暂停」(`cookies.paused_until`) 只被 `internal/automation` 消费，**不阻断 AI 回复**；`canAutoReply` 只校验商品归属与会话卖家角色，不读任何暂停状态。
4. `no-intent`（正常但不回复）与真故障在表现上完全同形；`ai_decision_log` 里其实有答案，但没有任何界面把它读出来。

本次目标：

1. 在线聊天里用内联徽标标出 AI 回复，与人工回复一眼可分；买家侧无任何变化。
2. 聊天内可打开客服抽屉，读得到「这一轮为什么接管 / 为什么没接管 / 依据是什么」。
3. 可对**单个会话**暂停和恢复 AI，不影响其他买家。
4. 可在抽屉内试跑：拿当前会话的上下文问一个假设问题，看 Agent 会怎么答、哪一关会拦。
5. 客服配置仍只有一份权威源，抽屉是第二个宿主，不是第二份实现。

## 2. 已确认决策

| 事项 | 决策 |
|---|---|
| 定位 | 客服 Agent 是在线聊天的能力插件，不是独立聊天机器人 |
| 标记范式 | 内联徽标：AI 气泡换底色 + 作者位挂「AI」标签 + 机器人头像 |
| 承载容器 | 右侧全高抽屉，内部三页签：诊断 / 配置 / 试跑；窄屏退化为覆盖层 |
| 控制深度 | 会话级暂停与恢复；不做发送前人工确认（不接受打破无人值守） |
| 配置权威源 | 仍为 `/app/customer-agent`；抽屉内的配置页是同一批组件的第二个宿主 |
| 诊断数据 | 只读：`ai_decision_log` / `ai_generation_log` / `ai_conversations` / `chat_sessions.role_source` |
| 试跑形态 | 模拟器：可手输假设问题；默认从当前会话 fork 历史与商品 |
| 试跑落库 | 全程只读，不写 `ai_decision_log` / `ai_generation_log` / `ai_conversations` |
| 试跑配置口径 | 一期只用**已保存**配置，结果带配置指纹；不承诺「未保存草稿也能试」 |

## 3. 非目标

- 不做发送前人工确认（草稿 → 确认 → 发送）；AI 仍是生成后经安全闸门外发。
- 不做配置的全量镜像：不在抽屉里复制一套三层 JSON 编辑器。
- 不把 `AgentTakeoverHistory`（整页接管历史回放）搬进抽屉；两者粒度不同，抽屉只做会话内诊断。
- 不改 `ReplyResult.Source` 的字面量取值（`AutoPriceQuote` 绑定依赖 `res.Source == "AI"`），只在落库边界做映射。
- 不做买家侧的 AI 声明或合规标识；买家看到的仍是卖家本人的普通消息。
- 不做多渠道（QQ / 企微）客服通道。
- 不做试跑结果入库成回归样本；一期只提供「复制本次输入输出」。
- 不做逐字流式输出。
- 不改滑块验证码冻结项（七个受保护文件）。

## 4. 总体架构与复用边界

| 能力 | 落点 | 权威数据 | 是否改引擎 |
|---|---|---|---|
| 消息标记 | 传输层：`chat_messages` 新增 `source` | `ReplyResult.Source` | 否（只在落库边界映射） |
| 诊断 | 只读查询 + 一个新 HTTP 接口 | 两张归因表 + `chat_sessions.role_source` | 否 |
| 会话级暂停 | 准入层：`canAutoReply` 新增末位闸门 | `chat_sessions.ai_paused_until` | 是（唯一动引擎的项） |
| 配置 | `features/settings` 现有组件 | 现有三层 JSON 配置 | 否 |
| 试跑 | 评测链路 | `engine.ApplyReplyGuardsForEval` + `reconstructLiveFacts` | 否 |

前端注入关系（这是架构上的硬约束，不是风格选择）：

```text
AuthenticatedShell          ← 唯一允许 React.lazy 与跨 feature 装配的位置
  ├─ 渲染 Chat（features/chat）
  └─ 同时以 props 注入 CustomerAgentDrawer（features/settings 的组件）
         │
         └─ Chat 只把它当作不透明 ReactNode 渲染，不知道其实现
```

依据：`frontend/featureArchitecture.test.ts` 的「feature 源文件不得导入另一个 feature 的实现」按**路径**判定，没有「公开入口豁免」；「动态 import 仅限路由级页面加载」且只允许 `AuthenticatedShell.tsx` 一处。

现有先例：`features/ops-agent/pages/OpsAgent.tsx` 的 `QQCommandChannel` prop，注释写明「应用壳按需注入的旧 QQ 会话与入站配置组件，保持路由级动态导入边界」。

关键取舍：

- 不把抽屉写成 chat feature 的内部组件再 import settings —— 门禁必挂，且会把整个配置 UI 拉进 chat 分片。
- 懒加载点必须留在壳里，否则 chat 入口分片会一次性吃下配置 UI，触碰 `bundleBoundary.test.ts` 的 100KiB 上限。
- 诊断与配置分页共存但不互相阻塞：三页各自独立加载、独立失败。

## 5. 数据模型

新增两条迁移，SQLite 与 PostgreSQL 编号与最终 schema 保持一致。最新已用编号为 `00071`。

### 5.1 `00072_chat_message_source.sql`（P1）

```text
chat_messages
  + source TEXT NOT NULL DEFAULT 'unknown'
    CHECK-style 约束不引入：取值由应用层枚举，见 §6.1
  INDEX 不新增：现有 idx_chat_messages_conversation 已覆盖读取路径
```

存量行全部为 `unknown`，不可回填（历史回复已无法判定来源）。前端把 `unknown` 当「未标注」，不渲染徽标。

### 5.2 `00073_chat_session_ai_pause.sql`（P2）

```text
chat_sessions
  + ai_paused_until INTEGER NOT NULL DEFAULT 0   -- 0=未暂停；-1=一直暂停；正数=暂停到该 Unix 秒
  + ai_pause_reason  TEXT    NOT NULL DEFAULT ''  -- 人读说明，如「运营在本会话手动暂停」
```

`ai_paused_until` 的三值语义必须显式约定，不能用「远期时间戳」冒充「一直暂停」——远期值会在若干年后自然失效，且无法区分「恰好暂停到 2099 年」与「无限期」。闸门判定因此写成：

```text
paused = ai_paused_until == -1 || (ai_paused_until > 0 && ai_paused_until > now)
```

放在 `chat_sessions` 而不新建表的理由：读路径上每条入站消息都要判这个状态，而 `canAutoReply` 已经查过 `ChatSessionRole`，复用同一次查询即可，零额外往返。`chat_sessions` 已有 `account_role` / `role_source` 等运行态列（迁移 00041 / 00044 / 00047），加控制列与本表职责一致。

跨方言注意：布尔语义的列在两方言下必须是能存整数的类型；本设计两列都是 `INTEGER`，Go 侧直接读写整数，不引入 `boolToInt`。

## 6. 后端运行链路

### 6.1 来源标记传播

引擎取值到持久化取值的映射（唯一映射点，放在 `internal/chat` 或 `internal/db` 的边界函数里，用表驱动测试覆盖）：

| `ReplyResult.Source` | `chat_messages.source` |
|---|---|
| `API` | `api` |
| `关键词` | `keyword` |
| `PLUGIN` | `plugin` |
| `AI` | `ai` |
| `默认` | `default` |
| 人工发送（UI 输入、快捷回复、商品卡片） | `manual` |
| 无法判定来源（缺 context、历史存量行） | `unknown` |

现存的写入链路（已核实）：

```text
engine.ReplyService.Handle(res.Source)
  → MessageSender.SendText(ctx, chatID, toUserID, text)
  → outgoingMessageCoordinator.sendText
  → observer.HandleOutgoingChatMessage(engine.OutgoingChatMessage{...})
  → adapter.HandleOutgoingChatMessage
  → chat.Service.RecordOutgoingMessageSent(ctx, session, key, messageType, content, observedAt...)
  → db.ChatMessage{...} → SaveMessage
```

改造点：

1. `engine.OutgoingChatMessage` 增加 `Source string` 字段（现为 `AccountID / ChatID / BuyerID / Text / RequestID / MessageKey / MessageType / Content / ObservedAt`）。
2. 来源经 **context value** 从 `ReplyService.Handle` 传到 `outgoingMessageCoordinator.sendText`。
   - 不扩大 `MessageSender.SendText` 契约：该接口同时被 `internal/automation` 的窄能力实现引用，加参数会波及无关调用方；仓库已有「不扩大 `automation.MessageSender` 契约」的既有约束。
3. `chat.Service.RecordOutgoingMessageSent` 增加显式 `source` 参数。调用点只有两处：
   - `RecordOutgoingSent`（兼容封装）传 `manual`
   - `adapter.HandleOutgoingChatMessage` 传 `message.Source`
4. `chat.Service.CreateOutgoingMedia` 创建本地待发送消息时必须写 `manual`。
   - 原因：人工发送先写 `sending` 行，随后旁路只调 `SetOutgoingStatus("sent")`，**不会回写 source**；漏这一步会让所有人工消息停在 `unknown`。
5. `db.ChatMessage` 增加 `Source` 字段，`SaveMessage` 与所有读取消息的查询同步带上该列。

失败语义：

- context 里没有来源 → 落 `unknown`，**不猜 `manual`**。猜错会让 AI 回复伪装成人工回复，比不标注更糟。
- 需要一个测试断言「AI 路径落 `ai`、人工路径落 `manual`、两者都不落 `unknown`」，防止 context 传递漏改静默退化。

### 6.2 诊断查询

新增两个仓储方法，均按 `cookies.user_id` 过滤归属，不返回任何凭证字段：

```text
ListAIDecisions(ctx, userID, cookieID, chatID, limit)   -- ai_decision_log 最近 N 条
ListAIGenerations(ctx, userID, cookieID, chatID, limit) -- ai_generation_log 最近 N 条
```

`answer_source` / `guarded` / `guard_reason` / `grounding_source` / `model` / `latency_ms` / `reply_preview` 全部回传；`message_hash` 与 `message_preview` 也回传，用于把决策行对到具体买家消息。

**三态判定**（诊断页必须显式区分，不能含糊成「系统不知道」）：

| 现象 | 依据 | 文案与动作 |
|---|---|---|
| 有记录被拦 | `ai_decision_log.reason` 有值 | 翻成 §6.2 原因表，给动作链接 |
| 有痕迹无决策 | `chat_sessions.role_source = 'platform_unresolved'` | 「商品不在本地库，已尝试回补」→ 去商品同步 |
| 完全无记录 | 会话商品为空（`chat_sessions.item_id = ''`） | 「会话未关联商品，AI 在准入层即被跳过，不产生决策记录」→ 去关联商品 |

原因码到人话的映射（取值来自 `internal/engine/ai_reason.go`，单一权威源，禁止另写字面量）：

| reason | 运营看到的结论 | 下一步动作 |
|---|---|---|
| `taken` | 已接管 | — |
| `no-intent` | 买家问了，但意图不在白名单 | 去补 intents |
| `negative` | 命中全局负向词，合规拦截 | 看负向词表 |
| `extra-negative` | 命中商品级负向词 | 看商品负向词 |
| `item-sync-requested` | 商品不在本地库，已发起回补 | 去商品同步 |
| `item-sync-failed` | 回补失败或超时，进入负缓存 | 去商品同步 |
| `master-off` | 全局总闸关闭 | 去开总闸 |
| `account-off` | 该账号单独关闭 | 去开账号开关 |

硬边界：`ai_decision_log` 与 `ai_generation_log` 都被 `internal/db/retention.go` 按 30 天清理。诊断页固定展示「仅展示近 30 天」，**不能**把「查不到」表述成「没有发生」。长期唯一留存是 `ai_conversations`（`role='assistant'`），它同时是接管轮次的既有事实源。

### 6.3 会话级暂停闸门

闸门位置：`messageDispatcher.canAutoReply` 的末位，即商品归属与卖家角色都通过之后。

```text
if session.AIPausedUntil > now          → 不接管（人读原因：本会话被人工暂停）
if session.AIPausedUntil == 0           → 沿用现有判定
```

语义边界必须在界面写清：

- 暂停只停**自动回复**；消息照常落库、照常实时推送、照常计未读。
- 暂停是会话级，不影响同账号其他买家；账号级开关与全局总闸仍独立生效。

默认时长与恢复：

- 默认 2 小时自动恢复，可选「一直暂停」（写入 `ai_paused_until` 的远期值）。
  - 依据：太短则运营刚接管就到期；太长会让人忘记恢复、买家被晾一整天。2 小时约等于一个工作时段。
- 暂停中的会话必须在**会话列表项**上有可见标记（复用 `ChatSession` 模型新增字段渲染），否则运营关掉某个买家后没有任何提示。

不写 `ai_decision_log`：诊断页直接读 `chat_sessions.ai_paused_until` 解释「这个会话被人为暂停」，比翻日志可靠，也不受 30 天保留影响。

失败语义：`ChatSessionRole` 读取失败已返回 false（现行 fail-closed），暂停列读失败随之走同一分支，不额外放宽。

### 6.4 试跑（模拟器）

输入：

- 必填：账号、商品。`canAutoReply` 第一关就是 `ItemID` 为空直接 false，不选商品只能得到「不会接管」。
- 默认从当前会话 fork：预填该会话最近若干轮对话与已关联商品，允许清空重来。
- 问题可多轮手输。

执行：

- 走评测链路 `engine.ApplyReplyGuardsForEval` + `reconstructLiveFacts`，这是「生成但不投递」的唯一入口。
- **禁止**走 `engine.ReplyService.Handle`：那条链会真发消息。
- 全程只读：不写 `ai_decision_log` / `ai_generation_log` / `ai_conversations` / `chat_messages`。
  - 原因：这两张归因表是线上行为度量的唯一来源（接管率、`no-intent` 占比、`grounding_source` 分布），沙箱结果写进去会直接污染统计口径。

输出四段：

1. 决策链：G1 归属 / G2 账号开关 / G3 意图 / G4 密钥，逐条给通过或否决与原因码。
2. 生成结果：回复原文。
3. 守卫改写：是否被替换、`guard_reason`。
4. 依据与成本：`grounding_source`、模型名、耗时。

必须显式声明的「没跑的部分」：防抖、发送限流闸门、报价绑定、真实投递、回显确认。不写清这几条，试跑结论会被当成线上行为。

配置口径：一期只用已保存配置，结果附配置指纹（沿用 `ai_decision_log.config_fingerprint` 的概念）。「未保存草稿也能试」需要引擎接受内存注入配置，成本不确定，不在一期承诺。

成本约束：每次试跑消耗真实模型调用。接口需限制单次最多轮数与每分钟调用次数。

## 7. API 契约

先改 `api/openapi.yaml`，再 `npm run api:generate --prefix frontend`，最后 `make api-check`。生成类型只读，前端特性适配器转成 UI 模型。

| 方法与路径 | 用途 | 鉴权 |
|---|---|---|
| `GET /api/v1/chat/ai-diagnosis?account_id=&chat_id=&limit=` | 诊断三态 + 决策/生成记录；`limit` 默认 50、上限 200 | 账号归属 |
| `PUT /api/v1/chat/ai-control` | 会话级暂停 / 恢复 | 账号归属 |
| `POST /api/v1/agent/support/simulate` | 试跑一轮 | 管理员 |

`PUT /api/v1/chat/ai-control` 的请求体语义：

| 字段 | 取值 | 含义 |
|---|---|---|
| `paused` | `true` | 暂停；`duration_minutes` 生效 |
| `paused` | `false` | 恢复；同时清空 `ai_pause_reason` |
| `duration_minutes` | 缺省或 `120` | 默认 2 小时后自动恢复 |
| `duration_minutes` | `0` | 一直暂停（写 `-1`） |
| `duration_minutes` | `> 0` | 暂停到 `now + N 分钟` |

`ChatSession` 响应 DTO 增加 `ai_paused_until`（整数，三值语义同 §5.2），供聊天列表渲染暂停标记与抽屉初始化。`ChatMessage` 响应 DTO 增加 `source`，缺失时前端按 `unknown` 处理。

约束：

- 新请求与响应使用具名 DTO，禁止匿名结构体与 map 契约。
- 失败使用统一错误信封与正确状态码；禁止 HTTP 200 搭配 `success:false`。
- 不新增 `detail` / `msg` / `error` 别名。
- `chat_messages` 响应 DTO 增加 `source` 字段，属兼容性扩展；前端把缺失值当 `unknown`。
## 8. 前端设计

### 8.1 抽屉

- 容器：右侧全高，宽 480–560px；`< 1024px` 退化为 `fixed inset-y-0 right-0 w-full`。
- 三页签：诊断 / 配置 / 试跑。三页独立加载、独立失败；一页接口挂了不阻塞另两页。
- 入口：聊天页头部操作区一个机器人图标按钮，`aria-label="客服 Agent"`，带状态点（接管中 / 已暂停 / 未启用）。
- 抽屉内容由壳注入并 `React.lazy` 加载（见 §4）。

### 8.2 消息标记

- 内联徽标：AI 消息气泡使用独立底色 + 作者位「AI」胶囊 + 机器人头像；人工消息保持现有出站样式不变。
- 语义色只在 `shared/ui/tokens.ts` 定义，调色板类名门禁为「绝对禁止」。AI 气泡需要一个新语义色（建议 `accent` 系），不得直接写 `blue-*` / `purple-*`。
- `source === 'unknown'` 不渲染徽标。
- `source` 在 `sending` / `failed` 状态同样保留，便于失败重试后标记不乱。
- 回合级收敛（可选）：连续多条 AI 消息只标第一条。一期实现，因为它明显降低长对话噪音。

### 8.3 诊断页

- 顶部结论卡：三态之一 + 一句话结论 + 下一步动作链接。
- 中部：本会话 AI 开关（暂停 / 恢复，显示到期时间或「一直暂停」）。
- 下部：最近 N 轮决策与生成记录，可折叠展开 `guard_reason` 与 `grounding_source`。
- 固定脚注：「仅展示近 30 天」，并说明准入层拒绝不产生决策记录。

### 8.4 试跑页

- 顶部：继承自哪个会话、当前商品、配置指纹。
- 中部：迷你对话流，每条 AI 回复下方挂决策链。
- 底部：输入框 + 「清空重来」+ 明确的「不会发送」标识。
- 结果区常驻「没跑的部分」提示（防抖 / 限流 / 报价绑定 / 投递 / 回显）。

## 9. 安全与权限

- 诊断与暂停：按 `cookies.user_id` 做归属校验，非所有者一律 403。不读取、不解密任何凭证字段。
- 配置页与试跑：仅管理员，与 `/app/customer-agent`（`adminOnlyRoutes`）一致。
  - 依据：配置改动影响所有账号的 AI 行为；试跑消耗真实模型额度。本条为本设计新定，需需求方确认。
- 试跑的请求与响应禁止出现 API Key、Base URL 明文；只允许出现模型名与收敛后的地址。
- 诊断响应只回 `message_preview` / `reply_preview` 的既有截断内容，不回完整提示词（`ai_generation_log` 本来就只存 `prompt_hash`）。

## 10. 验证与门禁

```bash
make check                                              # fmt/架构/契约/vet/lint/单测/注释
go test -count=1 -covermode=set -coverprofile=/tmp/cover-core.out \
  ./internal/automation ./internal/engine ./internal/adapter ./internal/db ./internal/xianyu/ws
npm --prefix frontend run test:coverage
npm run api:generate --prefix frontend && make api-check
go run ./tools/commentlint -mode check -root .
npm --prefix frontend run comments:check
```

必须覆盖的测试：

- 来源映射表驱动测试（五值 + `manual` + `unknown`）。
- 「AI 路径落 `ai`、人工路径落 `manual`、都不落 `unknown`」的端到端断言。
- `chat_messages.source` 与 `chat_sessions.ai_paused_until` 的读回测试，走 `TestMultiDB_*`，**断言读回的取值**而不只是「无错误」（踩过的坑）。
- `canAutoReply` 暂停分支：暂停中不回、到期自动恢复、手动恢复、不影响同账号其他会话。
- 前端：三页签切换、诊断三态渲染、`unknown` 不渲染徽标、窄屏退化、试跑「不会发送」提示常驻。
- `featureArchitecture.test.ts` 必须绿（只有走壳注入才绿）。
- `bundleBoundary.test.ts` 分片预算重算：配置 UI 经懒加载进入独立分片，chat 入口分片不得突破 100KiB。

## 11. 实施分期

每期一条提交，各自可编译、可验证。

| 期 | 内容 | 依赖 | 为什么这个顺序 |
|---|---|---|---|
| P1 | `00072` 迁移 + 来源传播 + 内联徽标 + 诊断页（只读） | 无 | 零风险，直接解决「看不到 AI 在干嘛」，可先上 |
| P2 | `00073` 迁移 + 会话级暂停闸门 + 会话列表暂停标记 | P1 | 唯一动核心准入链的项，需单独提交并跑核心链路覆盖率至 100% |
| P3 | 配置页宿主迁移（壳注入 + 懒加载 + 分片预算） | P1 | 分片预算风险，独立评估；与 P2 无耦合 |
| P4 | 试跑沙箱 | P1、P3（复用抽屉容器） | 依赖最多，放最后 |

## 12. 风险

| 风险 | 影响 | 缓解 |
|---|---|---|
| 漏设 context 来源 | AI 回复落 `unknown`，标记静默失效 | 专项测试断言三种来源各落各值 |
| `CreateOutgoingMedia` 未写 `manual` | 人工消息全变 `unknown` | 同上测试覆盖人工路径 |
| 配置 UI 撑爆 chat 分片 | 入口分片突破 100KiB 门禁 | 懒加载点留在壳；P3 单独重算预算 |
| 会话级暂停被遗忘 | 单个买家长期无人应答 | 默认 2h 自动恢复 + 会话列表可见标记 |
| 试跑污染统计 | 接管率与 `no-intent` 占比失真 | 全程只读；接口层禁止写归因表 |
| 30 天保留被误读 | 运营以为「从没发生过」 | 诊断页固定标注保留窗口，且区分三态 |
| 试跑结论被当线上行为 | 误判配置正确 | 常驻「没跑的部分」提示 |

## 13. 规格自审记录

- 占位符扫描：无 TBD / TODO。
- 内部一致性：§2 决策与 §6.3 / §6.4 / §8 实现一致；§8.2 的 `accent` 语义色要求与仓库调色板门禁一致。
- 范围检查：四个能力可分别独立交付（P1–P4），单期均可单独评审。
- 歧义检查（首轮修完后）：补了三处原本含糊的地方——来源映射表把「人工 / 未知」拆成两行；暂停语义改用 `0 / -1 / 正数` 三值而不是「远期时间戳」；`ai-control` 请求体的 `duration_minutes` 取值与 `0` 的含义写成表。明确点还包括「暂停只停自动回复」「`unknown` 不猜 `manual`」「试跑不走 `ReplyService.Handle`」「诊断只覆盖近 30 天」。
- 未决事项：§9 中「配置页与试跑限管理员」为本设计新定，需需求方确认。
