import { Save, X } from 'lucide-react';
import React, { useEffect, useState } from 'react';
import type { MarketSettings, MarketSettingsDraft } from '../models';

// MarketSettingsDrawerProps 描述市场设置抽屉所需的状态与动作。
interface MarketSettingsDrawerProps {
  // open 表示抽屉是否可见。
  open: boolean;
  // settings 是当前设置；null 表示尚未加载。
  settings: MarketSettings | null;
  // loading 表示设置是否正在读取。
  loading: boolean;
  // saving 表示设置是否正在保存。
  saving: boolean;
  // loadError 是设置读取失败原因。
  loadError: string;
  // saveError 是设置保存失败原因。
  saveError: string;
  // onSave 保存设置草稿。
  onSave: (draft: MarketSettingsDraft) => void;
  // onClose 关闭抽屉。
  onClose: () => void;
}

// emptyDraft 返回与后端默认值一致的空草稿。
const emptyDraft = (): MarketSettingsDraft => ({
  sourceCookieId: '', enabled: true, dailyRequestBudget: 200, digestTime: '09:00',
  feeRateBp: 160, refundRateBp: 500, bargainRateBp: 800, targetDiscountBp: 9500,
});

// toDraft 把只读设置转换为表单草稿。
const toDraft = (settings: MarketSettings): MarketSettingsDraft => ({
  sourceCookieId: settings.sourceCookieId,
  enabled: settings.enabled,
  dailyRequestBudget: settings.dailyRequestBudget,
  digestTime: settings.digestTime,
  feeRateBp: settings.feeRateBp,
  refundRateBp: settings.refundRateBp,
  bargainRateBp: settings.bargainRateBp,
  targetDiscountBp: settings.targetDiscountBp,
});

// PercentText 是四个费率输入框的百分比原文；保留中间态才能正常输入小数。
interface PercentText {
  // fee 是平台服务费率原文。
  fee: string;
  // refund 是退款缓冲率原文。
  refund: string;
  // bargain 是议价缓冲率原文。
  bargain: string;
  // discount 是转售折扣率原文。
  discount: string;
}

// percentToBp 把百分比输入转换为基点；非法输入按 0 处理。
const percentToBp = (value: string): number => Math.round((Number.parseFloat(value) || 0) * 100);

// bpToPercent 把基点转换为百分比输入文本。
const bpToPercent = (bp: number): string => (bp / 100).toString();

// textFromDraft 由草稿生成四个输入框原文。
const textFromDraft = (draft: MarketSettingsDraft): PercentText => ({
  fee: bpToPercent(draft.feeRateBp),
  refund: bpToPercent(draft.refundRateBp),
  bargain: bpToPercent(draft.bargainRateBp),
  discount: bpToPercent(draft.targetDiscountBp),
});

// validateDraft 校验表单必填项、摘要时间与费率区间，返回中文错误。
const validateDraft = (draft: MarketSettingsDraft): string => {
  if (draft.dailyRequestBudget < 1 || draft.dailyRequestBudget > 2000) return '日请求预算必须在 1 到 2000 之间。';
  if (!/^([01]\d|2[0-3]):[0-5]\d$/.test(draft.digestTime)) return '摘要时间必须为 HH:mm 格式。';
  if (draft.feeRateBp < 0 || draft.feeRateBp > 3000) return '平台服务费率必须在 0% 到 30% 之间。';
  if (draft.refundRateBp < 0 || draft.refundRateBp > 5000) return '退款缓冲率必须在 0% 到 50% 之间。';
  if (draft.bargainRateBp < 0 || draft.bargainRateBp > 5000) return '议价缓冲率必须在 0% 到 50% 之间。';
  if (draft.targetDiscountBp < 5000 || draft.targetDiscountBp > 10000) return '转售折扣率必须在 50% 到 100% 之间。';
  return '';
};

// PercentFieldProps 描述百分比输入框的受控值。
interface PercentFieldProps {
  // label 是字段中文名。
  label: string;
  // value 是百分比原文。
  value: string;
  // onChange 接收新的百分比原文。
  onChange: (text: string) => void;
}

// PercentField 渲染单个百分比输入框。
const PercentField: React.FC<PercentFieldProps> = ({ label, value, onChange }) => (
  <label className="block text-sm text-slate-600">{label}（%）
    <input
      aria-label={label}
      type="number"
      step="0.01"
      className="mt-1 w-full rounded-xl border border-slate-200 px-3 py-2"
      value={value}
      onChange={/* 处理百分比原文变更 */ event => onChange(event.target.value)}
    />
  </label>
);

// MarketSettingsDrawer 渲染采集账号、预算与利润测算参数的设置表单。
const MarketSettingsDrawer: React.FC<MarketSettingsDrawerProps> = ({
  open, settings, loading, saving, loadError, saveError, onSave, onClose,
}) => {
  // draft 是表单草稿，与服务端设置分离。
  const [draft, setDraft] = useState<MarketSettingsDraft>(emptyDraft());
  // percent 是费率输入框原文，避免把基点在每次按键时回写导致小数无法输入。
  const [percent, setPercent] = useState<PercentText>(() => textFromDraft(emptyDraft()));
  // formError 是本地校验错误。
  const [formError, setFormError] = useState('');
  useEffect(/* 设置加载完成后同步表单草稿与费率原文。 */ () => {
    if (!settings) return;
    // next 是由服务端设置生成的草稿。
    const next = toDraft(settings);
    setDraft(next);
    setPercent(textFromDraft(next));
  }, [settings]);
  if (!open) return null;
  // canSave 表示设置已成功读取且未处于保存中；读取失败时禁止用空草稿覆盖服务端配置。
  const canSave = Boolean(settings) && !loadError && !saving;
  // submit 校验后提交草稿。
  const submit = () => {
    // invalid 是本地校验错误。
    const invalid = validateDraft(draft);
    setFormError(invalid);
    if (!invalid) onSave(draft);
  };
  return (
    <div className="fixed inset-0 z-40 flex justify-end bg-slate-900/30" role="presentation" onClick={onClose}>
      <aside
        role="dialog"
        aria-modal="true"
        aria-label="市场设置"
        className="h-full w-full max-w-lg overflow-y-auto bg-white p-6 shadow-2xl"
        onClick={/* 阻止点击面板时关闭抽屉 */ event => event.stopPropagation()}
      >
        <div className="flex items-start justify-between gap-3">
          <div>
            <h3 className="text-xl font-black text-slate-900">市场设置</h3>
            <p className="mt-1 text-xs text-slate-500">采集账号必须显式绑定且归属当前用户；平台凭证不会在此展示。</p>
          </div>
          <button type="button" aria-label="关闭市场设置" onClick={onClose} className="rounded-xl bg-slate-100 p-2 text-slate-600 hover:bg-slate-200">
            <X className="h-4 w-4" />
          </button>
        </div>

        {loading ? <p className="mt-6 text-sm text-slate-500">加载中…</p> : (
          <div className="mt-6 space-y-4">
            {loadError && <p className="rounded-2xl bg-danger-50 px-4 py-3 text-sm text-danger-700">{loadError}，请关闭后重试读取。</p>}
            <label className="block text-sm text-slate-600">采集账号标识
              <input
                aria-label="采集账号标识"
                className="mt-1 w-full rounded-xl border border-slate-200 px-3 py-2 font-mono text-sm"
                value={draft.sourceCookieId}
                onChange={/* 处理采集账号变更 */ event => setDraft({ ...draft, sourceCookieId: event.target.value.trim() })}
              />
              <span className="mt-1 block text-xs text-slate-400">留空表示沿用当前已绑定账号。</span>
            </label>
            <label className="block text-sm text-slate-600">采集开关
              <select
                aria-label="采集开关"
                className="mt-1 w-full rounded-xl border border-slate-200 px-3 py-2"
                value={draft.enabled ? 'yes' : 'no'}
                onChange={/* 处理采集开关变更 */ event => setDraft({ ...draft, enabled: event.target.value === 'yes' })}
              >
                <option value="yes">启用</option>
                <option value="no">停用</option>
              </select>
            </label>
            <label className="block text-sm text-slate-600">日请求预算（次）
              <input
                aria-label="日请求预算"
                type="number"
                min={1}
                max={2000}
                className="mt-1 w-full rounded-xl border border-slate-200 px-3 py-2"
                value={draft.dailyRequestBudget}
                onChange={/* 处理日预算变更 */ event => setDraft({ ...draft, dailyRequestBudget: Number(event.target.value) || 0 })}
              />
            </label>
            <label className="block text-sm text-slate-600">摘要时间（HH:mm）
              <input
                aria-label="摘要时间"
                className="mt-1 w-full rounded-xl border border-slate-200 px-3 py-2 font-mono text-sm"
                value={draft.digestTime}
                onChange={/* 处理摘要时间变更 */ event => setDraft({ ...draft, digestTime: event.target.value })}
              />
            </label>
            <div className="grid grid-cols-2 gap-3">
              <PercentField label="平台服务费率" value={percent.fee} onChange={/* 处理服务费率原文 */ text => {
                setPercent({ ...percent, fee: text });
                setDraft({ ...draft, feeRateBp: percentToBp(text) });
              }} />
              <PercentField label="退款缓冲率" value={percent.refund} onChange={/* 处理退款缓冲率原文 */ text => {
                setPercent({ ...percent, refund: text });
                setDraft({ ...draft, refundRateBp: percentToBp(text) });
              }} />
              <PercentField label="议价缓冲率" value={percent.bargain} onChange={/* 处理议价缓冲率原文 */ text => {
                setPercent({ ...percent, bargain: text });
                setDraft({ ...draft, bargainRateBp: percentToBp(text) });
              }} />
              <PercentField label="转售折扣率" value={percent.discount} onChange={/* 处理转售折扣率原文 */ text => {
                setPercent({ ...percent, discount: text });
                setDraft({ ...draft, targetDiscountBp: percentToBp(text) });
              }} />
            </div>
            {(formError || saveError) && <p className="rounded-2xl bg-danger-50 px-4 py-3 text-sm text-danger-700">{formError || saveError}</p>}
            {settings && (
              <p className="text-xs text-slate-400">
                今日已用 {settings.dailyRequestCount} / {settings.dailyRequestBudget} 次
                {settings.blockedReason ? `；熔断：${settings.blockedReason}` : ''}
              </p>
            )}
            <div className="flex items-center justify-end gap-3 pt-2">
              <button type="button" onClick={onClose} className="rounded-xl bg-slate-100 px-4 py-2.5 text-sm font-bold text-slate-700 hover:bg-slate-200">取消</button>
              <button type="button" disabled={!canSave} onClick={submit} className="flex items-center gap-2 rounded-xl bg-slate-900 px-4 py-2.5 text-sm font-bold text-white hover:bg-slate-800 disabled:opacity-50">
                <Save className="h-4 w-4" />
                {saving ? '保存中…' : '保存设置'}
              </button>
            </div>
          </div>
        )}
      </aside>
    </div>
  );
};

export default MarketSettingsDrawer;
