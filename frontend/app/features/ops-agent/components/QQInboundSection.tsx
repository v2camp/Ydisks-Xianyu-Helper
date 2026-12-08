import { AlertTriangle, MessageSquare, ShieldAlert } from 'lucide-react';
import React from 'react';
import { DependencyRow } from '../../../../shared/ui/DependencyRow';
import { SaveBar } from '../../../../shared/ui/SaveBar';
import { useUserIntegrations } from '../../../../shared/async/useUserIntegrations';
import { isQQConnectorReady } from '../api';
import { QQConversationModal } from './QQConversationModal';

/** QQ_INBOUND_SCOPE 是 QQ 接入区保存请求的作用域标识，用于隔离保存反馈。 */
const QQ_INBOUND_SCOPE = 'ops-agent-qq-inbound';

/** QQInboundSectionProps 描述 QQ 接入区的外部依赖。 */
export interface QQInboundSectionProps {
  /** onNavigate 由外层提供时，凭据依赖行可跳转到接入与通知页补全 AppID 与 AppSecret。 */
  onNavigate?: (tab: string) => void;
}

/** InboundSwitchProps 是单个入站能力开关的输入契约。 */
interface InboundSwitchProps {
  /** label 是能力名称，例如「固定命令」。 */
  label: string;
  /** hint 是能力说明，写清开启后的实际行为。 */
  hint: string;
  /** checked 表示该能力当前是否开启。 */
  checked: boolean;
  /** onToggle 接收翻转后的目标值。 */
  onToggle: (enabled: boolean) => void;
}

/** InboundSwitch 渲染一行开关：能力名 + 行为说明 + 右侧开关，与抽屉其他行同一密度。 */
const InboundSwitch: React.FC<InboundSwitchProps> = ({ label, hint, checked, onToggle }) => (
  <div className="flex items-start justify-between gap-2 rounded-lg border border-slate-200 bg-white px-2.5 py-2">
    <div className="min-w-0">
      <p className="text-xs font-bold text-slate-800">{label}</p>
      <p className="mt-0.5 text-[10px] leading-4 text-slate-400">{hint}</p>
    </div>
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      onClick={/* 点击把开关翻转到目标值。 */ () => onToggle(!checked)}
      className={`mt-0.5 flex h-5 w-9 shrink-0 items-center rounded-full p-0.5 transition-colors ${checked ? 'justify-end bg-brand-500' : 'justify-start bg-slate-300'}`}
    >
      <span className="h-4 w-4 rounded-full bg-white shadow-sm" />
    </button>
  </div>
);

/**
 * QQInboundSection 汇总 QQ 机器人入站的全部配置：凭据依赖、两种入站能力、共享白名单与会话入口。
 *
 * 两种能力（固定命令 / 自然语言对话）共用同一个机器人连接和同一份白名单，
 * 任一开启都会建立 QQ 长连接，因此放在同一区、共用一个保存入口，
 * 避免「两个开关各自声称是运营 Agent 的 QQ 入口」。
 */
export const QQInboundSection: React.FC<QQInboundSectionProps> = ({ onNavigate }) => {
  // integrations 提供当前用户的集成配置草稿与保存动作。
  const integrations = useUserIntegrations();
  // settings 是当前用户的集成配置草稿。
  const settings = integrations.settings;
  // commandsEnabled 表示固定命令（销量 / 会话 / 健康等指令）是否开启；未配置按关闭处理。
  const commandsEnabled = settings['qqbot.commands_enabled'] === true;
  // conversationEnabled 表示自然语言消息是否交给运营 Agent 对话。
  const conversationEnabled = settings['qqbot.agent_conversation'] === true;
  // openidAllowlist 是命令与对话共用的发送者白名单草稿，支持换行或逗号分隔。
  const openidAllowlist = String(settings['qqbot.command_openids'] ?? '');
  // credentialsReady 表示 AppID 与 AppSecret 是否已就绪。
  const credentialsReady = isQQConnectorReady(settings);
  // allowlistReady 表示白名单是否至少有一个发送者。
  const allowlistReady = openidAllowlist.trim() !== '';
  // anyEnabled 表示是否至少开启一种入站能力。
  const anyEnabled = commandsEnabled || conversationEnabled;
  // blocked 表示开关已开启但凭据或白名单不足，保存后仍收不到消息。
  const blocked = anyEnabled && (!credentialsReady || !allowlistReady);
  // chatOpen 表示 QQ 会话弹窗是否展开。
  const [chatOpen, setChatOpen] = React.useState(false);

  /** applyPatch 把单个集成键合并进当前用户草稿，等待用户统一保存。 */
  const applyPatch = (key: string, value: string | boolean): void => {
    integrations.setSettings(/* previous 是当前集成配置草稿。 */ previous => ({ ...previous, [key]: value }));
  };

  /** handleSave 只提交本区声明的三个键，避免回写其他集成配置。 */
  const handleSave = (): void => {
    void integrations.save({
      'qqbot.commands_enabled': commandsEnabled,
      'qqbot.agent_conversation': conversationEnabled,
      'qqbot.command_openids': openidAllowlist,
    }, QQ_INBOUND_SCOPE);
  };

  return (
    <div className="space-y-3">
      <DependencyRow
        testId="dependency-qq-connector"
        label="QQ 机器人凭据"
        state={credentialsReady ? 'ready' : 'missing'}
        detail="在接入与通知页「共享凭据」维护，命令、对话与推送共用"
        linkLabel="前往接入与通知页"
        onNavigate={/* 跳转到接入与通知页补全 QQ 机器人凭据。 */ () => onNavigate?.('connectors')}
      />

      <div className="space-y-1.5">
        <InboundSwitch
          label="固定命令"
          hint="销量、会话、健康等固定指令；命中命令时优先由命令服务处理"
          checked={commandsEnabled}
          onToggle={/* 切换固定命令开关。 */ enabled => applyPatch('qqbot.commands_enabled', enabled)}
        />
        <InboundSwitch
          label="自然语言对话"
          hint="非命令消息交给运营 Agent，回复同步回到 QQ；写操作仍需在任一端确认"
          checked={conversationEnabled}
          onToggle={/* 切换自然语言对话开关。 */ enabled => applyPatch('qqbot.agent_conversation', enabled)}
        />
        <p className="px-1 text-[10px] leading-4 text-slate-400">两个开关共用同一个机器人连接与同一份白名单，任一开启都会建立 QQ 长连接。</p>
      </div>

      <div className="space-y-1.5">
        <label className="block text-[11px] font-bold text-slate-600" htmlFor="ops-command-openids">发送者白名单（openid）</label>
        <textarea
          id="ops-command-openids"
          aria-label="发送者白名单（openid）"
          value={openidAllowlist}
          onChange={/* 输入变化更新白名单草稿原文。 */ event => applyPatch('qqbot.command_openids', event.target.value)}
          placeholder={'留空表示拒绝所有发送者。每行一个或用逗号分隔，例如：\n0A1B2C3D4E5F6G7H8I9J0K1L2M3N4O5P'}
          className="h-20 w-full resize-y rounded-xl border border-slate-200 px-3 py-2 font-mono text-xs leading-5 focus:border-brand focus:outline-none"
        />
        <p className="text-[10px] leading-4 text-slate-400">机器人上线后任何找到它的人都能发消息，只有白名单内的 openid 能驱动命令或对话。</p>
      </div>

      {!credentialsReady ? (
        <p className="flex items-center gap-1.5 rounded-lg bg-warning-50 px-2.5 py-1.5 text-[11px] font-semibold text-warning-800">
          <AlertTriangle className="h-3 w-3 shrink-0" />
          机器人凭据未配置，两种入站能力都不会生效
        </p>
      ) : null}
      {credentialsReady && !allowlistReady ? (
        <p className="flex items-center gap-1.5 rounded-lg bg-warning-50 px-2.5 py-1.5 text-[11px] font-semibold text-warning-800">
          <ShieldAlert className="h-3 w-3 shrink-0" />
          白名单为空，所有发送者都会被拒绝
        </p>
      ) : null}
      {blocked ? (
        <p className="rounded-lg bg-danger-50 px-2.5 py-1.5 text-[11px] font-bold text-danger-700" role="alert">
          开关已开启但条件不足，保存后仍不会收到 QQ 消息
        </p>
      ) : null}
      {credentialsReady && allowlistReady && !anyEnabled ? (
        <p className="rounded-lg bg-slate-50 px-2.5 py-1.5 text-[11px] leading-4 text-slate-500">
          两种能力都关闭：QQ 消息不会进入本系统，也不会建立对外连接。
        </p>
      ) : null}

      {credentialsReady ? (
        <button
          type="button"
          onClick={/* 点击展开 QQ 会话弹窗。 */ () => setChatOpen(true)}
          className="flex w-full items-center justify-center gap-1.5 rounded-lg border border-slate-200 bg-white px-3 py-2 text-xs font-bold text-slate-700 transition-colors hover:border-brand-200 hover:text-brand-700"
        >
          <MessageSquare className="h-3.5 w-3.5" />
          打开 QQ 会话（查看消息与人工补发）
        </button>
      ) : null}

      <SaveBar
        state={integrations.saveStateFor(QQ_INBOUND_SCOPE)}
        onSave={handleSave}
        label="保存 QQ 接入"
        scopeLabel="修改后需保存"
        errorMessage={/* 使用 Hook 捕获的具体失败原因，未取到时回落到保存条默认文案。 */ integrations.saveError || undefined}
        successMessage="QQ 接入设置已保存"
        sticky={false}
        onSettled={/* 成功提示结束后只复位本区保存态。 */ () => integrations.resetSaveState(QQ_INBOUND_SCOPE)}
      />

      <QQConversationModal
        open={chatOpen}
        onClose={/* 收起 QQ 会话弹窗。 */ () => setChatOpen(false)}
        credentialsReady={credentialsReady}
      />
    </div>
  );
};

export default QQInboundSection;
