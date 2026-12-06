import { ShieldAlert,ShieldCheck } from 'lucide-react';
import React,{ useState } from 'react';

/** AutoApproveToggleProps 是免授权开关的输入契约。 */
export interface AutoApproveToggleProps {
  /** enabled 表示免授权当前是否开启。 */
  enabled: boolean;
  /** saving 表示保存请求是否进行中。 */
  saving?: boolean;
  /** onChange 请求切换免授权状态；开启前组件会先要求二次确认。 */
  onChange: (enabled: boolean) => void;
}

/** AutoApproveToggle 渲染免授权开关、开启前的内联二次确认与开启后的红色常驻提示。 */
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
    <div className="flex flex-col items-end gap-1" data-testid="auto-approve-toggle">
      <button
        type="button"
        role="switch"
        aria-checked={enabled}
        aria-label="免授权执行"
        onClick={/* 点击切换开关；开启方向会先进入二次确认。 */ handleToggle}
        disabled={saving}
        className={`inline-flex items-center gap-1.5 rounded-full px-3 py-1.5 text-xs font-bold transition-colors ${enabled ? 'bg-danger-600 text-white' : 'bg-slate-200 text-slate-600 hover:bg-slate-300'} disabled:opacity-50`}
      >
        {enabled ? <ShieldAlert className="h-3.5 w-3.5" /> : <ShieldCheck className="h-3.5 w-3.5" />}
        免授权执行
      </button>

      {enabled ? (
        <p className="max-w-[22rem] text-right text-[10px] font-semibold leading-4 text-danger-600" role="alert">免授权已开启：所有风险动作将直接执行并写入审计</p>
      ) : null}

      {confirming && !enabled ? (
        <div className="mt-1 w-64 rounded-xl border border-danger-100 bg-danger-50 p-3 text-left" data-testid="auto-approve-confirm">
          <p className="text-xs leading-5 text-danger-700">开启后所有风险动作将直接执行，不再逐条确认。</p>
          <div className="mt-2 flex items-center justify-end gap-2">
            <button
              type="button"
              onClick={/* 取消本次开启意图并收起确认行。 */ () => setConfirming(false)}
              className="rounded-lg bg-white px-2.5 py-1 text-xs font-bold text-slate-600 ring-1 ring-slate-200"
            >
              取消
            </button>
            <button
              type="button"
              onClick={/* 确认开启免授权并提交保存。 */ handleConfirm}
              disabled={saving}
              className="rounded-lg bg-danger-600 px-2.5 py-1 text-xs font-bold text-white disabled:opacity-50"
            >
              确认开启
            </button>
          </div>
        </div>
      ) : null}
    </div>
  );
};

export default AutoApproveToggle;
