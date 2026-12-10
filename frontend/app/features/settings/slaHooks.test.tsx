// @vitest-environment jsdom
import { renderHook, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, test, vi } from 'vitest';
import { getSlaAccountOptions } from './api';
import { useSlaAccountOptions } from './slaHooks';

vi.mock('./api', /* optionsApiMock 用可控替身替代账号选项读取，避免测试触网。 */ () => ({ getSlaAccountOptions: vi.fn() }));
// optionsMock 是账号下拉 API 的可断言替身。
const optionsMock = vi.mocked(getSlaAccountOptions);

beforeEach(/* 每个用例重置替身并给出一份稳定的账号下拉数据。 */ () => {
  vi.clearAllMocks();
  optionsMock.mockResolvedValue([{ cookie_id: 'acc1', label: '账号一' }]);
});

describe('useSlaAccountOptions', /* 本组验证账号下拉 Hook 的加载、取消与错误暴露。 */ () => {
  test('加载账号并在卸载时取消请求', /* 本用例验证请求信号在卸载后中止。 */ async () => {
    // hook 是账号下拉 Hook 的渲染结果。
    const hook = renderHook(/* renderHookCallback 以无参回调挂载账号下拉 Hook。 */ () => useSlaAccountOptions());
    await waitFor(/* 本回调等待账号选项填充到 Hook 状态。 */ () => expect(hook.result.current.accounts).toEqual([{ cookie_id: 'acc1', label: '账号一' }]));
    expect(hook.result.current.loading).toBe(false);
    expect(optionsMock.mock.calls[0][0]?.signal?.aborted).toBe(false);
    hook.unmount();
    expect(optionsMock.mock.calls[0][0]?.signal?.aborted).toBe(true);
  });
  test('账号接口失败时暴露错误且账号为空', /* 本用例验证失败时只保留错误信息。 */ async () => {
    optionsMock.mockRejectedValue(new Error('账号读取失败'));
    // hook 是账号下拉 Hook 的渲染结果。
    const hook = renderHook(/* renderHookCallback 以无参回调挂载账号下拉 Hook。 */ () => useSlaAccountOptions());
    await waitFor(/* 本回调等待失败原因进入 Hook 状态。 */ () => expect(hook.result.current.error).toContain('账号读取失败'));
    expect(hook.result.current.accounts).toEqual([]);
  });
});
