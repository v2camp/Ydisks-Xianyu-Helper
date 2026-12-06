// models 保存 QQ 运营会话适配层输出的 UI 模型；这些模型不直接代表 HTTP DTO。

/** 运营会话 UI 模型；首版只含 QQ 通道。 */
export interface OpsConversation {
  /** 会话主键。 */
  id: number;
  /** 通道标识，首版固定为 qq。 */
  channel: string;
  /** 通道目标 openid：群聊为群 openid，单聊为用户 openid。 */
  targetOpenid: string;
  /** 是否群聊会话。 */
  isGroup: boolean;
  /** 最近消息时间的 Unix 毫秒。 */
  lastMessageAt: number;
  /** 最近消息预览，单行截断。 */
  lastMessagePreview: string;
}

/** 运营会话消息 UI 模型。 */
export interface OpsMessage {
  /** 消息主键。 */
  id: number;
  /** 所属会话主键。 */
  conversationId: number;
  /** 方向：inbound 或 outbound。 */
  direction: string;
  /** 来源：inbound、command 或 operator。 */
  source: string;
  /** 纯文本内容。 */
  content: string;
  /** 消息时间的 Unix 毫秒。 */
  createdAt: number;
}

/** 运营会话分页结果。 */
export interface OpsConversationPage {
  /** 当前页会话。 */
  conversations: OpsConversation[];
  /** 会话总数。 */
  total: number;
  /** 当前页码。 */
  page: number;
  /** 当前页大小。 */
  pageSize: number;
  /** 总页数。 */
  totalPages: number;
}

/** 运营会话消息分页结果。 */
export interface OpsMessagePage {
  /** 当前页消息，按时间正序。 */
  messages: OpsMessage[];
  /** 是否还有更早消息。 */
  hasMore: boolean;
}

/** Web 人工发送成功后的消息与会话摘要。 */
export interface OpsSendMessageResult {
  /** 已落库的出站消息。 */
  message: OpsMessage;
  /** 更新后的会话摘要。 */
  conversation: OpsConversation;
}
