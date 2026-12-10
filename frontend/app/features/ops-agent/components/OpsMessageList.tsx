import { Bot, Boxes, Check, ClipboardCheck, Copy, PackageSearch, SlidersHorizontal } from 'lucide-react';
import React from 'react';
import { formatLocalDateTime } from '../../../../dateTime';
import { MessageBubble } from '../../../../shared/chat/MessageBubble';
import { renderMarkdown } from '../../../../shared/chat/renderMarkdown';
import type { MessageBubbleRole } from '../../../../shared/chat/MessageBubble';
import type { OpsPendingActionView, OpsThreadMessageView } from '../models';
import { sanitizeOpsContent } from '../lib/sanitize';
import type { OpsStreamingState } from '../state';
import { OpsTurnTrace } from './OpsTurnTrace';
import { PendingActionCard } from './PendingActionCard';

/** OpsQuickPrompt 是一条预置指令：点击只填入输入框，不直接发送。 */
export interface OpsQuickPrompt {
  /** text 是填入输入框的指令正文。 */
  text: string;
}

/** OPS_QUICK_PROMPTS 是空会话页展示的常用运营指令，全部对应 Agent 已具备的只读探查能力。 */
const OPS_QUICK_PROMPTS: OpsQuickPrompt[] = [
  { text: '做一次今日巡检，汇总需要我处理的异常' },
  { text: '列出待发货与异常订单，给出处置建议' },
  { text: '检查卡密低库存的卡券组，给出补货优先级' },
  { text: '体检 AI 回复与议价配置，指出冲突项' },
];

/** QUICK_PROMPT_ICONS 按指令顺序给出对应图标，保持图标与语义一一对应。 */
const QUICK_PROMPT_ICONS = [ClipboardCheck, PackageSearch, Boxes, SlidersHorizontal];

/** messageTime 把消息时间渲染为 HH:mm；时刻缺失或非法时保留原占位。 */
const messageTime = (createdAt: number): string => {
  // formatted 是本地时间全量文本，固定为 YYYY-MM-DD HH:mm:ss。
  const formatted = formatLocalDateTime(createdAt);
  return formatted.length >= 16 ? formatted.slice(11, 16) : formatted;
};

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
  /** threadLabel 是当前线程的展示日期文案，渲染在消息流顶部的分隔行。 */
  threadLabel?: string;
  /** readOnlyHint 为真时在分隔行旁标注历史只读。 */
  readOnlyHint?: boolean;
  /** onLoadOlder 触发加载更早一页消息。 */
  onLoadOlder: () => void;
  /** onConfirm 确认并执行指定待确认动作。 */
  onConfirm: (actionId: number) => void;
  /** onCancel 取消指定待确认动作。 */
  onCancel: (actionId: number) => void;
  /** onPickPrompt 在空会话点击预置指令时把正文填回输入框。 */
  onPickPrompt?: (text: string) => void;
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

/** OpsMessageList 渲染运营线程消息、关联确认卡片、流式过程与空会话引导。 */
export const OpsMessageList: React.FC<OpsMessageListProps> = ({
  messages,
  pendingActions,
  hasMore,
  loading = false,
  streaming,
  threadLabel = '',
  readOnlyHint = false,
  onLoadOlder,
  onConfirm,
  onCancel,
  onPickPrompt,
  scrollRef,
  onScroll,
}) => {
  // copiedId 是刚刚复制成功的消息主键；用于把复制按钮短暂切换成对勾。
  const [copiedId, setCopiedId] = React.useState<number | null>(null);

  React.useEffect(/* 复制成功后 1.5 秒清除对勾状态，避免长期停留在已完成样式。 */ () => {
    if (copiedId === null) return undefined;
    // timer 是本条消息对勾状态的复位定时器。
    const timer = setTimeout(/* 复位回调清除复制成功标记。 */ () => setCopiedId(null), 1500);
    return /* 清理回调在状态变化或卸载时取消定时器。 */ () => clearTimeout(timer);
  }, [copiedId]);

  /** handleCopy 把净化后的 Agent 回复正文写入剪贴板；环境不支持时保持原状。 */
  const handleCopy = async (id: number, content: string): Promise<void> => {
    try {
      await navigator.clipboard.writeText(content);
      setCopiedId(id);
    } catch {
      // 剪贴板不可用（非安全上下文或权限被拒）时静默失败，不打断阅读。
    }
  };

  // blank 表示当前线程没有任何消息且没有流式内容，需要展示空会话引导。
  const blank = !loading && messages.length === 0 && !streaming?.content && (!streaming || streaming.tools.length === 0);

  return (
    <div
      ref={scrollRef}
      onScroll={/* 滚动回调把贴底状态同步给自动滚动 Hook。 */ onScroll}
      className="min-h-0 flex-1 overflow-y-auto px-4 py-4"
      data-testid="ops-message-list"
    >
      {hasMore ? (
        <div className="mb-3 flex justify-center">
          <button
            type="button"
            onClick={/* 点击加载更早一页消息。 */ onLoadOlder}
            disabled={loading}
            className="rounded-full border border-slate-200 bg-white px-3 py-1 text-[11px] font-bold text-slate-500 shadow-sm transition-colors hover:text-slate-800 disabled:opacity-50"
          >
            {loading ? '加载中...' : '加载更早消息'}
          </button>
        </div>
      ) : null}

      {blank ? <OpsEmptyThread onPickPrompt={onPickPrompt} /> : null}

      {!blank ? (
        <div className="mx-auto flex w-full max-w-3xl flex-col gap-4">
          {threadLabel ? (
            <div className="flex items-center gap-3 text-[11px] font-semibold text-slate-400">
              <span className="h-px flex-1 bg-slate-200" />
              {threadLabel}
              {readOnlyHint ? <span className="rounded bg-slate-200/70 px-1.5 py-0.5 text-[10px] font-bold text-slate-500">只读</span> : null}
              <span className="h-px flex-1 bg-slate-200" />
            </div>
          ) : null}

          {loading && messages.length === 0 ? (
            <div className="py-2 text-xs text-slate-400" role="status">加载消息中...</div>
          ) : null}

          {messages.map(/* message 是当前渲染的单条线程消息。 */ message => {
            // action 是消息关联的待确认动作；pendingActionId 为 0 或动作缺失时不渲染卡片。
            const action = message.pendingActionId > 0
              ? pendingActions.find(/* item 是当前比较的动作项，主键命中即关联。 */ item => item.id === message.pendingActionId)
              : undefined;
            // copied 表示该条 Agent 回复刚刚复制成功。
            const copied = copiedId === message.id;
            // 只有 Agent 回复可能带模型工具标记；管理员与系统消息可能是人工粘贴的日志原文。
            // content 是 Agent 回复净化后的正文，非 Agent 消息保持原文。
            const content = message.actor === 'agent' ? sanitizeOpsContent(message.content) : message.content;
            return (
              <div key={message.id} className="space-y-2">
                {message.actor === 'agent' ? (
                  <div className="group flex justify-start gap-3" data-testid="ops-message-agent">
                    <div className="mt-0.5 flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-accent-100 text-accent-700 ring-2 ring-white">
                      <Bot className="h-4 w-4" />
                    </div>
                    <div className="min-w-0 flex-1">
                      <div className="mb-1 flex items-center gap-2 text-[11px] text-slate-400">
                        <span className="font-bold text-slate-600">运营 Agent</span>
                        <span className="rounded bg-accent-100 px-1 text-[10px] font-bold text-accent-700">AI</span>
                        <span>{messageTime(message.createdAt)}</span>
                        <button
                          type="button"
                          aria-label={copied ? '已复制回复' : '复制回复'}
                          onClick={/* 点击把该条回复净化后的正文写入剪贴板。 */ () => void handleCopy(message.id, content)}
                          className="ml-auto flex h-6 w-6 items-center justify-center rounded text-slate-400 opacity-100 transition-opacity hover:bg-white hover:text-slate-700 md:opacity-0 md:focus:opacity-100 md:group-hover:opacity-100"
                        >
                          {copied ? <Check className="h-3.5 w-3.5 text-success-600" /> : <Copy className="h-3.5 w-3.5" />}
                        </button>
                      </div>
                      <div className="space-y-1.5 rounded-2xl border border-slate-200 bg-white px-4 py-3 text-sm leading-7 text-slate-800 shadow-sm">
                        {renderMarkdown(content)}
                      </div>
                    </div>
                  </div>
                ) : (
                  <MessageBubble
                    role={actorRole(message.actor)}
                    author={message.actor === 'admin' ? '管理员' : undefined}
                    timestamp={messageTime(message.createdAt)}
                    testId={`ops-message-${message.actor}`}
                  >
                    {message.content}
                  </MessageBubble>
                )}
                {action ? <PendingActionCard action={action} onConfirm={onConfirm} onCancel={onCancel} /> : null}
              </div>
            );
          })}

          {streaming && (streaming.content !== '' || streaming.tools.length > 0) ? (
            <div className="space-y-2" data-testid="ops-streaming-turn" aria-live="polite">
              <OpsTurnTrace steps={streaming.tools} />
              {streaming.content !== '' ? (
                <div className="flex justify-start gap-3" data-testid="ops-message-streaming">
                  <div className="mt-0.5 flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-accent-100 text-accent-700 ring-2 ring-white">
                    <Bot className="h-4 w-4" />
                  </div>
                  <div className="min-w-0 flex-1">
                    <div className="mb-1 flex items-center gap-2 text-[11px] text-slate-400">
                      <span className="font-bold text-slate-600">运营 Agent</span>
                      <span className="font-semibold text-brand-600">正在生成</span>
                    </div>
                    <div className="space-y-1.5 rounded-2xl border border-slate-200 bg-white px-4 py-3 text-sm leading-7 text-slate-800 shadow-sm">
                      {renderMarkdown(sanitizeOpsContent(streaming.content))}
                      <span className="ml-0.5 inline-block h-4 w-[2px] animate-pulse bg-brand-500 align-middle" aria-hidden="true" />
                    </div>
                  </div>
                </div>
              ) : (
                <div className="flex items-center gap-2 pl-10 text-xs text-slate-500" role="status">
                  <span>正在思考</span>
                  <span className="flex gap-1" aria-hidden="true">
                    {[0, 1, 2].map(/* index 是跳动圆点的序号，用延迟错开动画。 */ index => (
                      <span key={index} className="h-1 w-1 animate-bounce rounded-full bg-slate-400" style={{ animationDelay: `${index * 120}ms` }} />
                    ))}
                  </span>
                </div>
              )}
            </div>
          ) : null}
        </div>
      ) : null}
    </div>
  );
};

/** OpsEmptyThreadProps 是空会话引导的输入契约。 */
export interface OpsEmptyThreadProps {
  /** onPickPrompt 在点击预置指令时把正文填回输入框；缺省时指令不可点击。 */
  onPickPrompt?: (text: string) => void;
}

/** OpsEmptyThread 渲染空会话的首屏引导：能力说明与四条常用运营指令。 */
export const OpsEmptyThread: React.FC<OpsEmptyThreadProps> = ({ onPickPrompt }) => (
  <div className="mx-auto flex min-h-[68%] w-full max-w-2xl flex-col items-center justify-center gap-5 py-8 text-center">
    <div className="flex h-14 w-14 items-center justify-center rounded-2xl bg-gradient-to-br from-brand-500 to-brand-700 text-white shadow-brand-active">
      <Bot className="h-7 w-7" />
    </div>
    <div className="space-y-1.5">
      <h3 className="text-lg font-black tracking-tight text-slate-900">把店铺运营交给对话</h3>
      <p className="mx-auto max-w-md text-xs leading-6 text-slate-500">
        查账号、订单、商品、销量与 AI 配置；任何写操作都会先变成确认卡片，你点头之后才会执行。
      </p>
    </div>
    {onPickPrompt ? (
      <div className="grid w-full gap-2 sm:grid-cols-2">
        {OPS_QUICK_PROMPTS.map(/* prompt 是当前渲染的预置指令。 */ (prompt, index) => {
          // Icon 是该指令对应的图标组件。
          const Icon = QUICK_PROMPT_ICONS[index] ?? ClipboardCheck;
          return (
            <button
              key={prompt.text}
              type="button"
              onClick={/* 点击把预置指令填入输入框，由管理员确认后再发送。 */ () => onPickPrompt(prompt.text)}
              className="flex items-start gap-2 rounded-xl border border-slate-200 bg-white px-3 py-2.5 text-left text-xs font-semibold leading-5 text-slate-600 shadow-sm transition-colors hover:border-brand-200 hover:text-brand-700"
            >
              <Icon className="mt-0.5 h-4 w-4 shrink-0 text-brand-500" />
              {prompt.text}
            </button>
          );
        })}
      </div>
    ) : null}
    <p className="text-[11px] text-slate-400">Enter 发送 · Shift+Enter 换行 · 运行中可随时停止</p>
  </div>
);

export default OpsMessageList;
