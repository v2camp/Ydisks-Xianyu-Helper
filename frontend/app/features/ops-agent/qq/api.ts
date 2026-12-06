import { contractClient,runContractRequest } from '../../../../shared/api-contract/client';
import type { RequestControlOptions } from '../../../../shared/http/client';
import type { OpsConversation,OpsConversationPage,OpsMessage,OpsMessagePage,OpsSendMessageResult } from './models';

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
