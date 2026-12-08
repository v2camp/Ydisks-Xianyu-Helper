// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, test } from 'vitest';
import { OpsTurnTrace } from './OpsTurnTrace';

afterEach(/* 当前回调隔离每个用例创建的 DOM。 */ () => cleanup());

describe('OpsTurnTrace', /* 当前测试组验证工具执行过程的时间线展示与状态区分。 */ () => {
  test('结束后默认收起，展开后可见步骤与耗时', /* 当前测试验证折叠语义与整体耗时。 */ () => {
    render(<OpsTurnTrace steps={[
      { name: 'order_list', callId: 'c1', argsSummary: '', resultSummary: '3 条订单', status: 'succeeded', durationMs: 320 },
      { name: 'item_get', callId: 'c2', argsSummary: '', resultSummary: '账号离线', status: 'failed', durationMs: 80 },
    ]} />);
    expect(screen.getByText(/2 个步骤/)).toBeTruthy();
    expect(screen.getByText(/400ms/)).toBeTruthy();
    expect(screen.queryByText('order_list')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: /执行过程/ }));
    expect(screen.getByText('order_list')).toBeTruthy();
    expect(screen.getByText(/320ms/)).toBeTruthy();
  });

  test('单步参数与结果按需展开', /* 当前测试验证详情默认收起，点击后展示结果。 */ () => {
    render(<OpsTurnTrace steps={[
      { name: 'order_list', callId: 'c1', argsSummary: 'limit=20', resultSummary: '3 条订单', status: 'succeeded', durationMs: 320 },
    ]} />);
    fireEvent.click(screen.getByRole('button', { name: /执行过程/ }));
    expect(screen.queryByText('3 条订单', { exact: false })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: '查看 order_list 详情' }));
    expect(screen.getByText(/limit=20/)).toBeTruthy();
    expect(screen.getByText(/3 条订单/)).toBeTruthy();
  });

  test('运行中的步骤自动展开且不显示耗时', /* 当前测试验证进行中状态与自动展开。 */ () => {
    render(<OpsTurnTrace steps={[
      { name: 'order_list', callId: 'c1', argsSummary: '', resultSummary: '', status: 'running', durationMs: 0 },
    ]} />);
    expect(screen.getByText(/1 个步骤/)).toBeTruthy();
    expect(screen.getByText('进行中')).toBeTruthy();
    expect(screen.getByText('执行中')).toBeTruthy();
    expect(screen.queryByText(/0ms/)).toBeNull();
  });

  test('没有步骤时不渲染任何内容', /* 当前测试验证空列表不占位。 */ () => {
    // container 是渲染结果容器，用于断言空列表不产生节点。
    const { container } = render(<OpsTurnTrace steps={[]} />);
    expect(container.firstChild).toBeNull();
  });
});
