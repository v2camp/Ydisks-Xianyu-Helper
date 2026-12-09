// @vitest-environment jsdom
import { act,renderHook,waitFor } from '@testing-library/react';
import { beforeEach,describe,expect,test,vi } from 'vitest';
import type { NotificationEvent } from './models';
import { useNotificationBadges } from './useNotificationBadges';

// badgeMocks 在模块求值前创建接口与广播替身。
const { getNotificationEventsMock,subscribeMock } = vi.hoisted(/* hoistedBadgeMocks 创建徽章 Hook 替身。 */ () => ({
  getNotificationEventsMock: vi.fn(),
  subscribeMock: vi.fn(),
}));

vi.mock('./api', /* apiModuleMock 替换真实通知请求。 */ () => ({ getNotificationEvents: getNotificationEventsMock }));
vi.mock('./notificationBadgeLive', /* liveModuleMock 替换真实广播通道。 */ () => ({ subscribeNotificationBadgeRefresh: subscribeMock }));

// makeEvent 构造级别与已读状态可控的最小事件。
const makeEvent = (id: string, level: string, read: boolean): NotificationEvent => ({
  id, scope: 'tenant', account_id: '', event_type: 'system_error', level, title: '', body: '', read, created_at: 0,
});

describe('useNotificationBadges', /* 当前测试组验证徽章分级未读加载与通知变更刷新。 */ () => {
  beforeEach(/* resetMocks 重置替身并安装默认订阅返回。 */ () => {
    vi.resetAllMocks();
    subscribeMock.mockImplementation(/* subscribeStub 返回空取消函数替身。 */ () => vi.fn());
    getNotificationEventsMock.mockResolvedValue({
      items: [makeEvent('1', 'critical', false), makeEvent('2', 'warn', false), makeEvent('3', 'warn', true), makeEvent('4', 'info', false)],
      unread_count: 3,
    });
  });

  test('加载后按级别统计未读且忽略已读事件', /* 当前用例验证徽章三档计数来源正确。 */ async () => {
    // hook 是徽章 Hook 的渲染结果。
    const hook = renderHook(/* badgeFactory 创建徽章 Hook。 */ () => useNotificationBadges());
    await waitFor(/* countsAssertion 等待统计完成。 */ () => expect(hook.result.current.counts).toEqual({ critical: 1, warn: 1, info: 1 }));
    expect(getNotificationEventsMock).toHaveBeenCalledWith(100, expect.anything());
  });

  test('收到通知变更信号后重新统计', /* 当前用例验证广播触发徽章刷新。 */ async () => {
    // refreshListener 捕获订阅的刷新回调。
    let refreshListener: (() => void) | undefined;
    subscribeMock.mockImplementation(/* capturingSubscribe 捕获刷新回调。 */ listener => {
      refreshListener = listener;
      return () => undefined;
    });
    // hook 是徽章 Hook 的渲染结果。
    const hook = renderHook(/* badgeFactory 创建徽章 Hook。 */ () => useNotificationBadges());
    await waitFor(/* firstLoadAssertion 等待首次加载。 */ () => expect(hook.result.current.counts.critical).toBe(1));
    getNotificationEventsMock.mockResolvedValue({
      items: [makeEvent('1', 'critical', true), makeEvent('2', 'warn', false), makeEvent('3', 'info', false), makeEvent('4', 'info', false)],
      unread_count: 3,
    });
    await act(/* refreshAction 触发通知变更刷新。 */ async () => {
      refreshListener?.();
      await Promise.resolve();
    });
    await waitFor(/* refreshedAssertion 等待重新统计生效。 */ () => expect(hook.result.current.counts).toEqual({ critical: 0, warn: 1, info: 2 }));
  });

  test('统计失败时保留上一次计数并暴露错误', /* 当前用例验证读取失败不清零徽章。 */ async () => {
    // hook 是徽章 Hook 的渲染结果。
    const hook = renderHook(/* badgeFactory 创建徽章 Hook。 */ () => useNotificationBadges());
    await waitFor(/* firstLoadAssertion 等待首次加载。 */ () => expect(hook.result.current.counts.critical).toBe(1));
    getNotificationEventsMock.mockRejectedValueOnce(new Error('网络异常'));
    await act(/* failedReloadAction 触发一次失败刷新。 */ async () => { await hook.result.current.load(); });
    expect(hook.result.current.error).toBe('网络异常');
    expect(hook.result.current.counts).toEqual({ critical: 1, warn: 1, info: 1 });
  });
});
