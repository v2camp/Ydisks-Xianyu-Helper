import { describe, expect, test } from 'vitest';
import {
  formatMarketBp, formatMarketCents, isSampleInsufficient, marketErrorMessage, type MarketCandidate,
} from './models';

// candidateFixture 是样本充足的最小候选对象。
const candidateFixture: MarketCandidate = {
  id: 1, listingId: 2, itemId: '123456', title: '课程', priceCents: 9900,
  marketMedianCents: 12000, clusterSize: 3, score: 42,
  breakdown: {
    priceGap: 8, velocity: 0, freshness: 0, sellerQuality: 4,
    contentQuality: 3, crowdingPenalty: 1, riskPenalty: 0, total: 42,
  },
  estRevenueCents: 11400, estCostCents: 9900, estMarginCents: 1500, estRoiBp: 1515,
  riskFlags: [], status: 'new', note: '', updatedAt: 1,
};

describe('市场情报 UI 模型', /* 当前测试组验证金额、百分比与样本不足口径。 */ () => {
  test('金额与基点格式化保留两位小数', /* 当前回调验证展示格式。 */ () => {
    expect(formatMarketCents(9900)).toBe('¥99.00');
    expect(formatMarketCents(0)).toBe('¥0.00');
    expect(formatMarketBp(1515)).toBe('15.15%');
  });

  test('簇规模小于 3 判定为样本不足', /* 当前回调验证样本不足口径。 */ () => {
    expect(isSampleInsufficient(candidateFixture)).toBe(false);
    expect(isSampleInsufficient({ ...candidateFixture, clusterSize: 1 })).toBe(true);
    expect(isSampleInsufficient({ ...candidateFixture, clusterSize: 0 })).toBe(true);
  });

  test('稳定错误码映射为中文提示与兜底文案', /* 当前回调验证错误文案映射。 */ () => {
    expect(marketErrorMessage('market_disabled')).toBe('市场采集总开关已关闭，请先在市场设置中启用。');
    expect(marketErrorMessage('market_blocked')).toBe('市场采集处于熔断冷却期，请稍后再试。');
    expect(marketErrorMessage('session_expired')).toBe('采集账号会话已失效，请重新登录该账号。');
    expect(marketErrorMessage('unknown_code')).toBe('请求失败，请稍后重试。');
  });
});
