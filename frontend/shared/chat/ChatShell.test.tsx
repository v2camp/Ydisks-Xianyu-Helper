// @vitest-environment jsdom
import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, test } from 'vitest';
import { ChatShell } from './ChatShell';

afterEach(/* 每个用例结束后卸载渲染树，避免跨用例的 DOM 残留。 */ () => cleanup());

describe('ChatShell', /* 用例组验证共享聊天布局的标题、页签、左右栏与加载态。 */ () => {
  test('渲染标题、副标题、操作区、页签、左栏与主内容', /* 验证两栏布局把各插槽放到约定的容器中。 */ () => {
    render(
      <ChatShell
        title="后台对话"
        subtitle="按日期自动切分"
        actions={<button type="button">刷新</button>}
        tabs={<span role="tab">今日</span>}
        sidebar={<p>线程列表</p>}
        sidebarWidthClassName="grid-cols-[280px_minmax(0,1fr)]"
      >
        <p>消息流</p>
      </ChatShell>,
    );
    expect(screen.getByRole('heading', { name: '后台对话' })).toBeTruthy();
    expect(screen.getByText('按日期自动切分')).toBeTruthy();
    expect(screen.getByRole('button', { name: '刷新' })).toBeTruthy();
    expect(screen.getByRole('tablist', { name: '后台对话' })).toBeTruthy();
    expect(screen.getByText('线程列表').closest('aside')).toBeTruthy();
    expect(screen.getByText('消息流').closest('main')).toBeTruthy();
    // grid 是两栏布局容器，用于断言调用方传入的列宽配置生效。
    const grid = screen.getByText('线程列表').closest('aside')?.parentElement as HTMLElement;
    expect(grid.className).toContain('grid-cols-[280px_minmax(0,1fr)]');
  });

  test('loading 为真时只渲染加载态', /* 验证加载期间不渲染标题与业务内容。 */ () => {
    render(
      <ChatShell title="后台对话" subtitle="按日期自动切分" sidebar={<p>线程列表</p>}>
        <p>消息流</p>
      </ChatShell>,
    );
    // 先渲染一次完整布局，确保加载态替换的是同一棵树。
    expect(screen.queryByText('线程列表')).toBeTruthy();

    cleanup();

    render(
      <ChatShell title="后台对话" subtitle="按日期自动切分" sidebar={<p>线程列表</p>} loading>
        <p>消息流</p>
      </ChatShell>,
    );
    expect(screen.queryByRole('heading', { name: '后台对话' })).toBeNull();
    expect(screen.queryByText('消息流')).toBeNull();
    expect(screen.getByRole('status', { name: '加载中' })).toBeTruthy();
  });

  test('sidebar 为空时退化为单栏内容区', /* 验证空账号等场景仍可占满聊天卡片宽度。 */ () => {
    render(
      <ChatShell title="在线聊天" subtitle="实时同步" sidebar={null}>
        <p>暂无启用账号</p>
      </ChatShell>,
    );
    expect(screen.queryByRole('complementary')).toBeNull();
    expect(screen.getByText('暂无启用账号')).toBeTruthy();
  });
});
