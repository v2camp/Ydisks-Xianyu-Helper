import React from 'react';
import { formatLocalDateTime } from '../../../../dateTime';
import { MessageBubble } from '../../../../shared/chat/MessageBubble';
import { renderMarkdown } from '../../../../shared/chat/renderMarkdown';
import type { MessageBubbleRole } from '../../../../shared/chat/MessageBubble';
import { OpsTurnTrace } from './OpsTurnTrace';
import { PendingActionCard } from './PendingActionCard';
import type { OpsPendingActionView,OpsThreadMessageView } from '../models';
import type { OpsStreamingState } from '../state';

/** OpsMessageListProps 是运营消息流的输入契约。 */
export interface OpsMessageListProps {
  /** messages 是当前线程按时间正序的消息列表。 */
  messages: OpsThreadMessageView[];
  /** pendingActions 是当前线程的待确认动作，用于按主键与消息关联。 */
  pendingActions: OpsPendingActionView[];
  /** hasMore 表示是否还有更早消息可加载。 */
  hasMore: boolean;
  /** loading 表示消息是否正在读取。 */
  loading?: boolean;
  /** streaming 是本回合的流式过程；正文为空时不渲染临时气泡。 */
  streaming?: OpsStreamingState;
  /** onLoadOlder 触发加载更早一页消息。 */
  onLoadOlder: () => void;
  /** onConfirm 确认并执行指定待确认动作。 */
  onConfirm: (actionId: number) => void;
  /** onCancel 取消指定待确认动作。 */
  onCancel: (actionId: number) => void;
  /** scrollRef 是消息滚动容器引用，由页面自动滚动 Hook 提供。 */
  scrollRef?: React.RefObject<HTMLDivElement | null>;
  /** onScroll 在滚动时交给自动滚动 Hook 更新贴底状态。 */
  onScroll?: () => void;
}

/** actorRole 把发言方映射为消息气泡方向：管理员右、Agent 左、系统居中。 */
const actorRole = (actor: OpsThreadMessageView['actor']): MessageBubbleRole => {
  if (actor === 'admin') return 'outgoing';
  if (actor === 'agent') return 'incoming';
  return 'system';
};

/** actorAuthor 返回气泡上方的发送者名称；系统消息不显示作者。 */
const actorAuthor = (actor: OpsThreadMessageView['actor']): string | undefined => {
  if (actor === 'admin') return '管理员';
  if (actor === 'agent') return '运营 Agent';
  return undefined;
};

/** OpsMessageList 渲染运营线程消息、关联的确认卡片与加载更早消息入口。 */
export const OpsMessageList: React.FC<OpsMessageListProps> = ({
  messages,
  pendingActions,
  hasMore,
  loading = false,
  streaming,
  onLoadOlder,
  onConfirm,
  onCancel,
  scrollRef,
  onScroll,
}) => (
  <div
    ref={scrollRef}
    onScroll={/* 滚动回调把贴底状态同步给自动滚动 Hook。 */ onScroll}
    className="min-h-0 flex-1 space-y-3 overflow-y-auto px-4 py-4"
    data-testid="ops-message-list"
  >
    {hasMore ? (
      <button
        type="button"
        onClick={/* 点击加载更早一页消息。 */ onLoadOlder}
        disabled={loading}
        className="mx-auto block rounded-lg bg-white px-3 py-1.5 text-xs font-bold text-slate-600 ring-1 ring-slate-200 hover:bg-slate-50 disabled:opacity-50"
      >
        {loading ? '加载中...' : '加载更早'}
      </button>
    ) : null}

    {loading && messages.length === 0 ? <div className="text-sm text-slate-400" role="status">加载消息中...</div> : null}
    {!loading && messages.length === 0 ? <div className="text-sm text-slate-400">暂无消息</div> : null}

    {messages.map(/* message 是当前渲染的单条线程消息。 */ message => {
      // action 是消息关联的待确认动作；pendingActionId 为 0 或动作缺失时不渲染卡片。
      const action = message.pendingActionId > 0
        ? pendingActions.find(/* item 是当前比较的动作项，主键命中即关联。 */ item => item.id === message.pendingActionId)
        : undefined;
      return (
        <div key={message.id} className="space-y-2">
          <MessageBubble
            role={actorRole(message.actor)}
            author={actorAuthor(message.actor)}
            timestamp={formatLocalDateTime(message.createdAt)}
            testId={`ops-message-${message.actor}`}
          >
            {message.actor === 'agent' ? renderMarkdown(message.content) : message.content}
          </MessageBubble>
          {action ? <PendingActionCard action={action} onConfirm={onConfirm} onCancel={onCancel} /> : null}
        </div>
      );
    })}

    {streaming && (streaming.content !== '' || streaming.tools.length > 0) ? (
      <div className="space-y-2" data-testid="ops-streaming-turn">
        <OpsTurnTrace steps={streaming.tools} />
        {streaming.content !== '' ? (
          <MessageBubble role="incoming" author="运营 Agent" testId="ops-message-streaming">
            {renderMarkdown(streaming.content)}
          </MessageBubble>
        ) : null}
      </div>
    ) : null}
  </div>
);

export default OpsMessageList;
