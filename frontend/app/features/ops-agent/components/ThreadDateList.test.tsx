// @vitest-environment jsdom
import { cleanup,fireEvent,render,screen } from '@testing-library/react';
import { afterEach,describe,expect,test,vi } from 'vitest';
import { ThreadDateList } from './ThreadDateList';
import type { OpsThreadView } from '../models';

// todayThread 是今日线程。
const todayThread: OpsThreadView = { id: 2, threadDate: '2026-12-06', lastMessageAt: 1_700_000_100_000, lastMessagePreview: '今日消息' };
// historicalThread 是更早日期的历史线程。
const historicalThread: OpsThreadView = { id: 1, threadDate: '2026-12-05', lastMessageAt: 1_700_000_000_000, lastMessagePreview: '历史消息' };

afterEach(/* 当前回调隔离每个用例创建的 DOM。 */ () => cleanup());

describe('ThreadDateList', /* 当前测试组验证日期排序、选中态与历史标记。 */ () => {
  test('按日期倒序渲染并标记历史线程', /* 当前测试验证排序与历史标记。 */ () => {
    render(<ThreadDateList threads={[historicalThread, todayThread]} selectedThreadId={2} today="2026-12-06" onSelect={vi.fn()} />);
    // items 是按渲染顺序排列的线程项。
    const items = screen.getAllByTestId('thread-date-item');
    expect(items[0].textContent).toContain('2026-12-06');
    expect(items[1].textContent).toContain('2026-12-05');
    expect(items[1].textContent).toContain('历史');
    expect(items[0].getAttribute('aria-pressed')).toBe('true');
    expect(items[1].getAttribute('aria-pressed')).toBe('false');
  });

  test('点击线程触发切换回调', /* 当前测试验证选择回调。 */ () => {
    // onSelect 是线程切换回调替身。
    const onSelect = vi.fn();
    render(<ThreadDateList threads={[todayThread, historicalThread]} selectedThreadId={2} today="2026-12-06" onSelect={onSelect} />);
    fireEvent.click(screen.getByText('2026-12-05'));
    expect(onSelect).toHaveBeenCalledWith(historicalThread);
  });

  test('空列表展示空态', /* 当前测试验证无数据时不渲染空白区域。 */ () => {
    render(<ThreadDateList threads={[]} selectedThreadId={null} today="2026-12-06" onSelect={vi.fn()} />);
    expect(screen.getByText('暂无会话')).toBeTruthy();
  });
});
