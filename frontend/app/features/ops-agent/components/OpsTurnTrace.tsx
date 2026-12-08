import { CheckCircle2, ChevronDown, ChevronRight, Loader2, XCircle } from 'lucide-react';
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

/** stepDurationText 把耗时毫秒渲染为可读时长；未结束的步骤返回空串。 */
const stepDurationText = (durationMs: number): string => {
  if (durationMs <= 0) return '';
  if (durationMs < 1000) return `${durationMs}ms`;
  return `${(durationMs / 1000).toFixed(1)}s`;
};

/** StepStatusIconProps 是步骤状态图标的输入契约。 */
export interface StepStatusIconProps {
  /** status 取 running、failed 或 succeeded，决定图标与语义色。 */
  status: string;
}

/** StepStatusIcon 按步骤状态渲染图标：进行中旋转、成功对勾、失败叉号。 */
const StepStatusIcon: React.FC<StepStatusIconProps> = ({ status }) => {
  if (status === 'running') return <Loader2 className="h-3.5 w-3.5 animate-spin text-warning-600" />;
  if (status === 'failed') return <XCircle className="h-3.5 w-3.5 text-danger-600" />;
  return <CheckCircle2 className="h-3.5 w-3.5 text-success-600" />;
};

/** OpsTurnTrace 以时间线渲染工具执行过程；运行中自动展开，结束后默认收起。 */
export const OpsTurnTrace: React.FC<OpsTurnTraceProps> = ({ steps }) => {
  // expanded 表示执行过程是否已展开。
  const [expanded, setExpanded] = React.useState(false);
  // openCallIds 保存已展开参数与结果的步骤标识。
  const [openCallIds, setOpenCallIds] = React.useState<string[]>([]);
  // running 表示本回合仍有工具在执行。
  const running = steps.some(/* 判断回调返回该步骤是否仍在执行。 */ step => step.status === 'running');

  React.useEffect(/* 有工具进入执行时自动展开，让过程可见；结束后保持用户当前展开状态。 */ () => {
    if (running) setExpanded(true);
  }, [running]);

  if (steps.length === 0) return null;

  // totalDurationMs 是已结束步骤的耗时之和，用于在标题给出整体耗时。
  const totalDurationMs = steps.reduce(/* 累加回调把每个步骤的耗时计入总数。 */ (sum, step) => sum + step.durationMs, 0);
  // totalText 是整体耗时的可读文本；没有可统计耗时时为空串。
  const totalText = running ? '' : stepDurationText(totalDurationMs);

  /** toggleStep 展开或收起单个步骤的参数与结果。 */
  const toggleStep = (callId: string): void => {
    setOpenCallIds(/* 更新回调按调用标识增删展开项。 */ current => (current.includes(callId) ? current.filter(/* 过滤回调移除被收起的步骤。 */ id => id !== callId) : [...current, callId]));
  };

  return (
    <div className="rounded-xl border border-slate-200 bg-white/70 px-3 py-2" data-testid="ops-turn-trace">
      <button
        type="button"
        onClick={/* 点击切换执行过程的整体展开状态。 */ () => setExpanded(/* current 是当前展开状态。 */ current => !current)}
        className="flex w-full items-center gap-1.5 text-left text-[11px] font-bold text-slate-600"
        aria-expanded={expanded}
      >
        {expanded ? <ChevronDown className="h-3.5 w-3.5" /> : <ChevronRight className="h-3.5 w-3.5" />}
        <span>执行过程</span>
        <span className="font-medium text-slate-400">
          · {steps.length} 个步骤{totalText ? ` · ${totalText}` : ''}
        </span>
        {running ? (
          <span className="ml-auto inline-flex items-center gap-1 rounded-full bg-warning-50 px-2 py-0.5 text-[10px] font-bold text-warning-700">
            <Loader2 className="h-3 w-3 animate-spin" />
            执行中
          </span>
        ) : null}
      </button>

      {expanded ? (
        <ol className="mt-2 space-y-2 border-l border-slate-200">
          {steps.map(/* step 是当前渲染的工具步骤。 */ step => {
            // detailOpen 表示该步骤的参数与结果是否展开。
            const detailOpen = openCallIds.includes(step.callId);
            // duration 是该步骤的耗时文本。
            const duration = stepDurationText(step.durationMs);
            return (
              <li key={step.callId} className="relative pl-4">
                <span className="absolute -left-1.5 top-0.5 flex h-3 w-3 items-center justify-center rounded-full bg-white ring-1 ring-slate-200" aria-hidden="true">
                  <StepStatusIcon status={step.status} />
                </span>
                <div className="flex flex-wrap items-center gap-x-2 gap-y-1 text-[11px]">
                  <span className="font-mono font-bold text-slate-700">{step.name || '未知工具'}</span>
                  <span className={step.status === 'failed' ? 'text-danger-700' : step.status === 'running' ? 'text-warning-700' : 'text-success-700'}>
                    {statusLabel(step.status)}
                  </span>
                  {duration ? <span className="text-slate-400">{duration}</span> : null}
                  <button
                    type="button"
                    aria-label={`查看 ${step.name || '未知工具'} 详情`}
                    aria-expanded={detailOpen}
                    onClick={/* 点击展开或收起该步骤的参数与结果。 */ () => toggleStep(step.callId)}
                    className="ml-auto flex h-5 w-5 items-center justify-center rounded text-slate-400 hover:bg-slate-100 hover:text-slate-700"
                  >
                    {detailOpen ? <ChevronDown className="h-3 w-3" /> : <ChevronRight className="h-3 w-3" />}
                  </button>
                </div>
                {detailOpen ? (
                  <div className="mt-1 space-y-1 rounded-lg bg-slate-50 px-2 py-1.5 text-[11px] leading-5">
                    {step.argsSummary ? <div className="text-slate-500"><span className="font-bold text-slate-600">参数</span> · {step.argsSummary}</div> : null}
                    {step.resultSummary ? <div className="text-slate-600"><span className="font-bold text-slate-700">结果</span> · {step.resultSummary}</div> : null}
                    {!step.argsSummary && !step.resultSummary ? <div className="text-slate-400">仅记录了执行状态</div> : null}
                  </div>
                ) : null}
              </li>
            );
          })}
        </ol>
      ) : null}
    </div>
  );
};

export default OpsTurnTrace;
