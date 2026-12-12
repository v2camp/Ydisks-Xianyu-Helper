import { X } from 'lucide-react';
import React from 'react';
import {
  MARKET_RISK_LABELS, formatMarketBp, formatMarketCents, isSampleInsufficient,
  type MarketCandidateDetail,
} from '../models';

// CandidateDetailDrawerProps 描述候选详情抽屉所需的只读状态。
interface CandidateDetailDrawerProps {
  // open 表示抽屉是否可见。
  open: boolean;
  // detail 是详情与同簇对比；null 表示尚未加载完成。
  detail: MarketCandidateDetail | null;
  // loading 表示详情是否正在加载。
  loading: boolean;
  // error 是详情加载失败原因。
  error: string;
  // onClose 关闭抽屉。
  onClose: () => void;
}

// BreakdownRow 是评分拆解表格的一行。
interface BreakdownRow {
  // label 是维度中文名。
  label: string;
  // value 是该维度得分。
  value: number;
}

// CandidateDetailDrawer 展示评分拆解、同簇对比与风险提示。
// M1 没有快照时间序列接口，因此只展示当前观测值，不绘制价格走势。
const CandidateDetailDrawer: React.FC<CandidateDetailDrawerProps> = ({ open, detail, loading, error, onClose }) => {
  if (!open) return null;
  // rows 是评分拆解展示顺序。
  const rows: BreakdownRow[] = detail ? [
    { label: '价差', value: detail.candidate.breakdown.priceGap },
    { label: '热度增速（待接入）', value: detail.candidate.breakdown.velocity },
    { label: '上架新鲜度（待接入）', value: detail.candidate.breakdown.freshness },
    { label: '卖家质量', value: detail.candidate.breakdown.sellerQuality },
    { label: '内容完整度', value: detail.candidate.breakdown.contentQuality },
    { label: '供给拥挤惩罚', value: -detail.candidate.breakdown.crowdingPenalty },
    { label: '风险惩罚', value: -detail.candidate.breakdown.riskPenalty },
  ] : [];
  return (
    <div className="fixed inset-0 z-40 flex justify-end bg-slate-900/30" role="presentation" onClick={onClose}>
      <aside
        role="dialog"
        aria-modal="true"
        aria-label="候选详情"
        className="h-full w-full max-w-xl overflow-y-auto bg-white p-6 shadow-2xl"
        onClick={/* 阻止点击面板时关闭抽屉 */ event => event.stopPropagation()}
      >
        <div className="flex items-start justify-between gap-3">
          <div>
            <h3 className="text-xl font-black text-slate-900">候选详情</h3>
            <p className="mt-1 text-xs text-slate-500">热度是代理指标，不等于成交；授权与侵权风险需自行核实。</p>
          </div>
          <button type="button" aria-label="关闭详情" onClick={onClose} className="rounded-xl bg-slate-100 p-2 text-slate-600 hover:bg-slate-200">
            <X className="h-4 w-4" />
          </button>
        </div>

        {loading && <p className="mt-6 text-sm text-slate-500">加载中…</p>}
        {error && <p className="mt-6 rounded-2xl bg-danger-50 px-4 py-3 text-sm text-danger-700">{error}</p>}

        {detail && (
          <div className="mt-6 space-y-6">
            <section>
              <h4 className="text-sm font-bold text-slate-900">{detail.candidate.title || '未命名商品'}</h4>
              <p className="mt-1 font-mono text-xs text-slate-400">
                {detail.candidate.itemId}
                {' · '}
                <a
                  className="text-brand-600 underline"
                  href={`https://www.goofish.com/item?id=${detail.candidate.itemId}`}
                  target="_blank"
                  rel="noreferrer"
                >
                  原文链接
                </a>
              </p>
              <div className="mt-3 grid grid-cols-2 gap-3 text-sm">
                <p className="rounded-2xl bg-slate-50 px-3 py-2">标价 <span className="font-mono font-bold">{formatMarketCents(detail.candidate.priceCents)}</span></p>
                <p className="rounded-2xl bg-slate-50 px-3 py-2">
                  市场价 <span className="font-mono font-bold">{isSampleInsufficient(detail.candidate) ? '样本不足' : formatMarketCents(detail.candidate.marketMedianCents)}</span>
                </p>
                <p className="rounded-2xl bg-slate-50 px-3 py-2">预估毛利 <span className="font-mono font-bold">{isSampleInsufficient(detail.candidate) ? '样本不足' : formatMarketCents(detail.candidate.estMarginCents)}</span></p>
                <p className="rounded-2xl bg-slate-50 px-3 py-2">预估 ROI <span className="font-mono font-bold">{isSampleInsufficient(detail.candidate) ? '样本不足' : formatMarketBp(detail.candidate.estRoiBp)}</span></p>
              </div>
              <p className="mt-2 text-xs text-slate-400">利润为估算，不含人工时间与侵权风险。</p>
            </section>

            <section>
              <h4 className="text-sm font-bold text-slate-900">评分拆解（总分 {detail.candidate.score}）</h4>
              <div className="mt-2 divide-y divide-slate-100 rounded-2xl border border-slate-200">
                {rows.map(/* 单个评分维度 */ row => (
                  <div key={row.label} className="flex items-center justify-between px-4 py-2 text-sm">
                    <span className="text-slate-600">{row.label}</span>
                    <span className={`font-mono font-bold ${row.value < 0 ? 'text-danger-600' : 'text-slate-900'}`}>{row.value}</span>
                  </div>
                ))}
              </div>
            </section>

            <section>
              <h4 className="text-sm font-bold text-slate-900">同簇对比（{detail.peers.length} 条）</h4>
              {detail.peers.length === 0 ? (
                <p className="mt-2 text-sm text-slate-500">暂无同款候选；样本不足时市场价参考不可用。</p>
              ) : (
                <div className="mt-2 divide-y divide-slate-100 rounded-2xl border border-slate-200">
                  {detail.peers.map(/* 单条同簇候选 */ peer => (
                    <div key={peer.id} className="flex items-center justify-between gap-3 px-4 py-2 text-sm">
                      <span className="min-w-0 truncate text-slate-700">{peer.title || peer.itemId}</span>
                      <span className="shrink-0 font-mono text-slate-900">{formatMarketCents(peer.priceCents)}</span>
                      <span className="shrink-0 text-xs text-slate-500">分 {peer.score}</span>
                    </div>
                  ))}
                </div>
              )}
            </section>

            <section>
              <h4 className="text-sm font-bold text-slate-900">风险标记</h4>
              {detail.candidate.riskFlags.length === 0 ? (
                <p className="mt-2 text-sm text-slate-500">未识别到文本类风险，仍需人工核实授权。</p>
              ) : (
                <div className="mt-2 flex flex-wrap gap-2">
                  {detail.candidate.riskFlags.map(/* 单个风险标记 */ flag => (
                    <span key={flag} className="rounded-full bg-danger-100 px-3 py-1 text-xs font-bold text-danger-700">
                      {MARKET_RISK_LABELS[flag] ?? flag}
                    </span>
                  ))}
                </div>
              )}
            </section>

            <section className="rounded-2xl bg-slate-50 px-4 py-3 text-xs text-slate-500">
              价格走势：M1 只保存商品快照，暂未提供时间序列接口；想要数与上架时间待接入。
            </section>
          </div>
        )}
      </aside>
    </div>
  );
};

export default CandidateDetailDrawer;
