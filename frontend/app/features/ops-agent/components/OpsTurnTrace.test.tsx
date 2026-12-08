// @vitest-environment jsdom
import { cleanup,fireEvent,render,screen } from '@testing-library/react';
import { afterEach,describe,expect,test } from 'vitest';
import { OpsTurnTrace } from './OpsTurnTrace';

afterEach(/* 当前回调隔离每个用例创建的 DOM。 */ () => cleanup());

describe('OpsTurnTrace', /* 当前测试组验证工具执行过程的折叠展示与状态区分。 */ () => {
  test('工具步骤折叠展示并区分成功与失败', /* 当前测试验证默认收起、展开后可见工具名与耗时。 */ () => {
    render(<OpsTurnTrace steps={[
      { name: 'order_list', callId: 'c1', argsSummary: '', resultSummary: '3 条订单', status: 'succeeded', durationMs: 320 },
      { name: 'item_get', callId: 'c2', argsSummary: '', resultSummary: '账号离线', status: 'failed', durationMs: 80 },
    ]} />);
    expect(screen.getByText(/2 个步骤/)).toBeTruthy();
    expect(screen.queryByText('order_list')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: /执行过程/ }));
    expect(screen.getByText('order_list')).toBeTruthy();
    expect(screen.getByText(/320ms/)).toBeTruthy();
    expect(screen.getByText('账号离线')).toBeTruthy();
  });

  test('运行中的步骤显示进行中而不显示耗时', /* 当前测试验证 running 状态不渲染 0ms。 */ () => {
    render(<OpsTurnTrace steps={[
      { name: 'order_list', callId: 'c1', argsSummary: '', resultSummary: '', status: 'running', durationMs: 0 },
    ]} />);
    expect(screen.getByText(/1 个步骤/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: /执行过程/ }));
    expect(screen.getByText('进行中')).toBeTruthy();
    expect(screen.queryByText(/0ms/)).toBeNull();
  });

  test('没有步骤时不渲染任何内容', /* 当前测试验证空列表不占位。 */ () => {
    // container 是渲染结果容器，用于断言空列表不产生节点。
    const { container } = render(<OpsTurnTrace steps={[]} />);
    expect(container.firstChild).toBeNull();
  });
});
