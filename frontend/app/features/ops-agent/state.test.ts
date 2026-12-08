import { describe,expect,test } from 'vitest';
import type { OpsPendingActionView,OpsThreadMessageView } from './models';
import { agentStatusLabel,applyDelta,ensureTodayThread,expiryLabel,groupThreads,isHistoricalThread,mergeThreadMessages,parseOpsEventFrame,threadDateLabel,threadDateTitle,upsertPendingAction,upsertToolStep } from './state';

/** messageOf 构造指定主键与正文的线程消息，正文用于区分合并前后内容。 */
const messageOf = (id: number, content: string): OpsThreadMessageView => ({
  id, threadId: 1, actor: 'agent', content, status: 'sent', pendingActionId: 0, createdAt: id,
});

/** actionOf 构造指定主键与状态的待确认动作。 */
const actionOf = (id: number, status: string): OpsPendingActionView => ({
  id, threadId: 1, toolName: 'item_update', summary: '更新商品', risk: 'write', status,
  resultSummary: '', createdAt: 1, expiresAt: 2, resolvedAt: 0,
});

describe('ops agent state', /* 当前测试组验证运营数据层的纯函数合并、日期判断与帧解析。 */ () => {
  test('mergeThreadMessages 按主键去重并升序，同主键保留后到内容', /* 当前测试验证发送返回消息与 WS 回显去重。 */ () => {
    // merged 是两批含重复主键消息的合并结果。
    const merged = mergeThreadMessages([messageOf(3, '旧'), messageOf(1, '一')], [messageOf(2, '二'), messageOf(3, '新')]);
    expect(merged.map(/* message 是合并结果中的消息。 */ message => message.id)).toEqual([1, 2, 3]);
    expect(merged[2].content).toBe('新');
  });

  test('upsertPendingAction 按主键覆盖，新动作追加末尾', /* 当前测试验证动作实时更新与新增。 */ () => {
    // current 是初始动作列表。
    const current = [actionOf(5, 'pending')];
    // replaced 是同主键动作覆盖后的列表。
    const replaced = upsertPendingAction(current, actionOf(5, 'succeeded'));
    expect(replaced).toHaveLength(1);
    expect(replaced[0].status).toBe('succeeded');
    // appended 是新增动作追加后的列表。
    const appended = upsertPendingAction(replaced, actionOf(6, 'pending'));
    expect(appended.map(/* action 是动作列表项。 */ action => action.id)).toEqual([5, 6]);
  });

  test('isHistoricalThread 只在日期等于本地今日时为可写', /* 当前测试验证历史线程只读判断。 */ () => {
    expect(isHistoricalThread('2026-12-06', '2026-12-06')).toBe(false);
    expect(isHistoricalThread('2026-12-05', '2026-12-06')).toBe(true);
    expect(isHistoricalThread('', '2026-12-06')).toBe(true);
  });

  test('ensureTodayThread 在缺少今日线程时插入 id=0 占位', /* 当前测试验证当天首条消息前仍可开始对话。 */ () => {
    // history 是仅有历史线程的列表。
    const history = [{ id: 2, threadDate: '2026-12-05', lastMessageAt: 1, lastMessagePreview: '旧' }];
    // ensured 是补齐今日占位后的列表。
    const ensured = ensureTodayThread(history, '2026-12-06');
    expect(ensured).toHaveLength(2);
    expect(ensured[0]).toEqual({ id: 0, threadDate: '2026-12-06', lastMessageAt: 0, lastMessagePreview: '' });
    // already 是已含今日线程的列表，不应重复插入。
    expect(ensureTodayThread([{ id: 3, threadDate: '2026-12-06', lastMessageAt: 2, lastMessagePreview: '新' }], '2026-12-06')).toHaveLength(1);
  });

  test('agentStatusLabel 映射运行中、完成与失败', /* 当前测试验证运行状态文案。 */ () => {
    expect(agentStatusLabel('running')).toBe('Agent 正在处理');
    expect(agentStatusLabel('completed')).toBe('已完成');
    expect(agentStatusLabel('failed')).toBe('处理失败');
    expect(agentStatusLabel('unknown')).toBe('');
  });

  test('parseOpsEventFrame 归一消息、动作与状态帧并丢弃无效帧', /* 当前测试验证实时帧解析与归属字段。 */ () => {
    // messageFrame 是合法运营消息帧的解析结果。
    const messageFrame = parseOpsEventFrame({
      type: 'ops.message',
      thread_id: 7,
      message: { id: 11, thread_id: 7, actor: 'agent', content: '建议', status: 'sent', pending_action_id: 0, created_at: 100 },
    });
    expect(messageFrame?.type).toBe('ops.message');
    expect(messageFrame?.threadId).toBe(7);
    expect(messageFrame?.message?.actor).toBe('agent');

    // actionFrame 是合法动作帧的解析结果。
    const actionFrame = parseOpsEventFrame({
      type: 'ops.pending_action',
      thread_id: 7,
      pending_action: { id: 5, thread_id: 7, tool_name: 'item_update', summary: '更新', risk: 'write', status: 'pending', result_summary: '', created_at: 1, expires_at: 2, resolved_at: 0 },
    });
    expect(actionFrame?.pendingAction?.toolName).toBe('item_update');

    // statusFrame 是合法状态帧的解析结果。
    const statusFrame = parseOpsEventFrame({ type: 'ops.agent_status', thread_id: 7, status: 'running' });
    expect(statusFrame?.status).toBe('running');

    expect(parseOpsEventFrame({ type: 'message.created', message: { id: 1 } })).toBeNull();
    expect(parseOpsEventFrame({ type: 'ops.message' })).toBeNull();
    expect(parseOpsEventFrame('broken')).toBeNull();
  });

  test('parseOpsEventFrame 解析增量与工具过程帧', /* 当前测试验证流式过程帧的归一。 */ () => {
    // deltaFrame 是合法增量帧的解析结果。
    const deltaFrame = parseOpsEventFrame({ type: 'ops.delta', thread_id: 5, delta: '查询', seq: 3 });
    expect(deltaFrame?.type).toBe('ops.delta');
    expect(deltaFrame?.threadId).toBe(5);
    expect(deltaFrame?.delta).toBe('查询');
    expect(deltaFrame?.seq).toBe(3);

    // toolFrame 是合法工具开始帧的解析结果。
    const toolFrame = parseOpsEventFrame({
      type: 'ops.tool_call', thread_id: 5,
      tool: { name: 'order_list', call_id: 'c1', args_summary: 'status=paid', status: 'running' },
    });
    expect(toolFrame?.type).toBe('ops.tool_call');
    expect(toolFrame?.tool?.name).toBe('order_list');
    expect(toolFrame?.tool?.callId).toBe('c1');
    expect(toolFrame?.tool?.argsSummary).toBe('status=paid');
    expect(toolFrame?.tool?.status).toBe('running');

    // resultFrame 是合法工具结束帧的解析结果。
    const resultFrame = parseOpsEventFrame({
      type: 'ops.tool_result', thread_id: 5,
      tool: { call_id: 'c1', status: 'succeeded', duration_ms: 320, result_summary: '3 条订单' },
    });
    expect(resultFrame?.tool?.status).toBe('succeeded');
    expect(resultFrame?.tool?.durationMs).toBe(320);
    expect(resultFrame?.tool?.resultSummary).toBe('3 条订单');

    expect(parseOpsEventFrame({ type: 'ops.delta', thread_id: 5 })).toBeNull();
    expect(parseOpsEventFrame({ type: 'ops.tool_call', thread_id: 5 })).toBeNull();
  });

  test('applyDelta 丢弃过期序号并保留较新内容', /* 当前测试验证乱序增量不会让正文回退。 */ () => {
    // stale 是序号落后于当前的增量应用结果，必须原样返回。
    const stale = applyDelta({ content: '查询', seq: 5 }, '查询订单', 4);
    expect(stale).toEqual({ content: '查询', seq: 5 });

    // fresh 是序号领先的增量应用结果，必须覆盖正文。
    const fresh = applyDelta({ content: '查询', seq: 5 }, '查询订单', 6);
    expect(fresh).toEqual({ content: '查询订单', seq: 6 });
  });

  test('upsertToolStep 按调用标识把开始与结束合并成一条', /* 当前测试验证工具步骤不会被拆成两行。 */ () => {
    // running 是工具开始事件写入后的列表。
    const running = upsertToolStep([], { name: 'order_list', callId: 'c1', argsSummary: '', resultSummary: '', status: 'running', durationMs: 0 });
    expect(running).toHaveLength(1);

    // done 是工具结束事件更新后的列表。
    const done = upsertToolStep(running, { name: 'order_list', callId: 'c1', argsSummary: '', resultSummary: '3 条订单', status: 'succeeded', durationMs: 320 });
    expect(done).toHaveLength(1);
    expect(done[0].status).toBe('succeeded');
    expect(done[0].resultSummary).toBe('3 条订单');
    expect(done[0].durationMs).toBe(320);
  });

  test('upsertToolStep 在结束帧缺少工具名时保留开始帧的名称', /* 当前测试验证结束帧只带调用标识时不会把工具名清空。 */ () => {
    // running 是工具开始事件写入后的列表。
    const running = upsertToolStep([], { name: 'order_list', callId: 'c1', argsSummary: 'status=paid', resultSummary: '', status: 'running', durationMs: 0 });
    // done 是只携带调用标识与结果的结束事件应用结果。
    const done = upsertToolStep(running, { name: '', callId: 'c1', argsSummary: '', resultSummary: '3 条订单', status: 'succeeded', durationMs: 320 });
    expect(done[0].name).toBe('order_list');
    expect(done[0].argsSummary).toBe('status=paid');
    expect(done[0].resultSummary).toBe('3 条订单');
  });
  test('threadDateLabel 把日期渲染为相对称谓与带星期的日期', /* 当前测试验证今天、昨天与更早日期的文案。 */ () => {
    expect(threadDateLabel('2026-12-09', '2026-12-09')).toBe('今天');
    expect(threadDateLabel('2026-12-08', '2026-12-09')).toBe('昨天');
    expect(threadDateLabel('2026-12-06', '2026-12-09')).toBe('12月6日 周日');
    expect(threadDateLabel('', '2026-12-09')).toBe('');
    expect(threadDateTitle('2026-12-06')).toBe('12月6日 周日');
    expect(threadDateTitle('bad')).toBe('bad');
  });

  test('groupThreads 按今天、近 7 天、更早聚合且组内倒序', /* 当前测试验证分组边界与排序。 */ () => {
    // threads 是跨越三个分组且刻意乱序的线程列表。
    const threads = [
      { id: 1, threadDate: '2026-11-01', lastMessageAt: 1, lastMessagePreview: '' },
      { id: 2, threadDate: '2026-12-09', lastMessageAt: 2, lastMessagePreview: '' },
      { id: 3, threadDate: '2026-12-07', lastMessageAt: 3, lastMessagePreview: '' },
      { id: 4, threadDate: '2026-12-09', lastMessageAt: 4, lastMessagePreview: '' },
    ];
    // groups 是聚合后的线程分组。
    const groups = groupThreads(threads, '2026-12-09');
    expect(groups.map(/* 映射回调只取分组标识。 */ group => group.key)).toEqual(['today', 'recent', 'older']);
    expect(groups[0].threads.map(/* 映射回调只取主键。 */ thread => thread.id)).toEqual([4, 2]);
    expect(groups[1].threads.map(/* 映射回调只取主键。 */ thread => thread.id)).toEqual([3]);
    expect(groups[2].threads.map(/* 映射回调只取主键。 */ thread => thread.id)).toEqual([1]);
  });

  test('expiryLabel 按剩余时长给出秒、分钟与小时文案', /* 当前测试验证倒计时分级与过期态。 */ () => {
    expect(expiryLabel(0, 1_000)).toBe('');
    expect(expiryLabel(1_000, 1_000)).toBe('已过期');
    expect(expiryLabel(1_000 + 30_000, 1_000)).toBe('30 秒后过期');
    expect(expiryLabel(1_000 + 120_000, 1_000)).toBe('2 分钟后过期');
    expect(expiryLabel(1_000 + 7_200_000, 1_000)).toBe('2 小时后过期');
  });
});
