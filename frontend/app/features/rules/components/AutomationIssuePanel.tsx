import { AlertCircle,ExternalLink } from 'lucide-react';
import type { AutomationRunIssue,DeferredAutomationIssue } from '../api';
import { automationIssueKindLabel,canResolveAutomationIssue,type AutomationResolution } from '../issueState';

// ChatFocusRequest 描述从异常卡片跳转到在线聊天的目标会话。
export interface ChatFocusRequest {
  // cookieId 是目标闲鱼账号标识。
  cookieId: string;
  // chatId 是目标会话标识。
  chatId: string;
}

// AutomationIssuePanelProps 描述人工处理异常面板的输入和动作回调。
export interface AutomationIssuePanelProps {
  // runs 是需要处理的自动化运行异常。
  runs: AutomationRunIssue[];
  // pendingTasks 是需要重试或忽略的延迟任务异常。
  pendingTasks: DeferredAutomationIssue[];
  // onResolveRun 处理自动化运行的继续、重试或终止动作。
  onResolveRun: (id: number, resolution: AutomationResolution) => void;
  // onResolveDeferredTask 处理延迟任务的重试或忽略动作。
  onResolveDeferredTask: (id: number, resolution: 'retry' | 'dismiss') => void;
  // onDismissAllPendingTasks 一次忽略当前列表中的全部延迟任务异常。
  onDismissAllPendingTasks: () => void;
  // dismissingAllPendingTasks 表示批量忽略请求是否正在执行，用于阻断重复提交。
  dismissingAllPendingTasks: boolean;
  // onOpenChat 打开死信事件关联的闲鱼会话供人工核对，缺省时不展示跳转入口。
  onOpenChat?: (target: ChatFocusRequest) => void;
}

// deferredTriggerLabel 将延期任务的触发类型映射为便于定位的中文短名。
const deferredTriggerLabel = (triggerType: string): string => {
  // 未知触发类型保留原值，避免掩盖线上真实事件。
  switch (triggerType) {
    case 'order_created': return '拍下';
    case 'order_paid': return '付款';
    case 'bargain_pending': return '砍价';
    case 'order_completed': return '完成';
    default: return triggerType;
  }
};

// AutomationIssuePanel 展示规则执行失败后需要用户确认的外部动作状态。
export const AutomationIssuePanel = ({
  runs,
  pendingTasks,
  onResolveRun,
  onResolveDeferredTask,
  onDismissAllPendingTasks,
  dismissingAllPendingTasks,
  onOpenChat,
}: AutomationIssuePanelProps) => (
  <section className="rounded-2xl border border-danger-200 bg-danger-50 p-5 space-y-4">
    <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
      <div className="flex items-start gap-3">
        <AlertCircle className="w-5 h-5 text-danger-600 mt-0.5" />
        <div>
          <h3 className="font-black text-danger-900">需要人工处理的自动化任务</h3>
          <p className="text-sm text-danger-700 mt-1">请先在闲鱼聊天、订单或商品列表中核对真实结果，再选择继续或重试。</p>
        </div>
      </div>
      {pendingTasks.length > 0 && (
        <button onClick={
          // 批量忽略由父级统一执行并刷新规则状态。
          () => onDismissAllPendingTasks()
        } disabled={dismissingAllPendingTasks} className="shrink-0 px-3 py-2 rounded-lg border border-danger-300 bg-white text-danger-700 text-xs font-bold disabled:opacity-60 disabled:cursor-not-allowed">全部忽略（{pendingTasks.length} 条）</button>
      )}
    </div>
    <div className="space-y-3">
      {runs.map(
        // 运行异常渲染器展示外部动作状态和允许的处理按钮。
        issue => (
        <div key={`run-${issue.id}`} className="rounded-xl border border-danger-100 bg-white p-4 flex flex-col lg:flex-row lg:items-center justify-between gap-3">
          <div className="min-w-0">
            <div className="font-bold text-gray-900">账号 {issue.cookie_id} · 订单 {issue.order_id || '-'} · 已记录发送 {issue.sent_count} 条</div>
            <div className="text-xs font-bold text-danger-800 mt-1">{automationIssueKindLabel(issue.issue_kind)}</div>
            <div className="text-xs text-danger-700 mt-1 break-words">{issue.error_message}</div>
          </div>
          <div className="flex flex-wrap gap-2 shrink-0">
            {canResolveAutomationIssue(issue, 'continue') && <button onClick={
              // 继续动作由父级统一执行并刷新规则状态。
              () => onResolveRun(issue.id, 'continue')
            } className="px-3 py-2 rounded-lg bg-success-100 text-success-800 text-xs font-bold">已执行，继续下一步</button>}
            {canResolveAutomationIssue(issue, 'retry') && <button onClick={
              // 重试动作由父级统一执行并刷新规则状态。
              () => onResolveRun(issue.id, 'retry')
            } className="px-3 py-2 rounded-lg bg-warning-100 text-warning-800 text-xs font-bold">未执行，安全重试</button>}
            {canResolveAutomationIssue(issue, 'cancel') && <button onClick={
              // 终止动作由父级统一执行并刷新规则状态。
              () => onResolveRun(issue.id, 'cancel')
            } className="px-3 py-2 rounded-lg bg-gray-100 text-gray-700 text-xs font-bold">终止</button>}
          </div>
        </div>
      ))}
      {pendingTasks.map(
        // 延迟任务渲染器展示重试和忽略按钮。
        issue => (
        <div key={`task-${issue.id}`} className="rounded-xl border border-danger-100 bg-white p-4 flex flex-col lg:flex-row lg:items-center justify-between gap-3">
          <div className="min-w-0 space-y-1">
            <div className="font-bold text-gray-900">账号 {issue.cookie_id} · {deferredTriggerLabel(issue.trigger_type)} · 延迟任务重试已达 {issue.attempt_count} 次</div>
            <div className="text-xs text-gray-700">
              买家 {issue.buyer_name || issue.buyer_id || '未知'} · 商品 {issue.item_title || issue.item_id || '未知'}
              {issue.event_text && ` · 事件「${issue.event_text}」`}
            </div>
            <div className="text-xs text-danger-700 break-words">原因：{issue.error_message}</div>
          </div>
          <div className="flex flex-wrap gap-2 shrink-0">
            {onOpenChat && issue.chat_id && <button onClick={
              // 跳转到关联会话供人工核对真实结果。
              () => onOpenChat({ cookieId: issue.cookie_id, chatId: issue.chat_id })
            } className="inline-flex items-center gap-1 px-3 py-2 rounded-lg bg-brand-100 text-brand-700 text-xs font-bold" title={`会话 ${issue.chat_id}`}>
              <ExternalLink className="w-3.5 h-3.5" />查看会话
            </button>}
            <button onClick={
              // 重试延迟任务由父级统一执行。
              () => onResolveDeferredTask(issue.id, 'retry')
            } className="px-3 py-2 rounded-lg bg-warning-100 text-warning-800 text-xs font-bold">重新入队</button>
            <button onClick={
              // 忽略延迟任务由父级统一执行。
              () => onResolveDeferredTask(issue.id, 'dismiss')
            } className="px-3 py-2 rounded-lg bg-gray-100 text-gray-700 text-xs font-bold">忽略</button>
          </div>
        </div>
      ))}
    </div>
  </section>
);
