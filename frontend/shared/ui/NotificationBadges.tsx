import React from 'react';

/** NotificationBadgeLevel 是徽章对应的三档通知级别，与后端 level 取值一致。 */
export type NotificationBadgeLevel = 'critical' | 'warn' | 'info';

/** NotificationBadgeCounts 保存三档通知未读条数，数值均为非负整数。 */
export interface NotificationBadgeCounts {
  /** critical 是严重级别未读条数。 */
  critical: number;
  /** warn 是警告级别未读条数。 */
  warn: number;
  /** info 是提示级别未读条数。 */
  info: number;
}

/** NotificationBadgesProps 描述 logo 处三色未读徽章的展示与点击回调。 */
export interface NotificationBadgesProps {
  /** counts 保存三档未读条数。 */
  counts: NotificationBadgeCounts;
  /** onSelect 在点击某一档徽章时接收对应级别，用于跳转通知中心分类。 */
  onSelect: (level: NotificationBadgeLevel) => void;
  /** compact 表示侧边栏折叠态，此时只显示色点与未读数，隐藏级别文案。 */
  compact?: boolean;
}

// badgeLevels 定义徽章从左到右的顺序与视觉语义：红=严重、黄=警告、绿=提示。
const badgeLevels: readonly { /** level 是徽章对应的通知级别。 */ level: NotificationBadgeLevel; /** label 是级别中文文案。 */ label: string; /** dotClass 是色点使用的语义色背景类名。 */ dotClass: string }[] = [
  { level: 'critical', label: '严重', dotClass: 'bg-danger-500' },
  { level: 'warn', label: '警告', dotClass: 'bg-warning-500' },
  { level: 'info', label: '提示', dotClass: 'bg-success-500' },
];

// NotificationBadges 在左上角 logo 处渲染红黄绿三档未读徽章，每档可点击跳转到对应分类。
export const NotificationBadges: React.FC<NotificationBadgesProps> = ({ counts, onSelect, compact = false }) => (
  <div className={`flex items-center ${compact ? 'flex-col gap-0.5' : 'gap-1.5'}`} role="group" aria-label="通知未读分级">
    {badgeLevels.map(
      // item 是当前渲染的级别定义。
      item => {
        // unread 是当前级别的未读条数。
        const unread = counts[item.level];
        // muted 表示当前级别没有未读，需要弱化展示。
        const muted = unread <= 0;
        return (
          <button
            key={item.level}
            type="button"
            onClick={/* 点击后跳转到该级别对应的通知分类。 */ () => onSelect(item.level)}
            title={`${item.label}通知 ${unread} 条未读，点击查看`}
            aria-label={`${item.label}通知 ${unread} 条未读，点击查看`}
            className={`inline-flex items-center gap-1 rounded-lg px-1.5 py-0.5 text-xs font-bold transition-opacity hover:opacity-70 ${muted ? 'opacity-40' : ''}`}
          >
            <span className={`h-2 w-2 shrink-0 rounded-full ${item.dotClass}`} aria-hidden="true" />
            {!compact && <span className="text-gray-600">{item.label}</span>}
            <span className={muted ? 'text-gray-400' : 'text-gray-800'}>{unread}</span>
          </button>
        );
      },
    )}
  </div>
);
