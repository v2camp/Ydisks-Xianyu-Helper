import { Eye, EyeOff, Star } from 'lucide-react';
import React from 'react';
import { STATUS_TONE_STYLES, type StatusTone } from '../../../../shared/ui/tokens';
import {
  MARKET_CANDIDATE_STATUS_LABELS, MARKET_RISK_LABELS, formatMarketBp, formatMarketCents,
  isSampleInsufficient, type MarketCandidate, type MarketCandidateStatus,
} from '../models';

// CandidateTableProps 描述候选表格所需的只读数据与人工动作。
interface CandidateTableProps {
  // candidates 是当前页候选。
  candidates: MarketCandidate[];
  // onOpen 打开候选详情抽屉。
  onOpen: (candidate: MarketCandidate) => void;
  // onUpdateStatus 更新候选人工状态。
  onUpdateStatus: (candidate: MarketCandidate, status: MarketCandidateStatus) => void;
}

// statusToneOf 把人工状态映射为语义色档位。
const statusToneOf = (status: MarketCandidateStatus): StatusTone => {
  switch (status) {
    case 'starred': return 'info';
    case 'purchased': return 'ready';
    case 'ignored': return 'neutral';
    default: return 'warning';
  }
};

// CandidateTable 渲染候选清单：价格对比、机会分、利润测算与风险标记。
const CandidateTable: React.FC<CandidateTableProps> = ({ candidates, onOpen, onUpdateStatus }) => {
  if (candidates.length === 0) {
    return <p className="rounded-2xl bg-slate-50 px-4 py-6 text-sm text-slate-500">还没有候选。先导入竞品链接，系统会补详情并重算评分。</p>;
  }
  return (
    <div className="overflow-x-auto rounded-3xl border border-slate-200 bg-white">
      <table className="min-w-full divide-y divide-slate-100 text-sm">
        <thead>
          <tr className="text-left text-xs font-bold uppercase tracking-wide text-slate-400">
            <th className="px-4 py-3">商品</th>
            <th className="px-4 py-3">标价 / 市场价</th>
            <th className="px-4 py-3">机会分</th>
            <th className="px-4 py-3">预估毛利 / ROI</th>
            <th className="px-4 py-3">风险</th>
            <th className="px-4 py-3">状态</th>
            <th className="px-4 py-3">操作</th>
          </tr>
        </thead>
        <tbody className="divide-y divide-slate-100">
          {candidates.map(/* 单条候选行 */ candidate => (
            <tr key={candidate.id} className="align-top">
              <td className="max-w-[22rem] px-4 py-4">
                <p className="font-bold text-slate-900 line-clamp-2">{candidate.title || '未命名商品'}</p>
                <p className="mt-1 font-mono text-xs text-slate-400">{candidate.itemId}</p>
                {candidate.note && <p className="mt-1 text-xs text-warning-700">{candidate.note}</p>}
              </td>
              <td className="px-4 py-4">
                <p className="font-mono text-slate-900">{formatMarketCents(candidate.priceCents)}</p>
                <p className="mt-1 text-xs text-slate-500">
                  {isSampleInsufficient(candidate) ? '样本不足' : `市场 ${formatMarketCents(candidate.marketMedianCents)}`}
                </p>
              </td>
              <td className="px-4 py-4">
                <p className="text-lg font-black text-slate-900">{candidate.score}</p>
              </td>
              <td className="px-4 py-4">
                {isSampleInsufficient(candidate) ? (
                  <p className="text-xs text-slate-500">样本不足</p>
                ) : (
                  <>
                    <p className="font-mono text-slate-900">{formatMarketCents(candidate.estMarginCents)}</p>
                    <p className="mt-1 text-xs text-slate-500">ROI {formatMarketBp(candidate.estRoiBp)}</p>
                  </>
                )}
              </td>
              <td className="px-4 py-4">
                {candidate.riskFlags.length === 0 ? (
                  <span className="text-xs text-slate-400">无标记</span>
                ) : (
                  <div className="flex max-w-[12rem] flex-wrap gap-1">
                    {candidate.riskFlags.map(/* 单条风险标记 */ flag => (
                      <span key={flag} className="rounded-full bg-danger-100 px-2 py-0.5 text-xs font-bold text-danger-700">
                        {MARKET_RISK_LABELS[flag] ?? flag}
                      </span>
                    ))}
                  </div>
                )}
              </td>
              <td className="px-4 py-4">
                <span className={`rounded-full px-2.5 py-1 text-xs font-bold ${STATUS_TONE_STYLES[statusToneOf(candidate.status)]}`}>
                  {MARKET_CANDIDATE_STATUS_LABELS[candidate.status]}
                </span>
              </td>
              <td className="px-4 py-4">
                <div className="flex flex-wrap items-center gap-2">
                  <button type="button" onClick={/* 打开详情 */ () => onOpen(candidate)} className="rounded-xl bg-slate-100 px-3 py-1.5 text-xs font-bold text-slate-700 hover:bg-slate-200">
                    <Eye className="mr-1 inline h-3.5 w-3.5" />详情
                  </button>
                  <button type="button" onClick={/* 标记关注 */ () => onUpdateStatus(candidate, 'starred')} className="rounded-xl bg-brand-50 px-3 py-1.5 text-xs font-bold text-brand-700 hover:bg-brand-100">
                    <Star className="mr-1 inline h-3.5 w-3.5" />关注
                  </button>
                  <button type="button" onClick={/* 标记忽略 */ () => onUpdateStatus(candidate, 'ignored')} className="rounded-xl bg-slate-50 px-3 py-1.5 text-xs font-bold text-slate-500 hover:bg-slate-100">
                    <EyeOff className="mr-1 inline h-3.5 w-3.5" />忽略
                  </button>
                </div>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
};

export default CandidateTable;
