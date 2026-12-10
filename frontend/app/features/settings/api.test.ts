import { beforeEach, describe, expect, test, vi } from 'vitest';

// getMock 是账号 ID 与摘要 GET 请求的共享契约客户端替身。
const { getMock, putMock } = vi.hoisted(/* getMockFactory 创建契约客户端 GET 与 PUT 方法替身。 */ () => ({ getMock: vi.fn(), putMock: vi.fn() }));

// ContractMockResult 是测试契约请求回调返回的最小响应模型。
interface ContractMockResult {
  // data 是契约客户端解码出的成功响应。
  data?: unknown;
}

vi.mock('../../../shared/api-contract/client', /* contractClientModuleMockFactory 提供 SLA 账号选项适配测试所需的契约依赖。 */ () => ({
  // contractClientMock 只提供本测试覆盖的 GET 与 PUT 操作。
  contractClient: { GET: getMock, PUT: putMock },
  // runContractRequestMock 执行真实 feature adapter 传入的请求回调。
  runContractRequest: /* runContractRequestMock 执行 feature adapter 构造的契约请求回调。 */ async (/* execute 是 feature adapter 构造的契约请求动作。 */ execute: (signal: AbortSignal) => Promise<ContractMockResult>) => (await execute(new AbortController().signal)).data,
}));

import { contractClient } from '../../../shared/api-contract/client';
import { getMCPServiceStatus,getSlaAccountOptions,updateMCPServiceSettings } from './api';

// settingsGetMock 是带有生成契约类型的 GET 方法替身。
const settingsGetMock = vi.mocked(contractClient.GET);
// settingsPutMock 是带有生成契约类型的 PUT 方法替身。
const settingsPutMock = vi.mocked(contractClient.PUT);

describe('settings SLA account API adapter', /* 本组验证账号摘要失败时仍能生成 ID 回退选项。 */ () => {
  beforeEach(/* 当前回调重置账号选项读取的契约替身。 */ () => {
    vi.clearAllMocks();
  });

  test('摘要接口失败时仍返回账号 ID 作为 label', /* 本用例验证摘要降级路径不会丢失账号 ID 清单。 */ async () => {
    settingsGetMock.mockResolvedValueOnce({ data: ['acc-1', 'acc-2'] } as never);
    settingsGetMock.mockRejectedValueOnce(new Error('摘要接口不可用'));

    // options 是摘要失败后适配器返回的账号覆盖下拉项。
    const options = await getSlaAccountOptions();

    expect(options).toEqual([
      { cookie_id: 'acc-1', label: 'acc-1' },
      { cookie_id: 'acc-2', label: 'acc-2' },
    ]);
    // paths 是适配器实际请求的版本化路径，用于确认降级前仍读取了 ID 与摘要接口。
    const paths = settingsGetMock.mock.calls.map(/* call 是一次契约客户端 GET 调用。 */ call => call[0]);
    expect(paths).toEqual(['/api/v1/accounts', '/api/v1/accounts/details']);
  });
});

describe('settings MCP publish tier API adapter', /* 本组验证发布档在状态读取与设置保存两个方向的透传。 */ () => {
  beforeEach(/* 当前回调重置 MCP 契约替身。 */ () => {
    vi.clearAllMocks();
  });

  test('状态读取透传发布档关闭值', /* 本用例验证服务端返回的发布档关闭不会被适配器改写成开放。 */ async () => {
    // response 是仅含发布档关注字段的最小状态响应。
    const response = { enabled: true, allow_non_loopback: false, tiers: { core: true, optional: false, restricted: false, publish: false } };
    settingsGetMock.mockResolvedValueOnce({ data: response } as never);

    // model 是适配器归一后的 MCP 服务 UI 模型。
    const model = await getMCPServiceStatus();

    expect(model.tiers.publish).toBe(false);
  });

  test('状态缺少发布档时按开放处理', /* 本用例验证缺省语义与后端默认开放一致。 */ async () => {
    // response 是旧服务端未携带发布档字段的状态响应。
    const response = { enabled: true, allow_non_loopback: false, tiers: { core: true, optional: false, restricted: false } };
    settingsGetMock.mockResolvedValueOnce({ data: response } as never);

    // model 是适配器归一后的 MCP 服务 UI 模型。
    const model = await getMCPServiceStatus();

    expect(model.tiers.publish).toBe(true);
  });

  test('保存设置始终携带发布档开关', /* 本用例验证保存载荷不会省略发布档，避免服务端按缺省语义误判。 */ async () => {
    settingsPutMock.mockResolvedValueOnce({ data: { success: true } } as never);

    await updateMCPServiceSettings({ enabled: true, allowNonLoopback: false, tiers: { core: true, optional: false, restricted: false, publish: false } });

    // callArgs 是契约替身记录的首个 PUT 调用参数；替身未声明参数类型，此处按实际位置读取。
    const callArgs = settingsPutMock.mock.calls[0] as unknown as Record<number, Record<string, unknown>>;
    // savedTiers 是请求体中的档位字段，用于断言发布档未被省略。
    const savedTiers = (callArgs[1].body as Record<string, Record<string, boolean>>).tiers;
    expect(savedTiers.publish).toBe(false);
  });
});
