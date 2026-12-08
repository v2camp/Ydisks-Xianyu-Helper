// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, test, vi } from 'vitest';
import { OpsAgentSettings } from './OpsAgentSettings';
import type { UseOpsAgentSettingsResult } from '../hooks';
import type { OpsNotifyChannelView } from '../models';

// channelFeishu 是已启用的飞书渠道。
const channelFeishu: OpsNotifyChannelView = { id: 3, name: '运营群', type: 'feishu', enabled: true };
// channelQQ 是已停用的 QQ 渠道。
const channelQQ: OpsNotifyChannelView = { id: 9, name: '我的QQ', type: 'qq', enabled: false };

/** buildSettings 构造 Agent 设置面板的替身返回值。 */
const buildSettings = (overrides: Partial<UseOpsAgentSettingsResult> = {}): UseOpsAgentSettingsResult => ({
  push: { pushChannelIDs: [], pushReply: false, pushActions: true, pushFailures: true },
  qqConversation: false,
  channels: [channelFeishu, channelQQ],
  qqReady: true,
  allowlistConfigured: true,
  loading: false,
  saving: false,
  error: '',
  notice: '',
  dirty: false,
  setPushChannel: vi.fn(),
  setPushKind: vi.fn(),
  setQQConversation: vi.fn(),
  save: vi.fn().mockResolvedValue(undefined),
  reload: vi.fn(),
  ...overrides,
});

afterEach(/* 当前回调隔离每个用例创建的 DOM。 */ () => cleanup());

describe('OpsAgentSettings', /* 当前测试组验证通道多选、开关与保存入口。 */ () => {
  test('展示渠道多选、推送内容与 QQ 开关', /* 当前测试验证面板主体。 */ () => {
    render(<OpsAgentSettings settings={buildSettings()} />);
    expect(screen.getByRole('switch', { name: 'QQ 远程对话' }).getAttribute('aria-checked')).toBe('false');
    expect(screen.getByLabelText('推送通道 运营群')).toBeTruthy();
    expect(screen.getByLabelText('推送通道 我的QQ')).toBeTruthy();
    expect(screen.getByText('已停用')).toBeTruthy();
    expect(screen.getByLabelText('推送 Agent 回复')).toBeTruthy();
    expect(screen.getByLabelText('推送 待确认动作')).toBeTruthy();
    expect(screen.getByLabelText('推送 回合失败')).toBeTruthy();
    expect((screen.getByRole('button', { name: '保存 Agent 设置' }) as HTMLButtonElement).disabled).toBe(true);
  });

  test('勾选渠道与类别时回传主键与类别', /* 当前测试验证多选接线。 */ () => {
    // settings 是本用例的替身返回值。
    const settings = buildSettings();
    render(<OpsAgentSettings settings={settings} />);
    fireEvent.click(screen.getByLabelText('推送通道 运营群'));
    expect(settings.setPushChannel).toHaveBeenCalledWith(3, true);
    fireEvent.click(screen.getByLabelText('推送 Agent 回复'));
    expect(settings.setPushKind).toHaveBeenCalledWith('reply', true);
    fireEvent.click(screen.getByRole('switch', { name: 'QQ 远程对话' }));
    expect(settings.setQQConversation).toHaveBeenCalledWith(true);
  });

  test('有改动时可保存并展示进行中状态', /* 当前测试验证保存入口与禁用条件。 */ () => {
    // settings 是脏状态下的替身返回值。
    const settings = buildSettings({ dirty: true, saving: true });
    render(<OpsAgentSettings settings={settings} />);
    // saveButton 是保存按钮，脏状态下可用但保存中必须禁用。
    const saveButton = screen.getByRole('button', { name: '保存 Agent 设置' }) as HTMLButtonElement;
    expect(saveButton.disabled).toBe(true);
    cleanup();
    // dirtySettings 是仅脏但不在保存中的替身返回值。
    const dirtySettings = buildSettings({ dirty: true });
    render(<OpsAgentSettings settings={dirtySettings} />);
    fireEvent.click(screen.getByRole('button', { name: '保存 Agent 设置' }));
    expect(dirtySettings.save).toHaveBeenCalledTimes(1);
  });

  test('凭据缺失或白名单为空时给出阻断提示', /* 当前测试验证前置条件提示。 */ () => {
    render(<OpsAgentSettings settings={buildSettings({ qqConversation: true, qqReady: false })} />);
    expect(screen.getByText('机器人凭据未配置，通道不会生效')).toBeTruthy();
    expect(screen.getByText('开关已开启但条件不足，保存后仍不会接收 QQ 消息')).toBeTruthy();
    cleanup();
    render(<OpsAgentSettings settings={buildSettings({ allowlistConfigured: false })} />);
    expect(screen.getByText('白名单为空，所有发送者都会被拒绝')).toBeTruthy();
  });

  test('无渠道时给出新增入口并透传跳转', /* 当前测试验证空渠道引导。 */ () => {
    // onNavigate 是跨页跳转替身。
    const onNavigate = vi.fn();
    render(<OpsAgentSettings settings={buildSettings({ channels: [] })} onNavigate={onNavigate} />);
    expect(screen.getByText('还没有通知渠道')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: '去新增' }));
    expect(onNavigate).toHaveBeenCalledWith('connectors');
  });

  test('展示保存失败原因', /* 当前测试验证错误可见。 */ () => {
    render(<OpsAgentSettings settings={buildSettings({ error: '保存 Agent 设置失败' })} />);
    expect(screen.getByRole('alert').textContent).toContain('保存 Agent 设置失败');
  });
});
