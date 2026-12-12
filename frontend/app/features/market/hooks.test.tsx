// @vitest-environment jsdom
import { act, renderHook, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, test, vi } from 'vitest';
import { ApiError } from '../../../shared/http/client';
import {
  getMarketSettings, importMarketLinks, listMarketCandidates, saveMarketSettings, updateMarketCandidate,
} from './api';
import { useMarketCandidates, useMarketImport, useMarketSettings } from './hooks';
import type { MarketCandidate } from './models';

vi.mock('./api', /* marketApiMockFactory 保留错误文案映射并为请求函数提供替身。 */ async importOriginal => {
  // actual 是真实 api 适配器，保留 marketErrorText 等纯函数。
  const actual = await importOriginal<typeof import('./api')>();
  return {
    ...actual,
    listMarketCandidates: vi.fn(),
    getMarketCandidate: vi.fn(),
    updateMarketCandidate: vi.fn(),
    getMarketSettings: vi.fn(),
    saveMarketSettings: vi.fn(),
    importMarketLinks: vi.fn(),
    scanMarket: vi.fn(),
    listMarketScanRuns: vi.fn(),
  };
});

// listCandidatesMock 是候选列表请求的可控替身。
const listCandidatesMock = vi.mocked(listMarketCandidates);
// updateCandidateMock 是候选状态更新请求的可控替身。
const updateCandidateMock = vi.mocked(updateMarketCandidate);
// getSettingsMock 是设置读取请求的可控替身。
const getSettingsMock = vi.mocked(getMarketSettings);
// saveSettingsMock 是设置保存请求的可控替身。
const saveSettingsMock = vi.mocked(saveMarketSettings);
// importLinksMock 是链接导入请求的可控替身。
const importLinksMock = vi.mocked(importMarketLinks);

// candidateFixture 是候选 Hook 的完整测试对象。
const candidateFixture: MarketCandidate = {
  id: 1, listingId: 2, itemId: '123456', title: '课程资料', priceCents: 9900,
  marketMedianCents: 12000, clusterSize: 3, score: 42,
  breakdown: {
    priceGap: 8, velocity: 0, freshness: 0, sellerQuality: 4,
    contentQuality: 3, crowdingPenalty: 1, riskPenalty: 0, total: 42,
  },
  estRevenueCents: 11400, estCostCents: 9900, estMarginCents: 1500, estRoiBp: 1515,
  riskFlags: ['copyright_suspected'], status: 'new', note: '', updatedAt: 1,
};

// settingsFixture 是设置 Hook 的完整测试对象。
const settingsFixture = {
  sourceCookieId: 'acc1', sourceSellerId: 'seller-1', enabled: true,
  dailyRequestDate: '2026-12-12', dailyRequestCount: 3, dailyRequestBudget: 200,
  blockedUntil: 0, blockedReason: '', digestTime: '09:00',
  feeRateBp: 160, refundRateBp: 500, bargainRateBp: 800, targetDiscountBp: 9500,
};

describe('市场情报 hooks', /* 当前测试组验证候选、设置与导入 Hook。 */ () => {
  beforeEach(/* 当前回调重置市场 API 替身与错误日志。 */ () => {
    vi.clearAllMocks();
    listCandidatesMock.mockResolvedValue({ total: 1, page: 1, pageSize: 20, candidates: [candidateFixture] });
    updateCandidateMock.mockResolvedValue(undefined);
    getSettingsMock.mockResolvedValue(settingsFixture);
    saveSettingsMock.mockResolvedValue(settingsFixture);
    importLinksMock.mockResolvedValue([
      { link: '123456', itemId: '123456', status: 'imported', errorCode: '', message: '已导入' },
    ]);
    vi.spyOn(console, 'error').mockImplementation(
      // errorImplementation 屏蔽失败路径的日志输出。
      () => undefined,
    );
  });

  test('候选加载成功后映射分数与金额字段', /* 当前回调验证候选列表成功路径。 */ async () => {
    // hook 是候选列表 Hook 的渲染结果。
    const hook = renderHook(/* 候选 Hook 工厂 */ () => useMarketCandidates('', 0));
    await waitFor(/* 等待加载完成 */ () => expect(hook.result.current.loading).toBe(false));
    expect(hook.result.current.candidates).toHaveLength(1);
    expect(hook.result.current.candidates[0].score).toBe(42);
    expect(hook.result.current.candidates[0].priceCents).toBe(9900);
    expect(hook.result.current.total).toBe(1);
    hook.unmount();
  });

  test('加载失败给出可读错误且不覆盖旧列表', /* 当前回调验证失败保留已有数据。 */ async () => {
    // hook 是候选列表 Hook 的渲染结果。
    const hook = renderHook(/* 候选 Hook 工厂 */ () => useMarketCandidates('', 0));
    await waitFor(/* 等待首次加载完成 */ () => expect(hook.result.current.loading).toBe(false));
    listCandidatesMock.mockRejectedValueOnce(new ApiError(400, { code: 'market_source_account_required', message: '未绑定' }));
    await act(/* 触发二次刷新 */ async () => {
      await hook.result.current.reload();
    });
    expect(hook.result.current.candidates).toEqual([candidateFixture]);
    expect(hook.result.current.error).toBe('请先在市场设置中绑定采集账号。');
    hook.unmount();
  });

  test('空列表返回空数组而不是 undefined', /* 当前回调验证空数据形态稳定。 */ async () => {
    listCandidatesMock.mockResolvedValue({ total: 0, page: 1, pageSize: 20, candidates: [] });
    // hook 是候选列表 Hook 的渲染结果。
    const hook = renderHook(/* 候选 Hook 工厂 */ () => useMarketCandidates('', 0));
    await waitFor(/* 等待加载完成 */ () => expect(hook.result.current.loading).toBe(false));
    expect(hook.result.current.candidates).toEqual([]);
    hook.unmount();
  });

  test('过期响应被代次保护丢弃', /* 当前回调验证后发请求优先。 */ async () => {
    // hook 是候选列表 Hook 的渲染结果。
    const hook = renderHook(/* 候选 Hook 工厂 */ () => useMarketCandidates('', 0));
    await waitFor(/* 等待首次加载完成 */ () => expect(hook.result.current.loading).toBe(false));
    // slow 是较晚返回的旧请求。
    let resolveSlow: (page: Awaited<ReturnType<typeof listMarketCandidates>>) => void = () => undefined;
    const slow = new Promise<Awaited<ReturnType<typeof listMarketCandidates>>>(/* 手动控制旧请求完成时机 */ resolve => {
      resolveSlow = resolve;
    });
    // fast 是较早返回的新请求。
    let resolveFast: (page: Awaited<ReturnType<typeof listMarketCandidates>>) => void = () => undefined;
    // fast 保存可手动完成的新请求 Promise。
    const fast = new Promise<Awaited<ReturnType<typeof listMarketCandidates>>>(/* 手动控制新请求完成时机 */ resolve => {
      resolveFast = resolve;
    });
    listCandidatesMock.mockReturnValueOnce(slow).mockReturnValueOnce(fast);
    act(/* 连续发起两次刷新 */ () => {
      void hook.result.current.reload();
      void hook.result.current.reload();
    });
    await act(/* 新请求先完成 */ async () => {
      resolveFast({ total: 1, page: 1, pageSize: 20, candidates: [{ ...candidateFixture, id: 9, title: '新结果' }] });
      await fast;
    });
    await act(/* 旧请求后完成 */ async () => {
      resolveSlow({ total: 1, page: 1, pageSize: 20, candidates: [candidateFixture] });
      await slow;
    });
    expect(hook.result.current.candidates.map(/* 候选标题 */ row => row.title)).toEqual(['新结果']);
    hook.unmount();
  });

  test('状态更新只改本地行且不整页重载', /* 当前回调验证人工状态更新。 */ async () => {
    // hook 是候选列表 Hook 的渲染结果。
    const hook = renderHook(/* 候选 Hook 工厂 */ () => useMarketCandidates('', 0));
    await waitFor(/* 等待加载完成 */ () => expect(hook.result.current.loading).toBe(false));
    await act(/* 标记关注 */ async () => {
      await hook.result.current.updateStatus(hook.result.current.candidates[0], 'starred');
    });
    expect(updateCandidateMock).toHaveBeenCalledWith(1, 'starred', '');
    expect(hook.result.current.candidates[0].status).toBe('starred');
    expect(listCandidatesMock).toHaveBeenCalledTimes(1);
    hook.unmount();
  });

  test('设置读取与保存失败返回可读错误', /* 当前回调验证设置 Hook。 */ async () => {
    // hook 是设置 Hook 的渲染结果。
    const hook = renderHook(/* 设置 Hook 工厂 */ () => useMarketSettings());
    await waitFor(/* 等待设置读取完成 */ () => expect(hook.result.current.loading).toBe(false));
    expect(hook.result.current.settings?.dailyRequestBudget).toBe(200);
    saveSettingsMock.mockRejectedValueOnce(new ApiError(400, { code: 'market_settings_invalid', message: '非法' }));
    // saved 是保存动作的结果标记。
    let saved = true;
    await act(/* 提交非法设置 */ async () => {
      saved = await hook.result.current.save({
        sourceCookieId: 'acc1', enabled: true, dailyRequestBudget: 0, digestTime: '09:00',
        feeRateBp: 160, refundRateBp: 500, bargainRateBp: 800, targetDiscountBp: 9500,
      });
    });
    expect(saved).toBe(false);
    expect(hook.result.current.saveError).toBe('设置参数超出允许范围，请检查费率与日预算。');
    hook.unmount();
  });

  test('导入返回逐条结果', /* 当前回调验证导入 Hook。 */ async () => {
    // hook 是导入 Hook 的渲染结果。
    const hook = renderHook(/* 导入 Hook 工厂 */ () => useMarketImport());
    // accepted 表示是否存在成功项。
    let accepted = false;
    await act(/* 提交两条链接 */ async () => {
      accepted = await hook.result.current.submit(['123456']);
    });
    expect(accepted).toBe(true);
    expect(hook.result.current.results).toHaveLength(1);
    expect(hook.result.current.results[0].status).toBe('imported');
    hook.unmount();
  });
});
