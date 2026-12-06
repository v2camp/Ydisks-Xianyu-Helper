import { AlertTriangle,Check,Loader2,X } from 'lucide-react';
import React from 'react';

import type { OpsPendingActionView } from '../models';

/** PendingActionCardProps 是待确认动作卡片的输入契约。 */
export interface PendingActionCardProps {
  /** action 是服务端下发的动作状态视图。 */
  action: OpsPendingActionView;
  /** onConfirm 在管理员确认执行时回调动作主键。 */
  onConfirm: (actionId: number) => void;
  /** onCancel 在管理员取消动作时回调动作主键。 */
  onCancel: (actionId: number) => void;
  /** now 是过期判断基准毫秒；缺省取当前时间，测试可注入固定值。 */
  now?: number;
}

/** ACTION_STATUS_LABELS 把动作状态映射为界面文案；未知状态回退原文。 */
const ACTION_STATUS_LABELS: Record<string, string> = {
  pending: '待确认',
  confirmed: '已确认',
  cancelled: '已取消',
  expired: '已过期',
  succeeded: '已执行',
  failed: '执行失败',
};

/** statusLabel 返回动作状态的中文展示文案。 */
const statusLabel = (status: string): string => ACTION_STATUS_LABELS[status] ?? status;

/** riskTone 按风险等级返回徽标配色；未知等级使用中性灰。 */
const riskTone = (risk: string): string => {
  if (risk === 'high' || risk === 'critical') return 'bg-danger-100 text-danger-700';
  if (risk === 'medium') return 'bg-warning-100 text-warning-800';
  return 'bg-slate-200 text-slate-700';
};

/** PendingActionCard 展示工具名、参数摘要、风险与结果，并只在 pending 且未过期时允许操作。 */
export const PendingActionCard: React.FC<PendingActionCardProps> = ({ action, onConfirm, onCancel, now = Date.now() }) => {
  // expired 表示动作已超过过期时间；expiresAt 为 0 时视为无过期限制。
  const expired = action.expiresAt > 0 && action.expiresAt <= now;
  // actionable 表示动作仍处于待确认且未过期，可以确认或取消。
  const actionable = action.status === 'pending' && !expired;

  return (
    <div className="rounded-xl border border-warning-200 bg-warning-50 p-4" data-testid="pending-action-card">
      <div className="flex items-start justify-between gap-3">
        <div className="flex items-start gap-2">
          <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0 text-warning-600" />
          <div>
            <div className="text-sm font-bold text-slate-900">{action.toolName || '未命名工具'}</div>
            <div className="mt-1 whitespace-pre-wrap break-words text-xs leading-5 text-slate-600">{action.summary || '无参数摘要'}</div>
          </div>
        </div>
        <div className="flex shrink-0 flex-col items-end gap-1">
          <span className={`rounded-full px-2 py-0.5 text-[10px] font-bold ${riskTone(action.risk)}`}>风险 · {action.risk || '未知'}</span>
          <span className="rounded-full bg-white px-2 py-0.5 text-[10px] font-bold text-slate-600">{expired && action.status === 'pending' ? '已过期' : statusLabel(action.status)}</span>
        </div>
      </div>

      {action.resultSummary ? (
        <p className="mt-3 rounded-lg bg-white/70 px-3 py-2 text-xs leading-5 text-slate-600">{action.resultSummary}</p>
      ) : null}

      <div className="mt-3 flex items-center gap-2">
        <button
          type="button"
          onClick={/* 点击确认执行该动作并把主键交给页面。 */ () => onConfirm(action.id)}
          disabled={!actionable}
          className="inline-flex items-center gap-1 rounded-lg bg-success-600 px-3 py-1.5 text-xs font-bold text-white hover:bg-success-700 disabled:cursor-not-allowed disabled:bg-slate-300"
        >
          <Check className="h-3 w-3" />
          确认执行
        </button>
        <button
          type="button"
          onClick={/* 点击取消该动作并把主键交给页面。 */ () => onCancel(action.id)}
          disabled={!actionable}
          className="inline-flex items-center gap-1 rounded-lg bg-white px-3 py-1.5 text-xs font-bold text-slate-600 ring-1 ring-slate-200 hover:bg-slate-50 disabled:cursor-not-allowed disabled:text-slate-300"
        >
          <X className="h-3 w-3" />
          取消
        </button>
        {!actionable && !expired ? <span className="ml-auto inline-flex items-center gap-1 text-[10px] text-slate-400"><Loader2 className="h-3 w-3" />状态已结束</span> : null}
      </div>
    </div>
  );
};

export default PendingActionCard;
