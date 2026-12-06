// @vitest-environment jsdom
import { cleanup,fireEvent,render,screen } from '@testing-library/react';
import { afterEach,beforeEach,describe,expect,test,vi } from 'vitest';
import OpsAgent from './OpsAgent';
import { useOpsAutoApprove,useOpsChannels,useOpsThreads } from '../hooks';
import type { UseOpsAutoApproveResult,UseOpsChannelsResult,UseOpsThreadsResult } from '../hooks';
import type { OpsChannelView,OpsPendingActionView,OpsThreadMessageView,OpsThreadView } from '../models';
import { useUserIntegrations } from '../../../../shared/async/useUserIntegrations';
import type { UserIntegrationsState } from '../../../../shared/async/useUserIntegrations';

vi.mock('../hooks', /* 当前工厂替代运营数据层，页面测试只关注渲染与交互。 */ () => ({
  useOpsThreads: vi.fn(),
  useOpsAutoApprove: vi.fn(),
  useOpsChannels: vi.fn(),
}));

vi.mock('../components/QQConversationPanel', /* 当前工厂用轻量替身隔离旧 QQ 会话的网络请求。 */ () => ({
  QQConversationPanel: /* 轻量替身只渲染固定标识，避免触发旧 QQ 会话网络请求。 */ () => <div data-testid="qq-panel">QQ 会话面板</div>,
}));

vi.mock('../../../../shared/async/useUserIntegrations', /* 当前工厂替代用户集成配置读取与保存。 */ () => ({
  useUserIntegrations: vi.fn(),
}));

// threadsHook 是运营数据层替身。
const threadsHook = vi.mocked(useOpsThreads);
// autoApproveHook 是免授权开关替身。
const autoApproveHook = vi.mocked(useOpsAutoApprove);
// channelsHook 是通道状态替身。
const channelsHook = vi.mocked(useOpsChannels);
// integrationsHook 是用户集成配置替身。
const integrationsHook = vi.mocked(useUserIntegrations);

/** localDateLabel 复刻页面的本地日期格式，用于构造今日与历史线程。 */
const localDateLabel = (date: Date): string => {
  // month 是补零后的一基月份文本。
  const month = String(date.getMonth() + 1).padStart(2, '0');
  // day 是补零后的日期文本。
  const day = String(date.getDate()).padStart(2, '0');
  return `${date.getFullYear()}-${month}-${day}`;
};

// todayLabel 是今日线程日期。
const todayLabel = localDateLabel(new Date());
// yesterdayLabel 是昨日历史线程日期。
const yesterdayLabel = localDateLabel(new Date(Date.now() - 86_400_000));

// todayThread 是今日线程。
const todayThread: OpsThreadView = { id: 10, threadDate: todayLabel, lastMessageAt: Date.now(), lastMessagePreview: '今日最后一条' };
// historicalThread 是历史线程，进入后只读。
const historicalThread: OpsThreadView = { id: 9, threadDate: yesterdayLabel, lastMessageAt: Date.now() - 86_400_000, lastMessagePreview: '历史最后一条' };
// adminMessage 是管理员消息。
const adminMessage: OpsThreadMessageView = { id: 1, threadId: 10, actor: 'admin', content: '管理员消息', status: 'sent', pendingActionId: 0, createdAt: Date.now() };
// agentMessage 是关联确认卡片的 Agent 消息。
const agentMessage: OpsThreadMessageView = { id: 2, threadId: 10, actor: 'agent', content: '请确认发货', status: 'sent', pendingActionId: 7, createdAt: Date.now() };
// pendingAction 是等待确认的动作。
const pendingAction: OpsPendingActionView = {
  id: 7, threadId: 10, toolName: 'confirm_shipment', summary: '订单 123 发货', risk: 'high',
  status: 'pending', resultSummary: '', createdAt: Date.now(), expiresAt: Date.now() + 600_000, resolvedAt: 0,
};
// channelWeb 是始终可用的 Web 通道。
const channelWeb: OpsChannelView = { channel: 'web', label: 'Web', available: true, status: 'ready' };
// channelQQ 是后续接入的 QQ 通道。
const channelQQ: OpsChannelView = { channel: 'qq', label: 'QQ', available: false, status: 'unconfigured' };
// channelWeCom 是后续接入的企微通道。
const channelWeCom: OpsChannelView = { channel: 'wecom', label: '企微', available: false, status: 'unconfigured' };

/** buildThreadsState 构造运营数据层返回值，允许按用例覆盖选中线程与状态。 */
const buildThreadsState = (overrides: Partial<UseOpsThreadsResult> = {}): UseOpsThreadsResult => ({
  threads: [todayThread, historicalThread],
  selectedThread: todayThread,
  messages: [adminMessage, agentMessage],
  pendingActions: [pendingAction],
  agentStatus: 'completed',
  loading: false,
  messagesLoading: false,
  hasMoreMessages: false,
  sending: false,
  error: '',
  notice: '',
  draft: '',
  setDraft: vi.fn(),
  selectThread: vi.fn(),
  loadOlderMessages: vi.fn(),
  send: vi.fn(),
  confirmAction: vi.fn(),
  cancelAction: vi.fn(),
  refresh: vi.fn(),
  ...overrides,
});

/** buildAutoApproveState 构造免授权开关返回值。 */
const buildAutoApproveState = (overrides: Partial<UseOpsAutoApproveResult> = {}): UseOpsAutoApproveResult => ({
  enabled: false,
  loading: false,
  saving: false,
  error: '',
  setEnabled: vi.fn(),
  refresh: vi.fn(),
  ...overrides,
});

/** buildChannelsState 构造通道状态返回值。 */
const buildChannelsState = (): UseOpsChannelsResult => ({
  channels: [channelWeb, channelQQ, channelWeCom],
  loading: false,
  error: '',
  refresh: vi.fn(),
});

/** buildIntegrationsState 构造用户集成配置返回值。 */
const buildIntegrationsState = (): UserIntegrationsState => ({
  settings: {
    'qqbot.app_id': '102012345',
    'qqbot.app_secret_configured': true,
    'qqbot.commands_enabled': false,
    'qqbot.command_openids': '',
  },
  loading: false,
  loadError: '',
  saveState: 'idle',
  saveError: '',
  setSettings: vi.fn(),
  load: vi.fn(),
  save: vi.fn(),
  resetSaveState: vi.fn(),
});

afterEach(/* 当前回调隔离每个用例创建的 DOM。 */ () => cleanup());

beforeEach(/* 当前回调重置各 Hook 替身的默认返回值。 */ () => {
  vi.clearAllMocks();
  threadsHook.mockReturnValue(buildThreadsState());
  autoApproveHook.mockReturnValue(buildAutoApproveState());
  channelsHook.mockReturnValue(buildChannelsState());
  integrationsHook.mockReturnValue(buildIntegrationsState());
});

describe('OpsAgent', /* 当前测试组验证运营页渲染、历史只读、运行中禁用、确认卡片与通道状态。 */ () => {
  test('渲染今日线程、消息、输入框、通道选择器与免授权开关', /* 当前测试验证页面主体结构。 */ () => {
    render(<OpsAgent />);
    expect(screen.getByText(todayLabel)).toBeTruthy();
    expect(screen.getByText('管理员消息')).toBeTruthy();
    expect(screen.getByPlaceholderText('输入消息，Enter 发送')).toBeTruthy();
    expect(screen.getByTestId('channel-selector')).toBeTruthy();
    expect(screen.getByRole('switch', { name: '免授权执行' })).toBeTruthy();
  });

  test('选中历史线程时输入框禁用并显示历史只读提示', /* 当前测试验证历史线程只读。 */ () => {
    threadsHook.mockReturnValue(buildThreadsState({ selectedThread: historicalThread, messages: [], pendingActions: [] }));
    render(<OpsAgent />);
    // input 是历史线程下的输入框，必须禁用并给出只读提示。
    const input = screen.getByPlaceholderText('历史会话只读') as HTMLTextAreaElement;
    expect(input.disabled).toBe(true);
  });

  test('Agent 运行中显示处理提示并禁用发送', /* 当前测试验证运行中互斥。 */ () => {
    threadsHook.mockReturnValue(buildThreadsState({ agentStatus: 'running' }));
    render(<OpsAgent />);
    expect(screen.getByText('Agent 正在处理')).toBeTruthy();
    expect((screen.getByPlaceholderText('输入消息，Enter 发送') as HTMLTextAreaElement).disabled).toBe(true);
  });

  test('确认卡片展示风险摘要并在点击确认时调用确认回调', /* 当前测试验证确认卡片与动作回调。 */ () => {
    // confirmAction 是确认回调替身，用于断言动作主键。
    const confirmAction = vi.fn();
    threadsHook.mockReturnValue(buildThreadsState({ confirmAction }));
    render(<OpsAgent />);
    expect(screen.getByText(/风险 · high/)).toBeTruthy();
    expect(screen.getByText('订单 123 发货')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: '确认执行' }));
    expect(confirmAction).toHaveBeenCalledWith(7);
  });

  test('免授权开启时展示红色常驻提示', /* 当前测试验证免授权开启态提示。 */ () => {
    autoApproveHook.mockReturnValue(buildAutoApproveState({ enabled: true }));
    render(<OpsAgent />);
    expect(screen.getAllByText('免授权已开启：所有风险动作将直接执行并写入审计').length).toBeGreaterThan(0);
  });

  test('通道选择器显示 Web 可用与后续接入通道', /* 当前测试验证通道状态展示。 */ () => {
    render(<OpsAgent />);
    expect(screen.getByTestId('channel-web').textContent).toContain('可用');
    expect(screen.getByTestId('channel-qq').textContent).toContain('后续接入');
    expect(screen.getByTestId('channel-wecom').textContent).toContain('后续接入');
  });

  test('保留旧 QQ 命令通道折叠区', /* 当前测试验证旧 QQ 会话与配置仍在页面内。 */ () => {
    render(<OpsAgent />);
    expect(screen.getByText('QQ 命令通道（现有）')).toBeTruthy();
    expect(screen.getByTestId('qq-panel')).toBeTruthy();
  });
});
