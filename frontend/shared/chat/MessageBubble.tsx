import React from 'react';
import { AI_MESSAGE_BUBBLE_STYLE } from '../ui/tokens';

/** MessageTone 是本人消息的气泡语气：default 为品牌色，ai 为 AI 生成浅底。 */
export type MessageTone = 'default' | 'ai';

/** MessageBubbleRole 是消息在会话中的展示方向。 */
export type MessageBubbleRole = 'incoming' | 'outgoing' | 'system';

/** MessageBubbleProps 描述通用消息气泡。 */
export interface MessageBubbleProps {
  /** role 决定左右对齐与配色。 */
  role: MessageBubbleRole;
  /** author 是气泡上方的发送者名称。 */
  author?: string;
  /** authorBadge 是发送者名称后的徽标节点，例如 AI 标记。 */
  authorBadge?: React.ReactNode;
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
  /** tone 是本人消息的气泡语气；对方与系统消息忽略该字段。 */
  tone?: MessageTone;
  /** className 是外层容器的附加类名，供调用方做定位高亮等临时标记。 */
  className?: string;
  /** contentClassName 是内容容器的额外样式。 */
  contentClassName?: string;
  /** testId 是测试定位标识。 */
  testId?: string;
}

/** MessageBubble 渲染系统提示、对方消息与本人消息的统一外壳。 */
export const MessageBubble: React.FC<MessageBubbleProps> = ({
  role,
  author,
  authorBadge,
  avatar,
  timestamp,
  status,
  children,
  bare = false,
  tone = 'default',
  className,
  contentClassName,
  testId,
}) => {
  if (role === 'system') {
    return (
      <div className={`flex justify-center py-1 ${className ?? ''}`} data-testid={testId}>
        <div className={`max-w-[82%] whitespace-pre-wrap break-words rounded-xl border border-slate-200 bg-slate-100 px-4 py-2 text-center text-xs leading-5 text-slate-500 ${contentClassName ?? ''}`}>
          {children}
          {timestamp ? <div className="mt-1 text-[10px] text-slate-400">{timestamp}</div> : null}
        </div>
      </div>
    );
  }

  // outgoing 表示消息是否由当前账号发出。
  const outgoing = role === 'outgoing';

  return (
    <div className={`flex items-end gap-2.5 ${outgoing ? 'justify-end' : 'justify-start'} ${className ?? ''}`} data-testid={testId}>
      {!outgoing && avatar ? <div className="h-9 w-9 shrink-0 overflow-hidden rounded-full bg-slate-200 ring-2 ring-white">{avatar}</div> : null}
      <div className={`max-w-[72%] ${outgoing ? 'items-end' : 'items-start'} flex flex-col`}>
        {author ? <div className="mb-1 flex items-center gap-1 px-1 text-[10px] font-semibold text-slate-400">{author}{authorBadge}</div> : null}
        {bare ? (
          <div className={contentClassName}>{children}</div>
        ) : (
          <div className={`whitespace-pre-wrap break-words rounded-2xl px-4 py-2.5 text-sm leading-6 shadow-sm ${outgoing ? `rounded-br-md ${tone === 'ai' ? AI_MESSAGE_BUBBLE_STYLE : 'bg-brand-500 text-white'}` : 'rounded-bl-md border border-slate-200 bg-white text-slate-800'} ${contentClassName ?? ''}`}>{children}</div>
        )}
        {timestamp || status ? (
          <div className="mt-1 flex items-center gap-1 text-[10px] text-slate-400">
            {timestamp}
            {status}
          </div>
        ) : null}
      </div>
      {outgoing && avatar ? <div className="h-9 w-9 shrink-0 overflow-hidden rounded-full bg-brand-100 ring-2 ring-white">{avatar}</div> : null}
    </div>
  );
};

export default MessageBubble;
