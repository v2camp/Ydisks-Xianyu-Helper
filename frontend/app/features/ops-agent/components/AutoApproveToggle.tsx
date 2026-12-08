import { ShieldAlert, ShieldCheck } from 'lucide-react';
import React, { useState } from 'react';

/** AutoApproveToggleProps 是免授权开关的输入契约。 */
export interface AutoApproveToggleProps {
  /** enabled 表示免授权当前是否开启。 */
  enabled: boolean;
  /** saving 表示保存请求是否进行中。 */
  saving?: boolean;
  /** onChange 请求切换免授权状态；开启前组件会先要求二次确认。 */
  onChange: (enabled: boolean) => void;
}

/** AutoApproveToggle 在侧栏底部渲染免授权开关、开启前的内联二次确认与开启后的红色提示。 */
export const AutoApproveToggle: React.FC<AutoApproveToggleProps> = ({ enabled, saving = false, onChange }) => {
  // confirming 表示用户已点击开启但尚未完成二次确认。
  const [confirming, setConfirming] = useState(false);

  /** handleToggle 在已开启时直接关闭，未开启时先进入二次确认而不是立即开启。 */
  const handleToggle = (): void => {
    if (saving) return;
    if (enabled) {
      setConfirming(false);
      onChange(false);
      return;
    }
    setConfirming(true);
  };

  /** handleConfirm 完成二次确认后提交开启请求。 */
  const handleConfirm = (): void => {
    setConfirming(false);
    onChange(true);
  };

  return (
    <div className="border-t border-slate-200 px-3 py-2.5" data-testid="auto-approve-toggle">
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-1.5">
          {enabled
            ? <ShieldAlert className="h-3.5 w-3.5 shrink-0 text-danger-600" />
            : <ShieldCheck className="h-3.5 w-3.5 shrink-0 text-slate-400" />}
          <div>
            <p className={`text-[11px] font-bold ${enabled ? 'text-danger-700' : 'text-slate-700'}`}>免授权执行</p>
            <p className="text-[10px] leading-4 text-slate-400">开启后风险动作跳过确认</p>
          </div>
        </div>
        <button
          type="button"
          role="switch"
          aria-checked={enabled}
          aria-label="免授权执行"
          onClick={/* 点击切换开关；开启方向会先进入二次确认。 */ handleToggle}
          disabled={saving}
          className={`flex h-5 w-9 shrink-0 items-center rounded-full p-0.5 transition-colors ${enabled ? 'justify-end bg-danger-600' : 'justify-start bg-slate-300'} disabled:opacity-50`}
        >
          <span className="h-4 w-4 rounded-full bg-white shadow-sm" />
        </button>
      </div>

      {confirming && !enabled ? (
        <div className="mt-2 rounded-lg border border-danger-100 bg-danger-50 p-2.5" data-testid="auto-approve-confirm">
          <p className="text-[11px] leading-4 text-danger-700">开启后所有风险动作将直接执行，不再逐条确认。</p>
          <div className="mt-2 flex items-center justify-end gap-2">
            <button
              type="button"
              onClick={/* 取消本次开启意图并收起确认行。 */ () => setConfirming(false)}
              className="rounded-md bg-white px-2 py-1 text-[11px] font-bold text-slate-600 ring-1 ring-slate-200"
            >
              取消
            </button>
            <button
              type="button"
              onClick={/* 确认开启免授权并提交保存。 */ handleConfirm}
              disabled={saving}
              className="rounded-md bg-danger-600 px-2 py-1 text-[11px] font-bold text-white disabled:opacity-50"
            >
              确认开启
            </button>
          </div>
        </div>
      ) : null}

      {enabled ? (
        <p className="mt-1.5 rounded bg-danger-50 px-2 py-1 text-[10px] font-semibold leading-4 text-danger-600" role="alert">
          免授权已开启：所有风险动作将直接执行并写入审计
        </p>
      ) : null}
    </div>
  );
};

export default AutoApproveToggle;
