import { toOpsPendingActionView, toOpsThreadMessageView, toOpsToolStepView } from './models';
import type { OpsPendingActionDTO, OpsPendingActionView, OpsThreadMessageDTO, OpsThreadMessageView, OpsThreadView, OpsToolStepDTO, OpsToolStepView } from './models';

/** mergeThreadMessages 按消息主键去重并按主键升序排列；后到的同主键消息覆盖先到内容。 */
export const mergeThreadMessages = (current: OpsThreadMessageView[], incoming: OpsThreadMessageView[]): OpsThreadMessageView[] => {
  // merged 是按消息主键去重后的结果映射，主键覆盖后统一按主键升序输出。
  const merged = new Map<number, OpsThreadMessageView>();
  for (const /* message 是当前待合并的单条线程消息。 */ message of [...current, ...incoming]) {
    merged.set(message.id, message);
  }
  return [...merged.values()].sort(/* 排序回调按消息主键升序还原时间顺序。 */ (left, right) => left.id - right.id);
};

/** upsertPendingAction 按动作主键覆盖已有项；新动作追加在末尾，保持插入顺序。 */
export const upsertPendingAction = (current: OpsPendingActionView[], incoming: OpsPendingActionView): OpsPendingActionView[] => {
  // exists 表示待确认动作列表中是否已有同主键项。
  const exists = current.some(/* item 是当前比较的动作列表项。 */ item => item.id === incoming.id);
  if (!exists) return [...current, incoming];
  return current.map(/* item 是当前动作列表项，命中主键时替换为最新状态。 */ item => (item.id === incoming.id ? incoming : item));
};

/** isHistoricalThread 判断线程是否为历史只读；日期缺失或与本地今日不一致都视为只读。 */
export const isHistoricalThread = (threadDate: string, today: string): boolean => threadDate !== today;

/**
 * ensureTodayThread 在列表缺少今日线程时插入 id=0 的今日占位线程。
 * 占位线程让管理员在当天还没有任何消息时也能开始第一轮对话；发送成功后由真实线程替换。
 */
export const ensureTodayThread = (threads: OpsThreadView[], today: string): OpsThreadView[] => {
  // hasToday 表示列表是否已经包含今日的真实线程。
  const hasToday = threads.some(/* thread 是当前比较的线程项。 */ thread => thread.threadDate === today);
  if (hasToday) return threads;
  return [{ id: 0, threadDate: today, lastMessageAt: 0, lastMessagePreview: '' }, ...threads];
};

/** agentStatusLabel 把 Agent 运行状态映射为界面文案；未知状态返回空串表示不展示。 */
export const agentStatusLabel = (status: string): string => {
  if (status === 'running') return 'Agent 正在处理';
  if (status === 'completed') return '已完成';
  if (status === 'failed') return '处理失败';
  return '';
};

/** OpsEventFrameType 是运营实时帧的已知类型。 */
export type OpsEventFrameType = 'ops.message' | 'ops.agent_status' | 'ops.pending_action' | 'ops.delta' | 'ops.tool_call' | 'ops.tool_result';

/** OpsEventFrame 是归一后的运营实时帧；按类型携带消息、动作、运行状态或过程事件。 */
export interface OpsEventFrame {
  /** type 是运营事件类型。 */
  type: OpsEventFrameType;
  /** threadId 是关联线程主键。 */
  threadId: number;
  /** message 是消息事件载荷；仅 ops.message 事件携带。 */
  message?: OpsThreadMessageView;
  /** pendingAction 是动作事件载荷；仅 ops.pending_action 事件携带。 */
  pendingAction?: OpsPendingActionView;
  /** status 是运行状态；仅 ops.agent_status 事件携带。 */
  status?: string;
  /** delta 是累积回复正文；仅 ops.delta 事件携带。 */
  delta?: string;
  /** seq 是增量序号；前端据此丢弃过期帧。 */
  seq?: number;
  /** tool 是工具过程快照；仅 ops.tool_call 与 ops.tool_result 携带。 */
  tool?: OpsToolStepView;
}

/** OpsDeltaCursor 是增量应用的位置游标：已累积正文与已应用的最新增量序号。 */
export interface OpsDeltaCursor {
  /** content 是已累积的回复正文。 */
  content: string;
  /** seq 是已应用的最新增量序号。 */
  seq: number;
}

/** OpsStreamingState 是本回合的流式过程状态；不落库，收到落库消息即清空。 */
export interface OpsStreamingState extends OpsDeltaCursor {
  /** tools 是本回合已发生的工具步骤，按调用顺序排列。 */
  tools: OpsToolStepView[];
}

/** EMPTY_STREAMING 是空流式状态；每次新建对象避免共享可变引用。 */
export const EMPTY_STREAMING: OpsStreamingState = { content: '', seq: 0, tools: [] };

/**
 * applyDelta 应用一次增量帧：序号不新于当前值时原样返回，避免乱序帧让正文回退。
 * 入参只要求含 content 与 seq，便于直接传入完整流式状态。
 */
export const applyDelta = (
  current: OpsDeltaCursor,
  delta: string,
  seq: number,
): OpsDeltaCursor => {
  if (seq <= current.seq) return current;
  return { content: delta, seq };
};

/** upsertToolStep 按调用标识合并工具步骤；缺失时追加到末尾，保持执行顺序。 */
export const upsertToolStep = (current: OpsToolStepView[], incoming: OpsToolStepView): OpsToolStepView[] => {
  // index 是命中调用标识的位置；-1 表示新步骤。
  const index = current.findIndex(/* step 是当前比较的工具步骤。 */ step => step.callId === incoming.callId);
  if (index < 0) return [...current, incoming];
  return current.map(/* step 是当前工具步骤，命中位置合并为最新快照。 */ (step, position) => (position === index ? mergeToolStep(step, incoming) : step));
};

/** mergeToolStep 合并工具步骤快照：空字符串与 0 不覆盖已有值，避免结束帧丢掉开始帧的工具名与参数。 */
const mergeToolStep = (current: OpsToolStepView, incoming: OpsToolStepView): OpsToolStepView => ({
  name: incoming.name || current.name,
  callId: incoming.callId || current.callId,
  argsSummary: incoming.argsSummary || current.argsSummary,
  resultSummary: incoming.resultSummary || current.resultSummary,
  status: incoming.status || current.status,
  durationMs: incoming.durationMs || current.durationMs,
});

/** parseOpsEventFrame 把统一事件总线的原始帧归一为运营帧；未知类型或缺少载荷返回 null。 */
export const parseOpsEventFrame = (frame: unknown): OpsEventFrame | null => {
  if (!frame || typeof frame !== 'object') return null;
  // source 是可安全读取字段的原始帧视图。
  const source = frame as Record<string, unknown>;
  if (typeof source.type !== 'string') return null;
  // threadId 是帧关联的线程主键；缺失按 0 回落并在后续归属比较中被丢弃。
  const threadId = Number(source.thread_id) || 0;
  if (source.type === 'ops.message') {
    if (!source.message || typeof source.message !== 'object') return null;
    return { type: 'ops.message', threadId, message: toOpsThreadMessageView(source.message as OpsThreadMessageDTO) };
  }
  if (source.type === 'ops.pending_action') {
    if (!source.pending_action || typeof source.pending_action !== 'object') return null;
    return { type: 'ops.pending_action', threadId, pendingAction: toOpsPendingActionView(source.pending_action as OpsPendingActionDTO) };
  }
  if (source.type === 'ops.agent_status') {
    if (typeof source.status !== 'string') return null;
    return { type: 'ops.agent_status', threadId, status: source.status };
  }
  if (source.type === 'ops.delta') {
    if (typeof source.delta !== 'string' || source.delta === '') return null;
    return { type: 'ops.delta', threadId, delta: source.delta, seq: Number(source.seq) || 0 };
  }
  if (source.type === 'ops.tool_call' || source.type === 'ops.tool_result') {
    if (!source.tool || typeof source.tool !== 'object') return null;
    return { type: source.type, threadId, tool: toOpsToolStepView(source.tool as OpsToolStepDTO) };
  }
  return null;
};
