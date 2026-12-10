// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, test, vi } from 'vitest';
import { OpsMessageList } from './OpsMessageList';
import type { OpsPendingActionView, OpsThreadMessageView } from '../models';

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

describe('OpsMessageList', /* 当前测试组验证消息方向、卡片关联、复制与空会话引导。 */ () => {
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
    expect(screen.getByText('运营 Agent')).toBeTruthy();
    expect(screen.getByText('AI')).toBeTruthy();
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

  test('Agent 消息里的指标表格渲染为表格而非竖线原文', /* 当前测试复现线上截图：运营 Agent 输出 GFM 表格时竖线必须被解析。 */ () => {
    // tableText 是含段落与指标表格的 Agent 回复正文。
    const tableText = '今日已实现（12-10，截至约 20:20）\n| 指标 | 值 |\n|---|---|\n| 订单 | 17 单 |\n| 收益 | **29.30 元** |';
    // tableAgent 是输出指标表格的 Agent 消息。
    const tableAgent: OpsThreadMessageView = { id: 6, threadId: 1, actor: 'agent', content: tableText, status: 'sent', pendingActionId: 0, createdAt: 3 };
    // tableAdmin 是管理员粘贴的同类原文，必须保留纯文本。
    const tableAdmin: OpsThreadMessageView = { id: 7, threadId: 1, actor: 'admin', content: '| 指标 | 值 |\n|---|---|', status: 'sent', pendingActionId: 0, createdAt: 4 };
    // container 是渲染结果容器。
    const { container } = render(
      <OpsMessageList messages={[tableAgent, tableAdmin]} pendingActions={[]} hasMore={false} onLoadOlder={vi.fn()} onConfirm={vi.fn()} onCancel={vi.fn()} />,
    );
    expect(container.querySelectorAll('table')).toHaveLength(1);
    expect(screen.getByText('指标').tagName).toBe('TH');
    expect(screen.getByText('29.30 元').tagName).toBe('STRONG');
    expect(screen.getByTestId('ops-message-admin').textContent).toContain('| 指标 | 值 |');
  });

  test('Agent 回复可一键复制并给出成功反馈', /* 当前测试验证复制按钮写入剪贴板后切换为已复制。 */ async () => {
    // writeText 是剪贴板替身，用于断言复制内容。
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true });
    render(
      <OpsMessageList messages={[agentMessage]} pendingActions={[]} hasMore={false} onLoadOlder={vi.fn()} onConfirm={vi.fn()} onCancel={vi.fn()} />,
    );
    fireEvent.click(screen.getByRole('button', { name: '复制回复' }));
    expect(await screen.findByRole('button', { name: '已复制回复' })).toBeTruthy();
    expect(writeText).toHaveBeenCalledWith('请确认发货');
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
    expect(screen.getByText('正在生成')).toBeTruthy();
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

  test('只有工具步骤没有正文时展示正在思考', /* 当前测试验证工具执行早于正文时的等待提示。 */ () => {
    render(
      <OpsMessageList
        messages={[adminMessage]}
        pendingActions={[]}
        hasMore={false}
        onLoadOlder={vi.fn()}
        onConfirm={vi.fn()}
        onCancel={vi.fn()}
        streaming={{
          content: '',
          seq: 0,
          tools: [{ name: 'order_list', callId: 'c1', argsSummary: '', resultSummary: '', status: 'running', durationMs: 0 }],
        }}
      />,
    );
    expect(screen.getByText('正在思考')).toBeTruthy();
    expect(screen.queryByTestId('ops-message-streaming')).toBeNull();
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
    fireEvent.click(screen.getByRole('button', { name: '加载更早消息' }));
    expect(onLoadOlder).toHaveBeenCalledTimes(1);
  });

  test('空会话展示首屏引导并可点选预置指令', /* 当前测试验证空态文案与指令填回。 */ () => {
    // onPickPrompt 是预置指令点击回调替身。
    const onPickPrompt = vi.fn();
    render(
      <OpsMessageList messages={[]} pendingActions={[]} hasMore={false} onLoadOlder={vi.fn()} onConfirm={vi.fn()} onCancel={vi.fn()} onPickPrompt={onPickPrompt} />,
    );
    expect(screen.getByText('把店铺运营交给对话')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: '检查卡密低库存的卡券组，给出补货优先级' }));
    expect(onPickPrompt).toHaveBeenCalledWith('检查卡密低库存的卡券组，给出补货优先级');
  });

  test('历史脏回复中的模型工具标记在渲染前被清除', /* 当前测试验证前端兜底净化。 */ () => {
    // dirtyAgent 是历史脏数据：正文原样存着原生工具调用标记与参数原文。
    const dirtyAgent: OpsThreadMessageView = {
      id: 6,
      threadId: 1,
      actor: 'agent',
      content: '已核对。\n<｜｜DSML｜｜ calls>\n<｜｜DSML｜｜ invoke name="item_get">\n<｜｜DSML｜｜ parameter name="item_id">SN001</｜｜DSML｜｜ parameter>\n</｜｜DSML｜｜ invoke>\n</｜｜DSML｜｜ calls>',
      status: 'sent',
      pendingActionId: 0,
      createdAt: 3,
    };
    render(
      <OpsMessageList messages={[dirtyAgent]} pendingActions={[]} hasMore={false} onLoadOlder={vi.fn()} onConfirm={vi.fn()} onCancel={vi.fn()} />,
    );
    // text 是 Agent 气泡渲染出的全部可见文本。
    const text = screen.getByTestId('ops-message-agent').textContent ?? '';
    expect(text).not.toContain('｜DSML｜');
    expect(text).not.toContain('SN001');
    expect(text).toContain('已核对。');
  });

  test('管理员粘贴的含标记日志保持原文', /* 当前测试验证只对 Agent 回复净化。 */ () => {
    // adminLog 是管理员粘贴的日志原文，里面带有与模型标记相同的字符。
    const adminLog: OpsThreadMessageView = { id: 7, threadId: 1, actor: 'admin', content: '日志：<｜｜DSML｜｜ calls>', status: 'sent', pendingActionId: 0, createdAt: 4 };
    render(
      <OpsMessageList messages={[adminLog]} pendingActions={[]} hasMore={false} onLoadOlder={vi.fn()} onConfirm={vi.fn()} onCancel={vi.fn()} />,
    );
    expect(screen.getByTestId('ops-message-admin').textContent).toContain('日志：<｜｜DSML｜｜ calls>');
  });

  test('复制 Agent 回复时写入净化后的正文', /* 当前测试验证剪贴板内容不含模型标记。 */ async () => {
    // writeText 是剪贴板替身，用于断言复制内容。
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true });
    // dirtyAgent 是含工具标记的 Agent 回复。
    const dirtyAgent: OpsThreadMessageView = {
      id: 8, threadId: 1, actor: 'agent', content: '已核对。\n<｜｜DSML｜｜ calls>\n</｜｜DSML｜｜ calls>', status: 'sent', pendingActionId: 0, createdAt: 5,
    };
    render(
      <OpsMessageList messages={[dirtyAgent]} pendingActions={[]} hasMore={false} onLoadOlder={vi.fn()} onConfirm={vi.fn()} onCancel={vi.fn()} />,
    );
    fireEvent.click(screen.getByRole('button', { name: '复制回复' }));
    expect(await screen.findByRole('button', { name: '已复制回复' })).toBeTruthy();
    expect(writeText).toHaveBeenCalledWith('已核对。');
  });

  test('线程分隔行展示日期与只读标记', /* 当前测试验证线程上下文标识。 */ () => {
    render(
      <OpsMessageList
        messages={[adminMessage]}
        pendingActions={[]}
        hasMore={false}
        threadLabel="今天"
        readOnlyHint
        onLoadOlder={vi.fn()}
        onConfirm={vi.fn()}
        onCancel={vi.fn()}
      />,
    );
    expect(screen.getByText('今天')).toBeTruthy();
    expect(screen.getByText('只读')).toBeTruthy();
  });
});
