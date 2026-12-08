// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, test, vi } from 'vitest';
import { ThreadDateList } from './ThreadDateList';
import type { OpsThreadView } from '../models';

// todayThread 是今日线程。
const todayThread: OpsThreadView = { id: 3, threadDate: '2026-12-06', lastMessageAt: 1_700_000_300_000, lastMessagePreview: '今日消息' };
// yesterdayThread 是昨日线程，归入近 7 天分组且只读。
const yesterdayThread: OpsThreadView = { id: 2, threadDate: '2026-12-05', lastMessageAt: 1_700_000_200_000, lastMessagePreview: '昨日消息' };
// olderThread 是更早线程，归入更早分组且只读。
const olderThread: OpsThreadView = { id: 1, threadDate: '2026-11-20', lastMessageAt: 1_700_000_100_000, lastMessagePreview: '更早消息' };

afterEach(/* 当前回调隔离每个用例创建的 DOM。 */ () => cleanup());

describe('ThreadDateList', /* 当前测试组验证日期分组、选中态、只读标记与刷新入口。 */ () => {
  test('按今天、近 7 天、更早分组并标记只读', /* 当前测试验证分组标题与历史只读标记。 */ () => {
    render(<ThreadDateList threads={[olderThread, yesterdayThread, todayThread]} selectedThreadId={3} today="2026-12-06" onSelect={vi.fn()} />);
    // items 是按渲染顺序排列的线程项：今日在前，更早在最后。
    const items = screen.getAllByTestId('thread-date-item');
    expect(items).toHaveLength(3);
    expect(items[0].textContent).toContain('12月6日');
    expect(items[1].textContent).toContain('12月5日');
    expect(items[1].textContent).toContain('只读');
    expect(items[2].textContent).toContain('11月20日');
    expect(items[0].getAttribute('aria-pressed')).toBe('true');
    expect(items[1].getAttribute('aria-pressed')).toBe('false');
    expect(screen.getByRole('region', { name: '今天' })).toBeTruthy();
    expect(screen.getByRole('region', { name: '近 7 天' })).toBeTruthy();
    expect(screen.getByRole('region', { name: '更早' })).toBeTruthy();
  });

  test('点击线程触发切换回调', /* 当前测试验证选择回调。 */ () => {
    // onSelect 是线程切换回调替身。
    const onSelect = vi.fn();
    render(<ThreadDateList threads={[todayThread, yesterdayThread]} selectedThreadId={3} today="2026-12-06" onSelect={onSelect} />);
    fireEvent.click(screen.getByText('12月5日 周六'));
    expect(onSelect).toHaveBeenCalledWith(yesterdayThread);
  });

  test('点击刷新入口触发刷新回调', /* 当前测试验证侧栏刷新按钮接线。 */ () => {
    // onRefresh 是刷新回调替身。
    const onRefresh = vi.fn();
    render(<ThreadDateList threads={[todayThread]} selectedThreadId={3} today="2026-12-06" onSelect={vi.fn()} onRefresh={onRefresh} />);
    fireEvent.click(screen.getByRole('button', { name: '刷新会话列表' }));
    expect(onRefresh).toHaveBeenCalledTimes(1);
  });

  test('空列表展示空态', /* 当前测试验证无数据时给出空态与创建说明。 */ () => {
    render(<ThreadDateList threads={[]} selectedThreadId={null} today="2026-12-06" onSelect={vi.fn()} />);
    expect(screen.getByText('暂无会话')).toBeTruthy();
    expect(screen.getByText('今天的第一条消息会自动创建会话')).toBeTruthy();
  });
});
