import type { ChatMessage,ChatSession } from './api';
import type { ChatReadReceipt } from './types';
import { STATUS_TONE_STYLES } from '../../../shared/ui/tokens';

/** 将未读数规范为徽标可展示的文本，超过两位数时统一显示 99+。 */
export const unreadBadgeLabel = (count: number): string => {
  // normalized 保存排除 NaN、负数与小数后的未读数量。
  const normalized = Number.isFinite(count) ? Math.max(0, Math.floor(count)) : 0;
  return normalized > 99 ? '99+' : String(normalized);
};

/** 根据未读文本长度返回稳定徽标尺寸，单数字必须为正圆，双数字及 99+ 才可横向扩展。 */
export const unreadBadgeClassName = (count: number): string => {
  // normalized 保存用于区分单数字与多数字徽标的规范未读数量。
  const normalized = Number.isFinite(count) ? Math.max(0, Math.floor(count)) : 0;
  // badgeBase 是未读徽标共用的排版与 danger 语义底色，避免把未读误读成普通提示。
  const badgeBase = `inline-flex h-5 shrink-0 items-center justify-center rounded-full text-[10px] font-bold leading-none ${STATUS_TONE_STYLES.danger}`;
  return normalized < 10 ? `${badgeBase} w-5` : `${badgeBase} min-w-5 px-1.5`;
};

/** 将可确认的普通入站消息转换为平台已读回执。 */
export const collectChatReadReceipts = (messages: ChatMessage[], chatID: string): ChatReadReceipt[] => messages
  .filter(/* currentMessage 只保留平台可接受的普通入站消息。 */ currentMessage => (
    currentMessage.direction === 'incoming'
    && currentMessage.message_type !== 'system'
    && !currentMessage.message_key.startsWith('in-')
  ))
  .map(/* currentMessage 为每条消息构造其所属会话的已读确认。 */ currentMessage => ({
    messageId: currentMessage.message_key,
    sessionId: chatID,
    cid: `${chatID}@goofish`,
    conversationType: 1,
  }));

/** 按搜索条件筛选会话列表。 */
/** SessionFilter 是会话列表的过滤条件；各字段互相独立，同时满足才保留。 */
export interface SessionFilter {
  /** search 是用户、商品或最近消息的搜索关键词。 */
  search: string;
  /** unreadOnly 为真时只保留未读会话。 */
  unreadOnly: boolean;
  /** minAIReplyCount 是最小 AI 回复条数；0 表示不限制。 */
  minAIReplyCount: number;
  /** days 是最近消息的天数窗口；0 表示不限制。 */
  days: number;
}

/** filterChatSessions 按关键词、未读、AI 回复条数与时间窗口过滤会话。 */
export const filterChatSessions = (sessions: ChatSession[], filter: SessionFilter): ChatSession[] => {
  // keyword 搜索关键词。
  const keyword = filter.search.trim().toLowerCase();
  // since 是时间窗口下界（Unix 毫秒）；0 表示不限。
  const since = filter.days > 0 ? Date.now() - filter.days * 24 * 60 * 60 * 1000 : 0;
  return sessions.filter(/* 当前回调处理集合中的单个元素。 */ session => {
    if (filter.unreadOnly && session.unread_count <= 0) return false;
    if (filter.minAIReplyCount > 0 && (session.ai_reply_count ?? 0) < filter.minAIReplyCount) return false;
    if (since > 0 && session.last_message_at < since) return false;
    if (!keyword) return true;
    return [session.peer_name, session.peer_user_id, session.item_title, session.last_message]
      .some(/* 当前回调处理集合中的单个元素。 */ value => (value || '').toLowerCase().includes(keyword));
  });
};

/** 合并历史消息并按消息键去重。 */
export const mergeOlderMessages = (current: ChatMessage[], older: ChatMessage[]): ChatMessage[] => {
  // keys keys，负责当前功能中的对应处理。
  const keys = new Set(current.map(/* 当前回调处理集合中的单个元素。 */ message => message.message_key));
  return [...older.filter(/* 当前回调处理集合中的单个元素。 */ message => !keys.has(message.message_key)), ...current];
};

/** 合并实时消息并替换同消息键的临时记录。 */
export const mergeLiveMessage = (current: ChatMessage[], incoming: ChatMessage): ChatMessage[] => {
  // index 当前索引。
  const index = current.findIndex(/* 当前回调处理用户交互或异步状态变化。 */ message => message.message_key === incoming.message_key);
  if (index < 0) return [...current, incoming];
  return current.map(/* 当前回调处理集合中的单个元素。 */ (message, currentIndex) => currentIndex === index ? incoming : message);
};

/** 合并联系人分页结果，重复会话优先保留更晚时间；同时间时采用新响应以补全展示身份。 */
export const mergeChatSessions = (current: ChatSession[], incoming: ChatSession[]): ChatSession[] => {
  // sessions 保存按会话标识去重后的最新展示摘要。
  const sessions = new Map<string, ChatSession>();
  for (const /* session 表示来自既有列表或新分页响应的会话摘要。 */ session of [...current, ...incoming]) {
    // previous 保存同一会话在此前合并阶段保留的摘要。
    const previous = sessions.get(session.chat_id);
    if (!previous || session.last_message_at >= previous.last_message_at) sessions.set(session.chat_id, session);
  }
  return [...sessions.values()].sort(/* left 和 right 按稳定的会话排序键比较。 */ (left, right) => (
    right.last_message_at - left.last_message_at || right.chat_id.localeCompare(left.chat_id)
  ));
};

/** 对端普通入站消息到达时，把此前同会话的已发送出站消息同步为已读。 */
export const markOutgoingMessagesReadByIncoming = (current: ChatMessage[], incoming: ChatMessage): ChatMessage[] => {
  if (incoming.direction !== 'incoming' || incoming.message_type === 'system' || incoming.sent_at <= 0) return current;
  // readAt 保存平台提供的有效入站消息时间，避免用本机时钟对乱序消息做错误已读推断。
  const readAt = incoming.sent_at;
  return current.map(/* 当前回调把已被对端后续消息确认的出站消息更新为已读。 */ message => (
    message.chat_id === incoming.chat_id
    && message.direction === 'outgoing'
    && message.status === 'sent'
    && message.sent_at <= readAt
      ? { ...message, read_status: 2, read_at: readAt }
      : message
  ));
};

/** 判断 Chat 请求响应是否仍属于当前账号和会话。 */
export const isCurrentChatRequest = (currentSequence: number, requestSequence: number, signal: AbortSignal): boolean => (
  currentSequence === requestSequence && !signal.aborted
);

/** 判断错误是否来自请求主动取消。 */
export const isChatAbortError = (error: unknown): boolean => error instanceof Error && error.message === '请求已取消';

/** 将聊天时间戳格式化为列表时间。 */
export const formatClock = (value: number): string => {
  if (!value) return '';
  // date 日期。
  const date = new Date(value < 10_000_000_000 ? value * 1000 : value);
  // today 今天日期。
  const today = new Date();
  if (date.toDateString() === today.toDateString()) {
    return date.toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit', hour12: false });
  }
  return date.toLocaleDateString('zh-CN', { month: '2-digit', day: '2-digit' });
};

/** 将聊天时间戳格式化为消息详情时间。 */
export const messageTime = (value: number): string => {
  // date 日期。
  const date = new Date(value < 10_000_000_000 ? value * 1000 : value);
  return date.toLocaleString('zh-CN', { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false });
};

/** ChatMessageProvenance 是判断 AI 标记所需的最小消息字段，避免依赖完整消息模型。 */
export interface ChatMessageProvenance {
  /** direction 是消息方向，只有出站消息可能由 AI 产生。 */
  direction: string;
  /** source 是消息来源，缺失表示旧响应未标注。 */
  source?: string;
}

/** isAIMessage 判断一条消息是否由 AI 自动回复产生；旧响应缺失 source 时视为未标注。 */
export const isAIMessage = (message: ChatMessageProvenance): boolean =>
  message.direction === 'outgoing' && message.source === 'ai';

/** shouldShowAIBadge 只在连续 AI 回合的首条渲染徽标，避免长对话重复标记。 */
export const shouldShowAIBadge = (messages: ChatMessageProvenance[], index: number): boolean =>
  isAIMessage(messages[index]) && messages[index - 1]?.source !== 'ai';

/** AI 诊断结论文案：标题、说明与可选动作，供抽屉直接渲染。 */
export interface AIDiagnosisHeadline {
  /** title 是结论标题。 */
  title: string;
  /** detail 是一句话解释。 */
  detail: string;
  /** action 是建议动作；为空表示无需动作。 */
  action?: string;
}

/** aiDiagnosisHeadline 把三态结论与原因码翻译成运营可读的提示。 */
export const aiDiagnosisHeadline = (state: string, reason: string): AIDiagnosisHeadline => {
  if (state === 'no-item') {
    return { title: '未接管 · 未关联商品', detail: '会话未关联商品，AI 在准入层即被跳过，不产生决策记录。', action: '去关联商品' };
  }
  if (state === 'no-decision-trace') {
    return reason === 'platform_unresolved'
      ? { title: '未接管 · 商品未同步', detail: '商品不在本地商品库，已尝试回补；回补完成前不会接管。', action: '去商品同步' }
      : { title: '未接管 · 无归因记录', detail: '该会话在统计窗口内没有任何决策记录，可能是历史会话或准入层直接跳过。' };
  }
  // reasonCopy 是决策原因码对应的中文说明，未收录的原因码原样展示。
  const reasonCopy: Record<string, AIDiagnosisHeadline> = {
    taken: { title: '已接管', detail: '最近一轮由 AI 生成回复。' },
    'no-intent': { title: '未接管 · 意图未命中', detail: '买家问了，但意图不在白名单，属「正常但不回复」。', action: '去补 intents' },
    negative: { title: '未接管 · 合规拦截', detail: '命中全局负向词（投诉、站外引流、退款、转人工等）。', action: '去看负向词表' },
    'extra-negative': { title: '未接管 · 商品级拦截', detail: '命中该商品的额外负向词。', action: '去看商品负向词' },
    'item-sync-requested': { title: '未接管 · 商品回补中', detail: '商品不在本地库，已发起单商品回补。', action: '去商品同步' },
    'item-sync-failed': { title: '未接管 · 回补失败', detail: '商品回补失败或超时，已进入负缓存期。', action: '去商品同步' },
    'master-off': { title: '未接管 · 全局总闸关闭', detail: 'AI 总闸已关闭，所有账号的自动回复停止。', action: '去开总闸' },
    'account-off': { title: '未接管 · 账号已关闭', detail: '该账号单独关闭了 AI 回复。', action: '去开账号开关' },
  };
  return reasonCopy[reason] ?? { title: '未接管', detail: reason ? `原因码：${reason}` : '没有可用的归因信息。' };
};

/** isAIPaused 判断会话级 AI 暂停是否生效：-1 表示一直暂停，正数表示暂停到该 Unix 秒。 */
export const isAIPaused = (until: number | undefined, now: number = Date.now()): boolean => {
  if (!until) return false;
  if (until === -1) return true;
  return until * 1000 > now;
};
