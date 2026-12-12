// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, test, vi } from 'vitest';
import Sidebar from './Sidebar';

afterEach(/* 当前回调隔离每个侧边栏用例挂载的 DOM。 */ () => cleanup());

describe('Sidebar', /* 当前测试组验证全局聊天新消息状态在侧边栏中的可见标记。 */ () => {
  test('发货模板入口位于自动化规则上方', /* 当前回调验证两个相关自动化入口保持连续且符合操作顺序。 */ () => {
    // navigationHandler 是侧边栏导航测试使用的无副作用回调。
    const navigationHandler = vi.fn();
    // logoutHandler 是侧边栏注销测试使用的无副作用回调。
    const logoutHandler = vi.fn();
    // collapseHandler 是侧边栏折叠测试使用的无副作用回调。
    const collapseHandler = vi.fn();
    // buildInfo 是渲染侧边栏所需的最小公开构建标识。
    const buildInfo = { version: 'dev', commit: 'test' };
    render(<Sidebar activeTab="dashboard" collapsed={false} onToggleCollapsed={collapseHandler} onNavigate={navigationHandler} onLogout={logoutHandler} buildInfo={buildInfo} />);

    // navigationLabels 保存侧边栏按钮的可见顺序，包含业务入口和底部操作入口。
    const navigationLabels = screen.getAllByRole('button').map(/* button 是当前侧边栏中的可见按钮。 */ button => button.textContent?.trim() || '');
    expect(navigationLabels.indexOf('发货模板')).toBe(navigationLabels.indexOf('自动化规则') - 1);
  });

  test('未查看聊天消息时仅在在线聊天入口显示红点', /* 当前回调验证红点出现与消失不依赖页面标题状态。 */ () => {
    // navigationHandler 是侧边栏导航测试使用的无副作用回调。
    const navigationHandler = vi.fn();
    // logoutHandler 是侧边栏注销测试使用的无副作用回调。
    const logoutHandler = vi.fn();
    // collapseHandler 是侧边栏折叠测试使用的无副作用回调。
    const collapseHandler = vi.fn();
    // buildInfo 是渲染侧边栏所需的最小公开构建标识。
    const buildInfo = { version: 'dev', commit: 'test' };
    // view 保存带有新消息状态的侧边栏渲染控制器。
    const view = render(
      <Sidebar
        activeTab="dashboard"
        collapsed={false}
        onToggleCollapsed={collapseHandler}
        onNavigate={navigationHandler}
        onLogout={logoutHandler}
        buildInfo={buildInfo}
        hasUnreadChatMessage
      />,
    );
    // unreadIndicator 表示挂载在聊天图标右上角的未读提示元素。
    const unreadIndicator = screen.getByLabelText('在线聊天有未读消息');
    expect(unreadIndicator).toBeTruthy();
    expect(unreadIndicator.classList.contains('absolute')).toBe(true);
    expect(unreadIndicator.classList.contains('-right-1')).toBe(true);
    expect(unreadIndicator.classList.contains('-top-1')).toBe(true);
    expect(unreadIndicator.classList.contains('h-3')).toBe(true);
    expect(unreadIndicator.classList.contains('w-3')).toBe(true);
    view.rerender(
      <Sidebar
        activeTab="dashboard"
        collapsed={false}
        onToggleCollapsed={collapseHandler}
        onNavigate={navigationHandler}
        onLogout={logoutHandler}
        buildInfo={buildInfo}
        hasUnreadChatMessage={false}
      />,
    );
    expect(screen.queryByLabelText('在线聊天有未读消息')).toBeNull();
  });

  test('管理员可见运营 Agent 入口', /* 当前回调验证运营 Agent 仅对管理员可见且紧跟在在线聊天下方。 */ () => {
    // adminNavigationHandler 是管理员侧边栏导航测试使用的无副作用回调。
    const adminNavigationHandler = vi.fn();
    // adminLogoutHandler 是管理员侧边栏注销测试使用的无副作用回调。
    const adminLogoutHandler = vi.fn();
    // adminCollapseHandler 是管理员侧边栏折叠测试使用的无副作用回调。
    const adminCollapseHandler = vi.fn();
    // adminBuildInfo 是渲染侧边栏所需的最小公开构建标识。
    const adminBuildInfo = { version: 'dev', commit: 'test' };
    render(
      <Sidebar
        activeTab="dashboard"
        isAdmin
        collapsed={false}
        onToggleCollapsed={adminCollapseHandler}
        onNavigate={adminNavigationHandler}
        onLogout={adminLogoutHandler}
        buildInfo={adminBuildInfo}
      />,
    );
    expect(screen.getByRole('button', { name: '运营 Agent' })).toBeTruthy();
    // adminNavigationLabels 保存管理员侧边栏按钮的可见顺序。
    const adminNavigationLabels = screen.getAllByRole('button').map(/* button 是管理员侧边栏中的可见按钮。 */ button => button.textContent?.trim() || '');
    expect(adminNavigationLabels.indexOf('运营 Agent')).toBe(adminNavigationLabels.indexOf('聊天·客服 Agent') + 1);
  });

  test('logo 区展示三档未读徽章并回调选中级别', /* 当前回调验证红黄绿徽章点击后返回对应级别。 */ () => {
    // navigationHandler 是侧边栏导航测试使用的无副作用回调。
    const navigationHandler = vi.fn();
    // logoutHandler 是侧边栏注销测试使用的无副作用回调。
    const logoutHandler = vi.fn();
    // collapseHandler 是侧边栏折叠测试使用的无副作用回调。
    const collapseHandler = vi.fn();
    // selectLevelHandler 记录徽章点击的级别。
    const selectLevelHandler = vi.fn();
    // buildInfo 是渲染侧边栏所需的最小公开构建标识。
    const buildInfo = { version: 'dev', commit: 'test' };
    render(
      <Sidebar
        activeTab="dashboard"
        collapsed={false}
        onToggleCollapsed={collapseHandler}
        onNavigate={navigationHandler}
        onLogout={logoutHandler}
        buildInfo={buildInfo}
        notificationCounts={{ critical: 2, warn: 1, info: 0 }}
        onSelectNotificationLevel={selectLevelHandler}
      />,
    );
    expect(screen.getByRole('button', { name: /严重通知 2 条未读/ })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: /警告通知 1 条未读/ }));
    expect(selectLevelHandler).toHaveBeenCalledWith('warn');
  });

  test('普通用户不可见运营 Agent 入口', /* 当前回调验证非管理员菜单不出现运营 Agent。 */ () => {
    // userNavigationHandler 是普通用户侧边栏导航测试使用的无副作用回调。
    const userNavigationHandler = vi.fn();
    // userLogoutHandler 是普通用户侧边栏注销测试使用的无副作用回调。
    const userLogoutHandler = vi.fn();
    // userCollapseHandler 是普通用户侧边栏折叠测试使用的无副作用回调。
    const userCollapseHandler = vi.fn();
    // userBuildInfo 是渲染侧边栏所需的最小公开构建标识。
    const userBuildInfo = { version: 'dev', commit: 'test' };
    render(
      <Sidebar
        activeTab="dashboard"
        isAdmin={false}
        collapsed={false}
        onToggleCollapsed={userCollapseHandler}
        onNavigate={userNavigationHandler}
        onLogout={userLogoutHandler}
        buildInfo={userBuildInfo}
      />,
    );
    expect(screen.queryByRole('button', { name: '运营 Agent' })).toBeNull();
  });
});
