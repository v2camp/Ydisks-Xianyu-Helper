import { contractClient, runContractRequest } from '../../../shared/api-contract/client';
import { ApiError } from '../../../shared/http/client';
import type { RequestControlOptions } from '../../../shared/http/client';
import { toOpsChannelView, toOpsPendingActionView, toOpsThreadMessageView, toOpsThreadView } from './models';
import type { OpsChannelView, OpsPendingActionView, OpsThreadMessageView, OpsThreadView } from './models';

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
