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

/** OpsMessageActor 是线程消息的发言方。 */
export type OpsMessageActor = 'admin' | 'agent' | 'system';

/** OpsThreadMessageView 是线程消息的 UI 模型。 */
export interface OpsThreadMessageView {
  /** id 是消息主键。 */
  id: number;
  /** threadId 是所属线程。 */
  threadId: number;
  /** actor 是 admin、agent 或 system。 */
  actor: OpsMessageActor;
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

/** OpsThreadDTO 是线程生成契约的最小结构视图，仅供本 feature 适配层归一。 */
export interface OpsThreadDTO {
  /** id 是线程主键；缺失按 0 回落。 */
  id?: number;
  /** thread_date 是 YYYY-MM-DD 序列化日期。 */
  thread_date?: string;
  /** last_message_at 是最近消息 Unix 毫秒。 */
  last_message_at?: number;
  /** last_message_preview 是最近消息预览。 */
  last_message_preview?: string;
}

/** OpsThreadMessageDTO 是线程消息生成契约的最小结构视图，仅供本 feature 适配层归一。 */
export interface OpsThreadMessageDTO {
  /** id 是消息主键；缺失按 0 回落。 */
  id?: number;
  /** thread_id 是所属线程主键。 */
  thread_id?: number;
  /** actor 是发言方字符串，归一后限制为已知枚举。 */
  actor?: string;
  /** content 是纯文本正文。 */
  content?: string;
  /** status 是消息状态字符串。 */
  status?: string;
  /** pending_action_id 是关联动作主键；0 表示无。 */
  pending_action_id?: number;
  /** created_at 是消息 Unix 毫秒时间。 */
  created_at?: number;
}

/** OpsPendingActionDTO 是待确认动作生成契约的最小结构视图，仅供本 feature 适配层归一。 */
export interface OpsPendingActionDTO {
  /** id 是动作主键；缺失按 0 回落。 */
  id?: number;
  /** thread_id 是所属线程主键。 */
  thread_id?: number;
  /** tool_name 是工具名。 */
  tool_name?: string;
  /** summary 是参数摘要。 */
  summary?: string;
  /** risk 是危险等级字符串。 */
  risk?: string;
  /** status 是动作状态字符串。 */
  status?: string;
  /** result_summary 是结果摘要。 */
  result_summary?: string;
  /** created_at 是创建时间 Unix 毫秒。 */
  created_at?: number;
  /** expires_at 是过期时间 Unix 毫秒。 */
  expires_at?: number;
  /** resolved_at 是处理时间 Unix 毫秒；0 表示未处理。 */
  resolved_at?: number;
}

/** OpsChannelDTO 是通道状态生成契约的最小结构视图，仅供本 feature 适配层归一。 */
export interface OpsChannelDTO {
  /** channel 是通道标识。 */
  channel?: string;
  /** label 是展示名称。 */
  label?: string;
  /** available 表示当前是否可用。 */
  available?: boolean;
  /** status 是 ready/unconfigured/error。 */
  status?: string;
}

/** normalizeActor 把服务端发言方字符串收敛为已知枚举；未知值按系统消息处理。 */
const normalizeActor = (actor: string | undefined): OpsMessageActor => (actor === 'admin' || actor === 'agent' ? actor : 'system');

/** toOpsThreadView 把线程传输 DTO 归一为 UI 模型；数字与文本缺失按 0 或空串回落。 */
export const toOpsThreadView = (row: OpsThreadDTO): OpsThreadView => ({
  id: Number(row.id) || 0,
  threadDate: typeof row.thread_date === 'string' ? row.thread_date : '',
  lastMessageAt: Number(row.last_message_at) || 0,
  lastMessagePreview: typeof row.last_message_preview === 'string' ? row.last_message_preview : '',
});

/** toOpsThreadMessageView 把线程消息传输 DTO 归一为 UI 模型；发言方未知时按系统消息处理。 */
export const toOpsThreadMessageView = (row: OpsThreadMessageDTO): OpsThreadMessageView => ({
  id: Number(row.id) || 0,
  threadId: Number(row.thread_id) || 0,
  actor: normalizeActor(row.actor),
  content: typeof row.content === 'string' ? row.content : '',
  status: typeof row.status === 'string' ? row.status : '',
  pendingActionId: Number(row.pending_action_id) || 0,
  createdAt: Number(row.created_at) || 0,
});

/** toOpsPendingActionView 把待确认动作传输 DTO 归一为 UI 模型；缺失字段按 0 或空串回落。 */
export const toOpsPendingActionView = (row: OpsPendingActionDTO): OpsPendingActionView => ({
  id: Number(row.id) || 0,
  threadId: Number(row.thread_id) || 0,
  toolName: typeof row.tool_name === 'string' ? row.tool_name : '',
  summary: typeof row.summary === 'string' ? row.summary : '',
  risk: typeof row.risk === 'string' ? row.risk : '',
  status: typeof row.status === 'string' ? row.status : '',
  resultSummary: typeof row.result_summary === 'string' ? row.result_summary : '',
  createdAt: Number(row.created_at) || 0,
  expiresAt: Number(row.expires_at) || 0,
  resolvedAt: Number(row.resolved_at) || 0,
});

/** toOpsChannelView 把通道状态传输 DTO 归一为 UI 模型；可用性只接受布尔真值。 */
export const toOpsChannelView = (row: OpsChannelDTO): OpsChannelView => ({
  channel: typeof row.channel === 'string' ? row.channel : '',
  label: typeof row.label === 'string' ? row.label : '',
  available: row.available === true,
  status: typeof row.status === 'string' ? row.status : '',
});

/** OpsToolStepView 是一次工具调用的过程视图；用于流式阶段的执行过程折叠展示。 */
export interface OpsToolStepView {
  /** name 是工具名。 */
  name: string;
  /** callId 是调用标识，用于把开始与结束事件配对。 */
  callId: string;
  /** argsSummary 是脱敏后的参数摘要。 */
  argsSummary: string;
  /** resultSummary 是截断后的结果摘要。 */
  resultSummary: string;
  /** status 取 running、succeeded 或 failed。 */
  status: string;
  /** durationMs 是调用耗时毫秒数；running 状态为 0。 */
  durationMs: number;
}

/** OpsToolStepDTO 是工具过程帧的最小结构视图，仅供本 feature 适配层归一。 */
export interface OpsToolStepDTO {
  /** name 是工具名。 */
  name?: string;
  /** call_id 是调用标识。 */
  call_id?: string;
  /** args_summary 是脱敏后的参数摘要。 */
  args_summary?: string;
  /** result_summary 是截断后的结果摘要。 */
  result_summary?: string;
  /** status 取 running、succeeded 或 failed。 */
  status?: string;
  /** duration_ms 是调用耗时毫秒数。 */
  duration_ms?: number;
}

/** toOpsToolStepView 把工具过程帧载荷转换为视图模型；缺失字段按空串与 0 回落。 */
export const toOpsToolStepView = (raw: OpsToolStepDTO): OpsToolStepView => ({
  name: typeof raw.name === 'string' ? raw.name : '',
  callId: typeof raw.call_id === 'string' ? raw.call_id : '',
  argsSummary: typeof raw.args_summary === 'string' ? raw.args_summary : '',
  resultSummary: typeof raw.result_summary === 'string' ? raw.result_summary : '',
  status: typeof raw.status === 'string' ? raw.status : '',
  durationMs: Number(raw.duration_ms) || 0,
});

/** OpsAgentPushSettings 是运营事件的出站推送绑定；QQ 远程对话开关独立存放于集成配置。 */
export interface OpsAgentPushSettings {
  /** pushChannelIDs 是接收推送的通知渠道主键。 */
  pushChannelIDs: number[];
  /** pushReply 表示是否推送 Agent 回复。 */
  pushReply: boolean;
  /** pushActions 表示是否推送待确认动作。 */
  pushActions: boolean;
  /** pushFailures 表示是否推送回合失败。 */
  pushFailures: boolean;
}

/** OpsNotifyChannelView 是推送通道可选项，来自通知渠道列表。 */
export interface OpsNotifyChannelView {
  /** id 是渠道主键。 */
  id: number;
  /** name 是渠道名称。 */
  name: string;
  /** type 是渠道协议类型，例如 feishu、qq、email。 */
  type: string;
  /** enabled 表示渠道本身是否启用；未启用的渠道推送会被服务端跳过。 */
  enabled: boolean;
}

/** EMPTY_OPS_PUSH_SETTINGS 是未配置推送时的默认值。 */
export const EMPTY_OPS_PUSH_SETTINGS: OpsAgentPushSettings = {
  pushChannelIDs: [],
  pushReply: false,
  pushActions: true,
  pushFailures: true,
};

/** toOpsPushSettings 把设置原文解析为推送绑定；空白或非法 JSON 回落默认值。 */
export const toOpsPushSettings = (raw: string): OpsAgentPushSettings => {
  if (!raw.trim()) return { ...EMPTY_OPS_PUSH_SETTINGS };
  try {
    // parsed 是原始 JSON 视图；非对象一律回落默认值。
    const parsedRaw = JSON.parse(raw) as unknown;
    if (typeof parsedRaw !== 'object' || parsedRaw === null || Array.isArray(parsedRaw)) return { ...EMPTY_OPS_PUSH_SETTINGS };
    const parsed = parsedRaw as Record<string, unknown>;
    // ids 是过滤掉非法主键后的渠道列表。
    const ids = Array.isArray(parsed.push_channels)
      ? parsed.push_channels.map(/* 映射回调把渠道值归一为正整数。 */ value => Number(value)).filter(/* 过滤回调只保留正整数。 */ value => Number.isInteger(value) && value > 0)
      : [];
    return {
      pushChannelIDs: ids,
      pushReply: parsed.push_reply === true,
      pushActions: parsed.push_actions !== false,
      pushFailures: parsed.push_failures !== false,
    };
  } catch {
    return { ...EMPTY_OPS_PUSH_SETTINGS };
  }
};

/** toOpsPushSettingsJSON 把推送绑定序列化为服务端存储的 JSON 文本。 */
export const toOpsPushSettingsJSON = (settings: OpsAgentPushSettings): string => JSON.stringify({
  push_channels: settings.pushChannelIDs,
  push_reply: settings.pushReply,
  push_actions: settings.pushActions,
  push_failures: settings.pushFailures,
});
