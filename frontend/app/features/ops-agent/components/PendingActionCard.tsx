import { AlertTriangle, Check, Loader2, X } from 'lucide-react';
import React from 'react';
import type { OpsPendingActionView } from '../models';
import { expiryLabel } from '../state';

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

/** cardTone 按风险等级返回卡片描边与图标底色，让高风险动作在消息流中一眼可辨。 */
const cardTone = (risk: string): string => {
  if (risk === 'high' || risk === 'critical') return 'border-danger-200';
  if (risk === 'medium') return 'border-warning-200';
  return 'border-slate-200';
};

/** statusTone 按动作状态返回状态徽标配色；未结束状态保持中性。 */
const statusTone = (status: string, expired: boolean): string => {
  if (status === 'pending' && expired) return 'bg-slate-200 text-slate-600';
  if (status === 'succeeded') return 'bg-success-100 text-success-700';
  if (status === 'failed') return 'bg-danger-100 text-danger-700';
  if (status === 'pending') return 'bg-white text-slate-600 ring-1 ring-slate-200';
  return 'bg-slate-200 text-slate-600';
};

/** PendingActionCard 展示工具名、参数摘要、风险与结果，并只在 pending 且未过期时允许操作。 */
export const PendingActionCard: React.FC<PendingActionCardProps> = ({ action, onConfirm, onCancel, now = Date.now() }) => {
  // ticking 表示该动作仍会过期，需要每秒刷新剩余时间。
  const ticking = action.status === 'pending' && action.expiresAt > 0;
  // current 是过期判断基准时间；ticking 时由定时器推进。
  const [current, setCurrent] = React.useState(now);

  React.useEffect(/* 待确认动作每秒推进基准时间，让剩余有效期可见。 */ () => {
    if (!ticking) return undefined;
    // timer 是每秒推进基准时间的定时器。
    const timer = setInterval(/* 推进回调把基准时间更新到当前时刻。 */ () => setCurrent(Date.now()), 1000);
    return /* 清理回调在动作结束或卸载时停止定时器。 */ () => clearInterval(timer);
  }, [ticking, action.expiresAt]);

  // expired 表示动作已超过过期时间；expiresAt 为 0 时视为无过期限制。
  const expired = action.expiresAt > 0 && action.expiresAt <= current;
  // actionable 表示动作仍处于待确认且未过期，可以确认或取消。
  const actionable = action.status === 'pending' && !expired;
  // expiry 是剩余有效期文案；无过期限制时为空串。
  const expiry = expiryLabel(action.expiresAt, current);

  return (
    <div className={`rounded-xl border bg-white p-4 shadow-sm ${cardTone(action.risk)}`} data-testid="pending-action-card">
      <div className="flex flex-wrap items-center gap-2">
        <span className="flex h-6 w-6 shrink-0 items-center justify-center rounded-lg bg-warning-100 text-warning-700">
          <AlertTriangle className="h-3.5 w-3.5" />
        </span>
        <span className="font-mono text-xs font-bold text-slate-900">{action.toolName || '未命名工具'}</span>
        <span className="rounded bg-slate-100 px-1.5 py-0.5 text-[10px] font-bold text-slate-500">#{action.id}</span>
        <span className={`rounded-full px-2 py-0.5 text-[10px] font-bold ${riskTone(action.risk)}`}>风险 · {action.risk || '未知'}</span>
        <span className={`rounded-full px-2 py-0.5 text-[10px] font-bold ${statusTone(action.status, expired)}`}>
          {expired && action.status === 'pending' ? '已过期' : statusLabel(action.status)}
        </span>
        {expiry && actionable ? <span className="ml-auto text-[10px] font-semibold text-warning-700">{expiry}</span> : null}
      </div>

      <p className="mt-2 whitespace-pre-wrap break-words text-xs leading-5 text-slate-600">{action.summary || '无参数摘要'}</p>

      {action.resultSummary ? (
        <p className="mt-2 rounded-lg bg-slate-50 px-3 py-2 text-xs leading-5 text-slate-600">{action.resultSummary}</p>
      ) : null}

      <div className="mt-3 flex items-center gap-2">
        <button
          type="button"
          onClick={/* 点击确认执行该动作并把主键交给页面。 */ () => onConfirm(action.id)}
          disabled={!actionable}
          className="inline-flex items-center gap-1 rounded-lg bg-success-600 px-3 py-1.5 text-xs font-bold text-white transition-colors hover:bg-success-700 disabled:cursor-not-allowed disabled:bg-slate-300"
        >
          <Check className="h-3 w-3" />
          确认执行
        </button>
        <button
          type="button"
          onClick={/* 点击取消该动作并把主键交给页面。 */ () => onCancel(action.id)}
          disabled={!actionable}
          className="inline-flex items-center gap-1 rounded-lg bg-white px-3 py-1.5 text-xs font-bold text-slate-600 ring-1 ring-slate-200 transition-colors hover:bg-slate-50 disabled:cursor-not-allowed disabled:text-slate-300"
        >
          <X className="h-3 w-3" />
          取消
        </button>
        {!actionable ? (
          <span className="ml-auto inline-flex items-center gap-1 text-[10px] text-slate-400">
            <Loader2 className="h-3 w-3" />
            不可操作
          </span>
        ) : null}
      </div>
    </div>
  );
};

export default PendingActionCard;
