// @vitest-environment jsdom
import { cleanup,fireEvent,render,screen } from '@testing-library/react';
import { afterEach,beforeEach,describe,expect,test,vi } from 'vitest';
import OpsAgent from './OpsAgent';
import QQInboundSection from '../components/QQInboundSection';
import { useOpsAutoApprove,useOpsChannels,useOpsPushSettings,useOpsThreads } from '../hooks';
import type { UseOpsAutoApproveResult,UseOpsChannelsResult,UseOpsPushSettingsResult,UseOpsThreadsResult } from '../hooks';
import type { OpsChannelView,OpsPendingActionView,OpsThreadMessageView,OpsThreadView } from '../models';
import { useUserIntegrations } from '../../../../shared/async/useUserIntegrations';
import type { UserIntegrationsState } from '../../../../shared/async/useUserIntegrations';
import type { UserIntegrationSettings } from '../../../../shared/api-contract/userIntegrations';

vi.mock('../hooks', /* 当前工厂替代运营数据层，页面测试只关注渲染与交互。 */ () => ({
  useOpsThreads: vi.fn(),
  useOpsAutoApprove: vi.fn(),
  useOpsChannels: vi.fn(),
  useOpsPushSettings: vi.fn(),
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
// pushSettingsHook 是出站推送设置替身。
const pushSettingsHook = vi.mocked(useOpsPushSettings);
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
  streaming: { content: '', seq: 0, tools: [] },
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
  cancelTurn: vi.fn().mockResolvedValue(true),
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

/** buildPushSettingsState 构造出站推送设置返回值，允许按用例覆盖推送绑定。 */
const buildPushSettingsState = (overrides: Partial<UseOpsPushSettingsResult> = {}): UseOpsPushSettingsResult => ({
  push: { pushChannelIDs: [], pushReply: false, pushActions: true, pushFailures: true },
  channels: [],
  loading: false,
  saving: false,
  error: '',
  notice: '',
  dirty: false,
  setPushChannel: vi.fn(),
  setPushKind: vi.fn(),
  save: vi.fn().mockResolvedValue(undefined),
  reload: vi.fn(),
  ...overrides,
});

/** buildIntegrationsState 构造用户集成配置返回值，允许按用例覆盖设置快照与保存替身。 */
const buildIntegrationsState = (overrides: Partial<UserIntegrationsState> = {}): UserIntegrationsState => ({
  settings: {
    'qqbot.app_id': '102012345',
    'qqbot.app_secret_configured': true,
    'qqbot.commands_enabled': false,
    'qqbot.command_openids': '',
  },
  loading: false,
  loadError: '',
  saveState: 'idle',
  saveScope: 'default',
  saveError: '',
  saving: false,
  setSettings: vi.fn(),
  load: vi.fn(),
  save: vi.fn(),
  saveStateFor: vi.fn<UserIntegrationsState['saveStateFor']>(() => 'idle'),
  resetSaveState: vi.fn(),
  ...overrides,
});

/** renderOpsAgent 渲染运营页并注入真实 QQ 接入区，覆盖抽屉内的按需渲染入口。 */
const renderOpsAgent = (): ReturnType<typeof render> => render(<OpsAgent QQInbound={QQInboundSection} />);

/** openSidePanel 展开通道与接入设置抽屉，QQ 接入、出站推送与通道状态都在抽屉内。 */
const openSidePanel = (): void => {
  fireEvent.click(screen.getByRole('button', { name: '通道与接入设置' }));
};

/** expandStatusSection 在抽屉内展开通道状态区，状态默认收起。 */
const expandStatusSection = (): void => {
  openSidePanel();
  fireEvent.click(screen.getByRole('button', { name: /通道状态/ }));
};

afterEach(/* 当前回调隔离每个用例创建的 DOM。 */ () => cleanup());

beforeEach(/* 当前回调重置各 Hook 替身的默认返回值。 */ () => {
  vi.clearAllMocks();
  threadsHook.mockReturnValue(buildThreadsState());
  autoApproveHook.mockReturnValue(buildAutoApproveState());
  channelsHook.mockReturnValue(buildChannelsState());
  pushSettingsHook.mockReturnValue(buildPushSettingsState());
  integrationsHook.mockReturnValue(buildIntegrationsState());
});

describe('OpsAgent', /* 当前测试组验证运营页渲染、历史只读、运行中禁用、确认卡片与通道状态。 */ () => {
  test('渲染今日线程、消息、输入区与免授权开关', /* 当前测试验证页面主体结构。 */ () => {
    renderOpsAgent();
    expect(screen.getByRole('heading', { name: '运营 Agent' })).toBeTruthy();
    expect(screen.getAllByTestId('thread-date-item').length).toBeGreaterThan(0);
    expect(screen.getByText('管理员消息')).toBeTruthy();
    expect(screen.getByPlaceholderText('输入指令，Enter 发送')).toBeTruthy();
    expect(screen.getByRole('switch', { name: '免授权执行' })).toBeTruthy();
    expect(screen.getByRole('button', { name: '刷新会话列表' })).toBeTruthy();
  });

  test('选中历史线程时输入框禁用并提示切回今天', /* 当前测试验证历史线程只读与回到今天的入口。 */ () => {
    // selectThread 是线程切换回调替身，用于断言回到今天按钮接线。
    const selectThread = vi.fn();
    threadsHook.mockReturnValue(buildThreadsState({ selectedThread: historicalThread, messages: [], pendingActions: [], selectThread }));
    renderOpsAgent();
    // input 是历史线程下的输入框，必须禁用并给出只读提示。
    const input = screen.getByPlaceholderText('历史会话只读') as HTMLTextAreaElement;
    expect(input.disabled).toBe(true);
    expect(screen.getByText('历史会话只读，切回今天才能继续对话')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: '回到今天' }));
    expect(selectThread).toHaveBeenCalledWith(todayThread);
  });

  test('Agent 运行中给出处理状态、保留输入并允许停止', /* 当前测试验证运行中互斥与停止入口。 */ () => {
    // cancelTurn 是取消回合回调替身，用于断言按钮接线。
    const cancelTurn = vi.fn().mockResolvedValue(true);
    // send 是发送回调替身，用于断言运行中回车不发送。
    const send = vi.fn().mockResolvedValue(true);
    threadsHook.mockReturnValue(buildThreadsState({ agentStatus: 'running', cancelTurn, send }));
    renderOpsAgent();
    expect(screen.getByText('处理中')).toBeTruthy();
    // input 是运行中的输入框：仍可编辑草稿，但不能发送。
    const input = screen.getByPlaceholderText('输入指令，Enter 发送') as HTMLTextAreaElement;
    expect(input.disabled).toBe(false);
    fireEvent.keyDown(input, { key: 'Enter' });
    expect(send).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: '停止生成' }));
    expect(cancelTurn).toHaveBeenCalledTimes(1);
  });

  test('确认卡片展示风险摘要并在点击确认时调用确认回调', /* 当前测试验证确认卡片与动作回调。 */ () => {
    // confirmAction 是确认回调替身，用于断言动作主键。
    const confirmAction = vi.fn();
    threadsHook.mockReturnValue(buildThreadsState({ confirmAction }));
    renderOpsAgent();
    expect(screen.getByText(/风险 · high/)).toBeTruthy();
    expect(screen.getByText('订单 123 发货')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: '确认执行' }));
    expect(confirmAction).toHaveBeenCalledWith(7);
  });

  test('免授权开启时展示红色常驻提示', /* 当前测试验证免授权开启态提示。 */ () => {
    autoApproveHook.mockReturnValue(buildAutoApproveState({ enabled: true }));
    renderOpsAgent();
    expect(screen.getAllByText('免授权已开启：所有风险动作将直接执行并写入审计').length).toBeGreaterThan(0);
  });

  test('抽屉内展示出站推送设置并把改动交给推送 Hook', /* 当前测试验证推送绑定面板接入页面。 */ () => {
    // setPushChannel 是渠道勾选替身。
    const setPushChannel = vi.fn();
    pushSettingsHook.mockReturnValue(buildPushSettingsState({
      channels: [{ id: 3, name: '运营群', type: 'feishu', enabled: true }],
      setPushChannel,
    }));
    renderOpsAgent();
    openSidePanel();
    expect(screen.getByTestId('ops-push-settings')).toBeTruthy();
    fireEvent.click(screen.getByLabelText('推送通道 运营群'));
    expect(setPushChannel).toHaveBeenCalledWith(3, true);
    // 两种入站能力都收在同一个 QQ 接入区，不再各自声称是 QQ 入口。
    expect(screen.getByRole('switch', { name: '固定命令' })).toBeTruthy();
    expect(screen.getByRole('switch', { name: '自然语言对话' })).toBeTruthy();
  });

  test('展开通道状态后展示 Web 可用与后续接入通道', /* 当前测试验证通道状态按需展开。 */ () => {
    renderOpsAgent();
    expandStatusSection();
    expect(screen.getByTestId('channel-web').textContent).toContain('可用');
    expect(screen.getByTestId('channel-qq').textContent).toContain('后续接入');
    expect(screen.getByTestId('channel-wecom').textContent).toContain('后续接入');
  });

  test('空会话展示预置指令并把点击内容填回输入框', /* 当前测试验证空态引导只填入草稿，不直接发送。 */ () => {
    // setDraft 是草稿更新替身，用于断言预置指令填回输入框。
    const setDraft = vi.fn();
    // send 是发送回调替身，预置指令不得触发发送。
    const send = vi.fn();
    threadsHook.mockReturnValue(buildThreadsState({ messages: [], pendingActions: [], setDraft, send }));
    renderOpsAgent();
    fireEvent.click(screen.getByRole('button', { name: '做一次今日巡检，汇总需要我处理的异常' }));
    expect(setDraft).toHaveBeenCalledWith('做一次今日巡检，汇总需要我处理的异常');
    expect(send).not.toHaveBeenCalled();
  });

  test('抽屉打开即展示 QQ 接入区与凭据依赖', /* 当前测试验证 QQ 接入不再藏在折叠区里。 */ async () => {
    renderOpsAgent();
    openSidePanel();
    expect(screen.getByRole('switch', { name: '固定命令' })).toBeTruthy();
    expect(screen.getByText('打开 QQ 会话（查看消息与人工补发）')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: '打开 QQ 会话（查看消息与人工补发）' }));
    expect(screen.getByTestId('qq-panel')).toBeTruthy();
  });

  test('保存只提交 QQ 入站三个键与固定作用域', /* 当前测试验证运营页保存范围隔离。 */ async () => {
    // save 是用户集成配置保存替身，用于检查提交载荷。
    const save = vi.fn();
    // settings 是已开启入站命令并配置白名单的集成配置快照。
    const settings: UserIntegrationSettings = {
      'qqbot.app_id': '102012345',
      'qqbot.app_secret_configured': true,
      'qqbot.commands_enabled': true,
      'qqbot.command_openids': 'openid-a',
    };
    integrationsHook.mockReturnValue(buildIntegrationsState({ settings, save }));
    renderOpsAgent();
    openSidePanel();
    fireEvent.click(screen.getByRole('button', { name: '保存 QQ 接入' }));
    expect(save).toHaveBeenCalledTimes(1);
    expect(save).toHaveBeenCalledWith({
      'qqbot.commands_enabled': true,
      'qqbot.agent_conversation': false,
      'qqbot.command_openids': 'openid-a',
    }, 'ops-agent-qq-inbound');
  });

  test('切换入站开关与白名单只更新各自配置键', /* 当前测试验证配置草稿按单键合并。 */ async () => {
    // setSettings 是集成配置草稿更新替身，用于检查局部合并语义。
    const setSettings = vi.fn();
    // settings 是待编辑的集成配置快照，保留无关键以便验证不被覆盖。
    const settings: UserIntegrationSettings = {
      'qqbot.app_id': '102012345',
      'qqbot.app_secret_configured': true,
      'qqbot.commands_enabled': false,
      'qqbot.command_openids': '',
    };
    integrationsHook.mockReturnValue(buildIntegrationsState({ settings, setSettings }));
    renderOpsAgent();
    openSidePanel();
    fireEvent.click(screen.getByRole('switch', { name: '固定命令' }));
    // toggleUpdater 是开关变更提交的草稿合并函数。
    const toggleUpdater = setSettings.mock.calls[0][0] as (previous: UserIntegrationSettings) => UserIntegrationSettings;
    expect(toggleUpdater(settings)).toEqual({ ...settings, 'qqbot.commands_enabled': true });
    fireEvent.change(screen.getByLabelText('发送者白名单（openid）'), { target: { value: 'openid-b' } });
    // allowlistUpdater 是白名单变更提交的草稿合并函数。
    const allowlistUpdater = setSettings.mock.calls[1][0] as (previous: UserIntegrationSettings) => UserIntegrationSettings;
    expect(allowlistUpdater(settings)).toEqual({ ...settings, 'qqbot.command_openids': 'openid-b' });
  });

  test('QQ 凭据就绪时依赖行显示已配置', /* 当前测试验证凭据状态来自用户集成配置快照。 */ () => {
    renderOpsAgent();
    openSidePanel();
    expect(screen.getByTestId('dependency-qq-connector').textContent).toContain('已配置');
  });

  test('QQ 凭据未就绪时依赖行显示未配置', /* 当前测试验证凭据缺失时页面给出明确依赖状态。 */ () => {
    integrationsHook.mockReturnValue(buildIntegrationsState({
      settings: {
        'qqbot.commands_enabled': false,
        'qqbot.command_openids': '',
      },
    }));
    renderOpsAgent();
    openSidePanel();
    expect(screen.getByTestId('dependency-qq-connector').textContent).toContain('未配置');
  });
});
