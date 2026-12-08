// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, test, vi } from 'vitest';
import { OpsPushSettings } from './OpsPushSettings';
import type { UseOpsPushSettingsResult } from '../hooks';
import type { OpsNotifyChannelView } from '../models';

// channelFeishu 是已启用的飞书渠道。
const channelFeishu: OpsNotifyChannelView = { id: 3, name: '运营群', type: 'feishu', enabled: true };
// channelQQ 是已停用的 QQ 渠道。
const channelQQ: OpsNotifyChannelView = { id: 9, name: '我的QQ', type: 'qq', enabled: false };

/** buildSettings 构造出站推送设置区的替身返回值。 */
const buildSettings = (overrides: Partial<UseOpsPushSettingsResult> = {}): UseOpsPushSettingsResult => ({
  push: { pushChannelIDs: [], pushReply: false, pushActions: true, pushFailures: true },
  channels: [channelFeishu, channelQQ],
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

afterEach(/* 当前回调隔离每个用例创建的 DOM。 */ () => cleanup());

describe('OpsPushSettings', /* 当前测试组验证推送渠道多选、推送类别与保存入口。 */ () => {
  test('展示渠道多选与推送内容', /* 当前测试验证面板主体。 */ () => {
    render(<OpsPushSettings settings={buildSettings()} />);
    expect(screen.getByLabelText('推送通道 运营群')).toBeTruthy();
    expect(screen.getByLabelText('推送通道 我的QQ')).toBeTruthy();
    expect(screen.getByText('已停用')).toBeTruthy();
    expect(screen.getByLabelText('推送 Agent 回复')).toBeTruthy();
    expect(screen.getByLabelText('推送 待确认动作')).toBeTruthy();
    expect(screen.getByLabelText('推送 回合失败')).toBeTruthy();
    expect((screen.getByRole('button', { name: '保存推送设置' }) as HTMLButtonElement).disabled).toBe(true);
  });

  test('勾选渠道与类别时回传主键与类别', /* 当前测试验证多选接线。 */ () => {
    // settings 是本用例的替身返回值。
    const settings = buildSettings();
    render(<OpsPushSettings settings={settings} />);
    fireEvent.click(screen.getByLabelText('推送通道 运营群'));
    expect(settings.setPushChannel).toHaveBeenCalledWith(3, true);
    fireEvent.click(screen.getByLabelText('推送 Agent 回复'));
    expect(settings.setPushKind).toHaveBeenCalledWith('reply', true);
  });

  test('有改动时可保存并展示进行中状态', /* 当前测试验证保存入口与禁用条件。 */ () => {
    // settings 是脏状态下的替身返回值。
    const settings = buildSettings({ dirty: true, saving: true });
    render(<OpsPushSettings settings={settings} />);
    // saveButton 是保存按钮，脏状态下可用但保存中必须禁用。
    const saveButton = screen.getByRole('button', { name: '保存推送设置' }) as HTMLButtonElement;
    expect(saveButton.disabled).toBe(true);
    cleanup();
    // dirtySettings 是仅脏但不在保存中的替身返回值。
    const dirtySettings = buildSettings({ dirty: true });
    render(<OpsPushSettings settings={dirtySettings} />);
    fireEvent.click(screen.getByRole('button', { name: '保存推送设置' }));
    expect(dirtySettings.save).toHaveBeenCalledTimes(1);
  });

  test('无渠道时给出新增入口并透传跳转', /* 当前测试验证空渠道引导。 */ () => {
    // onNavigate 是跨页跳转替身。
    const onNavigate = vi.fn();
    render(<OpsPushSettings settings={buildSettings({ channels: [] })} onNavigate={onNavigate} />);
    expect(screen.getByText('还没有通知渠道')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: '去接入与通知页新增' }));
    expect(onNavigate).toHaveBeenCalledWith('connectors');
  });

  test('展示保存失败原因', /* 当前测试验证错误可见。 */ () => {
    render(<OpsPushSettings settings={buildSettings({ error: '保存推送设置失败' })} />);
    expect(screen.getByRole('alert').textContent).toContain('保存推送设置失败');
  });
});
