// @vitest-environment jsdom
import { cleanup,fireEvent,render,screen } from '@testing-library/react';
import { Bot } from 'lucide-react';
import { afterEach,describe,expect,test } from 'vitest';
import { CollapsibleCard } from './CollapsibleCard';

afterEach(/* 当前回调隔离每个用例创建的 DOM。 */ () => cleanup());

describe('CollapsibleCard', /* 当前测试组验证收起态状态常显、内容默认隐藏与手动展开。 */ () => {
  test('默认收起时只展示标题、状态与摘要', /* 当前测试验证长表单不会在首屏铺开。 */ () => {
    render(
      <CollapsibleCard id="demo" icon={Bot} title="演示卡" description="用途说明" tone="missing" statusText="未配置" summary="尚无实例">
        <p>卡片正文</p>
      </CollapsibleCard>,
    );
    expect(screen.getByText('演示卡')).toBeTruthy();
    expect(screen.getByTestId('collapsible-status-demo').textContent).toBe('未配置');
    expect(screen.getByText('尚无实例')).toBeTruthy();
    expect(screen.queryByText('卡片正文')).toBeNull();
    // toggle 是收起状态的标题行按钮。
    const toggle = screen.getByRole('button', { name: /展开/ });
    expect(toggle.getAttribute('aria-expanded')).toBe('false');
    expect(toggle.getAttribute('aria-controls')).toBe('demo-body');
  });

  test('点击标题行展开正文与保存区，再次点击收起', /* 当前测试验证展开后保存条只在卡片内出现。 */ () => {
    render(
      <CollapsibleCard id="demo" icon={Bot} title="演示卡" tone="ready" statusText="已就绪" footer={<button type="button">保存演示</button>}>
        <p>卡片正文</p>
      </CollapsibleCard>,
    );
    fireEvent.click(screen.getByRole('button', { name: /展开/ }));
    expect(screen.getByText('卡片正文')).toBeTruthy();
    expect(screen.getByRole('button', { name: '保存演示' })).toBeTruthy();
    expect(screen.getByRole('button', { name: /收起/ }).getAttribute('aria-expanded')).toBe('true');
    fireEvent.click(screen.getByRole('button', { name: /收起/ }));
    expect(screen.queryByText('卡片正文')).toBeNull();
    expect(screen.queryByRole('button', { name: '保存演示' })).toBeNull();
  });

  test('声明 defaultExpanded 时首次渲染即展开', /* 当前测试验证需要直接暴露内容的场景。 */ () => {
    render(
      <CollapsibleCard id="demo" icon={Bot} title="演示卡" tone="loading" statusText="读取中" defaultExpanded>
        <p>卡片正文</p>
      </CollapsibleCard>,
    );
    expect(screen.getByText('卡片正文')).toBeTruthy();
    expect(screen.getByRole('button', { name: /收起/ })).toBeTruthy();
  });
});
