import { Radio,RefreshCw,ShieldCheck } from 'lucide-react';
import React from 'react';
import { DependencyRow } from '../../../../shared/ui/DependencyRow';
import { PageHeader } from '../../../../shared/ui/PageHeader';
import { PageShell } from '../../../../shared/ui/PageShell';
import { SaveBar } from '../../../../shared/ui/SaveBar';
import { ChatShell } from '../../../../shared/chat/ChatShell';
import { Composer } from '../../../../shared/chat/Composer';
import { useAutoScroll } from '../../../../shared/chat/useAutoScroll';
import { useUserIntegrations } from '../../../../shared/async/useUserIntegrations';
import { isQQConnectorReady } from '../../../../shared/api-contract/settings';
import { useOpsAutoApprove,useOpsChannels,useOpsThreads } from '../hooks';
import { isHistoricalThread } from '../state';
import { AutoApproveToggle } from '../components/AutoApproveToggle';
import { ChannelSelector } from '../components/ChannelSelector';
import { OpsMessageList } from '../components/OpsMessageList';
import { QQConversationPanel } from '../components/QQConversationPanel';
import { ThreadDateList } from '../components/ThreadDateList';

/** OpsAgentProps 描述运营 Agent 页可选的跨页跳转能力。 */
export interface OpsAgentProps {
  /** onNavigate 由外层提供时，凭据依赖行可跳转到连接器页；缺省时只展示就绪状态。 */
  onNavigate?: (tab: string) => void;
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
const OpsAgent: React.FC<OpsAgentProps> = ({ onNavigate }) => {
  // threadsState 管理线程列表、消息分页、发送、动作确认与运营实时事件。
  const threadsState = useOpsThreads();
  // autoApproveState 管理用户级免授权开关。
  const autoApproveState = useOpsAutoApprove();
  // channelsState 管理 Web 与后续接入通道的状态。
  const channelsState = useOpsChannels();
  // integrations 提供当前用户的集成配置草稿，用于旧 QQ 入站命令开关与白名单。
  const integrations = useUserIntegrations();
  // settings 是当前用户的集成配置草稿。
  const settings = integrations.settings;
  // autoScroll 维护消息区贴底状态与自动滚动引用。
  const autoScroll = useAutoScroll(threadsState.messages.length);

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

  // commandsEnabled 表示 QQ 入站命令开关是否已打开；未配置按关闭处理。
  const commandsEnabled = settings['qqbot.commands_enabled'] === true;
  // openidAllowlist 是命令发送者白名单的草稿原文，支持换行或逗号分隔。
  const openidAllowlist = String(settings['qqbot.command_openids'] ?? '');
  // credentialsReady 表示 QQ 机器人凭据是否就绪，决定旧 QQ 会话区能否发送人工消息。
  const credentialsReady = isQQConnectorReady(settings);

  /** handleSend 把输入框草稿提交到今日线程；历史或运行中直接忽略。 */
  const handleSend = (): void => {
    if (composerDisabled) return;
    void threadsState.send(threadsState.draft);
  };

  /** handlePageSave 只提交 QQ 入站命令开关与白名单两个键，避免回写其他集成配置。 */
  const handlePageSave = (): void => {
    void integrations.save({
      'qqbot.commands_enabled': commandsEnabled,
      'qqbot.command_openids': openidAllowlist,
    });
  };

  /** applyIntegrationPatch 把单个集成配置键值合并进当前用户草稿。 */
  const applyIntegrationPatch = (key: string, value: string | boolean): void => {
    integrations.setSettings(/* previous 是当前集成配置草稿。 */ previous => ({ ...previous, [key]: value }));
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
          <div className="mx-4 mt-3 rounded-lg border border-emerald-100 bg-emerald-50 px-3 py-2 text-xs text-emerald-700" role="status">{threadsState.notice}</div>
        ) : null}
        {agentRunning ? (
          <div className="mx-4 mt-3 rounded-lg bg-warning-50 px-3 py-2 text-xs font-bold text-warning-800" role="status">Agent 正在处理</div>
        ) : null}

        <OpsMessageList
          messages={threadsState.messages}
          pendingActions={threadsState.pendingActions}
          hasMore={threadsState.hasMoreMessages}
          loading={threadsState.messagesLoading}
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
        <summary className="cursor-pointer select-none text-sm font-bold text-slate-700">QQ 命令通道（现有）</summary>
        <div className="mt-4 space-y-5">
          <QQConversationPanel credentialsReady={credentialsReady} />

          <label className="flex cursor-pointer items-start gap-3 rounded-xl border border-brand-200 bg-brand-50 p-4">
            <input
              type="checkbox"
              className="mt-1"
              aria-label="启用运营 Agent（QQ 入站）"
              checked={commandsEnabled}
              onChange={/* 输入变化更新 QQ 入站命令开关草稿。 */ event => applyIntegrationPatch('qqbot.commands_enabled', event.target.checked)}
            />
            <span>
              <span className="block text-sm font-bold text-brand-900">启用运营 Agent（QQ 入站）</span>
              <span className="mt-1 block text-xs leading-5 text-brand-800">关闭时不产生任何对外连接；开启前提是连接器页的 QQ 机器人凭据已配置完成。</span>
            </span>
          </label>

          <div className="space-y-3">
            <label className="block text-sm font-bold text-gray-800" htmlFor="ops-command-openids">命令发送者白名单（openid）</label>
            <textarea
              id="ops-command-openids"
              aria-label="命令发送者白名单（openid）"
              value={openidAllowlist}
              onChange={/* 输入变化更新命令发送者白名单草稿原文。 */ event => applyIntegrationPatch('qqbot.command_openids', event.target.value)}
              placeholder={'留空表示拒绝所有发送者。每行一个或用逗号分隔，例如：\n0A1B2C3D4E5F6G7H8I9J0K1L2M3N4O5P'}
              className="ios-input h-28 w-full resize-y rounded-xl px-4 py-3 font-mono text-sm leading-6"
            />
            <p className="text-xs text-gray-500">机器人一旦上线，任何找到它的人都能发消息；只有白名单内的 openid 才能触发命令。</p>
          </div>

          <DependencyRow
            testId="dependency-qq-connector"
            label="QQ 机器人凭据"
            state={credentialsReady ? 'ready' : 'missing'}
            detail="AppID 与 AppSecret 在连接器页维护"
            linkLabel="前往连接器页"
            onNavigate={/* 跳转到连接器页补全 QQ 机器人凭据。 */ () => onNavigate?.('connectors')}
          />

          <SaveBar
            state={integrations.saveState}
            onSave={handlePageSave}
            label="保存运营配置"
            scopeLabel="保存运营 Agent 配置"
            errorMessage={/* 使用 Hook 捕获的具体失败原因，未取到时回落到保存条默认文案。 */ integrations.saveError || undefined}
            successMessage="运营 Agent 配置已保存"
            sticky={false}
            onSettled={integrations.resetSaveState}
          />
        </div>
      </details>

      <div className="flex items-center gap-2 px-1 text-xs text-slate-500">
        <ShieldCheck className="h-3.5 w-3.5" />
        确认卡片只在待确认且未过期时可操作；结果以服务端返回状态为准。
      </div>
    </PageShell>
  );
};

export default OpsAgent;
