// @vitest-environment jsdom
import { act,renderHook,waitFor } from '@testing-library/react';
import { beforeEach,describe,expect,test,vi } from 'vitest';
import { getUserIntegrations,updateUserIntegrations } from '../api-contract/userIntegrations';
import { useUserIntegrations } from './useUserIntegrations';

vi.mock('../api-contract/userIntegrations', /* userIntegrationsMockFactory 提供读取与保存的可控替身。 */ () => ({
  getUserIntegrations: vi.fn(),
  updateUserIntegrations: vi.fn(),
}));

// getMock 是集成配置读取的可控替身。
const getMock = vi.mocked(getUserIntegrations);
// updateMock 是集成配置保存的可控替身。
const updateMock = vi.mocked(updateUserIntegrations);

describe('useUserIntegrations', /* 当前测试组验证保存反馈归属、连续保存与失败重试。 */ () => {
  beforeEach(/* 当前回调重置读取与保存替身。 */ () => {
    vi.clearAllMocks();
    getMock.mockResolvedValue({ ai_model: 'm1' });
    updateMock.mockResolvedValue({ success: true });
  });

  test('保存成功后保存态归属发起卡且不阻塞下一次保存', /* 当前测试回归「首次保存后 saving 永久为 true」导致后续保存静默失效。 */ async () => {
    // hook 是集成配置 Hook 的渲染结果。
    const hook = renderHook(/* hookFactory 创建集成配置 Hook。 */ () => useUserIntegrations());
    await waitFor(/* loadingAssertion 等待首次读取完成。 */ () => expect(hook.result.current.loading).toBe(false));

    await act(/* firstSave 提交 AI 卡载荷。 */ async () => {
      await hook.result.current.save({ ai_model: 'm2' }, 'integration-ai');
    });
    expect(updateMock).toHaveBeenCalledTimes(1);
    expect(hook.result.current.saving).toBe(false);
    expect(hook.result.current.saveStateFor('integration-ai')).toBe('success');
    // 其他配置卡不应看到这张卡的保存反馈。
    expect(hook.result.current.saveStateFor('integration-smtp')).toBe('idle');

    await act(/* secondSave 再次保存同一张卡，必须真正发出请求。 */ async () => {
      await hook.result.current.save({ ai_model: 'm3' }, 'integration-ai');
    });
    expect(updateMock).toHaveBeenCalledTimes(2);
    expect(updateMock).toHaveBeenLastCalledWith({ ai_model: 'm3' }, expect.objectContaining({ signal: expect.any(AbortSignal) }));
  });

  test('保存失败给出可重试的错误态，重试后回到成功', /* 当前测试验证失败不吞掉、不锁死。 */ async () => {
    updateMock.mockRejectedValueOnce(new Error('网络中断'));
    // hook 是集成配置 Hook 的渲染结果。
    const hook = renderHook(/* hookFactory 创建集成配置 Hook。 */ () => useUserIntegrations());
    await waitFor(/* loadingAssertion 等待首次读取完成。 */ () => expect(hook.result.current.loading).toBe(false));

    await act(/* failedSave 提交会失败的保存。 */ async () => {
      await hook.result.current.save({ smtp_server: 'smtp.example.com' }, 'integration-smtp');
    });
    expect(hook.result.current.saveStateFor('integration-smtp')).toBe('error');
    expect(hook.result.current.saveError).not.toBe('');
    expect(hook.result.current.saving).toBe(false);

    await act(/* retrySave 重试同一张卡。 */ async () => {
      await hook.result.current.save({ smtp_server: 'smtp.example.com' }, 'integration-smtp');
    });
    expect(hook.result.current.saveStateFor('integration-smtp')).toBe('success');
    expect(hook.result.current.saveError).toBe('');
  });

  test('只有声明卡能复位自己的成功提示', /* 当前测试验证各卡提示互不干扰。 */ async () => {
    // hook 是集成配置 Hook 的渲染结果。
    const hook = renderHook(/* hookFactory 创建集成配置 Hook。 */ () => useUserIntegrations());
    await waitFor(/* loadingAssertion 等待首次读取完成。 */ () => expect(hook.result.current.loading).toBe(false));
    await act(/* saveAction 保存 AI 卡。 */ async () => {
      await hook.result.current.save({ ai_model: 'm2' }, 'integration-ai');
    });
    await act(/* wrongScopeReset 用别的作用域复位，应保持成功态。 */ async () => {
      hook.result.current.resetSaveState('integration-smtp');
    });
    expect(hook.result.current.saveStateFor('integration-ai')).toBe('success');
    await act(/* ownScopeReset 用本卡作用域复位。 */ async () => {
      hook.result.current.resetSaveState('integration-ai');
    });
    expect(hook.result.current.saveStateFor('integration-ai')).toBe('idle');
  });

  test('空载荷不发请求但回收保存提示', /* 当前测试验证没有可提交键时不会误发 400。 */ async () => {
    // hook 是集成配置 Hook 的渲染结果。
    const hook = renderHook(/* hookFactory 创建集成配置 Hook。 */ () => useUserIntegrations());
    await waitFor(/* loadingAssertion 等待首次读取完成。 */ () => expect(hook.result.current.loading).toBe(false));
    await act(/* emptySave 提交空载荷。 */ async () => {
      await hook.result.current.save({}, 'integration-qqbot');
    });
    expect(updateMock).not.toHaveBeenCalled();
    expect(hook.result.current.saveStateFor('integration-qqbot')).toBe('success');
    expect(hook.result.current.saving).toBe(false);
  });
});
