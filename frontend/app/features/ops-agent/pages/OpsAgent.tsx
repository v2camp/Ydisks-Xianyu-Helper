import { Globe, Loader2, Lock } from 'lucide-react';
import React from 'react';
import { ChatShell } from '../../../../shared/chat/ChatShell';
import { Composer } from '../../../../shared/chat/Composer';
import { useAutoScroll } from '../../../../shared/chat/useAutoScroll';
import { AutoApproveToggle } from '../components/AutoApproveToggle';
import { OpsMessageList } from '../components/OpsMessageList';
import { OpsSidePanel } from '../components/OpsSidePanel';
import { ThreadDateList } from '../components/ThreadDateList';
import { useOpsAgentSettings, useOpsAutoApprove, useOpsChannels, useOpsThreads } from '../hooks';
import { isHistoricalThread, threadDateLabel, threadDateTitle } from '../state';

/** OpsAgentProps 描述运营 Agent 页可选的跨页跳转能力与按需注入的旧 QQ 通道区。 */
export interface OpsAgentProps {
  /** onNavigate 由外层提供时，通道设置抽屉可跳转到连接器页；缺省时只展示就绪状态。 */
  onNavigate?: (tab: string) => void;
  /** QQCommandChannel 是应用壳按需注入的旧 QQ 会话与入站配置组件，保持路由级动态导入边界。 */
  QQCommandChannel?: React.ComponentType<{ onNavigate?: (tab: string) => void }>;
}

/** localDateLabel 把浏览器本地日期格式化为 YYYY-MM-DD，用于判断今日线程与历史线程。 */
const localDateLabel = (date: Date = new Date()): string => {
  // month 是补零后的一基月份文本。
  const month = String(date.getMonth() + 1).padStart(2, '0');
  // day 是补零后的日期文本。
  const day = String(date.getDate()).padStart(2, '0');
  return `${date.getFullYear()}-${month}-${day}`;
};

/** OpsAgent 是运营 Agent 工作区：左侧按日期线程，右侧消息流、确认卡片与输入区，通道设置收纳在抽屉。 */
const OpsAgent: React.FC<OpsAgentProps> = ({ onNavigate, QQCommandChannel }) => {
  // threadsState 管理线程列表、消息分页、发送、动作确认与运营实时事件。
  const threadsState = useOpsThreads();
  // autoApproveState 管理用户级免授权开关。
  const autoApproveState = useOpsAutoApprove();
  // channelsState 管理 Web 与后续接入通道的状态。
  const channelsState = useOpsChannels();
  // agentSettings 管理推送通道、推送内容与 QQ 远程对话开关。
  const agentSettings = useOpsAgentSettings();
  // autoScroll 维护消息区贴底状态与自动滚动引用；把流式正文长度并入依赖，生成时持续贴底。
  const autoScroll = useAutoScroll(threadsState.messages.length + threadsState.streaming.content.length);
  // panelOpen 表示通道与接入设置抽屉是否展开。
  const [panelOpen, setPanelOpen] = React.useState(false);

  // today 是浏览器本地今日日期，用于区分今日线程与历史只读线程。
  const today = localDateLabel();
  // selected 是当前选中线程；null 表示线程列表尚未就绪。
  const selected = threadsState.selectedThread;
  // historical 表示当前选中线程是否为历史线程；历史线程禁止发送。
  const historical = selected ? isHistoricalThread(selected.threadDate, today) : false;
  // agentRunning 表示 Agent 正在处理上一条消息。
  const agentRunning = threadsState.agentStatus === 'running';
  // threadLabel 是当前线程的日期文案，用于页头与消息流分隔行。
  const threadLabel = selected ? (threadDateLabel(selected.threadDate, today) || selected.threadDate) : '';
  // composerDisabled 表示当前线程不可发送：未选中或历史只读。
  const composerDisabled = !selected || historical;
  // webChannel 是 Web 后台对话通道状态，用于页头提示通道可用性。
  const webChannel = channelsState.channels.find(/* 查找回调命中 Web 通道。 */ channel => channel.channel === 'web');
  // channelsReady 表示 Web 通道当前可用。
  const channelsReady = webChannel?.available === true;

  /** handleSend 把输入框草稿提交到今日线程；历史、运行中或发送中都直接忽略。 */
  const handleSend = (): void => {
    if (composerDisabled || agentRunning || threadsState.sending) return;
    void threadsState.send(threadsState.draft);
  };

  /** handleBackToToday 切回今日线程，让历史只读会话可以继续对话。 */
  const handleBackToToday = (): void => {
    // target 是当日线程；线程列表未就绪时保持当前选择。
    const target = threadsState.threads.find(/* 查找回调命中今日线程。 */ thread => thread.threadDate === today);
    if (target) threadsState.selectThread(target);
  };

  /** handlePickThread 按下拉选择切换会话，供窄屏替代左侧列表。 */
  const handlePickThread = (threadId: string): void => {
    // target 是下拉选中的线程。
    const target = threadsState.threads.find(/* 查找回调按主键匹配线程。 */ thread => String(thread.id) === threadId);
    if (target) threadsState.selectThread(target);
  };

  return (
    <ChatShell
      title="运营 Agent"
      subtitle={`提议 → 确认 → 执行${threadLabel ? ` · ${threadLabel}` : ''}${historical ? ' · 历史只读' : ''}`}
      actions={(
        <>
          {agentRunning ? (
            <span className="inline-flex items-center gap-1.5 rounded-full bg-warning-50 px-2.5 py-1 text-[11px] font-bold text-warning-700" role="status">
              <Loader2 className="h-3 w-3 animate-spin" />
              处理中
            </span>
          ) : null}
          {threadsState.agentStatus === 'failed' ? (
            <span className="inline-flex items-center gap-1.5 rounded-full bg-danger-50 px-2.5 py-1 text-[11px] font-bold text-danger-700" role="status">
              上一回合失败
            </span>
          ) : null}
          <select
            aria-label="切换会话"
            value={selected?.id ?? ''}
            onChange={/* 选择会话后加载对应线程的消息与动作。 */ event => handlePickThread(event.target.value)}
            className="h-8 rounded-lg border border-slate-200 bg-white px-2 text-xs font-semibold text-slate-700 md:hidden"
          >
            {threadsState.threads.map(/* thread 是下拉列表中的线程项。 */ thread => (
              <option key={thread.id} value={thread.id}>
                {threadDateTitle(thread.threadDate)}
              </option>
            ))}
          </select>
          <button
            type="button"
            aria-label="通道与接入设置"
            onClick={/* 点击展开通道与接入设置抽屉。 */ () => setPanelOpen(true)}
            className="inline-flex items-center gap-1.5 rounded-full border border-slate-200 bg-white px-3 py-1.5 text-xs font-bold text-slate-600 transition-colors hover:border-brand-200 hover:text-brand-700"
          >
            <Globe className="h-3.5 w-3.5" />
            通道
            <span className={`h-1.5 w-1.5 rounded-full ${channelsReady ? 'bg-success-500' : 'bg-slate-300'}`} aria-hidden="true" />
          </button>
        </>
      )}
      sidebar={(
        <>
          <ThreadDateList
            threads={threadsState.threads}
            selectedThreadId={selected?.id ?? null}
            today={today}
            loading={threadsState.loading}
            onSelect={/* 选中线程后加载该线程消息与动作。 */ thread => threadsState.selectThread(thread)}
            onRefresh={/* 点击刷新线程列表并保留当前线程。 */ () => threadsState.refresh()}
          />
          <AutoApproveToggle
            enabled={autoApproveState.enabled}
            saving={autoApproveState.saving}
            onChange={/* 开关变更直接交给免授权 Hook 保存。 */ enabled => void autoApproveState.setEnabled(enabled)}
          />
        </>
      )}
      sidebarWidthClassName="grid-cols-1 md:grid-cols-[264px_minmax(0,1fr)] max-md:[&>aside]:hidden"
    >
      {threadsState.error ? (
        <div className="mx-4 mt-3 rounded-lg border border-danger-100 bg-danger-50 px-3 py-2 text-xs text-danger-700" role="alert">{threadsState.error}</div>
      ) : null}
      {threadsState.notice ? (
        <div className="mx-4 mt-3 rounded-lg border border-success-100 bg-success-50 px-3 py-2 text-xs text-success-700" role="status">{threadsState.notice}</div>
      ) : null}

      <OpsMessageList
        messages={threadsState.messages}
        pendingActions={threadsState.pendingActions}
        hasMore={threadsState.hasMoreMessages}
        loading={threadsState.messagesLoading}
        streaming={threadsState.streaming}
        threadLabel={threadLabel}
        readOnlyHint={historical}
        onLoadOlder={/* 加载更早消息。 */ () => threadsState.loadOlderMessages()}
        onConfirm={/* 确认并执行待确认动作。 */ actionId => void threadsState.confirmAction(actionId)}
        onCancel={/* 取消待确认动作。 */ actionId => void threadsState.cancelAction(actionId)}
        onPickPrompt={historical ? undefined : /* 点击预置指令只填入输入框，由管理员确认后再发送。 */ text => threadsState.setDraft(text)}
        scrollRef={autoScroll.ref}
        onScroll={autoScroll.handleScroll}
      />

      {historical ? (
        <div className="mx-4 mb-2 flex items-center justify-between gap-2 rounded-lg border border-slate-200 bg-white px-3 py-2 text-xs text-slate-500">
          <span className="inline-flex items-center gap-1.5">
            <Lock className="h-3.5 w-3.5 text-slate-400" />
            历史会话只读，切回今天才能继续对话
          </span>
          <button
            type="button"
            onClick={/* 点击切回今日线程。 */ handleBackToToday}
            className="shrink-0 font-bold text-brand-600 transition-colors hover:text-brand-700"
          >
            回到今天
          </button>
        </div>
      ) : null}

      <Composer
        value={threadsState.draft}
        onChange={threadsState.setDraft}
        onSend={handleSend}
        onStop={/* 点击停止当前线程的在途回合。 */ () => void threadsState.cancelTurn()}
        busy={agentRunning}
        disabled={composerDisabled}
        sending={threadsState.sending}
        autoGrow
        innerClassName="mx-auto w-full max-w-3xl"
        placeholder={historical ? '历史会话只读' : '输入指令，Enter 发送'}
        hint={autoApproveState.enabled ? (
          <div className="rounded-lg border border-danger-100 bg-danger-50 px-3 py-2 text-xs font-bold text-danger-700" role="alert">免授权已开启：所有风险动作将直接执行并写入审计</div>
        ) : null}
      />

      <OpsSidePanel
        open={panelOpen}
        onClose={/* 关闭通道与接入设置抽屉。 */ () => setPanelOpen(false)}
        channels={channelsState.channels}
        channelsLoading={channelsState.loading}
        channelsError={channelsState.error}
        QQCommandChannel={QQCommandChannel}
        onNavigate={onNavigate}
        agentSettings={agentSettings}
      />
    </ChatShell>
  );
};

export default OpsAgent;
