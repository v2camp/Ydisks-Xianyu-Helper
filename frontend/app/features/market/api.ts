import { contractClient, runContractRequest } from '../../../shared/api-contract/client';
import { ApiError, type RequestControlOptions } from '../../../shared/http/client';
import { marketErrorMessage } from './models';
import type {
  MarketCandidate, MarketCandidateDetail, MarketCandidatePage, MarketCandidateStatus,
  MarketImportItem, MarketScanResult, MarketScanRun, MarketScoreBreakdown, MarketSettings, MarketSettingsDraft,
} from './models';

export type * from './models';

// marketErrorText 把任意请求失败转换为可直接展示的中文提示。
// 只有统一错误信封里的稳定错误码会命中精确文案，其余失败统一给出可重试提示。
export const marketErrorText = (error: unknown): string => {
  if (error instanceof ApiError) return marketErrorMessage(error.code);
  return marketErrorMessage('');
};

// MarketCandidateQuery 是候选列表的分页与过滤条件。
export interface MarketCandidateQuery {
  // status 为空表示不按状态过滤。
  status?: MarketCandidateStatus | '';
  // minScore 是最低机会分；0 表示不过滤。
  minScore?: number;
  // page 是页码，从 1 开始。
  page?: number;
  // pageSize 是每页条数。
  pageSize?: number;
}

// normalizeBreakdown 把评分拆解归一为 UI 模型。
const normalizeBreakdown = (raw: any): MarketScoreBreakdown => ({
  priceGap: Number(raw?.price_gap) || 0,
  velocity: Number(raw?.velocity) || 0,
  freshness: Number(raw?.freshness) || 0,
  sellerQuality: Number(raw?.seller_quality) || 0,
  contentQuality: Number(raw?.content_quality) || 0,
  crowdingPenalty: Number(raw?.crowding_penalty) || 0,
  riskPenalty: Number(raw?.risk_penalty) || 0,
  total: Number(raw?.total) || 0,
});

// normalizeStatus 把未知状态收敛到待评估，避免界面出现空标签。
const normalizeStatus = (value: unknown): MarketCandidateStatus => {
  switch (value) {
    case 'starred': return 'starred';
    case 'ignored': return 'ignored';
    case 'purchased': return 'purchased';
    default: return 'new';
  }
};

// normalizeCandidate 把候选响应归一为 UI 模型；未知状态回落到待评估。
const normalizeCandidate = (raw: any): MarketCandidate => ({
  id: Number(raw?.id) || 0,
  listingId: Number(raw?.listing_id) || 0,
  itemId: String(raw?.item_id ?? ''),
  title: String(raw?.title ?? ''),
  priceCents: Number(raw?.price_cents) || 0,
  marketMedianCents: Number(raw?.market_median_cents) || 0,
  clusterSize: Number(raw?.cluster_size) || 0,
  score: Number(raw?.score) || 0,
  breakdown: normalizeBreakdown(raw?.score_breakdown),
  estRevenueCents: Number(raw?.est_revenue_cents) || 0,
  estCostCents: Number(raw?.est_cost_cents) || 0,
  estMarginCents: Number(raw?.est_margin_cents) || 0,
  estRoiBp: Number(raw?.est_roi_bp) || 0,
  riskFlags: Array.isArray(raw?.risk_flags) ? raw.risk_flags.map(/* 单条风险编码 */ (flag: unknown) => String(flag)) : [],
  status: normalizeStatus(raw?.status),
  note: String(raw?.note ?? ''),
  updatedAt: Number(raw?.updated_at) || 0,
});

// normalizeSettings 把设置响应归一为 UI 模型。
const normalizeSettings = (raw: any): MarketSettings => ({
  sourceCookieId: String(raw?.source_cookie_id ?? ''),
  sourceSellerId: String(raw?.source_seller_id ?? ''),
  enabled: Boolean(raw?.enabled),
  dailyRequestDate: String(raw?.daily_request_date ?? ''),
  dailyRequestCount: Number(raw?.daily_request_count) || 0,
  dailyRequestBudget: Number(raw?.daily_request_budget) || 0,
  blockedUntil: Number(raw?.blocked_until) || 0,
  blockedReason: String(raw?.blocked_reason ?? ''),
  digestTime: String(raw?.digest_time ?? ''),
  feeRateBp: Number(raw?.fee_rate_bp) || 0,
  refundRateBp: Number(raw?.refund_rate_bp) || 0,
  bargainRateBp: Number(raw?.bargain_rate_bp) || 0,
  targetDiscountBp: Number(raw?.target_discount_bp) || 0,
});

// normalizeImportItem 把逐条导入结果归一为 UI 模型。
const normalizeImportItem = (raw: any): MarketImportItem => ({
  link: String(raw?.link ?? ''),
  itemId: String(raw?.item_id ?? ''),
  status: String(raw?.status ?? 'failed'),
  errorCode: String(raw?.error_code ?? ''),
  message: String(raw?.message ?? ''),
});

// normalizeScanRun 把采集运行记录归一为 UI 模型。
const normalizeScanRun = (raw: any): MarketScanRun => ({
  id: Number(raw?.id) || 0,
  kind: String(raw?.kind ?? ''),
  target: String(raw?.target ?? ''),
  status: String(raw?.status ?? ''),
  scannedCount: Number(raw?.scanned_count) || 0,
  newCount: Number(raw?.new_count) || 0,
  candidateCount: Number(raw?.candidate_count) || 0,
  stopReason: String(raw?.stop_reason ?? ''),
  startedAt: Number(raw?.started_at) || 0,
  finishedAt: Number(raw?.finished_at) || 0,
});

// listMarketCandidates 分页读取当前用户的选品候选。
export const listMarketCandidates = async (
  query: MarketCandidateQuery = {},
  options?: RequestControlOptions,
): Promise<MarketCandidatePage> => {
  // res 是候选分页原始响应。
  const res = await runContractRequest(/* signal 控制候选列表请求的取消。 */ signal => contractClient.GET('/api/v1/market/candidates', {
    params: {
      query: {
        status: query.status || undefined,
        min_score: query.minScore || undefined,
        page: query.page || undefined,
        page_size: query.pageSize || undefined,
      },
    },
    signal,
  }), options);
  // candidates 是归一后的候选列表。
  const candidates = Array.isArray(res?.candidates)
    ? res.candidates.map(/* 单条候选响应 */ (item: unknown) => normalizeCandidate(item))
    : [];
  return {
    total: Number(res?.total) || 0,
    page: Number(res?.page) || 1,
    pageSize: Number(res?.page_size) || 20,
    candidates,
  };
};

// getMarketCandidate 读取候选详情与同簇对比。
export const getMarketCandidate = async (id: number, options?: RequestControlOptions): Promise<MarketCandidateDetail> => {
  // res 是候选详情原始响应。
  const res = await runContractRequest(/* signal 控制候选详情请求的取消。 */ signal => contractClient.GET('/api/v1/market/candidates/{candidate_id}', {
    params: { path: { candidate_id: id } },
    signal,
  }), options);
  // peers 是同簇候选列表。
  const peers = Array.isArray(res?.peers) ? res.peers.map(/* 单条同簇候选 */ (item: unknown) => normalizeCandidate(item)) : [];
  return { candidate: normalizeCandidate(res?.candidate), peers };
};

// updateMarketCandidate 更新候选人工状态与备注。
export const updateMarketCandidate = async (
  id: number,
  status: MarketCandidateStatus,
  note = '',
  options?: RequestControlOptions,
): Promise<void> => {
  await runContractRequest(/* signal 控制状态更新请求的取消。 */ signal => contractClient.PATCH('/api/v1/market/candidates/{candidate_id}', {
    params: { path: { candidate_id: id } },
    body: { status, note },
    signal,
  }), options);
};

// getMarketSettings 读取当前用户的市场设置。
export const getMarketSettings = async (options?: RequestControlOptions): Promise<MarketSettings> => {
  // res 是设置原始响应。
  const res = await runContractRequest(/* signal 控制设置读取请求的取消。 */ signal => contractClient.GET('/api/v1/market/settings', { signal }), options);
  return normalizeSettings(res);
};

// saveMarketSettings 保存市场设置并返回服务端归一后的结果。
export const saveMarketSettings = async (draft: MarketSettingsDraft, options?: RequestControlOptions): Promise<MarketSettings> => {
  // res 是保存后的设置原始响应。
  const res = await runContractRequest(/* signal 控制设置保存请求的取消。 */ signal => contractClient.PUT('/api/v1/market/settings', {
    body: {
      source_cookie_id: draft.sourceCookieId,
      enabled: draft.enabled,
      daily_request_budget: draft.dailyRequestBudget,
      digest_time: draft.digestTime,
      fee_rate_bp: draft.feeRateBp,
      refund_rate_bp: draft.refundRateBp,
      bargain_rate_bp: draft.bargainRateBp,
      target_discount_bp: draft.targetDiscountBp,
    },
    signal,
  }), options);
  return normalizeSettings(res);
};

// importMarketLinks 导入一批商品链接并返回逐条结果。
export const importMarketLinks = async (links: string[], options?: RequestControlOptions): Promise<MarketImportItem[]> => {
  // res 是导入原始响应。
  const res = await runContractRequest(/* signal 控制导入请求的取消。 */ signal => contractClient.POST('/api/v1/market/import', {
    body: { links },
    signal,
  }), options);
  return Array.isArray(res?.results) ? res.results.map(/* 单条导入结果 */ (item: unknown) => normalizeImportItem(item)) : [];
};

// scanMarket 刷新已导入商品的过期详情并返回计数。
export const scanMarket = async (options?: RequestControlOptions): Promise<MarketScanResult> => {
  // res 是刷新结果原始响应。
  const res = await runContractRequest(/* signal 控制刷新请求的取消。 */ signal => contractClient.POST('/api/v1/market/scan', { signal }), options);
  return { refreshed: Number(res?.refreshed) || 0, failed: Number(res?.failed) || 0 };
};

// listMarketScanRuns 读取最近的采集运行记录。
export const listMarketScanRuns = async (options?: RequestControlOptions): Promise<MarketScanRun[]> => {
  // res 是运行记录原始响应。
  const res = await runContractRequest(/* signal 控制运行记录请求的取消。 */ signal => contractClient.GET('/api/v1/market/scan-runs', { signal }), options);
  return Array.isArray(res?.runs) ? res.runs.map(/* 单条运行记录 */ (item: unknown) => normalizeScanRun(item)) : [];
};
