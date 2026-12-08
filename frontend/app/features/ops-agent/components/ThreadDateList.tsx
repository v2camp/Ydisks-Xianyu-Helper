import { Lock, RefreshCw } from 'lucide-react';
import React from 'react';
import { formatLocalDateTime } from '../../../../dateTime';
import type { OpsThreadView } from '../models';
import { groupThreads, threadDateTitle } from '../state';

/** ThreadDateListProps 是运营线程日期列表的输入契约。 */
export interface ThreadDateListProps {
  /** threads 是待展示的运营线程列表，可同时包含今日与历史线程。 */
  threads: OpsThreadView[];
  /** selectedThreadId 是当前选中线程主键；null 表示尚未选中。 */
  selectedThreadId: number | null;
  /** today 是浏览器本地今日日期 YYYY-MM-DD，用于相对日期与分组。 */
  today: string;
  /** loading 表示线程列表是否正在读取。 */
  loading?: boolean;
  /** onSelect 在用户点击线程时切换当前线程。 */
  onSelect: (thread: OpsThreadView) => void;
  /** onRefresh 存在时在列表头部渲染刷新入口；缺省不渲染。 */
  onRefresh?: () => void;
}

/** threadClock 把毫秒时间渲染为 HH:mm 时刻；0 或非法值返回空串。 */
const threadClock = (value: number): string => {
  if (!value) return '';
  // formatted 是本地时间全量文本，固定为 YYYY-MM-DD HH:mm:ss。
  const formatted = formatLocalDateTime(value);
  return formatted.length >= 16 ? formatted.slice(11, 16) : '';
};

/** ThreadDateList 按今天、近 7 天、更早分组渲染线程，并标记选中态与历史只读。 */
export const ThreadDateList: React.FC<ThreadDateListProps> = ({
  threads,
  selectedThreadId,
  today,
  loading = false,
  onSelect,
  onRefresh,
}) => {
  // groups 是按日期远近聚合后的线程分组，空分组不出现。
  const groups = groupThreads(threads, today);

  return (
    <div className="flex min-h-0 flex-1 flex-col" data-testid="thread-date-list">
      <div className="flex items-center justify-between gap-2 border-b border-slate-200 px-3 py-2">
        <span className="text-[11px] font-bold tracking-wide text-slate-400">会话记录</span>
        {onRefresh ? (
          <button
            type="button"
            aria-label="刷新会话列表"
            onClick={/* 点击重新读取线程列表并保留当前线程。 */ onRefresh}
            className="flex h-7 w-7 items-center justify-center rounded-lg text-slate-400 transition-colors hover:bg-white hover:text-slate-700"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
          </button>
        ) : null}
      </div>

      {loading && groups.length === 0 ? (
        <div className="px-4 py-6 text-sm text-slate-400" role="status">加载线程中...</div>
      ) : null}
      {!loading && groups.length === 0 ? (
        <div className="flex flex-1 flex-col items-center justify-center gap-1 px-4 text-center">
          <p className="text-sm font-semibold text-slate-500">暂无会话</p>
          <p className="text-[11px] text-slate-400">今天的第一条消息会自动创建会话</p>
        </div>
      ) : null}

      <div className="min-h-0 flex-1 overflow-y-auto px-2 pb-3 pt-1">
        {groups.map(/* group 是当前渲染的线程分组。 */ group => (
          <section key={group.key} aria-label={group.label}>
            <h3 className="px-2 pb-1 pt-2 text-[10px] font-bold tracking-wider text-slate-400">{group.label}</h3>
            <ul className="space-y-0.5">
              {group.threads.map(/* thread 是当前渲染的线程摘要。 */ thread => {
                // active 表示该线程是否为当前选中项。
                const active = thread.id === selectedThreadId;
                // historical 表示该线程不是今日线程，进入后只读。
                const historical = thread.threadDate !== today;
                return (
                  <li key={thread.id}>
                    <button
                      type="button"
                      aria-pressed={active}
                      onClick={/* 点击切换当前线程并加载其消息与动作。 */ () => onSelect(thread)}
                      data-testid="thread-date-item"
                      className={`flex w-full flex-col gap-0.5 rounded-lg px-2.5 py-2 text-left transition-colors ${active ? 'bg-white shadow-chat-active' : 'hover:bg-white/70'}`}
                    >
                      <span className="flex items-baseline justify-between gap-2">
                        <span className={`truncate text-sm ${active ? 'font-bold text-slate-900' : 'font-semibold text-slate-700'}`}>
                          {threadDateTitle(thread.threadDate)}
                        </span>
                        <span className="shrink-0 text-[10px] font-medium text-slate-400">{threadClock(thread.lastMessageAt)}</span>
                      </span>
                      <span className="flex items-center gap-1.5">
                        {historical ? (
                          <span className="inline-flex shrink-0 items-center gap-0.5 rounded bg-slate-200/70 px-1 text-[10px] font-bold text-slate-500">
                            <Lock className="h-2.5 w-2.5" />
                            只读
                          </span>
                        ) : null}
                        <span className={`truncate text-[11px] ${active ? 'text-slate-500' : 'text-slate-400'}`}>
                          {thread.lastMessagePreview || '暂无消息'}
                        </span>
                      </span>
                    </button>
                  </li>
                );
              })}
            </ul>
          </section>
        ))}
      </div>
    </div>
  );
};

export default ThreadDateList;
