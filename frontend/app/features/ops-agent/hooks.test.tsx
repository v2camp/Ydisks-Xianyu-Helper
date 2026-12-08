// @vitest-environment jsdom
import { act,renderHook,waitFor } from '@testing-library/react';
import { beforeEach,describe,expect,test,vi } from 'vitest';
import { ApiError } from '../../../shared/http/client';
import type { OpsChannelView,OpsPendingActionView,OpsThreadMessageView,OpsThreadView } from './models';
import { cancelOpsPendingAction,cancelOpsTurn,confirmOpsPendingAction,getOpsAutoApprove,getOpsChannels,getOpsPendingActions,getOpsThreadMessages,getOpsThreads,sendOpsThreadMessage,setOpsAutoApprove } from './api';
import { useOpsAutoApprove,useOpsChannels,useOpsThreads } from './hooks';

// realtimeMock 保存实时订阅注册的处理函数，供测试直接投递运营帧。
const realtimeMock = vi.hoisted(/* 提升声明以便 mock 工厂在模块求值前引用。 */ () => ({ handler: null as ((frame: Record<string, unknown>) => void) | null }));

vi.mock('../../../shared/realtime/userEvents', /* 当前工厂替代实时总线，只暴露处理函数用于投递帧。 */ () => ({
  useUserEventsByPrefix: /* 替身记录实时订阅处理函数供测试投递。 */ (
    /* _prefixes 是业务订阅前缀。 */ _prefixes: readonly string[],
    /* handler 是运营帧处理函数。 */ handler: (frame: Record<string, unknown>) => void,
  ) => {
    /* 当前替身记录最新处理函数，供测试直接投递运营帧。 */
    realtimeMock.handler = handler;
  },
}));

vi.mock('./api', /* 当前工厂提供运营 API 的确定性替身。 */ () => ({
  getOpsThreads: vi.fn(),
  getOpsThreadMessages: vi.fn(),
  sendOpsThreadMessage: vi.fn(),
  getOpsChannels: vi.fn(),
  getOpsPendingActions: vi.fn(),
  confirmOpsPendingAction: vi.fn(),
  cancelOpsPendingAction: vi.fn(),
  cancelOpsTurn: vi.fn(),
  getOpsAutoApprove: vi.fn(),
  setOpsAutoApprove: vi.fn(),
  isOpsTurnConflict: /* 当前替身按统一错误状态码识别 409 冲突。 */ (error: unknown) => (
    typeof error === 'object' && error !== null && (error as Record<string, unknown>).status === 409
  ),
}));

// threadsMock 是线程列表读取的可控替身。
const threadsMock = vi.mocked(getOpsThreads);
// messagesMock 是线程消息读取的可控替身。
const messagesMock = vi.mocked(getOpsThreadMessages);
// sendMock 是发送请求的可控替身。
const sendMock = vi.mocked(sendOpsThreadMessage);
// channelsMock 是通道状态读取的可控替身。
const channelsMock = vi.mocked(getOpsChannels);
// actionsMock 是待确认动作读取的可控替身。
const actionsMock = vi.mocked(getOpsPendingActions);
// confirmMock 是动作确认的可控替身。
const confirmMock = vi.mocked(confirmOpsPendingAction);
// cancelMock 是动作取消的可控替身。
const cancelMock = vi.mocked(cancelOpsPendingAction);
// cancelTurnMock 是回合取消的可控替身。
const cancelTurnMock = vi.mocked(cancelOpsTurn);
// autoApproveMock 是免授权开关读取的可控替身。
const autoApproveMock = vi.mocked(getOpsAutoApprove);
// saveAutoApproveMock 是免授权开关保存的可控替身。
const saveAutoApproveMock = vi.mocked(setOpsAutoApprove);

/** localToday 复刻 Hook 的本地日期格式，用于构造今日线程夹具。 */
const localToday = (): string => {
  // now 是当前本地时刻。
  const now = new Date();
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}-${String(now.getDate()).padStart(2, '0')}`;
};

// todayDate 是测试运行时的本地今日日期。
const todayDate = localToday();
// todayThread 是今日线程，初始加载应自动选中。
const todayThread: OpsThreadView = { id: 1, threadDate: todayDate, lastMessageAt: 200, lastMessagePreview: '建议' };
// historyThread 是历史线程，发送必须被 Hook 层拒绝。
const historyThread: OpsThreadView = { id: 2, threadDate: '2000-01-01', lastMessageAt: 100, lastMessagePreview: '旧消息' };
// agentMessage 是今日线程的 Agent 首条消息。
const agentMessage: OpsThreadMessageView = { id: 11, threadId: 1, actor: 'agent', content: '建议调整标题', status: 'sent', pendingActionId: 0, createdAt: 100 };
// adminMessage 是发送成功后返回的管理员消息。
const adminMessage: OpsThreadMessageView = { id: 12, threadId: 1, actor: 'admin', content: '收到', status: 'sent', pendingActionId: 0, createdAt: 200 };
// pendingAction 是今日线程的待确认动作。
const pendingAction: OpsPendingActionView = {
  id: 5, threadId: 1, toolName: 'item_update', summary: '更新商品标题', risk: 'write', status: 'pending',
  resultSummary: '', createdAt: 150, expiresAt: 300, resolvedAt: 0,
};
// webChannel 是始终可用的 Web 通道状态。
const webChannel: OpsChannelView = { channel: 'web', label: 'Web（内置）', available: true, status: 'ready' };

/** StaleMessagesPage 是测试中挂起的历史线程消息页响应。 */
type StaleMessagesPage = {
  /** messages 是历史线程消息列表。 */
  messages: OpsThreadMessageView[];
  /** hasMore 表示是否还有更早消息。 */
  hasMore: boolean;
};

/** emitOpsFrame 通过实时订阅处理函数投递一帧运营事件。 */
const emitOpsFrame = (frame: Record<string, unknown>): void => {
  act(/* 投递回调触发实时帧处理。 */ () => { realtimeMock.handler?.(frame); });
};

beforeEach(/* 当前回调重置替身与实时处理函数，并设置默认成功响应。 */ () => {
  vi.clearAllMocks();
  realtimeMock.handler = null;
  threadsMock.mockResolvedValue([todayThread, historyThread]);
  messagesMock.mockResolvedValue({ messages: [agentMessage], hasMore: false });
  actionsMock.mockResolvedValue([pendingAction]);
  sendMock.mockResolvedValue({ message: adminMessage, thread: { ...todayThread, lastMessageAt: adminMessage.createdAt, lastMessagePreview: '收到' } });
  channelsMock.mockResolvedValue([webChannel]);
  autoApproveMock.mockResolvedValue(false);
  saveAutoApproveMock.mockResolvedValue(undefined);
  confirmMock.mockResolvedValue({ ...pendingAction, status: 'succeeded', resultSummary: '完成', resolvedAt: 400 });
  cancelMock.mockResolvedValue({ ...pendingAction, status: 'cancelled', resolvedAt: 400 });
  cancelTurnMock.mockResolvedValue(undefined);
});

describe('useOpsThreads', /* 当前测试组验证线程加载、发送、实时更新、历史只读与动作处置。 */ () => {
  test('当天没有线程时创建今日占位线程并允许首条发送', /* 当前测试验证空列表也能开始第一轮对话并由真实线程替换占位。 */ async () => {
    threadsMock.mockResolvedValue([]);
    messagesMock.mockResolvedValue({ messages: [], hasMore: false });
    actionsMock.mockResolvedValue([]);
    // realThread 是首条消息发送成功后服务端返回的真实今日线程。
    const realThread: OpsThreadView = { ...todayThread, lastMessageAt: adminMessage.createdAt, lastMessagePreview: '收到' };
    sendMock.mockResolvedValue({ message: adminMessage, thread: realThread });
    // hook 是空线程列表下的运营数据层。
    const hook = renderHook(/* 当前工厂挂载空线程列表场景。 */ () => useOpsThreads());
    await waitFor(/* 等待今日占位线程被自动选中。 */ () => expect(hook.result.current.selectedThread?.id).toBe(0));
    expect(hook.result.current.selectedThread?.threadDate).toBe(todayDate);
    expect(messagesMock).not.toHaveBeenCalled();
    await act(/* 首条发送回调触发真实线程创建。 */ async () => { await hook.result.current.send('你好'); });
    expect(sendMock).toHaveBeenCalledWith('你好', expect.objectContaining({ signal: expect.any(AbortSignal) }));
    await waitFor(/* 等待占位线程被真实线程替换。 */ () => expect(hook.result.current.selectedThread?.id).toBe(realThread.id));
    expect(hook.result.current.messages).toEqual([adminMessage]);
    expect(hook.result.current.threads.some(/* thread 是当前列表项。 */ thread => thread.id === 0)).toBe(false);
    hook.unmount();
  });


  test('初始加载线程并自动选中今日线程', /* 当前测试验证今日线程选择与消息、动作并行读取。 */ async () => {
    // hook 是运营数据层的渲染结果。
    const hook = renderHook(/* 当前工厂挂载运营数据层 Hook。 */ () => useOpsThreads());
    await waitFor(/* 等待今日线程被自动选中。 */ () => expect(hook.result.current.selectedThread?.id).toBe(todayThread.id));
    await waitFor(/* 等待首屏消息落地。 */ () => expect(hook.result.current.messages).toEqual([agentMessage]));
    expect(hook.result.current.threads).toEqual([todayThread, historyThread]);
    expect(threadsMock).toHaveBeenCalledWith(30, expect.objectContaining({ signal: expect.any(AbortSignal) }));
    expect(messagesMock).toHaveBeenCalledWith(todayThread.id, undefined, 50, expect.objectContaining({ signal: expect.any(AbortSignal) }));
    expect(actionsMock).toHaveBeenCalledWith(todayThread.id, 50, expect.objectContaining({ signal: expect.any(AbortSignal) }));
    hook.unmount();
  });

  test('发送成功追加管理员消息并清空草稿，409 提示 Agent 正在处理', /* 当前测试验证发送增量更新与冲突映射。 */ async () => {
    // hook 是运营数据层的渲染结果。
    const hook = renderHook(/* 当前工厂挂载运营数据层 Hook。 */ () => useOpsThreads());
    await waitFor(/* 等待今日线程消息落地。 */ () => expect(hook.result.current.messages).toHaveLength(1));
    act(/* 写入输入草稿。 */ () => hook.result.current.setDraft('收到'));
    // sent 表示本次发送是否成功。
    let sent = false;
    await act(/* 触发发送。 */ async () => { sent = await hook.result.current.send('收到'); });
    expect(sent).toBe(true);
    expect(sendMock).toHaveBeenCalledWith('收到', expect.objectContaining({ signal: expect.any(AbortSignal) }));
    expect(hook.result.current.messages.map(/* message 是消息流中的消息。 */ message => message.id)).toEqual([agentMessage.id, adminMessage.id]);
    expect(hook.result.current.draft).toBe('');
    expect(hook.result.current.threads[0].lastMessagePreview).toBe('收到');

    sendMock.mockRejectedValueOnce(new ApiError(409, { code: 'turn_in_progress', message: 'busy' }));
    await act(/* 再次发送触发 409 冲突。 */ async () => { sent = await hook.result.current.send('再来'); });
    expect(sent).toBe(false);
    expect(hook.result.current.error).toContain('Agent 正在处理');
    hook.unmount();
  });

  test('收到 ops.message 与 ops.pending_action 时只更新当前线程', /* 当前测试验证实时帧归属过滤与状态合并。 */ async () => {
    // hook 是运营数据层的渲染结果。
    const hook = renderHook(/* 当前工厂挂载运营数据层 Hook。 */ () => useOpsThreads());
    await waitFor(/* 等待今日线程消息落地。 */ () => expect(hook.result.current.messages).toHaveLength(1));
    emitOpsFrame({
      type: 'ops.message',
      thread_id: todayThread.id,
      message: { id: 13, thread_id: 1, actor: 'agent', content: '新建议', status: 'sent', pending_action_id: 0, created_at: 300 },
    });
    await waitFor(/* 等待实时消息合并。 */ () => expect(hook.result.current.messages.map(/* message 是消息流中的消息。 */ message => message.id)).toContain(13));
    emitOpsFrame({
      type: 'ops.pending_action',
      thread_id: todayThread.id,
      pending_action: { ...pendingAction, status: 'succeeded', result_summary: '完成' },
    });
    await waitFor(/* 等待动作状态覆盖。 */ () => expect(hook.result.current.pendingActions[0].status).toBe('succeeded'));
    emitOpsFrame({
      type: 'ops.message',
      thread_id: 999,
      message: { id: 14, thread_id: 999, actor: 'agent', content: '其他线程', status: 'sent', pending_action_id: 0, created_at: 400 },
    });
    expect(hook.result.current.messages.map(/* message 是消息流中的消息。 */ message => message.id)).not.toContain(14);
    hook.unmount();
  });

  test('收到增量与工具帧时累积流式过程，落库消息到达即清空', /* 当前测试验证流式气泡的累积、乱序丢弃与收口。 */ async () => {
    // hook 是运营数据层的渲染结果。
    const hook = renderHook(/* 当前工厂挂载运营数据层 Hook。 */ () => useOpsThreads());
    await waitFor(/* 等待今日线程消息落地。 */ () => expect(hook.result.current.messages).toHaveLength(1));
    emitOpsFrame({ type: 'ops.delta', thread_id: todayThread.id, delta: '查询', seq: 1 });
    await waitFor(/* 等待首帧增量。 */ () => expect(hook.result.current.streaming.content).toBe('查询'));
    emitOpsFrame({ type: 'ops.delta', thread_id: todayThread.id, delta: '查询订单', seq: 2 });
    await waitFor(/* 等待正文被更新。 */ () => expect(hook.result.current.streaming.content).toBe('查询订单'));
    emitOpsFrame({ type: 'ops.delta', thread_id: todayThread.id, delta: '旧内容', seq: 1 });
    expect(hook.result.current.streaming.content).toBe('查询订单');
    emitOpsFrame({
      type: 'ops.tool_call', thread_id: todayThread.id,
      tool: { name: 'order_list', call_id: 'c1', args_summary: 'status=paid', status: 'running' },
    });
    await waitFor(/* 等待工具步骤出现。 */ () => expect(hook.result.current.streaming.tools).toHaveLength(1));
    emitOpsFrame({
      type: 'ops.tool_result', thread_id: todayThread.id,
      tool: { call_id: 'c1', status: 'succeeded', duration_ms: 320, result_summary: '3 条订单' },
    });
    await waitFor(/* 等待工具步骤被合并为成功。 */ () => expect(hook.result.current.streaming.tools[0].status).toBe('succeeded'));
    expect(hook.result.current.streaming.tools[0].name).toBe('order_list');
    emitOpsFrame({
      type: 'ops.message', thread_id: todayThread.id,
      message: { id: 21, thread_id: 1, actor: 'agent', content: '查询订单完成', status: 'sent', pending_action_id: 0, created_at: 500 },
    });
    await waitFor(/* 等待落库消息清空流式状态。 */ () => expect(hook.result.current.streaming.content).toBe(''));
    expect(hook.result.current.streaming.tools).toHaveLength(0);
    hook.unmount();
  });

  test('取消在途回合后清空运行状态与流式预览', /* 当前测试验证取消成功后界面立即回到空闲态。 */ async () => {
    // hook 是运营数据层的渲染结果。
    const hook = renderHook(/* 当前工厂挂载运营数据层 Hook。 */ () => useOpsThreads());
    await waitFor(/* 等待今日线程消息落地。 */ () => expect(hook.result.current.messages).toHaveLength(1));
    emitOpsFrame({ type: 'ops.delta', thread_id: todayThread.id, delta: '查询中', seq: 1 });
    await waitFor(/* 等待流式正文出现。 */ () => expect(hook.result.current.streaming.content).toBe('查询中'));
    emitOpsFrame({ type: 'ops.agent_status', thread_id: todayThread.id, status: 'running' });
    await waitFor(/* 等待运行状态生效。 */ () => expect(hook.result.current.agentStatus).toBe('running'));
    // ok 是取消操作的返回值。
    const ok = await act(/* 当前回调触发取消请求。 */ async () => hook.result.current.cancelTurn());
    expect(ok).toBe(true);
    expect(cancelTurnMock).toHaveBeenCalledWith(todayThread.id);
    expect(hook.result.current.agentStatus).toBe('cancelled');
    expect(hook.result.current.streaming.content).toBe('');
    hook.unmount();
  });

  test('历史线程发送在 Hook 层被拒绝', /* 当前测试验证只读线程不发出请求。 */ async () => {
    // hook 是运营数据层的渲染结果。
    const hook = renderHook(/* 当前工厂挂载运营数据层 Hook。 */ () => useOpsThreads());
    await waitFor(/* 等待今日线程选中。 */ () => expect(hook.result.current.selectedThread?.id).toBe(todayThread.id));
    act(/* 切换到历史线程。 */ () => hook.result.current.selectThread(historyThread));
    await waitFor(/* 等待历史线程成为选中项。 */ () => expect(hook.result.current.selectedThread?.id).toBe(historyThread.id));
    await waitFor(/* 等待历史线程消息落地。 */ () => expect(hook.result.current.messages).toHaveLength(1));
    sendMock.mockClear();
    // sent 表示历史线程发送是否被接受。
    let sent = true;
    await act(/* 尝试向历史线程发送。 */ async () => { sent = await hook.result.current.send('测试'); });
    expect(sent).toBe(false);
    expect(sendMock).not.toHaveBeenCalled();
    expect(hook.result.current.error).toContain('历史会话只读');
    hook.unmount();
  });

  test('确认与取消动作后按服务端状态更新列表', /* 当前测试验证动作处置结果覆盖本地状态。 */ async () => {
    // hook 是运营数据层的渲染结果。
    const hook = renderHook(/* 当前工厂挂载运营数据层 Hook。 */ () => useOpsThreads());
    await waitFor(/* 等待待确认动作加载。 */ () => expect(hook.result.current.pendingActions).toHaveLength(1));
    // done 表示本次动作处置是否成功。
    let done = false;
    await act(/* 确认动作。 */ async () => { done = await hook.result.current.confirmAction(pendingAction.id); });
    expect(done).toBe(true);
    expect(confirmMock).toHaveBeenCalledWith(pendingAction.id, expect.objectContaining({ signal: expect.any(AbortSignal) }));
    expect(hook.result.current.pendingActions[0].status).toBe('succeeded');
    await act(/* 取消动作。 */ async () => { done = await hook.result.current.cancelAction(pendingAction.id); });
    expect(done).toBe(true);
    expect(hook.result.current.pendingActions[0].status).toBe('cancelled');
    hook.unmount();
  });

  test('切换线程时丢弃旧线程晚到的消息响应', /* 当前测试验证消息代次隔离，旧响应不得覆盖新线程。 */ async () => {
    // resolveStale 控制历史线程消息响应的完成时机。
    let resolveStale: (value: StaleMessagesPage) => void = () => undefined;
    // hook 是运营数据层的渲染结果。
    const hook = renderHook(/* 当前工厂挂载运营数据层 Hook。 */ () => useOpsThreads());
    await waitFor(/* 等待今日线程首屏消息落地。 */ () => expect(hook.result.current.messages).toHaveLength(1));
    // staleMessage 是历史线程晚到的消息。
    const staleMessage: OpsThreadMessageView = { id: 21, threadId: 2, actor: 'agent', content: '旧线程', status: 'sent', pendingActionId: 0, createdAt: 50 };
    messagesMock.mockImplementationOnce(/* 当前实现让历史线程请求保持挂起。 */ () => new Promise(/* executor 保存响应完成函数。 */ resolve => { resolveStale = resolve; }));
    act(/* 切到历史线程，消息请求挂起。 */ () => hook.result.current.selectThread(historyThread));
    messagesMock.mockResolvedValueOnce({ messages: [agentMessage], hasMore: false });
    await act(/* 立即切回今日线程。 */ async () => { hook.result.current.selectThread(todayThread); });
    await waitFor(/* 等待今日线程消息落地。 */ () => expect(hook.result.current.messages.map(/* message 是消息流中的消息。 */ message => message.id)).toEqual([agentMessage.id]));
    await act(/* 让历史线程响应最后到达。 */ async () => {
      resolveStale({ messages: [staleMessage], hasMore: false });
      await Promise.resolve();
    });
    expect(hook.result.current.messages.map(/* message 是消息流中的消息。 */ message => message.id)).toEqual([agentMessage.id]);
    hook.unmount();
  });
});

describe('useOpsAutoApprove', /* 当前测试组验证免授权开关的读取与保存。 */ () => {
  test('加载并保存免授权开关', /* 当前测试验证读取结果与服务端写回参数。 */ async () => {
    autoApproveMock.mockResolvedValueOnce(true);
    // hook 是免授权开关 Hook 的渲染结果。
    const hook = renderHook(/* 当前工厂挂载免授权开关 Hook。 */ () => useOpsAutoApprove());
    await waitFor(/* 等待读取结果落地。 */ () => expect(hook.result.current.enabled).toBe(true));
    expect(hook.result.current.loading).toBe(false);
    // saved 表示保存是否成功。
    let saved = false;
    await act(/* 关闭免授权开关。 */ async () => { saved = await hook.result.current.setEnabled(false); });
    expect(saved).toBe(true);
    expect(saveAutoApproveMock).toHaveBeenCalledWith(false, expect.objectContaining({ signal: expect.any(AbortSignal) }));
    expect(hook.result.current.enabled).toBe(false);
    hook.unmount();
  });
});

describe('useOpsChannels', /* 当前测试组验证通道状态读取。 */ () => {
  test('加载通道状态列表', /* 当前测试验证通道读取与返回值。 */ async () => {
    // hook 是通道状态 Hook 的渲染结果。
    const hook = renderHook(/* 当前工厂挂载通道状态 Hook。 */ () => useOpsChannels());
    await waitFor(/* 等待通道列表落地。 */ () => expect(hook.result.current.channels).toHaveLength(1));
    expect(hook.result.current.channels).toEqual([webChannel]);
    expect(channelsMock).toHaveBeenCalledWith(expect.objectContaining({ signal: expect.any(AbortSignal) }));
    hook.unmount();
  });
});
