// @vitest-environment jsdom
import { cleanup,fireEvent,render,screen } from '@testing-library/react';
import React from 'react';
import { afterEach,describe,expect,test,vi } from 'vitest';
import { NotificationBadges } from './NotificationBadges';

afterEach(/* cleanupDom 隔离每个用例创建的 DOM。 */ () => cleanup());

describe('logo 三色未读徽章', /* 当前测试组验证红黄绿三档未读数展示与点击回调。 */ () => {
  test('展示三档未读数并把级别传给点击回调', /* 当前用例验证点击严重徽章返回 critical 级别。 */ () => {
    // selectHandler 记录徽章点击选中的级别。
    const selectHandler = vi.fn();
    render(<NotificationBadges counts={{ critical: 2, warn: 0, info: 3 }} onSelect={selectHandler} />);
    expect(screen.getByRole('button', { name: /严重通知 2 条未读/ })).toBeTruthy();
    expect(screen.getByRole('button', { name: /警告通知 0 条未读/ })).toBeTruthy();
    expect(screen.getByRole('button', { name: /提示通知 3 条未读/ })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: /警告通知 0 条未读/ }));
    expect(selectHandler).toHaveBeenCalledWith('warn');
  });

  test('折叠态隐藏级别文案但保留可点击色点', /* 当前用例验证折叠态仍能点击各档徽章。 */ () => {
    // compactSelectHandler 记录折叠态徽章点击级别。
    const compactSelectHandler = vi.fn();
    render(<NotificationBadges counts={{ critical: 1, warn: 2, info: 0 }} onSelect={compactSelectHandler} compact />);
    expect(screen.queryByText('严重')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: /提示通知 0 条未读/ }));
    expect(compactSelectHandler).toHaveBeenCalledWith('info');
  });
});
