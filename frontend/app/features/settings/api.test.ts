import { beforeEach, describe, expect, test, vi } from 'vitest';

// getMock 是账号 ID 与摘要 GET 请求的共享契约客户端替身。
const { getMock } = vi.hoisted(/* getMockFactory 创建契约客户端 GET 方法替身。 */ () => ({ getMock: vi.fn() }));

// ContractMockResult 是测试契约请求回调返回的最小响应模型。
interface ContractMockResult {
  // data 是契约客户端解码出的成功响应。
  data?: unknown;
}

vi.mock('../../../shared/api-contract/client', /* contractClientModuleMockFactory 提供 SLA 账号选项适配测试所需的契约依赖。 */ () => ({
  // contractClientMock 只提供本测试覆盖的 GET 操作。
  contractClient: { GET: getMock },
  // runContractRequestMock 执行真实 feature adapter 传入的请求回调。
  runContractRequest: /* runContractRequestMock 执行 feature adapter 构造的契约请求回调。 */ async (/* execute 是 feature adapter 构造的契约请求动作。 */ execute: (signal: AbortSignal) => Promise<ContractMockResult>) => (await execute(new AbortController().signal)).data,
}));

import { contractClient } from '../../../shared/api-contract/client';
import { getSlaAccountOptions } from './api';

// settingsGetMock 是带有生成契约类型的 GET 方法替身。
const settingsGetMock = vi.mocked(contractClient.GET);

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
