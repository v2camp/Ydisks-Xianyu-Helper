// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import Market from './Market';
import type { MarketCandidate } from '../models';
import { getMarketCandidate, scanMarket } from '../api';

// candidateFixture 是页面渲染使用的候选对象。
const candidateFixture: MarketCandidate = {
  id: 1, listingId: 2, itemId: '123456', title: '课程资料合集', priceCents: 9900,
  marketMedianCents: 12000, clusterSize: 3, score: 42,
  breakdown: {
    priceGap: 8, velocity: 0, freshness: 0, sellerQuality: 4,
    contentQuality: 3, crowdingPenalty: 1, riskPenalty: 0, total: 42,
  },
  estRevenueCents: 11400, estCostCents: 9900, estMarginCents: 1500, estRoiBp: 1515,
  riskFlags: ['copyright_suspected'], status: 'new', note: '', updatedAt: 1,
};

// updateStatusMock 是页面注入的候选状态更新替身。
const updateStatusMock = vi.fn();
// reloadMock 是候选列表刷新替身。
const reloadMock = vi.fn();
// saveSettingsMock 是设置保存替身。
const saveSettingsMock = vi.fn();
// submitImportMock 是导入提交替身。
const submitImportMock = vi.fn();

vi.mock('../hooks', /* marketHooksMockFactory 提供页面所需的固定 Hook 状态。 */ () => ({
  useMarketCandidates: /* 候选 Hook 替身返回两条固定候选 */ () => ({
    candidates: [candidateFixture, { ...candidateFixture, id: 3, itemId: '654321', title: '样本不足商品', marketMedianCents: 0, clusterSize: 1 }],
    total: 2, loading: false, error: '', actionError: '',
    reload: reloadMock,
    updateStatus: updateStatusMock,
  }),
  useMarketSettings: /* 设置 Hook 替身返回已绑定采集账号的设置 */ () => ({
    settings: {
      sourceCookieId: 'acc1', sourceSellerId: '', enabled: true,
      dailyRequestDate: '', dailyRequestCount: 0, dailyRequestBudget: 200,
      blockedUntil: 0, blockedReason: '', digestTime: '09:00',
      feeRateBp: 160, refundRateBp: 500, bargainRateBp: 800, targetDiscountBp: 9500,
    },
    loading: false, saving: false, loadError: '', saveError: '',
    reload: vi.fn(),
    save: saveSettingsMock,
  }),
  useMarketImport: /* 导入 Hook 替身返回空结果 */ () => ({
    importing: false, results: [], error: '',
    submit: submitImportMock,
    reset: vi.fn(),
  }),
}));

vi.mock('../api', /* marketApiMockFactory 保留错误映射并为详情与刷新提供替身。 */ async importOriginal => {
  // actual 是真实 api 适配器，保留 marketErrorText。
  const actual = await importOriginal<typeof import('../api')>();
  return {
    ...actual,
    getMarketCandidate: vi.fn(/* 详情替身在调用时返回固定候选 */ () => Promise.resolve({ candidate: candidateFixture, peers: [] })),
    scanMarket: vi.fn().mockResolvedValue({ refreshed: 0, failed: 0 }),
  };
});

describe('Market 页面', /* 当前测试组验证选品页渲染与关键交互。 */ () => {
  beforeEach(/* 当前回调重置页面动作替身。 */ () => {
    vi.clearAllMocks();
  });

  afterEach(/* 当前回调卸载页面并清理 DOM。 */ () => {
    cleanup();
  });

  test('展示口径声明、候选与样本不足标记', /* 当前回调验证页面主结构。 */ () => {
    render(<Market />);
    expect(screen.getByText(/热度为代理指标，不等于成交/)).toBeTruthy();
    expect(screen.getByText('课程资料合集')).toBeTruthy();
    expect(screen.getByText('市场 ¥120.00')).toBeTruthy();
    expect(screen.getAllByText('样本不足').length).toBeGreaterThan(0);
    expect(screen.getByText(/共 2 条/)).toBeTruthy();
  });

  test('点击关注调用状态更新', /* 当前回调验证人工状态动作。 */ () => {
    render(<Market />);
    fireEvent.click(screen.getAllByText('关注')[0]);
    expect(updateStatusMock).toHaveBeenCalledWith(candidateFixture, 'starred');
  });

  test('打开导入弹窗并识别链接行数', /* 当前回调验证导入动线。 */ () => {
    render(<Market />);
    fireEvent.click(screen.getByText('导入链接'));
    expect(screen.getByRole('dialog', { name: '导入竞品链接' })).toBeTruthy();
    fireEvent.change(screen.getByLabelText('竞品链接'), { target: { value: '123456\n\n654321 ' } });
    expect(screen.getByText('已识别 2 条')).toBeTruthy();
  });

  test('打开设置抽屉并展示采集账号', /* 当前回调验证设置抽屉挂载。 */ async () => {
    render(<Market />);
    fireEvent.click(screen.getByText('市场设置'));
    expect(screen.getByRole('dialog', { name: '市场设置' })).toBeTruthy();
    await waitFor(/* 等待设置草稿同步 */ () => expect((screen.getByLabelText('采集账号标识') as HTMLInputElement).value).toBe('acc1'));
  });

  test('打开候选详情并加载同簇数据', /* 当前回调验证详情动线。 */ async () => {
    render(<Market />);
    fireEvent.click(screen.getAllByText('详情')[0]);
    await waitFor(/* 等待详情抽屉出现 */ () => expect(screen.getByRole('dialog', { name: '候选详情' })).toBeTruthy());
    expect(vi.mocked(getMarketCandidate)).toHaveBeenCalledWith(1, expect.objectContaining({ signal: expect.any(AbortSignal) }));
    expect(screen.getByText('原文链接')).toBeTruthy();
  });

  test('刷新失败时展示可读错误', /* 当前回调验证刷新失败提示。 */ async () => {
    vi.mocked(scanMarket).mockRejectedValueOnce(new Error('平台不可用'));
    render(<Market />);
    fireEvent.click(screen.getByText('刷新过期商品'));
    await waitFor(/* 等待失败提示 */ () => expect(screen.getByText('请求失败，请稍后重试。')).toBeTruthy());
  });

  test('保存设置成功后关闭抽屉', /* 当前回调验证设置保存成功动线。 */ async () => {
    saveSettingsMock.mockResolvedValueOnce(true);
    render(<Market />);
    fireEvent.click(screen.getByText('市场设置'));
    fireEvent.click(screen.getByText('保存设置'));
    await waitFor(/* 等待抽屉关闭 */ () => expect(screen.queryByRole('dialog', { name: '市场设置' })).toBeNull());
    expect(saveSettingsMock).toHaveBeenCalled();
  });
});
