import { describe,expect,test } from 'vitest';
import type { NotificationEvent } from './models';
import {
  countUnreadByLevel,
  emptyNotificationUnreadCounts,
  filterEventsByLevel,
  isNotificationLevel,
  notificationLevelMeta,
  notificationLevelOrder,
  unreadCountOfFilter,
} from './notificationLevels';

/** makeEvent 构造级别与已读状态可控的最小通知事件，用于级别统计与过滤测试。 */
const makeEvent = (id: string, level: string, read: boolean): NotificationEvent => ({
  id,
  scope: 'tenant',
  account_id: '',
  event_type: 'account_offline',
  level,
  title: '',
  body: '',
  read,
  created_at: 0,
});

describe('通知级别分类与统计', /* 当前测试组验证红黄绿三档的文案、统计与过滤语义。 */ () => {
  test('分类标签固定为全部、严重、警告、提示四档且 info 沿用提示文案', /* 当前用例锁定标签顺序与绿色档的中文语义。 */ () => {
    expect(notificationLevelOrder).toEqual(['all', 'critical', 'warn', 'info']);
    expect(notificationLevelMeta.critical.label).toBe('严重');
    expect(notificationLevelMeta.warn.label).toBe('警告');
    expect(notificationLevelMeta.info.label).toBe('提示');
    expect(notificationLevelMeta.info.badgeClassName).toBe('bg-success-500');
  });

  test('只识别三档已知级别', /* 当前用例保证未知 level 不会进入任何统计档位。 */ () => {
    expect(isNotificationLevel('critical')).toBe(true);
    expect(isNotificationLevel('warn')).toBe(true);
    expect(isNotificationLevel('info')).toBe(true);
    expect(isNotificationLevel('success')).toBe(false);
    expect(isNotificationLevel('')).toBe(false);
  });

  test('按级别统计未读数并忽略已读与未知级别', /* 当前用例验证未读统计只累计有效级别。 */ () => {
    // events 覆盖三档未读、一档已读与一个未知级别。
    const events = [
      makeEvent('1', 'critical', false),
      makeEvent('2', 'critical', false),
      makeEvent('3', 'critical', true),
      makeEvent('4', 'warn', false),
      makeEvent('5', 'info', false),
      makeEvent('6', 'success', false),
    ];
    expect(countUnreadByLevel(events)).toEqual({ critical: 2, warn: 1, info: 1 });
    expect(countUnreadByLevel([])).toEqual(emptyNotificationUnreadCounts());
  });

  test('按级别过滤事件且全部档位原样返回', /* 当前用例验证过滤的精确匹配与 all 的透传语义。 */ () => {
    // events 覆盖三档与一个未知级别。
    const events = [
      makeEvent('1', 'critical', false),
      makeEvent('2', 'warn', true),
      makeEvent('3', 'info', false),
      makeEvent('4', 'success', false),
    ];
    expect(filterEventsByLevel(events, 'all')).toBe(events);
    expect(filterEventsByLevel(events, 'critical').map(/* event 是当前过滤结果。 */ event => event.id)).toEqual(['1']);
    expect(filterEventsByLevel(events, 'warn').map(/* event 是当前过滤结果。 */ event => event.id)).toEqual(['2']);
    expect(filterEventsByLevel(events, 'info').map(/* event 是当前过滤结果。 */ event => event.id)).toEqual(['3']);
  });

  test('筛选未读数在全部档位汇总三档之和', /* 当前用例验证全部标签徽章数等于三档未读相加。 */ () => {
    // counts 是三档未读统计。
    const counts = { critical: 2, warn: 3, info: 4 };
    expect(unreadCountOfFilter(counts, 'all')).toBe(9);
    expect(unreadCountOfFilter(counts, 'critical')).toBe(2);
    expect(unreadCountOfFilter(counts, 'warn')).toBe(3);
    expect(unreadCountOfFilter(counts, 'info')).toBe(4);
  });
});
