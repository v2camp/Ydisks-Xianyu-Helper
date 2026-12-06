# 运营 Agent 后台对话 · Plan 3：共享聊天套件与运营页

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 把运营 Agent 页面从系统设置迁移为独立的管理员页面：左侧按日期线程、右侧消息流与输入框，复用在线聊天的布局与气泡组件；展示排队中的确认卡片、免授权开关与通道状态；通过统一 `/api/v1/events` WebSocket 同时接收聊天与运营事件；旧 QQ 命令会话以折叠区保留。

**Architecture:** 新增 `frontend/shared/realtime` 单连接事件总线，聊天标题通知与运营页共同订阅；新增 `frontend/shared/chat` 的 `ChatShell` / `MessageBubble` / `Composer`，聊天页与运营页共用；新增 `frontend/app/features/ops-agent` 数据层与页面；旧 QQ 会话面板与配置从 `features/settings` 迁入运营 feature，避免跨 feature 引用。

**Tech Stack:** React 19、Vite、TypeScript、Vitest、Testing Library、Tailwind、`openapi-fetch` 生成客户端。

---

## 前置约定

- 工作目录：`/Users/wanghui/Code/Ydisks-Xianyu-Helper/.worktree/ops-agent-chat`。
- 前端依赖不在 worktree 内；执行前端命令前先软链主工作区依赖：

```bash
ln -sfn /Users/wanghui/Code/Ydisks-Xianyu-Helper/frontend/node_modules frontend/node_modules
```

- Plan 2C 已新增 `/api/v1/agent/ops/pending-actions/{id}/confirm|cancel` 与 `/api/v1/agent/ops/threads/{id}/pending-actions`；Task 3 必须先重新生成前端类型。
- 运营页管理员专用：后端路由已 `RequireAdmin`，前端路由与侧边栏也必须只对管理员展示。
- 统一 WS 帧类型：
  - 聊天：`message.created` / `message.updated`，带 `message` 与可选 `session`。
  - 运营：`ops.message`、`ops.agent_status`、`ops.pending_action`，带 `thread_id`。
  - 握手：`ready`。
- 历史线程只读；发送始终进入今日线程。
- 所有新增 React 状态值、setter、ref、Hook 与组件 Props 必须有中文注释。

## 文件结构

```text
frontend/shared/realtime/userEvents.ts                 单连接事件总线与连接 Hook
frontend/shared/realtime/userEvents.test.tsx
frontend/shared/chat/ChatShell.tsx                     两栏聊天布局
frontend/shared/chat/ChatShell.test.tsx
frontend/shared/chat/MessageBubble.tsx                 通用消息气泡
frontend/shared/chat/MessageBubble.test.tsx
frontend/shared/chat/Composer.tsx                      通用输入框
frontend/shared/chat/Composer.test.tsx
frontend/shared/chat/useAutoScroll.ts                  自动滚动 Hook
frontend/shared/chat/useAutoScroll.test.tsx

frontend/app/features/chat/titleNotification.ts        改用共享连接
frontend/app/features/chat/titleNotification.test.tsx
frontend/app/features/chat/pages/Chat.tsx              改用 ChatShell / MessageBubble

frontend/app/features/ops-agent/models.ts              运营 UI 模型
frontend/app/features/ops-agent/api.ts                 运营 HTTP 适配
frontend/app/features/ops-agent/hooks.ts               线程/消息/动作/免授权 Hook
frontend/app/features/ops-agent/hooks.test.tsx
frontend/app/features/ops-agent/state.ts               纯函数合并与日期判断
frontend/app/features/ops-agent/state.test.ts
frontend/app/features/ops-agent/components/ThreadDateList.tsx
frontend/app/features/ops-agent/components/OpsMessageList.tsx
frontend/app/features/ops-agent/components/PendingActionCard.tsx
frontend/app/features/ops-agent/components/AutoApproveToggle.tsx
frontend/app/features/ops-agent/components/ChannelSelector.tsx
frontend/app/features/ops-agent/pages/OpsAgent.tsx
frontend/app/features/ops-agent/pages/OpsAgent.test.tsx

frontend/app/features/ops-agent/qq/api.ts              从 settings 迁入的 QQ 会话 API
frontend/app/features/ops-agent/qq/models.ts
frontend/app/features/ops-agent/qq/hooks.ts
frontend/app/features/ops-agent/components/QQConversationPanel.tsx
frontend/app/features/ops-agent/components/QQConversationPanel.test.tsx

frontend/app/shell/AuthenticatedShell.tsx              迁移懒加载路径与管理员门禁
frontend/app/shell/AuthenticatedShell.test.tsx
frontend/app/router/pageEntries.ts                     页面入口改为 ops-agent
frontend/shared/ui/Sidebar.tsx                         运营入口移入管理员分组
frontend/shared/ui/Sidebar.test.tsx

frontend/shared/api-contract/generated/schema.ts       api:generate 产物
internal/webui/static/*                                vite build 产物
docs/SDD.md                                            登记 Plan 3
```

---

### Task 1: 统一实时事件总线

**Files:**
- Create: `frontend/shared/realtime/userEvents.ts`
- Test: `frontend/shared/realtime/userEvents.test.tsx`
- Modify: `frontend/app/features/chat/titleNotification.ts`
- Modify: `frontend/app/features/chat/titleNotification.test.tsx`

- [x] **Step 1: 写失败测试**

`userEvents.test.tsx` 覆盖：

1. `useUserEventConnection` 挂载后创建 `/api/v1/events` WebSocket；卸载后关闭；断开后退避重连。
2. 收到合法 JSON 帧时向 `subscribeUserEvents` 订阅者广播；损坏帧被忽略。
3. `subscribeUserConnectionState` 在连接状态变化时收到 `connecting/online/offline`。
4. 关闭码 `1008` 且 reason `session_invalid` 时派发 `auth:logout`。
5. `useUserEventsByPrefix(['ops.'])` 只收到运营帧，不收到 `message.created`。

`titleNotification.test.tsx` 更新：

- WebSocket URL 断言改为 `/\/api\/v1\/events$/`。
- 服务端帧改为 `{ "type": "message.created", "message": incomingMessageFixture }`。
- 新增：`{ "type": "ops.message", "message": {...} }` 不触发标题提醒与 `publishChatLiveMessage`。

- [x] **Step 2: 运行测试确认失败**

```bash
npm --prefix frontend run test -- shared/realtime/userEvents.test.tsx app/features/chat/titleNotification.test.tsx
```

Expected: FAIL，模块或导出不存在。

- [x] **Step 3: 实现**

`frontend/shared/realtime/userEvents.ts`：

```ts
import { useEffect,useRef } from 'react';

/** UserEventConnectionState 是统一事件连接的可展示状态。 */
export type UserEventConnectionState = 'connecting' | 'online' | 'offline';

/** UserEventFrame 是服务端统一事件流的最小帧；type 决定业务分发。 */
export interface UserEventFrame {
  /** type 是帧类型，例如 message.created、ops.message 或 ready。 */
  type: string;
  /** 其余字段由各业务订阅方按帧类型解释。 */
  [key: string]: unknown;
}

/** UserEventListener 是业务订阅方的帧接收回调。 */
export type UserEventListener = (frame: UserEventFrame) => void;

/** UserEventConnectionListener 是连接状态订阅回调。 */
export type UserEventConnectionListener = (state: UserEventConnectionState) => void;

// listeners 保存已挂载业务页面的事件订阅者。
const listeners = new Set<UserEventListener>();
// connectionListeners 保存连接状态订阅者。
const connectionListeners = new Set<UserEventConnectionListener>();
// currentConnectionState 保存最近一次连接状态，供晚订阅页面立即回放。
let currentConnectionState: UserEventConnectionState = 'connecting';

/** subscribeUserEvents 注册帧监听并返回幂等取消函数。 */
export const subscribeUserEvents = (listener: UserEventListener): (() => void) => {
  listeners.add(listener);
  return () => listeners.delete(listener);
};

/** subscribeUserConnectionState 注册状态监听并立即回放当前状态。 */
export const subscribeUserConnectionState = (listener: UserEventConnectionListener): (() => void) => {
  listener(currentConnectionState);
  connectionListeners.add(listener);
  return () => connectionListeners.delete(listener);
};

/** publishUserEvent 向全部业务订阅者广播一帧。 */
export const publishUserEvent = (frame: UserEventFrame): void => {
  for (const listener of listeners) listener(frame);
};

/** publishUserConnectionState 更新并广播连接状态。 */
export const publishUserConnectionState = (state: UserEventConnectionState): void => {
  currentConnectionState = state;
  for (const listener of connectionListeners) listener(state);
};

/** useUserEventConnection 是统一 WebSocket 的唯一所有者；只能在应用壳调用一次。 */
export const useUserEventConnection = (): void => {
  useEffect(() => {
    // disposed 标记组件是否已卸载；卸载后禁止重连。
    let disposed = false;
    // reconnectTimer 保存退避重连定时器。
    let reconnectTimer = 0;
    // retryCount 保存连续断开次数。
    let retryCount = 0;
    // socket 保存当前连接。
    let socket: WebSocket | null = null;
    const connect = (): void => {
      if (disposed) return;
      publishUserConnectionState('connecting');
      // protocol 根据页面协议选择 ws/wss。
      const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
      socket = new WebSocket(`${protocol}//${window.location.host}/api/v1/events`);
      socket.onopen = () => {
        retryCount = 0;
        publishUserConnectionState('online');
      };
      socket.onmessage = event => {
        try {
          // frame 是解析后的统一事件帧。
          const frame = JSON.parse(event.data) as UserEventFrame;
          if (frame && typeof frame.type === 'string') publishUserEvent(frame);
        } catch {
          // 忽略损坏帧，后续合法帧仍可分发。
        }
      };
      socket.onclose = event => {
        if (disposed) return;
        if (event.code === 1008 && event.reason === 'session_invalid') {
          window.dispatchEvent(new Event('auth:logout'));
          publishUserConnectionState('offline');
          return;
        }
        publishUserConnectionState('offline');
        // delayMs 是最长 15 秒的指数退避。
        const delayMs = Math.min(15_000, 1_000 * 2 ** Math.min(retryCount++, 4));
        reconnectTimer = window.setTimeout(connect, delayMs);
      };
      socket.onerror = () => socket?.close();
    };
    connect();
    return () => {
      disposed = true;
      window.clearTimeout(reconnectTimer);
      socket?.close();
      publishUserConnectionState('offline');
    };
  }, []);
};

/** useUserEventsByPrefix 按帧类型前缀订阅事件；handler 用 ref 保持稳定。 */
export const useUserEventsByPrefix = (prefixes: readonly string[], handler: UserEventListener): void => {
  // handlerRef 保存最新回调，避免前缀数组或内联函数变化导致重复订阅。
  const handlerRef = useRef(handler);
  handlerRef.current = handler;
  // prefixKey 是前缀数组的稳定比较键。
  const prefixKey = prefixes.join('|');
  useEffect(() => {
    return subscribeUserEvents(frame => {
      // matched 表示当前帧类型是否命中任一前缀。
      const matched = prefixes.some(prefix => frame.type.startsWith(prefix));
      if (matched) handlerRef.current(frame);
    });
  }, [prefixKey]);
};
```

`titleNotification.ts` 修改：

- 删除原 `useEffect` 内的 WebSocket 连接代码。
- `useChatTitleNotification` 开头调用 `useUserEventConnection()`。
- 增加两个 effect：
  - 订阅 `subscribeUserConnectionState` 并调用 `publishChatConnectionState`。
  - 订阅 `subscribeUserEvents`：忽略 `frame.type.startsWith('ops.')` 与 `frame.type === 'ready'`；当 `frame.message` 存在时按 `ChatMessage` 处理，调用 `notifyIncomingMessage` 与 `publishChatLiveMessage`。
- 保持 `useChatTitleNotifier` 的标题与红点逻辑不变。

- [x] **Step 4: 运行测试确认通过**

```bash
npm --prefix frontend run test -- shared/realtime/userEvents.test.tsx app/features/chat/titleNotification.test.tsx
```

Expected: PASS。

- [x] **Step 5: 提交**

```bash
git add frontend/shared/realtime frontend/app/features/chat/titleNotification.ts frontend/app/features/chat/titleNotification.test.tsx
git commit -m "feat(webui): 新增统一实时事件总线"
```

---

### Task 2: 共享聊天布局与气泡

**Files:**
- Create: `frontend/shared/chat/ChatShell.tsx`
- Create: `frontend/shared/chat/MessageBubble.tsx`
- Create: `frontend/shared/chat/Composer.tsx`
- Create: `frontend/shared/chat/useAutoScroll.ts`
- Tests: 对应 `*.test.tsx`
- Modify: `frontend/app/features/chat/pages/Chat.tsx`

- [x] **Step 1: 写失败测试**

`ChatShell.test.tsx`：渲染标题、副标题、header actions、tabs、sidebar、children；`loading` 时只渲染加载态。
`MessageBubble.test.tsx`：
- `incoming` 左侧、`outgoing` 右侧、`system` 居中；
- 渲染 author、timestamp、status；
- `bare` 时只渲染 children 与对齐外壳，不套气泡背景。
`Composer.test.tsx`：
- 输入触发 `onChange`；Enter 调用 `onSend`，Shift+Enter 不调用；
- 中文输入法组合态（`isComposing`）不发送；
- 空值或 disabled/sending 时发送按钮禁用；
- toolbar 与 hint 渲染。
`useAutoScroll.test.tsx`：
- 内容变化且用户停留在底部时滚到底部；
- 用户上滚后内容变化不强制滚动；
- `preserveOnPrepend` 在插入更早消息时保持视口位置。

- [x] **Step 2: 运行测试确认失败**

```bash
npm --prefix frontend run test -- shared/chat
```

Expected: FAIL，模块不存在。

- [x] **Step 3: 实现**

`ChatShell`：

```tsx
/** ChatShellProps 描述两栏聊天页面的通用布局。 */
export interface ChatShellProps {
  /** title 是页面主标题。 */
  title: string;
  /** subtitle 是标题下的说明。 */
  subtitle: string;
  /** actions 是右上角操作区。 */
  actions?: React.ReactNode;
  /** tabs 是标题下方的页签区。 */
  tabs?: React.ReactNode;
  /** sidebar 是左侧列表内容。 */
  sidebar: React.ReactNode;
  /** children 是右侧主内容。 */
  children: React.ReactNode;
  /** loading 为真时只展示居中加载态。 */
  loading?: boolean;
  /** sidebarWidthClassName 是两栏网格列宽配置。 */
  sidebarWidthClassName?: string;
}
```

渲染结构与现有 `Chat.tsx` 第 73-118 行保持一致：`h-[calc(100vh-4rem)]`、圆角卡片、`header`、`grid`、`aside`、`main`。加载态使用 `Loader2`。

`MessageBubble`：

```tsx
/** MessageBubbleRole 是消息在会话中的展示方向。 */
export type MessageBubbleRole = 'incoming' | 'outgoing' | 'system';

/** MessageBubbleProps 描述通用消息气泡。 */
export interface MessageBubbleProps {
  /** role 决定左右对齐与配色。 */
  role: MessageBubbleRole;
  /** author 是气泡上方的发送者名称。 */
  author?: string;
  /** avatar 是头像节点。 */
  avatar?: React.ReactNode;
  /** timestamp 是时间节点。 */
  timestamp?: React.ReactNode;
  /** status 是发送状态节点。 */
  status?: React.ReactNode;
  /** children 是气泡内容。 */
  children: React.ReactNode;
  /** bare 为真时不套气泡背景，供图片/视频/卡片自行渲染。 */
  bare?: boolean;
  /** contentClassName 是内容容器的额外样式。 */
  contentClassName?: string;
  /** testId 是测试定位标识。 */
  testId?: string;
}
```

system 分支居中灰底；incoming/outgoing 分支复用现有 Chat 的气泡类名。

`Composer`：

```tsx
/** ComposerProps 描述聊天输入框。 */
export interface ComposerProps {
  /** value 是输入正文。 */
  value: string;
  /** onChange 接收新正文。 */
  onChange: (value: string) => void;
  /** onSend 提交发送。 */
  onSend: () => void;
  /** disabled 禁用整个输入与发送。 */
  disabled?: boolean;
  /** sending 表示发送进行中。 */
  sending?: boolean;
  /** placeholder 是占位文案。 */
  placeholder?: string;
  /** maxLength 是正文字符上限。 */
  maxLength?: number;
  /** rows 是文本域初始行数。 */
  rows?: number;
  /** toolbar 是输入框上方的左侧工具栏。 */
  toolbar?: React.ReactNode;
  /** extraToolbar 是输入框上方的右侧工具栏。 */
  extraToolbar?: React.ReactNode;
  /** hint 是输入框上方的提示区，例如免授权红色横幅。 */
  hint?: React.ReactNode;
  /** onPaste 透传粘贴事件。 */
  onPaste?: (event: React.ClipboardEvent<HTMLTextAreaElement>) => void;
  /** sendLabel 是发送按钮无障碍标签。 */
  sendLabel?: string;
}
```

Enter 发送、Shift+Enter 换行、`event.nativeEvent.isComposing` 跳过。发送按钮样式与现有 Chat 一致。

`useAutoScroll`：

```ts
/** UseAutoScrollResult 是自动滚动 Hook 的引用与动作。 */
export interface UseAutoScrollResult {
  /** ref 是消息滚动容器引用。 */
  ref: React.MutableRefObject<HTMLDivElement | null>;
  /** handleScroll 在滚动时更新是否贴底。 */
  handleScroll: () => void;
  /** scrollToBottom 强制滚到底部。 */
  scrollToBottom: () => void;
  /** preserveOnPrepend 在插入更早消息前保存高度，回调后恢复视口。 */
  preserveOnPrepend: (mutate: () => void) => void;
}

export const useAutoScroll = (/** dependency 是触发贴底判断的消息依赖。 */ dependency: unknown): UseAutoScrollResult => { ... }
```

`Chat.tsx` 改造：
- 外层 `section/header/grid` 替换为 `ChatShell`。
- 文本与系统消息使用 `MessageBubble`；图片/视频/音频/商品卡继续走现有分支并传 `bare`。
- Composer 区域可保持现有 JSX（表情/图片/商品按钮与图片预览逻辑过多），本任务只要求布局与气泡复用；Composer 供运营页使用。

- [x] **Step 4: 运行测试与类型检查**

```bash
npm --prefix frontend run test -- shared/chat app/features/chat
npm --prefix frontend run typecheck
```

Expected: PASS。

- [x] **Step 5: 提交**

```bash
git add frontend/shared/chat frontend/app/features/chat/pages/Chat.tsx
git commit -m "refactor(webui): 抽取共享聊天布局与气泡"
```

---

### Task 3: 运营数据层

**Files:**
- Regenerate: `frontend/shared/api-contract/generated/schema.ts`
- Create: `frontend/app/features/ops-agent/models.ts`
- Create: `frontend/app/features/ops-agent/api.ts`
- Create: `frontend/app/features/ops-agent/state.ts`
- Create: `frontend/app/features/ops-agent/hooks.ts`
- Tests: `state.test.ts`、`hooks.test.tsx`

- [x] **Step 1: 重新生成 API 类型**

```bash
npm --prefix frontend run api:generate
```

Expected: `schema.ts` 增加 `OpsPendingAction` 与三个新 operation；`npm --prefix frontend run api:check` 通过。

- [x] **Step 2: 写失败测试**

`state.test.ts`：
- `mergeThreadMessages` 按 id 去重并升序；
- `upsertPendingAction` 按 id 覆盖；
- `isHistoricalThread(threadDate, today)` 正确判断历史只读；
- `agentStatusLabel` 映射 running/completed/failed。

`hooks.test.tsx`（mock `./api` 与 `../../../shared/realtime/userEvents`）：
- 初始加载线程列表并自动选中今日线程；
- 发送消息成功后追加管理员消息并清空草稿；409 时显示「Agent 正在处理」；
- 收到 `ops.message` 时追加消息，收到 `ops.pending_action` 时更新卡片；
- 历史线程发送被拒绝（不调用 API）；
- 免授权开关加载/保存；
- 确认与取消动作后更新状态；
- 通道列表加载。

- [x] **Step 3: 实现**

`models.ts`：

```ts
/** OpsThreadView 是运营线程的 UI 模型。 */
export interface OpsThreadView {
  /** id 是线程主键。 */
  id: number;
  /** threadDate 是 YYYY-MM-DD 日期。 */
  threadDate: string;
  /** lastMessageAt 是最近消息 Unix 毫秒。 */
  lastMessageAt: number;
  /** lastMessagePreview 是最近消息预览。 */
  lastMessagePreview: string;
}

/** OpsThreadMessageView 是线程消息的 UI 模型。 */
export interface OpsThreadMessageView {
  /** id 是消息主键。 */
  id: number;
  /** threadId 是所属线程。 */
  threadId: number;
  /** actor 是 admin、agent 或 system。 */
  actor: 'admin' | 'agent' | 'system';
  /** content 是纯文本正文。 */
  content: string;
  /** status 是 sent、pending 或 failed。 */
  status: string;
  /** pendingActionId 是关联动作主键；0 表示无。 */
  pendingActionId: number;
  /** createdAt 是 Unix 毫秒。 */
  createdAt: number;
}

/** OpsPendingActionView 是确认卡片的 UI 模型。 */
export interface OpsPendingActionView {
  /** id 是动作主键。 */
  id: number;
  /** threadId 是所属线程。 */
  threadId: number;
  /** toolName 是工具名。 */
  toolName: string;
  /** summary 是参数摘要。 */
  summary: string;
  /** risk 是危险等级。 */
  risk: string;
  /** status 是 pending/confirmed/cancelled/expired/succeeded/failed。 */
  status: string;
  /** resultSummary 是结果摘要。 */
  resultSummary: string;
  /** createdAt 是创建时间。 */
  createdAt: number;
  /** expiresAt 是过期时间。 */
  expiresAt: number;
  /** resolvedAt 是处理时间。 */
  resolvedAt: number;
}

/** OpsChannelView 是通道选择器状态。 */
export interface OpsChannelView {
  /** channel 是通道标识。 */
  channel: string;
  /** label 是展示名称。 */
  label: string;
  /** available 表示当前可用。 */
  available: boolean;
  /** status 是 ready/unconfigured/error。 */
  status: string;
}
```

`api.ts` 使用 `contractClient` + `runContractRequest`：

```ts
export const getOpsThreads = async (limit = 30, options?: RequestControlOptions): Promise<OpsThreadView[]>
export const getOpsThreadMessages = async (threadId: number, beforeId: number | undefined, limit = 50, options?: RequestControlOptions): Promise<{ messages: OpsThreadMessageView[]; hasMore: boolean }>
export const sendOpsThreadMessage = async (content: string, options?: RequestControlOptions): Promise<{ message: OpsThreadMessageView; thread: OpsThreadView }>
export const getOpsChannels = async (options?: RequestControlOptions): Promise<OpsChannelView[]>
export const getOpsPendingActions = async (threadId: number, limit = 50, options?: RequestControlOptions): Promise<OpsPendingActionView[]>
export const confirmOpsPendingAction = async (actionId: number, options?: RequestControlOptions): Promise<OpsPendingActionView>
export const cancelOpsPendingAction = async (actionId: number, options?: RequestControlOptions): Promise<OpsPendingActionView>
export const getOpsAutoApprove = async (options?: RequestControlOptions): Promise<boolean>
export const setOpsAutoApprove = async (enabled: boolean, options?: RequestControlOptions): Promise<void>
```

`getOpsAutoApprove` 读 `/api/v1/settings/user/{key}`，`key = 'ops.auto_approve'`，值 `'true'`/`'1'` 视为开启；`setOpsAutoApprove` PUT 同一路径 `{ value: enabled ? 'true' : 'false' }`。

`state.ts` 纯函数：`mergeThreadMessages`、`upsertPendingAction`、`isHistoricalThread`、`agentStatusLabel`、`parseOpsEventFrame`（把原始帧归一为 `{type, threadId, message?, pendingAction?, status?}`，无效帧返回 null）。

`hooks.ts`：

- `useOpsThreads()`：
  - 状态：threads、selectedThreadID、messages、messagesHasMore、messagesLoading、threadsLoading、error、agentStatus、pendingActions、autoApprove、channels。
  - 初始 effect：并行 `getOpsThreads`、`getOpsChannels`、`getOpsAutoApprove`；线程加载后选中今日线程（按本地日期）或第一条，并加载消息与动作。
  - `selectThread(id)`：加载该线程消息与动作；历史线程只读由页面判断。
  - `loadOlder()`：before_id 分页。
  - `send(content)`：若 `isHistoricalThread` 返回错误；调用 API，成功后把返回消息合并进列表并清空草稿；409 映射为「Agent 正在处理上一条消息」。
  - `confirmAction(id)` / `cancelAction(id)`：调用 API，更新动作与列表；失败显示错误。
  - `toggleAutoApprove(enabled)`：调用 API 后更新状态。
  - 实时：`useUserEventsByPrefix(['ops.'])`；`ops.message` 若属于当前线程则合并；`ops.agent_status` 更新状态；`ops.pending_action` upsert。
  - 所有异步请求带 AbortController 与代次保护，切换线程丢弃旧响应。
- `useOpsAutoApprove` 可拆为独立 Hook，或在 `useOpsThreads` 内返回；计划要求拆成 `useOpsAutoApprove()` 与 `useOpsChannels()` 两个小 Hook，页面组合使用，便于测试。

- [x] **Step 4: 运行测试**

```bash
npm --prefix frontend run test -- app/features/ops-agent
npm --prefix frontend run typecheck
```

Expected: PASS。

- [x] **Step 5: 提交**

```bash
git add frontend/app/features/ops-agent frontend/shared/api-contract/generated/schema.ts
git commit -m "feat(webui): 新增运营 Agent 数据层"
```

---

### Task 4: 运营页与确认卡片

**Files:**
- Create: `frontend/app/features/ops-agent/components/ThreadDateList.tsx`
- Create: `frontend/app/features/ops-agent/components/OpsMessageList.tsx`
- Create: `frontend/app/features/ops-agent/components/PendingActionCard.tsx`
- Create: `frontend/app/features/ops-agent/components/AutoApproveToggle.tsx`
- Create: `frontend/app/features/ops-agent/components/ChannelSelector.tsx`
- Create: `frontend/app/features/ops-agent/pages/OpsAgent.tsx`
- Test: `frontend/app/features/ops-agent/pages/OpsAgent.test.tsx`
- Tests: 组件测试

- [x] **Step 1: 写失败测试**

`OpsAgent.test.tsx`（mock `../hooks` 与 QQ 面板）：
- 渲染今日线程、消息、输入框、通道选择器与免授权开关；
- 选中历史线程时输入框禁用并显示「历史会话只读」；
- Agent 运行中显示「Agent 正在处理」，输入发送禁用；
- 待确认卡片显示风险、摘要、确认/取消；确认调用 `confirmAction`；
- 免授权开启时显示红色常驻提示；开启需二次确认；
- 通道选择器显示 Web 可用、QQ/企微「后续接入」；
- 旧 QQ 会话折叠区存在。

`PendingActionCard.test.tsx`：pending 可操作；succeeded/failed/cancelled/expired 不可操作并显示结果；过期禁用。
`AutoApproveToggle.test.tsx`：关闭→点击开启出现确认；确认后调用 `onChange(true)`；开启时红色提示。
`ThreadDateList.test.tsx`：按日期倒序；选中态；历史标记。
`OpsMessageList.test.tsx`：管理员右、Agent 左、系统居中；`pendingActionId` 命中时渲染卡片；点击「加载更早」。

- [x] **Step 2: 实现**

`OpsAgent.tsx` 结构：

```tsx
<PageShell>
  <PageHeader icon={Radio} title="运营 Agent" subtitle="后台对话即接管：提议 → 确认 → 执行" actions={刷新/免授权开关} />
  <ChatShell
    title="后台对话"
    subtitle="按日期自动切分；历史会话只读"
    actions={<AutoApproveToggle ... />}
    sidebar={<ThreadDateList ... />}
    sidebarWidthClassName="grid-cols-[280px_minmax(0,1fr)]"
  >
    <ChannelSelector channels={channels} />
    {agentStatus === 'running' && <div>Agent 正在处理</div>}
    <OpsMessageList ... />
    <Composer
      value={draft}
      onChange={setDraft}
      onSend={handleSend}
      disabled={historical || agentStatus === 'running'}
      placeholder={historical ? '历史会话只读' : '输入消息，Enter 发送'}
      hint={autoApprove ? <div className="...danger...">免授权已开启：所有风险动作将直接执行并写审计</div> : null}
    />
  </ChatShell>
  <details>
    <summary>QQ 命令通道（现有）</summary>
    <QQConversationPanel credentialsReady={qqReady} />
    {/* QQ 入站命令开关与白名单，沿用原设置区 */}
  </details>
</PageShell>
```

- 历史判断：`isHistoricalThread(selectedThread.threadDate, todayDate())`。
- 待确认卡片：消息列表按 `pendingActionId` 查找动作；动作卡片显示在消息位置；无动作详情时显示普通系统消息。
- 自动滚动：`useAutoScroll(messages.length)`。
- 免授权二次确认：`AutoApproveToggle` 内部状态 `confirming`；开启时渲染确认行，确认后调用 `onChange(true)`。
- 通道选择器：`channels` 非空；Web 禁用展示；非 Web 显示 status 与「后续接入」。
- 旧 QQ 配置：从原 `settings/pages/OpsAgent.tsx` 迁移开关与白名单逻辑，使用 `useUserIntegrations` 与 `isQQConnectorReady`（`shared/api-contract/settings`）。

- [x] **Step 3: 运行测试**

```bash
npm --prefix frontend run test -- app/features/ops-agent
npm --prefix frontend run typecheck
```

Expected: PASS。

- [x] **Step 4: 提交**

```bash
git add frontend/app/features/ops-agent
git commit -m "feat(webui): 新增运营 Agent 后台对话页"
```

---

### Task 5: 迁移旧 QQ 面板与路由收口

**Files:**
- Move: `frontend/app/features/settings/components/OpsConversationPanel.tsx` → `frontend/app/features/ops-agent/components/QQConversationPanel.tsx`
- Move: `frontend/app/features/settings/components/OpsConversationPanel.test.tsx` → `frontend/app/features/ops-agent/components/QQConversationPanel.test.tsx`
- Move: `frontend/app/features/settings/opsHooks.ts` → `frontend/app/features/ops-agent/qq/hooks.ts`
- Move: `frontend/app/features/settings/opsHooks.test.tsx` → `frontend/app/features/ops-agent/qq/hooks.test.tsx`
- Create: `frontend/app/features/ops-agent/qq/api.ts`、`models.ts`
- Delete: `frontend/app/features/settings/pages/OpsAgent.tsx`、`OpsAgent.test.tsx`
- Modify: `frontend/app/features/settings/api.ts`、`models.ts`（移除旧运营会话 API/模型）
- Modify: `frontend/app/shell/AuthenticatedShell.tsx`、`AuthenticatedShell.test.tsx`
- Modify: `frontend/app/router/pageEntries.ts`
- Modify: `frontend/shared/ui/Sidebar.tsx`、`Sidebar.test.tsx`
- Modify: `frontend/app/router/AppRouter.tsx`（adminOnlyRoutes 增加 `ops-agent`）

- [x] **Step 1: 迁移旧 QQ 代码**

- 把 `OpsConversationPanel` 的 import 改为新 feature 内部 `../qq/hooks`、`../qq/models`，组件名可保留 `OpsConversationPanel` 或改 `QQConversationPanel`；测试同步。
- 把 `settings/api.ts` 的 `getOpsConversations`、`getOpsMessages`、`sendOpsMessage` 与 `toOpsConversation`/`toOpsMessage` 迁入 `ops-agent/qq/api.ts`；`settings/models.ts` 的 `OpsConversation`、`OpsMessage`、`OpsConversationPage`、`OpsMessagePage`、`OpsSendMessageResult` 迁入 `ops-agent/qq/models.ts`。
- 删除 settings 中旧运营 API/模型与 `opsHooks`。
- 运营页的 QQ 配置区使用 `useUserIntegrations` 与 `isQQConnectorReady`，不再依赖 settings feature。

- [x] **Step 2: 路由与权限**

- `AuthenticatedShell.tsx` 的懒加载路径改为 `../features/ops-agent/pages/OpsAgent`。
- `case 'ops-agent': return isAdmin ? <OpsAgent onNavigate={onNavigate} /> : <Dashboard />;`
- `AppRouter.tsx` 的 `adminOnlyRoutes` 增加 `'ops-agent'`。
- `pageEntries.ts` 的 `pageEntryFiles` 把 `'app/features/settings/pages/OpsAgent.tsx'` 改为 `'app/features/ops-agent/pages/OpsAgent.tsx'`；`lazyPageNames` 保持 `OpsAgent`。
- `Sidebar.tsx` 把 `{ id: 'ops-agent', ... }` 从公共菜单移到 `isAdmin` 分组。

- [x] **Step 3: 更新测试**

- `AuthenticatedShell.test.tsx` mock 路径改为 `../features/ops-agent/pages/OpsAgent`。
- 「非管理员访问运营 Agent 页」改为期望 Dashboard，而不是运营页。
- `Sidebar.test.tsx` 增加/更新：管理员可见运营 Agent，普通用户不可见。
- 删除 `settings/pages/OpsAgent.test.tsx`，新增 `ops-agent/pages/OpsAgent.test.tsx`（Task 4 已建）。
- 检查所有旧路径引用：

```bash
grep -rn "features/settings/pages/OpsAgent\|settings/components/OpsConversationPanel\|settings/opsHooks" frontend || true
```

Expected: 无输出。

- [x] **Step 4: 运行测试**

```bash
npm --prefix frontend run test -- app/shell app/router shared/ui/Sidebar.test.tsx app/features/ops-agent app/features/settings
npm --prefix frontend run typecheck
npm --prefix frontend run comments:check
```

Expected: PASS。

- [x] **Step 5: 提交**

```bash
git add frontend/app frontend/shared/ui/Sidebar.tsx frontend/shared/ui/Sidebar.test.tsx
git commit -m "refactor(webui): 运营页迁出设置并复用聊天框架"
```

---

### Task 6: 前端门禁、构建产物与 SDD

**Files:**
- Regenerate: `frontend/shared/api-contract/generated/schema.ts`（若 Task 3 后契约未变则无 diff）
- Build: `internal/webui/static/*`
- Modify: `docs/SDD.md`
- Update checkboxes in this plan file

- [x] **Step 1: 运行完整前端门禁**

```bash
npm --prefix frontend run typecheck
npm --prefix frontend run test
npm --prefix frontend run comments:check
npm --prefix frontend run build
```

Expected: 全部通过；`build` 更新 `internal/webui/static`。

- [x] **Step 2: 运行 Go 侧受影响门禁**

```bash
go build ./...
go test ./internal/server -run 'TestOps|TestOpenAPIRoutesMatchRouter' -count=1
go run ./tools/architecturecheck
```

Expected: PASS。

- [x] **Step 3: 删除临时依赖软链**

```bash
rm -f frontend/node_modules
```

- [x] **Step 4: SDD 与计划状态**

在 `docs/SDD.md` 的 Plan 2C 行之后增加：

```markdown
| `docs/superpowers/plans/2026-12-06-ops-agent-chat-frontend-plan.md` | 运营 Agent Plan 3：共享聊天套件与运营页 | 方案态（工作树 `feat/ops-agent-chat` 执行完成，未合并） |
```

把本文件全部 `- [ ]` 改为 `- [x]`。

- [x] **Step 5: 提交**

```bash
git add frontend internal/webui/static docs/SDD.md docs/superpowers/plans/2026-12-06-ops-agent-chat-frontend-plan.md
git commit -m "feat(webui): 完成运营 Agent 后台对话页与构建产物"
```

---

## 验证清单

- [x] `npm --prefix frontend run typecheck`
- [x] `npm --prefix frontend run test`
- [x] `npm --prefix frontend run comments:check`
- [x] `npm --prefix frontend run build`
- [x] `go build ./...`
- [x] `go test ./internal/server -run 'TestOps|TestOpenAPIRoutesMatchRouter' -count=1`
- [x] `go run ./tools/architecturecheck`

## 不变量

- 运营页只对管理员可见；普通用户地址栏直达回退仪表盘。
- `features/ops-agent` 不引用 `features/settings` 或 `features/chat` 的内部文件；共享能力只从 `shared/*` 引用。
- 历史线程只读；发送始终进入今日线程。
- 免授权开关默认关闭；开启需二次确认；开启期间红色提示常驻。
- 确认卡片只在 `pending` 且未过期时可操作；确认/取消后以服务端返回状态为准。
- 实时事件只由一个 `/api/v1/events` 连接推送；聊天与运营按帧类型前缀分发。
- 旧 QQ 命令会话与配置保留在折叠区，不阻塞新后台对话。
