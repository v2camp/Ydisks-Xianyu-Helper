import { Bot,RefreshCw } from 'lucide-react';
import React,{ useCallback,useEffect,useState } from 'react';
import { getChatAIDiagnosis,setChatAIControl } from '../api';
import type { AIDiagnosis,AIDiagnosisRecord } from '../models';
import { aiDiagnosisHeadline,isAIPaused,isChatAbortError } from '../state';

/** AIDiagnosisPanelProps 描述诊断页所需的最小会话上下文。 */
export interface AIDiagnosisPanelProps {
  /** accountID 是会话所属账号标识。 */
  accountID: string;
  /** chatID 是当前会话标识。 */
  chatID: string;
  /** aiPausedUntil 是当前会话的暂停截止时间，来自会话摘要。 */
  aiPausedUntil?: number;
  /** onPauseChanged 在暂停状态写入成功后通知外层刷新会话摘要。 */
  onPauseChanged: (until: number) => void;
}

/** recordLine 把一条归因记录渲染成「原因码 + 预览」的单行文本。 */
const recordLine = (record: AIDiagnosisRecord): string => {
  if (record.kind === 'decision') {
    return `${record.reason || 'unknown'} · ${record.message_preview}`;
  }
  // parts 收集生成记录的可解释维度，空字段不展示。
  const parts = [record.answer_source, record.grounding_source, record.guarded ? `守卫改写：${record.guard_reason}` : ''].filter(Boolean);
  return `${parts.join(' · ')} · ${record.reply_preview}`;
};

/** AIDiagnosisPanel 展示「为什么接管 / 为什么没接管」；只读，不改变线上行为。 */
const AIDiagnosisPanel: React.FC<AIDiagnosisPanelProps> = ({ accountID, chatID, aiPausedUntil, onPauseChanged }) => {
  // diagnosis 是最近一次读取到的诊断结论；空值表示尚未读取成功。
  const [diagnosis, setDiagnosis] = useState<AIDiagnosis | null>(null);
  // loading 表示诊断请求进行中。
  const [loading, setLoading] = useState(false);
  // error 是诊断读取失败原因；非空时只影响本区域。
  const [error, setError] = useState('');
  // saving 表示会话级暂停状态正在写入。
  const [saving, setSaving] = useState(false);
  // paused 表示当前会话的 AI 是否已暂停。
  const paused = isAIPaused(aiPausedUntil);

  // applyControl 写入会话级暂停状态；durationMinutes 为负表示一直暂停。
  const applyControl = useCallback(/* 当前回调按指定时长暂停或恢复本会话的 AI。 */ async (nextPaused: boolean, durationMinutes?: number): Promise<void> => {
    setSaving(true);
    setError('');
    try {
      // until 是写入后的暂停截止时间。
      const until = await setChatAIControl({ accountId: accountID, chatId: chatID, paused: nextPaused, durationMinutes });
      onPauseChanged(until);
    } catch (cause: unknown /* 暂停写入失败原因 */) {
      setError(nextPaused ? '暂停 AI 失败，请稍后重试' : '恢复 AI 失败，请稍后重试');
    } finally {
      setSaving(false);
    }
  }, [accountID, chatID, onPauseChanged]);

  // load 读取当前会话的诊断结论；signal 由调用方提供取消边界。
  const load = useCallback(/* 当前回调按账号与会话读取诊断结论。 */ async (signal?: AbortSignal): Promise<void> => {
    setLoading(true);
    setError('');
    try {
      // result 是本次读取的诊断结论。
      const result = await getChatAIDiagnosis(accountID, chatID, 50, signal ? { signal } : undefined);
      setDiagnosis(result);
    } catch (cause: unknown /* 诊断请求失败原因 */) {
      if (isChatAbortError(cause)) return;
      setDiagnosis(null);
      setError('读取 AI 诊断失败，请稍后重试');
    } finally {
      setLoading(false);
    }
  }, [accountID, chatID]);

  useEffect(/* 当前副作用在会话变化时重新读取诊断结论，并在卸载时取消在途请求。 */ () => {
    // controller 是本轮会话诊断请求的取消边界。
    const controller = new AbortController();
    void load(controller.signal);
    return /* 清理回调取消在途请求，防止过期响应覆盖新会话结论。 */ () => controller.abort();
  }, [load]);

  // headline 是结论对应的中文提示。
  const headline = aiDiagnosisHeadline(diagnosis?.state ?? '', diagnosis?.reason ?? '');

  return (
    <div className="space-y-3 p-4" data-testid="ai-diagnosis-panel">
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-2 text-sm font-black text-slate-900"><Bot className="h-4 w-4 text-accent-600" />客服诊断</div>
        <button type="button" onClick={/* 点击重新读取诊断结论。 */ () => void load()} className="rounded-lg p-1.5 text-slate-400 transition hover:bg-slate-100 hover:text-slate-700" aria-label="刷新诊断">
          <RefreshCw className={`h-4 w-4 ${loading ? 'animate-spin' : ''}`} />
        </button>
      </div>

      {error ? (
        <div className="rounded-xl border border-danger-100 bg-danger-50 px-3 py-2 text-xs font-medium text-danger-700" role="alert">
          {error}
          <button type="button" onClick={/* 点击重试诊断请求。 */ () => void load()} className="ml-2 font-bold underline">重试</button>
        </div>
      ) : null}

      <div className="flex flex-wrap items-center gap-2" data-testid="ai-control-actions">
        {paused ? (
          <button type="button" onClick={/* 点击恢复本会话的自动回复。 */ () => void applyControl(false)} disabled={saving}
            className="rounded-lg bg-brand-500 px-3 py-1.5 text-xs font-bold text-white transition hover:bg-brand-600 disabled:opacity-50">恢复 AI</button>
        ) : (
          <>
            <button type="button" onClick={/* 点击暂停本会话 2 小时的自动回复。 */ () => void applyControl(true, 120)} disabled={saving}
              className="rounded-lg border border-warning-200 bg-warning-50 px-3 py-1.5 text-xs font-bold text-warning-800 transition hover:bg-warning-100 disabled:opacity-50">暂停 2 小时</button>
            <button type="button" onClick={/* 点击一直暂停本会话的自动回复。 */ () => void applyControl(true, -1)} disabled={saving}
              className="rounded-lg border border-slate-200 px-3 py-1.5 text-xs font-bold text-slate-600 transition hover:bg-slate-100 disabled:opacity-50">一直暂停</button>
          </>
        )}
        {paused ? <span className="text-[11px] text-warning-700">本会话 AI 已暂停，消息仍照常接收</span> : null}
      </div>

      {diagnosis ? (
        <div className="rounded-xl border border-accent-200 bg-accent-100 px-3 py-2.5 text-accent-900" data-testid="ai-diagnosis-headline">
          <div className="text-sm font-black">{headline.title}</div>
          <div className="mt-1 text-xs leading-5">{headline.detail}</div>
          {headline.action ? <div className="mt-1 text-xs font-bold">下一步：{headline.action}</div> : null}
        </div>
      ) : null}

      {loading && !diagnosis ? <div className="py-6 text-center text-xs text-slate-400">加载中…</div> : null}

      {diagnosis && diagnosis.decisions.length > 0 ? (
        <div className="space-y-1">
          <div className="text-xs font-bold text-slate-500">接管决策（最新在前）</div>
          {diagnosis.decisions.map(/* 当前回调逐条渲染决策记录。 */ record => (
            <div key={`decision-${record.created_at}-${record.message_preview}`} className="rounded-lg border border-slate-200 px-3 py-2 text-xs leading-5 text-slate-600">
              {recordLine(record)}
            </div>
          ))}
        </div>
      ) : null}

      {diagnosis && diagnosis.generations.length > 0 ? (
        <div className="space-y-1">
          <div className="text-xs font-bold text-slate-500">生成与守卫（最新在前）</div>
          {diagnosis.generations.map(/* 当前回调逐条渲染生成记录。 */ record => (
            <div key={`generation-${record.created_at}-${record.reply_preview}`} className="rounded-lg border border-slate-200 px-3 py-2 text-xs leading-5 text-slate-600">
              {recordLine(record)}
            </div>
          ))}
        </div>
      ) : null}

      <p className="text-[11px] leading-5 text-slate-400">
        仅展示近 {diagnosis?.retention_days ?? 30} 天的归因记录。准入层直接拒绝的轮次不产生决策记录，因此「查不到」不等于「没发生」。
      </p>
    </div>
  );
};

export default AIDiagnosisPanel;
