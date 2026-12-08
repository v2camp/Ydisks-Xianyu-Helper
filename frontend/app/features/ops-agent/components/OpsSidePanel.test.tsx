// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import type React from 'react';
import { afterEach, describe, expect, test, vi } from 'vitest';
import { OpsSidePanel } from './OpsSidePanel';
import type { UseOpsPushSettingsResult } from '../hooks';
import type { OpsChannelView } from '../models';

// channelWeb 是始终可用的 Web 通道。
const channelWeb: OpsChannelView = { channel: 'web', label: 'Web', available: true, status: 'ready' };
// channelQQ 是尚未接入的 QQ 通道。
const channelQQ: OpsChannelView = { channel: 'qq', label: 'QQ', available: false, status: 'unconfigured' };

/** buildPushSettings 构造出站推送设置区的替身返回值。 */
const buildPushSettings = (): UseOpsPushSettingsResult => ({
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
});

/** renderPanel 渲染展开状态的抽屉并返回关闭回调替身。 */
const renderPanel = () => {
  // onClose 是关闭抽屉回调替身。
  const onClose = vi.fn();
  render(<OpsSidePanel open onClose={onClose} channels={[channelWeb, channelQQ]} pushSettings={buildPushSettings()} />);
  return { onClose };
};

afterEach(/* 当前回调隔离每个用例创建的 DOM。 */ () => cleanup());

describe('OpsSidePanel', /* 当前测试组验证抽屉的关闭路径与分区顺序。 */ () => {
  test('展开时按入站、出站、状态三段渲染', /* 当前测试验证抽屉主体内容。 */ () => {
    renderPanel();
    expect(screen.getByRole('dialog', { name: '通道与接入设置' })).toBeTruthy();
    expect(screen.getByRole('heading', { name: 'QQ 机器人（入站）' })).toBeTruthy();
    expect(screen.getByRole('heading', { name: '出站推送（运营事件）' })).toBeTruthy();
    expect(screen.getByRole('heading', { name: '通道状态' })).toBeTruthy();
    expect(screen.getByText('确认卡片只在待确认且未过期时可操作；执行结果以服务端返回状态为准。')).toBeTruthy();
  });

  test('通道状态默认收起，展开后才渲染状态列表', /* 当前测试验证参考信息不占首屏。 */ () => {
    renderPanel();
    expect(screen.queryByTestId('channel-web')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: /通道状态/ }));
    expect(screen.getByTestId('channel-web').textContent).toContain('可用');
    expect(screen.getByTestId('channel-qq').textContent).toContain('后续接入');
  });

  test('Escape 与遮罩点击都请求关闭', /* 当前测试验证两条关闭路径。 */ () => {
    // onClose 是关闭抽屉回调替身。
    const { onClose } = renderPanel();
    fireEvent.keyDown(window, { key: 'Escape' });
    expect(onClose).toHaveBeenCalledTimes(1);
    fireEvent.click(screen.getByRole('button', { name: '关闭设置面板' }));
    expect(onClose).toHaveBeenCalledTimes(2);
  });

  test('收起时不渲染任何节点', /* 当前测试验证关闭后不留遮罩。 */ () => {
    // container 是渲染结果容器。
    const { container } = render(<OpsSidePanel open={false} onClose={vi.fn()} channels={[]} pushSettings={buildPushSettings()} />);
    expect(container.firstChild).toBeNull();
  });

  test('打开抽屉即挂载注入的 QQ 接入区', /* 当前测试验证接入配置不再藏在折叠区里。 */ () => {
    // qqInbound 是 QQ 接入区替身。
    const qqInbound = (): React.ReactElement => <div data-testid="qq-stub">QQ 接入</div>;
    render(<OpsSidePanel open onClose={vi.fn()} channels={[]} QQInbound={qqInbound} pushSettings={buildPushSettings()} />);
    expect(screen.getByTestId('qq-stub')).toBeTruthy();
  });
});
