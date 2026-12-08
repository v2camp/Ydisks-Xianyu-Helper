import { Radio,RefreshCw,ShieldCheck } from 'lucide-react';
import React,{ Suspense } from 'react';
import { PageHeader } from '../../../../shared/ui/PageHeader';
import { PageShell } from '../../../../shared/ui/PageShell';
import { ChatShell } from '../../../../shared/chat/ChatShell';
import { Composer } from '../../../../shared/chat/Composer';
import { useAutoScroll } from '../../../../shared/chat/useAutoScroll';
import { useOpsAutoApprove,useOpsChannels,useOpsThreads } from '../hooks';
import { isHistoricalThread } from '../state';
import { AutoApproveToggle } from '../components/AutoApproveToggle';
import { ChannelSelector } from '../components/ChannelSelector';
import { OpsMessageList } from '../components/OpsMessageList';
import { ThreadDateList } from '../components/ThreadDateList';

/** OpsAgentProps 描述运营 Agent 页可选的跨页跳转能力与按需注入的旧 QQ 通道区。 */
export interface OpsAgentProps {
  /** onNavigate 由外层提供时，凭据依赖行可跳转到连接器页；缺省时只展示就绪状态。 */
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

/** OpsAgent 是运营 Agent 后台对话页：左侧按日期线程，右侧消息流、确认卡片与输入框，旧 QQ 会话折叠保留。 */
const OpsAgent: React.FC<OpsAgentProps> = ({ onNavigate, QQCommandChannel }) => {
  // threadsState 管理线程列表、消息分页、发送、动作确认与运营实时事件。
  const threadsState = useOpsThreads();
  // autoApproveState 管理用户级免授权开关。
  const autoApproveState = useOpsAutoApprove();
  // channelsState 管理 Web 与后续接入通道的状态。
  const channelsState = useOpsChannels();
  // autoScroll 维护消息区贴底状态与自动滚动引用。
  const autoScroll = useAutoScroll(threadsState.messages.length);
  // qqExpanded 表示旧 QQ 命令通道折叠区是否已展开，展开后才加载对应分片。
  const [qqExpanded, setQqExpanded] = React.useState(false);

  // today 是浏览器本地今日日期，用于区分今日线程与历史只读线程。
  const today = localDateLabel();
  // historical 表示当前选中线程是否为历史线程；历史线程禁止发送。
  const historical = threadsState.selectedThread ? isHistoricalThread(threadsState.selectedThread.threadDate, today) : false;
  // agentRunning 表示 Agent 正在处理上一条消息，期间禁止发送。
  const agentRunning = threadsState.agentStatus === 'running';
  // composerDisabled 汇总历史只读与 Agent 运行中的禁用条件。
  const composerDisabled = !threadsState.selectedThread || historical || agentRunning;
  // placeholder 根据历史态与空闲态给出输入提示。
  const placeholder = historical ? '历史会话只读' : '输入消息，Enter 发送';

  /** handleSend 把输入框草稿提交到今日线程；历史或运行中直接忽略。 */
  const handleSend = (): void => {
    if (composerDisabled) return;
    void threadsState.send(threadsState.draft);
  };

  return (
    <PageShell>
      <PageHeader
        icon={Radio}
        title="运营 Agent"
        subtitle="后台对话即接管：提议 → 确认 → 执行"
        actions={(
          <button
            type="button"
            onClick={/* 点击重新读取线程列表与当前线程最新消息。 */ () => threadsState.refresh()}
            className="flex items-center gap-2 rounded-xl bg-gray-100 px-4 py-2 font-bold text-gray-700 transition-colors hover:bg-gray-200"
          >
            <RefreshCw className="h-4 w-4" />
            刷新
          </button>
        )}
      />

      <ChatShell
        title="后台对话"
        subtitle="按日期自动切分；历史会话只读"
        actions={<AutoApproveToggle enabled={autoApproveState.enabled} saving={autoApproveState.saving} onChange={/* 开关变更直接交给免授权 Hook 保存。 */ enabled => void autoApproveState.setEnabled(enabled)} />}
        sidebar={(
          <ThreadDateList
            threads={threadsState.threads}
            selectedThreadId={threadsState.selectedThread?.id ?? null}
            today={today}
            loading={threadsState.loading}
            onSelect={/* 选中线程后加载该线程消息与动作。 */ thread => threadsState.selectThread(thread)}
          />
        )}
        sidebarWidthClassName="grid-cols-[280px_minmax(0,1fr)]"
      >
        <ChannelSelector channels={channelsState.channels} loading={channelsState.loading} error={channelsState.error} />

        {threadsState.error ? (
          <div className="mx-4 mt-3 rounded-lg border border-danger-100 bg-danger-50 px-3 py-2 text-xs text-danger-700" role="alert">{threadsState.error}</div>
        ) : null}
        {threadsState.notice ? (
          <div className="mx-4 mt-3 rounded-lg border border-success-100 bg-success-50 px-3 py-2 text-xs text-success-700" role="status">{threadsState.notice}</div>
        ) : null}
        {agentRunning ? (
          <div className="mx-4 mt-3 flex items-center justify-between gap-2 rounded-lg bg-warning-50 px-3 py-2 text-xs font-bold text-warning-800" role="status">
            <span>Agent 正在处理（可取消）</span>
            <button
              type="button"
              aria-label="取消当前回合"
              onClick={/* 点击取消当前线程的在途回合。 */ () => void threadsState.cancelTurn()}
              className="rounded-lg bg-white px-2 py-1 text-xs font-bold text-warning-800 ring-1 ring-warning-200 hover:bg-warning-100"
            >
              取消
            </button>
          </div>
        ) : null}

        <OpsMessageList
          messages={threadsState.messages}
          pendingActions={threadsState.pendingActions}
          hasMore={threadsState.hasMoreMessages}
          loading={threadsState.messagesLoading}
          streaming={threadsState.streaming}
          onLoadOlder={/* 加载更早消息。 */ () => threadsState.loadOlderMessages()}
          onConfirm={/* 确认并执行待确认动作。 */ actionId => void threadsState.confirmAction(actionId)}
          onCancel={/* 取消待确认动作。 */ actionId => void threadsState.cancelAction(actionId)}
          scrollRef={autoScroll.ref}
          onScroll={autoScroll.handleScroll}
        />

        <Composer
          value={threadsState.draft}
          onChange={threadsState.setDraft}
          onSend={handleSend}
          disabled={composerDisabled}
          sending={threadsState.sending}
          placeholder={placeholder}
          hint={autoApproveState.enabled ? (
            <div className="rounded-lg border border-danger-100 bg-danger-50 px-3 py-2 text-xs font-bold text-danger-700" role="alert">免授权已开启：所有风险动作将直接执行并写入审计</div>
          ) : null}
        />
      </ChatShell>

      <details className="rounded-2xl border border-slate-200 bg-white p-4">
        <summary
          className="cursor-pointer select-none text-sm font-bold text-slate-700"
          onClick={/* 展开折叠区后才按需加载旧 QQ 分片，避免首屏下载 QQ 会话代码。 */ () => setQqExpanded(true)}
        >
          QQ 命令通道（现有）
        </summary>
        {qqExpanded && QQCommandChannel ? (
          <Suspense fallback={<div className="mt-4 text-sm text-gray-500" role="status">QQ 命令通道加载中...</div>}>
            <QQCommandChannel onNavigate={onNavigate} />
          </Suspense>
        ) : null}
      </details>

      <div className="flex items-center gap-2 px-1 text-xs text-slate-500">
        <ShieldCheck className="h-3.5 w-3.5" />
        确认卡片只在待确认且未过期时可操作；结果以服务端返回状态为准。
      </div>
    </PageShell>
  );
};

export default OpsAgent;
