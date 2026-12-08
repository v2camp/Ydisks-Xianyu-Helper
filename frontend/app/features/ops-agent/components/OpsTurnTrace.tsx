import { ChevronDown,ChevronRight } from 'lucide-react';
import React from 'react';
import type { OpsToolStepView } from '../models';

/** OpsTurnTraceProps 是工具执行过程折叠区的输入契约。 */
export interface OpsTurnTraceProps {
  /** steps 是本回合已发生的工具步骤，按调用顺序排列。 */
  steps: OpsToolStepView[];
}

/** statusLabel 把工具状态映射为界面文案。 */
const statusLabel = (status: string): string => {
  if (status === 'running') return '进行中';
  if (status === 'failed') return '失败';
  return '成功';
};

/** statusClassName 把工具状态映射为语义色文本类；只用 tokens 定义的语义色。 */
const statusClassName = (status: string): string => {
  if (status === 'running') return 'text-warning-700';
  if (status === 'failed') return 'text-danger-700';
  return 'text-success-700';
};

/** OpsTurnTrace 渲染本回合的工具执行过程，默认收起，点击展开逐条步骤。 */
export const OpsTurnTrace: React.FC<OpsTurnTraceProps> = ({ steps }) => {
  // expanded 表示执行过程是否已展开。
  const [expanded, setExpanded] = React.useState(false);
  if (steps.length === 0) return null;
  return (
    <div className="rounded-xl bg-slate-50 px-3 py-2 ring-1 ring-slate-200" data-testid="ops-turn-trace">
      <button
        type="button"
        onClick={/* 点击切换执行过程展开状态。 */ () => setExpanded(/* current 是当前展开状态。 */ current => !current)}
        className="flex w-full items-center gap-1.5 text-left text-xs font-bold text-slate-600"
        aria-expanded={expanded}
      >
        {expanded ? <ChevronDown className="h-3.5 w-3.5" /> : <ChevronRight className="h-3.5 w-3.5" />}
        执行过程（{steps.length} 个步骤）
      </button>
      {expanded ? (
        <ol className="mt-2 space-y-1.5">
          {steps.map(/* step 是当前渲染的工具步骤。 */ step => (
            <li key={step.callId} className="text-xs text-slate-600">
              <div className="flex items-center gap-2">
                <span className="font-mono font-bold text-slate-700">{step.name || '未知工具'}</span>
                <span className={statusClassName(step.status)}>{statusLabel(step.status)}</span>
                {step.durationMs > 0 ? <span className="text-slate-400">{step.durationMs}ms</span> : null}
              </div>
              {step.argsSummary ? <div className="mt-0.5 text-slate-400">参数：{step.argsSummary}</div> : null}
              {step.resultSummary ? <div className="mt-0.5 text-slate-500">{step.resultSummary}</div> : null}
            </li>
          ))}
        </ol>
      ) : null}
    </div>
  );
};

export default OpsTurnTrace;
