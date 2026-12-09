import React from 'react';
import { notificationLevelMeta,notificationLevelOrder,unreadCountOfFilter } from '../notificationLevels';
import type { NotificationLevelFilter,NotificationUnreadCounts } from '../notificationLevels';

/** NotificationLevelTabsProps 描述通知级别分类标签的选中态、未读数与切换回调。 */
export interface NotificationLevelTabsProps {
  /** value 是当前选中的级别筛选值。 */
  value: NotificationLevelFilter;
  /** counts 保存三档未读条数，用于在每个标签上展示对应未读数。 */
  counts: NotificationUnreadCounts;
  /** onChange 在用户切换分类时接收新的筛选值。 */
  onChange: (filter: NotificationLevelFilter) => void;
}

// NotificationLevelTabs 渲染全部、严重、警告、提示四档分类标签，并按档展示未读数。
export const NotificationLevelTabs: React.FC<NotificationLevelTabsProps> = ({ value, counts, onChange }) => (
  <div className="flex flex-wrap gap-2" role="tablist" aria-label="通知级别筛选">
    {notificationLevelOrder.map(
      // filter 是当前渲染的筛选值。
      filter => {
        // meta 保存当前筛选值的文案与语义色。
        const meta = notificationLevelMeta[filter];
        // active 表示当前标签是否被选中。
        const active = value === filter;
        // unread 是当前筛选值对应的未读条数。
        const unread = unreadCountOfFilter(counts, filter);
        return (
          <button
            key={filter}
            type="button"
            role="tab"
            aria-selected={active}
            onClick={/* 点击后切换到当前级别分类。 */ () => onChange(filter)}
            className={`inline-flex items-center gap-2 rounded-xl px-3.5 py-2 text-sm font-bold transition-colors ${active ? meta.chipClassName : 'bg-gray-100 text-gray-600 hover:bg-gray-200'}`}
          >
            <span>{meta.label}</span>
            {unread > 0 && <span className="rounded-full bg-white/80 px-1.5 py-0.5 text-xs font-extrabold text-inherit">{unread}</span>}
          </button>
        );
      },
    )}
  </div>
);
