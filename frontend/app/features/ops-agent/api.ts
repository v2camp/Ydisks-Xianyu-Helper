import { contractClient, runContractRequest } from '../../../shared/api-contract/client';
import { ApiError } from '../../../shared/http/client';
import type { RequestControlOptions } from '../../../shared/http/client';
import { toOpsChannelView, toOpsPendingActionView, toOpsPushSettings, toOpsPushSettingsJSON, toOpsThreadMessageView, toOpsThreadView } from './models';
import type { OpsAgentPushSettings, OpsChannelView, OpsNotifyChannelView, OpsPendingActionView, OpsThreadMessageView, OpsThreadView } from './models';
import type { OpsConversation,OpsConversationPage,OpsMessage,OpsMessagePage,OpsSendMessageResult } from './qq/models';

// isQQConnectorReady 由本 feature 的 api adapter 统一转出，避免组件直接依赖 shared 契约模块。
export { isQQConnectorReady } from '../../../shared/api-contract/settings';

/** OPS_AUTO_APPROVE_KEY 是用户级免授权开关在通用用户设置中的键名。 */
const OPS_AUTO_APPROVE_KEY = 'ops.auto_approve';

/** UserSettingKeyPathParams 是通用用户键值端点的路径参数。 */
interface UserSettingKeyPathParams {
  /** key 是用户设置键名。 */
  key: string;
}

/** UserSettingKeyBody 是通用用户键值写回的请求体。 */
interface UserSettingKeyBody {
  /** value 是待写入的字符串值。 */
  value: string;
}

/** UserSettingPutInit 是通用用户键值写回的运行时初始化参数。 */
interface UserSettingPutInit {
  /** params 携带路径参数。 */
  params: { /** path 是路径参数映射。 */ path: UserSettingKeyPathParams };
  /** body 是键值写回载荷。 */
  body: UserSettingKeyBody;
  /** signal 是本次请求的取消与超时信号。 */
  signal: AbortSignal;
}

/** UserSettingPutResult 是通用用户键值写回的响应封装，只取统一成功 envelope。 */
type UserSettingPutResult = {
  /** data 是成功响应的统一 ApiResponse。 */
  data?: { /** success 表示写回是否成功。 */ success: boolean };
  /** error 是非成功状态码解析出的错误载荷。 */
  error?: unknown;
  /** response 是保留状态码的原始响应对象。 */
  response: Response;
};

// putUserSetting 是通用用户键值写回的窄封装；生成契约未声明该端点请求体，这里显式补齐运行时载荷。
const putUserSetting = contractClient.PUT as unknown as (
  path: '/api/v1/settings/user/{key}',
  init: UserSettingPutInit,
) => Promise<UserSettingPutResult>;

/** OpsThreadMessagePage 是线程消息分页的适配结果。 */
export interface OpsThreadMessagePage {
  /** messages 是按时间正序的当前页消息。 */
  messages: OpsThreadMessageView[];
  /** hasMore 表示是否还有更早消息可加载。 */
  hasMore: boolean;
}

/** OpsThreadSendResult 是发送成功后的管理员消息与线程摘要。 */
export interface OpsThreadSendResult {
  /** message 是服务端落库的管理员消息。 */
  message: OpsThreadMessageView;
  /** thread 是发送后刷新的线程摘要。 */
  thread: OpsThreadView;
}

/** isOpsTurnConflict 判断发送失败是否来自 Agent 正在处理上一条消息的 409 冲突。 */
export const isOpsTurnConflict = (error: unknown): boolean => error instanceof ApiError && error.status === 409;

/** getOpsThreads 读取最近运营线程列表；limit 由服务端限制在 1-100。 */
export const getOpsThreads = async (limit = 30, options?: RequestControlOptions): Promise<OpsThreadView[]> => {
  // response 是 OpenAPI 约束的线程列表响应。
  const response = await runContractRequest(/* signal 控制线程列表读取的取消与超时。 */ signal => contractClient.GET('/api/v1/agent/ops/threads', {
    params: { query: { limit } },
    signal,
  }), options);
  return Array.isArray(response.threads) ? response.threads.map(/* thread 是当前待归一的线程传输 DTO。 */ thread => toOpsThreadView(thread)) : [];
};

/** getOpsThreadMessages 读取线程消息；beforeId 用于加载更早一页。 */
export const getOpsThreadMessages = async (
  threadId: number,
  beforeId: number | undefined,
  limit = 50,
  options?: RequestControlOptions,
): Promise<OpsThreadMessagePage> => {
  // response 是 OpenAPI 约束的线程消息分页响应。
  const response = await runContractRequest(/* signal 控制线程消息读取的取消与超时。 */ signal => contractClient.GET('/api/v1/agent/ops/threads/{id}/messages', {
    params: { path: { id: threadId }, query: { before_id: beforeId, limit } },
    signal,
  }), options);
  return {
    messages: Array.isArray(response.messages) ? response.messages.map(/* message 是当前待归一的线程消息传输 DTO。 */ message => toOpsThreadMessageView(message)) : [],
    hasMore: response.has_more === true,
  };
};

/** sendOpsThreadMessage 向今日线程发送管理员消息；服务端拒绝历史线程或运行中冲突。 */
export const sendOpsThreadMessage = async (content: string, options?: RequestControlOptions): Promise<OpsThreadSendResult> => {
  // response 是 OpenAPI 约束的发送成功响应。
  const response = await runContractRequest(/* signal 控制发送请求的取消与超时。 */ signal => contractClient.POST('/api/v1/agent/ops/threads/today/messages', {
    body: { content },
    signal,
  }), options);
  return {
    message: toOpsThreadMessageView(response.message),
    thread: toOpsThreadView(response.thread),
  };
};

/** getOpsChannels 读取通道选择器状态；Web 通道始终可用，其余由用户端点决定。 */
export const getOpsChannels = async (options?: RequestControlOptions): Promise<OpsChannelView[]> => {
  // response 是 OpenAPI 约束的通道状态列表响应。
  const response = await runContractRequest(/* signal 控制通道状态读取的取消与超时。 */ signal => contractClient.GET('/api/v1/agent/ops/channels', { signal }), options);
  return Array.isArray(response.channels) ? response.channels.map(/* channel 是当前待归一的通道状态传输 DTO。 */ channel => toOpsChannelView(channel)) : [];
};

/** getOpsPendingActions 读取指定线程的待确认动作列表；只返回非敏感的动作摘要。 */
export const getOpsPendingActions = async (threadId: number, limit = 50, options?: RequestControlOptions): Promise<OpsPendingActionView[]> => {
  // response 是 OpenAPI 约束的待确认动作列表响应。
  const response = await runContractRequest(/* signal 控制动作列表读取的取消与超时。 */ signal => contractClient.GET('/api/v1/agent/ops/threads/{id}/pending-actions', {
    params: { path: { id: threadId }, query: { limit } },
    signal,
  }), options);
  return Array.isArray(response.actions) ? response.actions.map(/* action 是当前待归一的动作传输 DTO。 */ action => toOpsPendingActionView(action)) : [];
};

/** confirmOpsPendingAction 确认并执行一条待确认动作；返回服务端处理后的动作状态。 */
export const confirmOpsPendingAction = async (actionId: number, options?: RequestControlOptions): Promise<OpsPendingActionView> => {
  // response 是 OpenAPI 约束的动作确认响应。
  const response = await runContractRequest(/* signal 控制动作确认请求的取消与超时。 */ signal => contractClient.POST('/api/v1/agent/ops/pending-actions/{id}/confirm', {
    params: { path: { id: actionId } },
    signal,
  }), options);
  return toOpsPendingActionView(response.action);
};

/** cancelOpsPendingAction 取消一条待确认动作；返回服务端处理后的动作状态。 */
export const cancelOpsPendingAction = async (actionId: number, options?: RequestControlOptions): Promise<OpsPendingActionView> => {
  // response 是 OpenAPI 约束的动作取消响应。
  const response = await runContractRequest(/* signal 控制动作取消请求的取消与超时。 */ signal => contractClient.POST('/api/v1/agent/ops/pending-actions/{id}/cancel', {
    params: { path: { id: actionId } },
    signal,
  }), options);
  return toOpsPendingActionView(response.action);
};

/** getOpsAutoApprove 读取用户级免授权开关；字符串 'true' 或 '1' 视为开启。 */
export const getOpsAutoApprove = async (options?: RequestControlOptions): Promise<boolean> => {
  // response 是 OpenAPI 约束的用户设置键值响应。
  const response = await runContractRequest(/* signal 控制免授权开关读取的取消与超时。 */ signal => contractClient.GET('/api/v1/settings/user/{key}', {
    params: { path: { key: OPS_AUTO_APPROVE_KEY } },
    signal,
  }), options);
  // value 是服务端保存的原始字符串值。
  const value = typeof response.value === 'string' ? response.value : '';
  return value === 'true' || value === '1';
};

/** setOpsAutoApprove 保存用户级免授权开关；生成契约未登记该端点请求体，仍按统一键值 envelope 提交。 */
export const setOpsAutoApprove = async (enabled: boolean, options?: RequestControlOptions): Promise<void> => {
  await runContractRequest(/* signal 控制免授权开关保存的取消与超时。 */ signal => putUserSetting('/api/v1/settings/user/{key}', {
    params: { path: { key: OPS_AUTO_APPROVE_KEY } },
    body: { value: enabled ? 'true' : 'false' },
    signal,
  }), options);
};

/** 把运营会话 DTO 归一为 UI 模型。 */
const toOpsConversation = (row: {
  /** 会话主键。 */
  id?: number;
  /** 通道标识。 */
  channel?: string;
  /** 目标 openid。 */
  target_openid?: string;
  /** 是否群聊。 */
  is_group?: boolean;
  /** 最近消息毫秒时间。 */
  last_message_at?: number;
  /** 最近消息预览。 */
  last_message_preview?: string;
}): OpsConversation => ({
  id: Number(row.id) || 0,
  channel: String(row.channel ?? ''),
  targetOpenid: String(row.target_openid ?? ''),
  isGroup: row.is_group === true,
  lastMessageAt: Number(row.last_message_at) || 0,
  lastMessagePreview: String(row.last_message_preview ?? ''),
});

/** 把运营消息 DTO 归一为 UI 模型。 */
const toOpsMessage = (row: {
  /** 消息主键。 */
  id?: number;
  /** 会话主键。 */
  conversation_id?: number;
  /** 消息方向。 */
  direction?: string;
  /** 消息来源。 */
  source?: string;
  /** 纯文本内容。 */
  content?: string;
  /** 消息毫秒时间。 */
  created_at?: number;
}): OpsMessage => ({
  id: Number(row.id) || 0,
  conversationId: Number(row.conversation_id) || 0,
  direction: String(row.direction ?? ''),
  source: String(row.source ?? ''),
  content: String(row.content ?? ''),
  createdAt: Number(row.created_at) || 0,
});

/** 分页读取运营会话；按最近消息时间倒序。 */
export const getOpsConversations = async (
  query: { /** 从 1 开始的页码。 */ page?: number; /** 每页条数。 */ pageSize?: number } = {},
  options?: RequestControlOptions,
): Promise<OpsConversationPage> => {
  // response 是 OpenAPI 约束的运营会话分页响应。
  const response = await runContractRequest(/* signal 控制运营会话读取的取消和超时。 */ signal => contractClient.GET('/api/v1/agent/ops/conversations', {
    params: { query: { page: query.page, page_size: query.pageSize } },
    signal,
  }), options);
  // conversations 是归一后的会话列表。
  const conversations = Array.isArray(response.conversations) ? response.conversations.map(toOpsConversation) : [];
  return {
    conversations,
    total: Number(response.total) || 0,
    page: Number(response.page) || 1,
    pageSize: Number(response.page_size) || conversations.length,
    totalPages: Number(response.total_pages) || 0,
  };
};

/** 读取指定运营会话的消息；beforeId 用于加载更早消息。 */
export const getOpsMessages = async (
  conversationId: number,
  query: { /** 更早消息游标。 */ beforeId?: number; /** 单页数量。 */ limit?: number } = {},
  options?: RequestControlOptions,
): Promise<OpsMessagePage> => {
  // response 是 OpenAPI 约束的运营消息分页响应。
  const response = await runContractRequest(/* signal 控制运营消息读取的取消和超时。 */ signal => contractClient.GET('/api/v1/agent/ops/conversations/{id}/messages', {
    params: { path: { id: conversationId }, query: { before_id: query.beforeId, limit: query.limit } },
    signal,
  }), options);
  return {
    messages: Array.isArray(response.messages) ? response.messages.map(toOpsMessage) : [],
    hasMore: response.has_more === true,
  };
};

/** 从 Web 向运营会话发送一条人工文本；服务端先发 QQ，成功后落库并返回消息与会话摘要。 */
export const sendOpsMessage = async (conversationId: number, content: string, options?: RequestControlOptions): Promise<OpsSendMessageResult> => {
  // response 是 OpenAPI 约束的发送成功响应。
  const response = await runContractRequest(/* signal 控制运营消息发送的取消和超时。 */ signal => contractClient.POST('/api/v1/agent/ops/conversations/{id}/messages', {
    params: { path: { id: conversationId } },
    body: { content },
    signal,
  }), options);
  return {
    message: toOpsMessage(response.message),
    conversation: toOpsConversation(response.conversation),
  };
};

/** cancelOpsTurn 取消指定线程的在途回合；服务端返回 cancelled 为真表示已取消。 */
export const cancelOpsTurn = async (threadId: number, options?: RequestControlOptions): Promise<void> => {
  await runContractRequest(/* signal 控制取消请求的取消与超时。 */ signal => contractClient.POST('/api/v1/agent/ops/threads/{id}/cancel', {
    params: { path: { id: threadId } },
    signal,
  }), options);
};

/** OPS_AGENT_CHANNELS_KEY 是运营 Agent 推送绑定的用户设置键，值为 JSON。 */
const OPS_AGENT_CHANNELS_KEY = 'ops.agent_channels';

/** getOpsAgentPushSettings 读取运营事件的出站推送绑定。 */
export const getOpsAgentPushSettings = async (options?: RequestControlOptions): Promise<OpsAgentPushSettings> => {
  // response 是 OpenAPI 约束的用户设置键值响应。
  const response = await runContractRequest(/* signal 控制推送绑定读取的取消与超时。 */ signal => contractClient.GET('/api/v1/settings/user/{key}', {
    params: { path: { key: OPS_AGENT_CHANNELS_KEY } },
    signal,
  }), options);
  return toOpsPushSettings(typeof response.value === 'string' ? response.value : '');
};

/** saveOpsAgentPushSettings 保存运营事件的出站推送绑定。 */
export const saveOpsAgentPushSettings = async (settings: OpsAgentPushSettings, options?: RequestControlOptions): Promise<void> => {
  await runContractRequest(/* signal 控制推送绑定保存的取消与超时。 */ signal => putUserSetting('/api/v1/settings/user/{key}', {
    params: { path: { key: OPS_AGENT_CHANNELS_KEY } },
    body: { value: toOpsPushSettingsJSON(settings) },
    signal,
  }), options);
};

/** listOpsNotifyChannels 读取当前用户的通知渠道，供推送通道多选使用。 */
export const listOpsNotifyChannels = async (options?: RequestControlOptions): Promise<OpsNotifyChannelView[]> => {
  // rows 是通知渠道响应数组。
  const rows = await runContractRequest(/* signal 控制通知渠道列表读取的取消与超时。 */ signal => contractClient.GET('/api/v1/notifications/channels', { signal }), options);
  return (rows ?? []).map(/* 映射回调把渠道响应归一为可选项。 */ row => ({
    id: Number(row.id) || 0,
    name: typeof row.name === 'string' ? row.name : '',
    type: typeof row.type === 'string' ? row.type : '',
    enabled: row.enabled === true,
  })).filter(/* 过滤回调剔除主键非法或空名的渠道。 */ row => row.id > 0 && row.name !== '');
};
