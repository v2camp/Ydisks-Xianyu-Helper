// 市场情报 feature 的 UI 模型：只保留页面需要的字段，金额统一为整数分。
// 服务端契约使用 snake_case，本层在 api 适配器中完成归一，组件不再感知原始载荷。

// MarketCandidateStatus 是候选的人工状态白名单。
export type MarketCandidateStatus = 'new' | 'starred' | 'ignored' | 'purchased';

// MarketScoreBreakdown 是机会分拆解，字段与服务端评分维度一一对应。
export interface MarketScoreBreakdown {
  // priceGap 是价差得分。
  priceGap: number;
  // velocity 是热度增速得分；M1 恒为 0。
  velocity: number;
  // freshness 是新鲜度得分；M1 恒为 0。
  freshness: number;
  // sellerQuality 是卖家质量得分。
  sellerQuality: number;
  // contentQuality 是内容完整度得分。
  contentQuality: number;
  // crowdingPenalty 是供给拥挤惩罚。
  crowdingPenalty: number;
  // riskPenalty 是风险惩罚。
  riskPenalty: number;
  // total 是最终机会分，0 到 100。
  total: number;
}

// MarketCandidate 是候选列表与详情共用的 UI 模型。
export interface MarketCandidate {
  // id 是候选主键。
  id: number;
  // listingId 是关联商品主键。
  listingId: number;
  // itemId 是平台商品标识。
  itemId: string;
  // title 是商品标题。
  title: string;
  // priceCents 是商品标价，单位分。
  priceCents: number;
  // marketMedianCents 是同款市场中位价，单位分；0 表示样本不足。
  marketMedianCents: number;
  // clusterSize 是同款簇内商品数，小于 3 表示样本不足。
  clusterSize: number;
  // score 是机会分。
  score: number;
  // breakdown 是机会分拆解。
  breakdown: MarketScoreBreakdown;
  // estRevenueCents 是预估收入，单位分。
  estRevenueCents: number;
  // estCostCents 是预估成本，单位分。
  estCostCents: number;
  // estMarginCents 是预估毛利，单位分。
  estMarginCents: number;
  // estRoiBp 是预估 ROI，单位基点。
  estRoiBp: number;
  // riskFlags 是风险标记编码。
  riskFlags: string[];
  // status 是人工状态。
  status: MarketCandidateStatus;
  // note 是备注；样本不足时含系统提示。
  note: string;
  // updatedAt 是最近更新时间，Unix 毫秒。
  updatedAt: number;
}

// MarketCandidateDetail 是候选详情与同簇对比。
export interface MarketCandidateDetail {
  // candidate 是当前候选。
  candidate: MarketCandidate;
  // peers 是同簇其它候选。
  peers: MarketCandidate[];
}

// MarketCandidatePage 是候选分页结果。
export interface MarketCandidatePage {
  // total 是满足过滤条件的总条数。
  total: number;
  // page 是当前页码。
  page: number;
  // pageSize 是归一化后的每页条数。
  pageSize: number;
  // candidates 是当前页候选。
  candidates: MarketCandidate[];
}

// MarketSettings 是市场设置的只读视图。
export interface MarketSettings {
  // sourceCookieId 是显式绑定的采集账号标识；空串表示未绑定。
  sourceCookieId: string;
  // sourceSellerId 是采集账号对应的平台卖家标识。
  sourceSellerId: string;
  // enabled 表示采集总开关。
  enabled: boolean;
  // dailyRequestDate 是日计数所属本地日期。
  dailyRequestDate: string;
  // dailyRequestCount 是当日已消耗请求数。
  dailyRequestCount: number;
  // dailyRequestBudget 是当日请求上限。
  dailyRequestBudget: number;
  // blockedUntil 是熔断冷却截止时间，Unix 毫秒。
  blockedUntil: number;
  // blockedReason 是熔断原因。
  blockedReason: string;
  // digestTime 是每日摘要时间，格式 HH:mm。
  digestTime: string;
  // feeRateBp 是平台服务费率，单位基点。
  feeRateBp: number;
  // refundRateBp 是退款风险缓冲率，单位基点。
  refundRateBp: number;
  // bargainRateBp 是议价让利缓冲率，单位基点。
  bargainRateBp: number;
  // targetDiscountBp 是预估转售价折扣率，单位基点。
  targetDiscountBp: number;
}

// MarketSettingsDraft 是设置表单提交体；费率以基点存储，界面按百分比输入。
export interface MarketSettingsDraft {
  // sourceCookieId 是采集账号标识；空串表示沿用原账号。
  sourceCookieId: string;
  // enabled 是采集总开关。
  enabled: boolean;
  // dailyRequestBudget 是当日请求上限，必填。
  dailyRequestBudget: number;
  // digestTime 是每日摘要时间，格式 HH:mm。
  digestTime: string;
  // feeRateBp 是平台服务费率，单位基点。
  feeRateBp: number;
  // refundRateBp 是退款风险缓冲率，单位基点。
  refundRateBp: number;
  // bargainRateBp 是议价让利缓冲率，单位基点。
  bargainRateBp: number;
  // targetDiscountBp 是预估转售价折扣率，单位基点。
  targetDiscountBp: number;
}

// MarketImportItem 是单条链接的导入结果。
export interface MarketImportItem {
  // link 是原始输入链接。
  link: string;
  // itemId 是解析出的平台商品标识；解析失败时为空串。
  itemId: string;
  // status 是处理结果：imported、updated 或 failed。
  status: string;
  // errorCode 是失败分类，成功时为空串。
  errorCode: string;
  // message 是面向用户的中文说明。
  message: string;
}

// MarketScanResult 是一次过期商品刷新的计数。
export interface MarketScanResult {
  // refreshed 是成功刷新的商品数。
  refreshed: number;
  // failed 是刷新失败的商品数。
  failed: number;
}

// MarketScanRun 是一次采集运行的只读视图。
export interface MarketScanRun {
  // id 是运行主键。
  id: number;
  // kind 是运行类型：keyword、shop 或 manual。
  kind: string;
  // target 是目标描述。
  target: string;
  // status 是运行状态。
  status: string;
  // scannedCount 是处理条数。
  scannedCount: number;
  // newCount 是新增商品条数。
  newCount: number;
  // candidateCount 是重算写入的候选条数。
  candidateCount: number;
  // stopReason 是停止原因。
  stopReason: string;
  // startedAt 是开始时间，Unix 毫秒。
  startedAt: number;
  // finishedAt 是结束时间，Unix 毫秒。
  finishedAt: number;
}

// MARKET_CANDIDATE_STATUS_LABELS 把人工状态映射为中文标签。
export const MARKET_CANDIDATE_STATUS_LABELS: Record<MarketCandidateStatus, string> = {
  new: '待评估',
  starred: '已关注',
  ignored: '已忽略',
  purchased: '已采购',
};

// MARKET_RISK_LABELS 把风险标记编码映射为中文说明，未知编码原样展示。
export const MARKET_RISK_LABELS: Record<string, string> = {
  copyright_suspected: '疑似侵权',
  offsite_contact: '站外引导',
  low_price_bait: '低价诱导',
  category_mismatch: '类目错放',
  new_seller: '卖家新号',
  missing_description: '描述不足',
};

// formatMarketCents 把整数分格式化为带两位小数的金额文本。
export const formatMarketCents = (cents: number): string => `¥${(cents / 100).toFixed(2)}`;

// formatMarketBp 把基点格式化为百分比文本，用于费率与 ROI。
export const formatMarketBp = (bp: number): string => `${(bp / 100).toFixed(2)}%`;

// isSampleInsufficient 判断候选是否缺少有效市场价参考：簇规模小于 3 即样本不足。
// 后端在样本不足时已把价差得分与利润测算置 0，界面据此统一显示不可用而不是 0 元。
export const isSampleInsufficient = (candidate: MarketCandidate): boolean => candidate.clusterSize < 3;

// marketErrorMessage 把服务端稳定错误码映射为可读中文提示。
export const marketErrorMessage = (code: string): string => {
  switch (code) {
    case 'market_source_account_required': return '请先在市场设置中绑定采集账号。';
    case 'market_source_account_not_owned': return '采集账号不属于当前用户，请重新绑定。';
    case 'market_credential_unavailable': return '采集账号凭证不可用，请重新登录该账号。';
    case 'market_daily_budget_exceeded': return '今日采集请求预算已用尽，请明天再试或调高预算。';
    case 'market_disabled': return '市场采集总开关已关闭，请先在市场设置中启用。';
    case 'market_blocked': return '市场采集处于熔断冷却期，请稍后再试。';
    case 'market_import_limit': return '单次最多导入 20 条链接。';
    case 'invalid_link': return '链接格式无效，请粘贴商品链接或纯数字商品 ID。';
    case 'session_expired': return '采集账号会话已失效，请重新登录该账号。';
    case 'risk_verification': return '平台要求风控验证，请先完成验证再导入。';
    case 'market_settings_invalid': return '设置参数超出允许范围，请检查费率与日预算。';
    case 'market_candidate_not_found': return '候选不存在或已被清理。';
    case 'market_query_invalid': return '筛选参数无效，请检查状态与最低分。';
    case 'market_candidate_id_invalid': return '候选标识无效。';
    case 'market_request_invalid': return '请求格式无效，请刷新页面后重试。';
    default: return '请求失败，请稍后重试。';
  }
};
