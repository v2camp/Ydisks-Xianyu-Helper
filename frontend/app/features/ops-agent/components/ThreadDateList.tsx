import React from 'react';
import { formatLocalDateTime } from '../../../../dateTime';
import type { OpsThreadView } from '../models';

/** ThreadDateListProps 是运营线程日期列表的输入契约。 */
export interface ThreadDateListProps {
  /** threads 是待展示的运营线程列表，可同时包含今日与历史线程。 */
  threads: OpsThreadView[];
  /** selectedThreadId 是当前选中线程主键；null 表示尚未选中。 */
  selectedThreadId: number | null;
  /** today 是浏览器本地今日日期 YYYY-MM-DD，用于标记历史线程。 */
  today: string;
  /** loading 表示线程列表是否正在读取。 */
  loading?: boolean;
  /** onSelect 在用户点击线程时切换当前线程。 */
  onSelect: (thread: OpsThreadView) => void;
}

/** ThreadDateList 按日期倒序渲染运营线程，展示选中态与历史只读标记。 */
export const ThreadDateList: React.FC<ThreadDateListProps> = ({ threads, selectedThreadId, today, loading = false, onSelect }) => {
  // sortedThreads 是按日期倒序排列的线程副本，同一天再按主键倒序稳定排序。
  const sortedThreads = [...threads].sort(/* 排序回调按日期与主键倒序保证最新线程在最上方。 */ (left, right) => {
    // byDate 是两条线程日期的比较结果，非零时优先按日期排序。
    const byDate = right.threadDate.localeCompare(left.threadDate);
    return byDate !== 0 ? byDate : right.id - left.id;
  });

  return (
    <div className="flex min-h-0 flex-1 flex-col" data-testid="thread-date-list">
      {loading && sortedThreads.length === 0 ? (
        <div className="px-4 py-6 text-sm text-slate-400" role="status">加载线程中...</div>
      ) : null}
      {!loading && sortedThreads.length === 0 ? (
        <div className="px-4 py-6 text-sm text-slate-400">暂无会话</div>
      ) : null}
      <ul className="min-h-0 flex-1 divide-y divide-slate-100 overflow-y-auto">
        {sortedThreads.map(/* thread 是当前渲染的运营线程摘要。 */ thread => {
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
                className={`w-full px-4 py-3 text-left transition-colors ${active ? 'bg-brand-50' : 'hover:bg-white'}`}
              >
                <div className="flex items-center justify-between gap-2">
                  <span className="text-sm font-bold text-slate-900">{thread.threadDate}</span>
                  {historical ? (
                    <span className="shrink-0 rounded-full bg-slate-200 px-2 py-0.5 text-[10px] font-bold text-slate-600">历史</span>
                  ) : null}
                </div>
                <div className="mt-1 flex items-center justify-between gap-2">
                  <span className="truncate text-xs text-slate-500">{thread.lastMessagePreview || '暂无消息'}</span>
                  <span className="shrink-0 text-[10px] text-slate-400">{formatLocalDateTime(thread.lastMessageAt)}</span>
                </div>
              </button>
            </li>
          );
        })}
      </ul>
    </div>
  );
};

export default ThreadDateList;
