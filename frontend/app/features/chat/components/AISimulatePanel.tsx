import { FlaskConical,Loader2 } from 'lucide-react';
import React,{ useState } from 'react';
import { simulateChatReply } from '../api';
import type { AISimulateResult } from '../models';

/** AISimulatePanelProps 描述试跑页所需的最小会话上下文。 */
export interface AISimulatePanelProps {
  /** accountID 是会话所属账号标识。 */
  accountID: string;
  /** chatID 是当前会话标识，用于取历史与商品上下文。 */
  chatID: string;
  /** itemID 是试跑绑定的商品标识；为空时准入层会直接跳过。 */
  itemID: string;
}

/** AISimulatePanel 让运营用假设问题试探 Agent 的判定与措辞；只读，不发送。 */
const AISimulatePanel: React.FC<AISimulatePanelProps> = ({ accountID, chatID, itemID }) => {
  // draft 是待试跑的买家问题。
  const [draft, setDraft] = useState('');
  // running 表示试跑请求进行中；模型调用较慢，必须给可见反馈。
  const [running, setRunning] = useState(false);
  // result 是最近一次试跑结果。
  const [result, setResult] = useState<AISimulateResult | null>(null);
  // error 是试跑失败原因；非空时只影响本区域。
  const [error, setError] = useState('');

  // run 提交一次试跑；空问题直接忽略。
  const run = async (): Promise<void> => {
    // message 是去空白后的问题原文。
    const message = draft.trim();
    if (!message || running) return;
    setRunning(true);
    setError('');
    try {
      // outcome 是本次试跑结果。
      const outcome = await simulateChatReply({ accountId: accountID, chatId: chatID, itemId: itemID, message });
      setResult(outcome);
    } catch (cause: unknown /* 试跑请求失败原因 */) {
      setError('试跑失败：模型调用出错或账号无权访问');
    } finally {
      setRunning(false);
    }
  };

  return (
    <div className="space-y-3 p-4" data-testid="ai-simulate-panel">
      <div className="flex items-center gap-2 text-sm font-black text-slate-900"><FlaskConical className="h-4 w-4 text-accent-600" />试跑</div>
      <p className="text-[11px] leading-5 text-slate-500">
        用当前已保存的配置跑一遍判定与生成，<b>不会发送</b>。试跑不写任何归因表，因此不影响线上统计。
      </p>

      <textarea
        value={draft}
        onChange={/* 输入变化更新待试跑问题。 */ event => setDraft(event.target.value)}
        placeholder="输入一个假设的买家问题，例如：这个能自提吗？"
        aria-label="试跑问题"
        className="h-20 w-full resize-none rounded-xl border border-slate-200 px-3 py-2 text-sm outline-none focus:border-accent-300"
      />
      <div className="flex items-center gap-2">
        <button type="button" onClick={/* 点击提交一次试跑。 */ () => void run()} disabled={running || !draft.trim()}
          className="flex items-center gap-1.5 rounded-lg bg-accent-600 px-3 py-1.5 text-xs font-bold text-white transition hover:bg-accent-700 disabled:opacity-50">
          {running ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : null}试跑一次
        </button>
        {!itemID ? <span className="text-[11px] font-bold text-warning-700">本会话未关联商品，准入层会直接跳过</span> : null}
      </div>

      {error ? <div className="rounded-xl border border-danger-100 bg-danger-50 px-3 py-2 text-xs font-medium text-danger-700" role="alert">{error}</div> : null}

      {result ? (
        <div className="space-y-2" data-testid="ai-simulate-result">
          <div className={`rounded-xl border px-3 py-2 text-xs leading-5 ${result.takeover ? 'border-accent-200 bg-accent-100 text-accent-900' : 'border-warning-200 bg-warning-50 text-warning-800'}`}>
            <div className="font-black">{result.takeover ? '会接管' : '不会接管'}</div>
            <div className="mt-0.5">
              意图：{result.intent || '无'}
              {result.hit_intents.length > 0 ? `（${result.hit_intents.join('、')}）` : ''}
              {result.model ? ` · 模型：${result.model}` : ''}
              {result.latency_ms > 0 ? ` · ${result.latency_ms}ms` : ''}
            </div>
          </div>

          {result.reply ? (
            <div className="space-y-1">
              <div className="text-xs font-bold text-slate-500">模型原稿</div>
              <div className="whitespace-pre-wrap rounded-lg border border-slate-200 px-3 py-2 text-xs leading-5 text-slate-700">{result.reply}</div>
            </div>
          ) : null}

          {result.guard_hit ? (
            <div className="space-y-1">
              <div className="text-xs font-bold text-warning-700">守卫改写（{result.guard_reason || '规则命中'}）</div>
              <div className="whitespace-pre-wrap rounded-lg border border-warning-200 bg-warning-50 px-3 py-2 text-xs leading-5 text-warning-900">{result.guarded_reply}</div>
            </div>
          ) : null}

          {result.warnings.length > 0 ? (
            <div className="rounded-lg border border-slate-200 px-3 py-2 text-[11px] leading-5 text-slate-500">降级：{result.warnings.join('；')}</div>
          ) : null}

          <div className="rounded-lg bg-slate-100 px-3 py-2 text-[11px] leading-5 text-slate-600">
            未经过：{result.not_run.join('、')}。试跑结论不能直接当成线上行为。
          </div>

          <details className="rounded-lg border border-slate-200 px-3 py-2">
            <summary className="cursor-pointer text-xs font-bold text-slate-600">系统提示全文</summary>
            <pre className="mt-2 max-h-64 overflow-auto whitespace-pre-wrap text-[10px] leading-5 text-slate-500">{result.system_prompt}</pre>
          </details>
        </div>
      ) : null}
    </div>
  );
};

export default AISimulatePanel;
