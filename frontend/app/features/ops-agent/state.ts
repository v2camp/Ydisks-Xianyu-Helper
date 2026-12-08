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

/** WEEKDAY_LABELS 是按 Date.getDay() 索引的中文星期名。 */
const WEEKDAY_LABELS = ['周日', '周一', '周二', '周三', '周四', '周五', '周六'];

/** parseThreadDate 把 YYYY-MM-DD 线程日期解析为本地零点；格式不符返回 null。 */
const parseThreadDate = (threadDate: string): Date | null => {
  // matched 是日期正则的匹配结果，包含年、月、日三段文本。
  const matched = /^(\d{4})-(\d{2})-(\d{2})$/.exec(threadDate);
  if (!matched) return null;
  // parsed 是按本地时区构造的日期，避免 UTC 解析让日期跨天。
  const parsed = new Date(Number(matched[1]), Number(matched[2]) - 1, Number(matched[3]));
  return Number.isNaN(parsed.getTime()) ? null : parsed;
};

/** dayDistance 返回两个线程日期相差的自然日数；任一日期非法时返回 NaN。 */
const dayDistance = (threadDate: string, today: string): number => {
  // target 是线程日期解析结果，非法时为 null。
  const target = parseThreadDate(threadDate);
  // base 是今日日期解析结果，非法时为 null。
  const base = parseThreadDate(today);
  if (!target || !base) return Number.NaN;
  return Math.round((base.getTime() - target.getTime()) / 86_400_000);
};

/** threadDateLabel 把线程日期渲染为「今天 / 昨天 / 12月7日 周日」；非法日期返回空串。 */
export const threadDateLabel = (threadDate: string, today: string): string => {
  // parsed 是线程日期的本地零点。
  const parsed = parseThreadDate(threadDate);
  if (!parsed) return '';
  // distance 是与今日相差的自然日数，用来给出相对日期称谓。
  const distance = dayDistance(threadDate, today);
  if (distance === 0) return '今天';
  if (distance === 1) return '昨天';
  return `${parsed.getMonth() + 1}月${parsed.getDate()}日 ${WEEKDAY_LABELS[parsed.getDay()]}`;
};

/** threadDateTitle 把线程日期渲染为「12月7日 周日」；非法日期回退原文。 */
export const threadDateTitle = (threadDate: string): string => {
  // parsed 是线程日期的本地零点。
  const parsed = parseThreadDate(threadDate);
  if (!parsed) return threadDate;
  return `${parsed.getMonth() + 1}月${parsed.getDate()}日 ${WEEKDAY_LABELS[parsed.getDay()]}`;
};

/** OpsThreadGroupKey 是线程分组的稳定标识。 */
export type OpsThreadGroupKey = 'today' | 'recent' | 'older';

/** OpsThreadGroup 是按时间远近聚合后的线程分组。 */
export interface OpsThreadGroup {
  /** key 是分组标识，供测试与样式映射使用。 */
  key: OpsThreadGroupKey;
  /** label 是分组标题文案。 */
  label: string;
  /** threads 是组内线程，按日期与主键倒序排列。 */
  threads: OpsThreadView[];
}

/** THREAD_GROUP_LABELS 把分组标识映射为界面标题。 */
const THREAD_GROUP_LABELS: Record<OpsThreadGroupKey, string> = {
  today: '今天',
  recent: '近 7 天',
  older: '更早',
};

/** threadGroupKey 按与今日的自然日差归类：当天、近 7 天、更早；未来日期并入今天。 */
const threadGroupKey = (threadDate: string, today: string): OpsThreadGroupKey => {
  // distance 是与今日的自然日差；日期非法或为未来时归入今天分组，避免出现无标题的孤立项。
  const distance = dayDistance(threadDate, today);
  if (Number.isNaN(distance) || distance <= 0) return 'today';
  return distance <= 7 ? 'recent' : 'older';
};

/** groupThreads 把线程按今天、近 7 天、更早聚合，组内与组间都按日期倒序。 */
export const groupThreads = (threads: OpsThreadView[], today: string): OpsThreadGroup[] => {
  // ordered 是按日期与主键倒序排列的线程副本。
  const ordered = [...threads].sort(/* 排序回调先比日期再比主键，保证同一天内新线程在上。 */ (left, right) => {
    // byDate 是两条线程日期的比较结果。
    const byDate = right.threadDate.localeCompare(left.threadDate);
    return byDate !== 0 ? byDate : right.id - left.id;
  });
  // buckets 按固定顺序收集分组，空分组不输出。
  const buckets: Record<OpsThreadGroupKey, OpsThreadView[]> = { today: [], recent: [], older: [] };
  for (const /* thread 是当前归类的线程。 */ thread of ordered) {
    buckets[threadGroupKey(thread.threadDate, today)].push(thread);
  }
  return (Object.keys(buckets) as OpsThreadGroupKey[])
    .filter(/* 过滤回调去掉空分组。 */ key => buckets[key].length > 0)
    .map(/* 映射回调把分组桶转换为带标题的分组。 */ key => ({ key, label: THREAD_GROUP_LABELS[key], threads: buckets[key] }));
};

/** expiryLabel 把动作过期时间渲染为剩余时长；无过期限制返回空串。 */
export const expiryLabel = (expiresAt: number, now: number): string => {
  if (expiresAt <= 0) return '';
  // remainingMs 是距过期还剩的毫秒数。
  const remainingMs = expiresAt - now;
  if (remainingMs <= 0) return '已过期';
  // remainingSeconds 是向下取整的剩余秒数。
  const remainingSeconds = Math.floor(remainingMs / 1000);
  if (remainingSeconds < 60) return `${remainingSeconds} 秒后过期`;
  // remainingMinutes 是向下取整的剩余分钟数。
  const remainingMinutes = Math.floor(remainingSeconds / 60);
  if (remainingMinutes < 60) return `${remainingMinutes} 分钟后过期`;
  return `${Math.floor(remainingMinutes / 60)} 小时后过期`;
};
