// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import type React from 'react';
import { afterEach, describe, expect, test, vi } from 'vitest';
import { OpsSidePanel } from './OpsSidePanel';
import type { OpsChannelView } from '../models';

// channelWeb 是始终可用的 Web 通道。
const channelWeb: OpsChannelView = { channel: 'web', label: 'Web', available: true, status: 'ready' };
// channelQQ 是尚未接入的 QQ 通道。
const channelQQ: OpsChannelView = { channel: 'qq', label: 'QQ', available: false, status: 'unconfigured' };

/** renderPanel 渲染展开状态的抽屉并返回关闭回调替身。 */
const renderPanel = () => {
  // onClose 是关闭抽屉回调替身。
  const onClose = vi.fn();
  render(<OpsSidePanel open onClose={onClose} channels={[channelWeb, channelQQ]} />);
  return { onClose };
};

afterEach(/* 当前回调隔离每个用例创建的 DOM。 */ () => cleanup());

describe('OpsSidePanel', /* 当前测试组验证抽屉的关闭路径与通道展示。 */ () => {
  test('展开时渲染通道状态与旧通道折叠区', /* 当前测试验证抽屉主体内容。 */ () => {
    renderPanel();
    expect(screen.getByRole('dialog', { name: '通道与接入设置' })).toBeTruthy();
    expect(screen.getByTestId('channel-web').textContent).toContain('可用');
    expect(screen.getByTestId('channel-qq').textContent).toContain('后续接入');
    expect(screen.getByText('确认卡片只在待确认且未过期时可操作；执行结果以服务端返回状态为准。')).toBeTruthy();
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
    const { container } = render(<OpsSidePanel open={false} onClose={vi.fn()} channels={[]} />);
    expect(container.firstChild).toBeNull();
  });

  test('展开旧通道后才渲染注入的命令通道组件', /* 当前测试验证折叠区按需挂载。 */ () => {
    // qqChannel 是旧命令通道替身。
    const qqChannel = (): React.ReactElement => <div data-testid="qq-stub">旧通道</div>;
    render(<OpsSidePanel open onClose={vi.fn()} channels={[]} QQCommandChannel={qqChannel} />);
    expect(screen.queryByTestId('qq-stub')).toBeNull();
    fireEvent.click(screen.getByText('QQ 命令通道'));
    expect(screen.getByTestId('qq-stub')).toBeTruthy();
  });
});
