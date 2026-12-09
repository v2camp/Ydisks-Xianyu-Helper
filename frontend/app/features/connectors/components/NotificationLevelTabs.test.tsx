// @vitest-environment jsdom
import { cleanup,fireEvent,render,screen } from '@testing-library/react';
import React from 'react';
import { afterEach,describe,expect,test,vi } from 'vitest';
import { NotificationLevelTabs } from './NotificationLevelTabs';

afterEach(/* cleanupDom 隔离每个用例创建的 DOM。 */ () => cleanup());

describe('通知级别分类标签', /* 当前测试组验证四档标签的选中态、未读数展示与切换回调。 */ () => {
  test('渲染四档标签并在全部档展示三档未读合计', /* 当前用例验证红黄绿标签齐全且合计正确。 */ () => {
    // changeHandler 记录切换后的筛选值。
    const changeHandler = vi.fn();
    render(<NotificationLevelTabs value="all" counts={{ critical: 2, warn: 3, info: 4 }} onChange={changeHandler} />);
    // tabs 保存四档标签节点。
    const tabs = screen.getAllByRole('tab');
    expect(tabs.map(/* tab 是当前标签节点。 */ tab => tab.textContent)).toEqual(['全部9', '严重2', '警告3', '提示4']);
    expect(screen.getByRole('tab', { name: /全部/ }).getAttribute('aria-selected')).toBe('true');
    fireEvent.click(screen.getByRole('tab', { name: /严重/ }));
    expect(changeHandler).toHaveBeenCalledWith('critical');
  });

  test('切换选中档位后高亮随之变化', /* 当前用例验证受控选中态由 value 驱动。 */ () => {
    // noopHandler 是当前用例不关心的切换回调。
    const noopHandler = vi.fn();
    render(<NotificationLevelTabs value="warn" counts={{ critical: 0, warn: 1, info: 0 }} onChange={noopHandler} />);
    expect(screen.getByRole('tab', { name: /警告/ }).getAttribute('aria-selected')).toBe('true');
    expect(screen.getByRole('tab', { name: /全部/ }).getAttribute('aria-selected')).toBe('false');
  });
});
