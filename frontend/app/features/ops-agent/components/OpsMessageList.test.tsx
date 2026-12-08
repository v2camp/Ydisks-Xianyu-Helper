// @vitest-environment jsdom
import { cleanup,fireEvent,render,screen } from '@testing-library/react';
import { afterEach,describe,expect,test,vi } from 'vitest';
import { OpsMessageList } from './OpsMessageList';
import type { OpsPendingActionView,OpsThreadMessageView } from '../models';

// adminMessage 是管理员发出的消息，应展示在右侧。
const adminMessage: OpsThreadMessageView = { id: 3, threadId: 1, actor: 'admin', content: '帮我发货', status: 'sent', pendingActionId: 0, createdAt: 1_700_000_300_000 };
// agentMessage 是 Agent 回复的消息，应展示在左侧。
const agentMessage: OpsThreadMessageView = { id: 2, threadId: 1, actor: 'agent', content: '请确认发货', status: 'sent', pendingActionId: 5, createdAt: 1_700_000_200_000 };
// systemMessage 是系统提示，应居中展示。
const systemMessage: OpsThreadMessageView = { id: 1, threadId: 1, actor: 'system', content: '线程已创建', status: 'sent', pendingActionId: 0, createdAt: 1_700_000_100_000 };
// pendingAction 是与 Agent 消息关联的待确认动作。
const pendingAction: OpsPendingActionView = {
  id: 5, threadId: 1, toolName: 'confirm_shipment', summary: '订单 123 发货', risk: 'medium',
  status: 'pending', resultSummary: '', createdAt: 1_700_000_200_000, expiresAt: 0, resolvedAt: 0,
};

afterEach(/* 当前回调隔离每个用例创建的 DOM。 */ () => cleanup());

describe('OpsMessageList', /* 当前测试组验证消息方向、确认卡片关联与加载更早消息。 */ () => {
  test('管理员右、Agent 左、系统居中并渲染关联确认卡片', /* 当前测试验证消息对齐与卡片挂载。 */ () => {
    // onConfirm 是确认回调替身。
    const onConfirm = vi.fn();
    render(
      <OpsMessageList
        messages={[systemMessage, agentMessage, adminMessage]}
        pendingActions={[pendingAction]}
        hasMore={false}
        onLoadOlder={vi.fn()}
        onConfirm={onConfirm}
        onCancel={vi.fn()}
      />,
    );
    expect(screen.getByTestId('ops-message-admin').className).toContain('justify-end');
    expect(screen.getByTestId('ops-message-agent').className).toContain('justify-start');
    expect(screen.getByTestId('ops-message-system').className).toContain('justify-center');
    expect(screen.getByTestId('pending-action-card')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: '确认执行' }));
    expect(onConfirm).toHaveBeenCalledWith(5);
  });

  test('Agent 消息按 Markdown 渲染，管理员消息保持纯文本', /* 当前测试验证只对 Agent 输出做格式解析。 */ () => {
    // mdAgent 是含 Markdown 语法的 Agent 消息。
    const mdAgent: OpsThreadMessageView = { id: 4, threadId: 1, actor: 'agent', content: '- **重点** 项', status: 'sent', pendingActionId: 0, createdAt: 1 };
    // mdAdmin 是含 Markdown 语法的管理员消息，必须原样显示。
    const mdAdmin: OpsThreadMessageView = { id: 5, threadId: 1, actor: 'admin', content: '**不渲染**', status: 'sent', pendingActionId: 0, createdAt: 2 };
    render(
      <OpsMessageList
        messages={[mdAgent, mdAdmin]}
        pendingActions={[]}
        hasMore={false}
        onLoadOlder={vi.fn()}
        onConfirm={vi.fn()}
        onCancel={vi.fn()}
      />,
    );
    expect(screen.getByText('重点').tagName).toBe('STRONG');
    expect(screen.getByText('**不渲染**')).toBeTruthy();
  });

  test('有流式内容时渲染临时气泡与执行过程折叠区', /* 当前测试验证流式阶段的可视化。 */ () => {
    render(
      <OpsMessageList
        messages={[adminMessage]}
        pendingActions={[]}
        hasMore={false}
        onLoadOlder={vi.fn()}
        onConfirm={vi.fn()}
        onCancel={vi.fn()}
        streaming={{
          content: '正在查询',
          seq: 3,
          tools: [{ name: 'order_list', callId: 'c1', argsSummary: '', resultSummary: '', status: 'running', durationMs: 0 }],
        }}
      />,
    );
    expect(screen.getByTestId('ops-message-streaming')).toBeTruthy();
    expect(screen.getByTestId('ops-turn-trace')).toBeTruthy();
    expect(screen.getByText('正在查询')).toBeTruthy();
  });

  test('流式内容为空时不渲染临时气泡', /* 当前测试验证空闲态不出现空气泡。 */ () => {
    render(
      <OpsMessageList
        messages={[adminMessage]}
        pendingActions={[]}
        hasMore={false}
        onLoadOlder={vi.fn()}
        onConfirm={vi.fn()}
        onCancel={vi.fn()}
        streaming={{ content: '', seq: 0, tools: [] }}
      />,
    );
    expect(screen.queryByTestId('ops-message-streaming')).toBeNull();
    expect(screen.queryByTestId('ops-turn-trace')).toBeNull();
  });

  test('有待加载历史时展示加载更早入口', /* 当前测试验证分页入口。 */ () => {
    // onLoadOlder 是加载更早消息回调替身。
    const onLoadOlder = vi.fn();
    render(
      <OpsMessageList
        messages={[adminMessage]}
        pendingActions={[]}
        hasMore
        onLoadOlder={onLoadOlder}
        onConfirm={vi.fn()}
        onCancel={vi.fn()}
      />,
    );
    fireEvent.click(screen.getByRole('button', { name: '加载更早' }));
    expect(onLoadOlder).toHaveBeenCalledTimes(1);
  });

  test('空消息展示空态', /* 当前测试验证无消息时的提示。 */ () => {
    render(<OpsMessageList messages={[]} pendingActions={[]} hasMore={false} onLoadOlder={vi.fn()} onConfirm={vi.fn()} onCancel={vi.fn()} />);
    expect(screen.getByText('暂无消息')).toBeTruthy();
  });
});
