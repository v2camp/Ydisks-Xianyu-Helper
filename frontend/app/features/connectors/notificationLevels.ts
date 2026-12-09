import type { NotificationEvent } from './models';

/** NotificationLevel 表示通知事件的展示级别，与后端 level 字段的取值一一对应。 */
export type NotificationLevel = 'critical' | 'warn' | 'info';

/** NotificationLevelFilter 表示通知列表的级别筛选值，all 表示不按级别过滤。 */
export type NotificationLevelFilter = 'all' | NotificationLevel;

/** NotificationLevelMeta 描述单个级别的展示文案、语义色与对应图标语义。 */
export interface NotificationLevelMeta {
  /** value 是筛选值，与 NotificationLevelFilter 的级别取值一致。 */
  value: NotificationLevelFilter;
  /** label 是分类标签展示文案；info 沿用既有「提示」语义，不改写为「成功」。 */
  label: string;
  /** badgeClassName 是徽章圆点使用的语义色背景类名。 */
  badgeClassName: string;
  /** chipClassName 是分类标签选中态使用的「浅底 + 同族深字」类名。 */
  chipClassName: string;
}

/** notificationLevelOrder 定义分类标签从左到右的固定顺序：全部、严重、警告、提示。 */
export const notificationLevelOrder: readonly NotificationLevelFilter[] = ['all', 'critical', 'warn', 'info'];

/** notificationLevelMeta 定义各筛选值对应的中文文案与语义色，红=严重、黄=警告、绿=提示。 */
export const notificationLevelMeta: Record<NotificationLevelFilter, NotificationLevelMeta> = {
  all: { value: 'all', label: '全部', badgeClassName: 'bg-gray-400', chipClassName: 'bg-gray-100 text-gray-700' },
  critical: { value: 'critical', label: '严重', badgeClassName: 'bg-danger-500', chipClassName: 'bg-danger-100 text-danger-700' },
  warn: { value: 'warn', label: '警告', badgeClassName: 'bg-warning-500', chipClassName: 'bg-warning-100 text-warning-700' },
  info: { value: 'info', label: '提示', badgeClassName: 'bg-success-500', chipClassName: 'bg-success-100 text-success-700' },
};

/** NotificationFilterTarget 是 logo 徽章跳转到通知中心分类时携带的一次性载荷。 */
export interface NotificationFilterTarget {
  /** level 是目标分类级别，只取三档具体级别，不含 all。 */
  level: NotificationLevel;
  /** requestId 区分连续发起的跳转请求，保证重复点击同一级别也能重新应用。 */
  requestId: number;
}

/** NotificationUnreadCounts 保存按级别拆分的未读条数；数值均为非负整数。 */
export interface NotificationUnreadCounts {
  /** critical 是严重级别未读条数。 */
  critical: number;
  /** warn 是警告级别未读条数。 */
  warn: number;
  /** info 是提示级别未读条数。 */
  info: number;
}

/** emptyNotificationUnreadCounts 返回三档未读数均为零的初始值。 */
export const emptyNotificationUnreadCounts = (): NotificationUnreadCounts => ({ critical: 0, warn: 0, info: 0 });

/** isNotificationLevel 判断后端返回的 level 是否属于已定义的三档展示级别。 */
export const isNotificationLevel = (level: string): level is NotificationLevel => level === 'critical' || level === 'warn' || level === 'info';

/**
 * countUnreadByLevel 按级别统计未读事件数：只累计未读且 level 命中三档的事件。
 * 未知 level 不进入任何徽章计数，避免异常数据把消息数算到某一档。
 */
export const countUnreadByLevel = (events: NotificationEvent[]): NotificationUnreadCounts => {
  // counts 保存遍历过程中累加的三档未读数。
  const counts = emptyNotificationUnreadCounts();
  for (const /* event 是当前参与未读统计的通知事件。 */ event of events) {
    if (event.read || !isNotificationLevel(event.level)) continue;
    counts[event.level] += 1;
  }
  return counts;
};

/** filterEventsByLevel 按筛选值过滤事件；all 原样返回，其余只保留 level 精确匹配的事件。 */
export const filterEventsByLevel = (events: NotificationEvent[], filter: NotificationLevelFilter): NotificationEvent[] => {
  if (filter === 'all') return events;
  return events.filter(/* event 是当前待判定是否属于所选级别的事件。 */ event => event.level === filter);
};

/** unreadCountOfFilter 返回某筛选值对应的未读条数，all 汇总三档之和。 */
export const unreadCountOfFilter = (counts: NotificationUnreadCounts, filter: NotificationLevelFilter): number => {
  if (filter === 'all') return counts.critical + counts.warn + counts.info;
  return counts[filter];
};
