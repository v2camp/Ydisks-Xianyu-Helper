import { describe,expect,test } from 'vitest';
import type { OpsPendingActionView,OpsThreadMessageView } from './models';
import { agentStatusLabel,ensureTodayThread,isHistoricalThread,mergeThreadMessages,parseOpsEventFrame,upsertPendingAction } from './state';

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
});
