// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { QQInboundSection } from './QQInboundSection';
import { useUserIntegrations } from '../../../../shared/async/useUserIntegrations';
import type { UserIntegrationsState } from '../../../../shared/async/useUserIntegrations';
import type { UserIntegrationSettings } from '../../../../shared/api-contract/userIntegrations';

vi.mock('../../../../shared/async/useUserIntegrations', /* 当前工厂替代用户集成配置的读取与保存。 */ () => ({
  useUserIntegrations: vi.fn(),
}));

vi.mock('./QQConversationPanel', /* 当前工厂用轻量替身隔离 QQ 会话的网络请求。 */ () => ({
  QQConversationPanel: /* 轻量替身只渲染固定标识，避免触发会话网络请求。 */ () => <div data-testid="qq-panel">QQ 会话面板</div>,
}));

// integrationsHook 是用户集成配置替身。
const integrationsHook = vi.mocked(useUserIntegrations);

/** buildIntegrationsState 构造集成配置返回值，允许按用例覆盖设置快照与保存替身。 */
const buildIntegrationsState = (overrides: Partial<UserIntegrationsState> = {}): UserIntegrationsState => ({
  settings: {
    'qqbot.app_id': '102012345',
    'qqbot.app_secret_configured': true,
    'qqbot.commands_enabled': false,
    'qqbot.agent_conversation': false,
    'qqbot.command_openids': 'openid-a',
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

afterEach(/* 当前回调隔离每个用例创建的 DOM。 */ () => cleanup());

beforeEach(/* 当前回调重置集成配置替身。 */ () => {
  vi.clearAllMocks();
  integrationsHook.mockReturnValue(buildIntegrationsState());
});

describe('QQInboundSection', /* 当前测试组验证 QQ 入站的两种能力、共享白名单与保存范围。 */ () => {
  test('展示两种入站能力与共享白名单', /* 当前测试验证接入区主体。 */ () => {
    render(<QQInboundSection />);
    expect(screen.getByTestId('dependency-qq-connector').textContent).toContain('已配置');
    expect(screen.getByRole('switch', { name: '固定命令' })).toBeTruthy();
    expect(screen.getByRole('switch', { name: '自然语言对话' })).toBeTruthy();
    expect(screen.getByLabelText('发送者白名单（openid）')).toBeTruthy();
    expect(screen.getByText('两个开关共用同一个机器人连接与同一份白名单，任一开启都会建立 QQ 长连接。')).toBeTruthy();
  });

  test('保存只提交三个入站键与固定作用域', /* 当前测试验证保存范围隔离。 */ () => {
    // save 是集成配置保存替身，用于检查提交载荷。
    const save = vi.fn();
    integrationsHook.mockReturnValue(buildIntegrationsState({
      settings: {
        'qqbot.app_id': '102012345',
        'qqbot.app_secret_configured': true,
        'qqbot.commands_enabled': true,
        'qqbot.agent_conversation': true,
        'qqbot.command_openids': 'openid-a',
      },
      save,
    }));
    render(<QQInboundSection />);
    fireEvent.click(screen.getByRole('button', { name: '保存 QQ 接入' }));
    expect(save).toHaveBeenCalledWith({
      'qqbot.commands_enabled': true,
      'qqbot.agent_conversation': true,
      'qqbot.command_openids': 'openid-a',
    }, 'ops-agent-qq-inbound');
  });

  test('切换开关只合并对应配置键', /* 当前测试验证草稿按单键合并。 */ () => {
    // setSettings 是草稿更新替身，用于检查合并语义。
    const setSettings = vi.fn();
    // settings 是待编辑快照，保留无关键以便验证不被覆盖。
    const settings: UserIntegrationSettings = {
      'qqbot.app_id': '102012345',
      'qqbot.app_secret_configured': true,
      'qqbot.commands_enabled': false,
      'qqbot.agent_conversation': false,
      'qqbot.command_openids': '',
    };
    integrationsHook.mockReturnValue(buildIntegrationsState({ settings, setSettings }));
    render(<QQInboundSection />);
    fireEvent.click(screen.getByRole('switch', { name: '自然语言对话' }));
    // conversationUpdater 是对话开关提交的草稿合并函数。
    const conversationUpdater = setSettings.mock.calls[0][0] as (previous: UserIntegrationSettings) => UserIntegrationSettings;
    expect(conversationUpdater(settings)).toEqual({ ...settings, 'qqbot.agent_conversation': true });
    fireEvent.change(screen.getByLabelText('发送者白名单（openid）'), { target: { value: 'openid-b' } });
    // allowlistUpdater 是白名单提交的草稿合并函数。
    const allowlistUpdater = setSettings.mock.calls[1][0] as (previous: UserIntegrationSettings) => UserIntegrationSettings;
    expect(allowlistUpdater(settings)).toEqual({ ...settings, 'qqbot.command_openids': 'openid-b' });
  });

  test('凭据缺失时提示两种能力都不生效并隐藏会话入口', /* 当前测试验证前置条件阻断。 */ () => {
    integrationsHook.mockReturnValue(buildIntegrationsState({
      settings: { 'qqbot.commands_enabled': false, 'qqbot.agent_conversation': false, 'qqbot.command_openids': 'openid-a' },
    }));
    render(<QQInboundSection />);
    expect(screen.getByTestId('dependency-qq-connector').textContent).toContain('未配置');
    expect(screen.getByText('机器人凭据未配置，两种入站能力都不会生效')).toBeTruthy();
    expect(screen.queryByRole('button', { name: '打开 QQ 会话（查看消息与人工补发）' })).toBeNull();
  });

  test('白名单为空时拒绝所有发送者，开启开关后给出阻断提示', /* 当前测试验证白名单与阻断提示。 */ () => {
    integrationsHook.mockReturnValue(buildIntegrationsState({
      settings: {
        'qqbot.app_id': '102012345',
        'qqbot.app_secret_configured': true,
        'qqbot.commands_enabled': true,
        'qqbot.agent_conversation': false,
        'qqbot.command_openids': '   ',
      },
    }));
    render(<QQInboundSection />);
    expect(screen.getByText('白名单为空，所有发送者都会被拒绝')).toBeTruthy();
    expect(screen.getByRole('alert').textContent).toContain('开关已开启但条件不足，保存后仍不会收到 QQ 消息');
  });

  test('两种能力都关闭时说明不会建立连接', /* 当前测试验证全关状态的说明。 */ () => {
    render(<QQInboundSection />);
    expect(screen.getByText('两种能力都关闭：QQ 消息不会进入本系统，也不会建立对外连接。')).toBeTruthy();
  });

  test('点击会话入口在弹窗内渲染会话面板', /* 当前测试验证会话改由弹窗承载。 */ () => {
    render(<QQInboundSection />);
    expect(screen.queryByTestId('qq-panel')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: '打开 QQ 会话（查看消息与人工补发）' }));
    expect(screen.getByRole('dialog', { name: 'QQ 会话' })).toBeTruthy();
    expect(screen.getByTestId('qq-panel')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: '关闭' }));
    expect(screen.queryByTestId('qq-panel')).toBeNull();
  });
});
