import { Check,Mail,PlugZap,Plus,RefreshCw,Sparkles,X } from 'lucide-react';
import React,{ useCallback,useState } from 'react';
import { AsyncSection } from '../../../../shared/ui/AsyncSection';
import { CollapsibleCard } from '../../../../shared/ui/CollapsibleCard';
import { PageHeader } from '../../../../shared/ui/PageHeader';
import { PageShell } from '../../../../shared/ui/PageShell';
import { SaveBar } from '../../../../shared/ui/SaveBar';
import { SectionHeader } from '../../../../shared/ui/SectionHeader';
import { ConnectorFields } from '../components/ConnectorFields';
import { NotificationChannelModal } from '../components/NotificationChannelModal';
import { NotificationChannelTypeCard } from '../components/NotificationChannelTypeCard';
import { NotificationSmtpFields } from '../components/NotificationSmtpFields';
import { UserAIConnectionFields } from '../components/UserAIConnectionFields';
import { useConnectors } from '../hooks';
import { qqBotConnector } from '../registry';
import {
  AI_INTEGRATION_KEYS,QQ_BOT_INTEGRATION_KEYS,SMTP_INTEGRATION_KEYS,
  connectorReady,isAIReady,notificationChannelTypes,pickIntegrationSettings,smtpReady,
} from '../state';
import type { NotificationChannelType,SystemSettings } from '../api';
import { useUserIntegrations } from '../../../../shared/async/useUserIntegrations';

// AI_CARD_SCOPE 是 AI 模型与密钥卡的保存作用域标识。
const AI_CARD_SCOPE = 'integration-ai';
// QQ_CARD_SCOPE 是 QQ 机器人卡的保存作用域标识。
const QQ_CARD_SCOPE = 'integration-qqbot';
// SMTP_CARD_SCOPE 是邮件发送（SMTP）卡的保存作用域标识。
const SMTP_CARD_SCOPE = 'integration-smtp';
// CHANNEL_TYPE_ORDER 是通知渠道卡的固定展示顺序，取自渠道类型注册表的声明顺序。
const CHANNEL_TYPE_ORDER = Object.keys(notificationChannelTypes) as NotificationChannelType[];

// Connectors 渲染当前用户的全部连接配置：通知渠道按类型收起、集成配置按卡收起，各自独立保存。
const Connectors: React.FC = () => {
  // connectorState 统一提供通知渠道的异步状态与动作。
  const connectorState = useConnectors();
  // integrations 提供当前用户的 AI、QQ 与 SMTP 集成配置草稿与保存动作。
  const integrations = useUserIntegrations();
  // showSmtpPassword 控制当前用户 SMTP 密码是否明文显示。
  const [showSmtpPassword, setShowSmtpPassword] = useState(false);
  // refreshing 表示页头「刷新」涉及的任一数据源仍在读取；此时按钮禁用并旋转，避免重复触发。
  const refreshing = connectorState.loading || integrations.loading;
  // handleIntegrationChange 把集成卡片提交的补丁合并进当前用户草稿。
  const handleIntegrationChange = useCallback(
    // patch 是单张配置卡写回的键值补丁。
    (patch: Partial<SystemSettings>) => {
      integrations.setSettings(/* previous 是当前集成配置草稿。 */ previous => ({ ...previous, ...patch }));
    },
    [integrations.setSettings],
  );
  // saveCard 只提交某张配置卡声明的键，避免顺带覆盖其他卡未保存的编辑。
  const saveCard = useCallback(
    // scope 标识发起保存的配置卡，keys 是该卡声明的设置键。
    (scope: string, keys: readonly string[]) => {
      void integrations.save(pickIntegrationSettings(integrations.settings, keys), scope);
    },
    [integrations.settings, integrations.save],
  );
  // refreshAll 同时刷新通知渠道与当前用户的集成配置。
  const refreshAll = async () => {
    await Promise.all([connectorState.loadChannels(), integrations.load()]);
  };

  // aiReady 表示 AI 模型与密钥卡是否已具备模型与密钥。
  const aiReady = isAIReady(integrations.settings);
  // qqReady 表示 QQ 机器人卡是否已具备 AppID 与已保存的 AppSecret。
  const qqReady = connectorReady(qqBotConnector, integrations.settings);
  // smtpConfigured 表示 SMTP 卡是否具备可发信的发件配置。
  const smtpConfigured = smtpReady(integrations.settings);
  // qqChannelCount 是引用 QQ 机器人凭据的 QQ 通知渠道数量，用于把「谁依赖这份凭据」写进卡片。
  const qqChannelCount = connectorState.channels.filter(/* 过滤回调只保留 QQ 类型的渠道。 */ channel => channel.type === 'qq').length;
  // emailChannelCount 是引用共享 SMTP 发件配置的邮件渠道数量。
  const emailChannelCount = connectorState.channels.filter(/* 过滤回调只保留邮件类型的渠道。 */ channel => channel.type === 'email').length;
  // qqInboundOn 表示运营 Agent 的 QQ 入站是否已开启；开启时入站消息也复用这份机器人凭据。
  const qqInboundOn = integrations.settings['qqbot.commands_enabled'] === true || integrations.settings['qqbot.agent_conversation'] === true;
  // 只有首次读取才用整块加载态替换卡片：保存成功后的回读必须让卡片与保存条留在原位，否则反馈会瞬间消失。
  // channelInitialLoading 表示渠道列表首次读取尚未完成。
  const channelInitialLoading = connectorState.loading && connectorState.channels.length === 0;
  // integrationInitialLoading 表示集成配置首次读取尚未取得任何键。
  const integrationInitialLoading = integrations.loading && Object.keys(integrations.settings).length === 0;

  return (
    <PageShell>
      <PageHeader
        icon={PlugZap}
        title="接入与通知"
        subtitle="管理通知渠道与共享凭据：渠道是推送目的地，凭据是一次配置多处复用的上游账号"
        actions={(
          <>
            {/* 刷新对管理员是「渠道 + 集成配置」的整体重载，普通用户只刷新自己的配置。 */}
            <button
              type="button"
              onClick={/* 点击后并行重载通知渠道与集成配置。 */ () => void refreshAll()}
              disabled={refreshing}
              className="px-4 py-2 bg-gray-100 hover:bg-gray-200 rounded-xl font-bold text-gray-700 flex items-center gap-2 transition-colors disabled:opacity-50 disabled:cursor-not-allowed"
            >
              <RefreshCw className={`w-4 h-4${refreshing ? ' animate-spin' : ''}`} />
              刷新
            </button>
            <button onClick={/* 打开不带类型的通用新建渠道弹窗。 */ () => connectorState.openCreate()} className="ios-btn-primary px-5 py-2.5 rounded-xl font-bold flex items-center gap-2"><Plus className="w-4 h-4" />新建渠道</button>
          </>
        )}
      />

      {/* 分区顺序：先「一个目的地一条」的渠道，再「一次配置多处复用」的凭据；两者都以收起态示人。 */}
      <section className="space-y-4">
        <SectionHeader
          icon={PlugZap}
          tone="brand"
          title="通知渠道"
          description="一个渠道 = 一个推送目的地（群、设备、邮箱或单聊）。属于当前用户，对其全部闲鱼账号生效；渠道需要的 AppID、发件邮箱等上游凭据不在渠道里填，统一在下方「共享凭据」维护。"
        />

        <div className="ios-card rounded-xl px-5 py-4 bg-brand-50/50 border border-brand-100">
          <p className="text-xs leading-5 text-gray-700">
            渠道会接收掉线/恢复、风控验证、续期与四类自动化任务（拍下改价、付款发货、评价赠品、求评价）结果，以及手动发货与需人工处理告警。单个闲鱼账号可在「账号管理 → 编辑」里静音。
          </p>
        </div>

        <AsyncSection
          loading={channelInitialLoading}
          error={connectorState.loadError}
          onRetry={/* 点击重试重新读取当前用户的渠道列表。 */ () => void connectorState.loadChannels()}
          retryLabel="重新读取"
        >
          <div className="space-y-3">
            {CHANNEL_TYPE_ORDER.map(/* type 是当前待渲染的渠道类型。 */ type => (
              <NotificationChannelTypeCard
                key={type}
                type={type}
                channels={connectorState.channels.filter(
                  // channel 是当前待归类到该类型的渠道实例。
                  channel => channel.type === type,
                )}
                loading={false}
                testingId={connectorState.testingId}
                tested={connectorState.testedTypes[type] === true}
                onCreate={connectorState.openCreate}
                onEdit={connectorState.openEdit}
                onDelete={connectorState.handleDelete}
                onToggleEnabled={connectorState.handleToggleEnabled}
                onTest={connectorState.handleTest}
              />
            ))}
          </div>
        </AsyncSection>
      </section>

      <section className="space-y-4">
        <SectionHeader
          icon={Sparkles}
          tone="slate"
          title="共享凭据"
          description="一次配置，多处复用：QQ 机器人、邮件发件与 AI 模型都在这里维护，上方渠道与运营 Agent 引用它们。仅当前用户可见，密钥加密保存在本机且不回显明文。"
        />

        <AsyncSection
          loading={integrationInitialLoading}
          error={integrations.loadError}
          onRetry={/* 点击重试重新读取当前用户的集成配置。 */ () => void integrations.load()}
          retryLabel="重新读取"
        >
          <div className="space-y-3">
            <CollapsibleCard
              id="integration-ai"
              icon={Sparkles}
              title="AI 模型与密钥"
              description="使用方：所有账号的 AI 自动回复（账号级开关与优惠上限在「账号管理」里设置）。"
              tone={integrations.loading ? 'loading' : aiReady ? 'ready' : 'missing'}
              statusText={integrations.loading ? '读取中' : aiReady ? '已就绪' : '未配置'}
              summary={aiReady ? `模型：${String(integrations.settings.ai_model ?? '')} · ${String(integrations.settings.ai_api_url ?? '')}` : '填写 API 地址、密钥与模型后可用'}
              footer={(
                <SaveBar
                  state={integrations.saveStateFor(AI_CARD_SCOPE)}
                  onSave={/* 只提交 AI 卡声明的三个键。 */ () => saveCard(AI_CARD_SCOPE, AI_INTEGRATION_KEYS)}
                  label="保存 AI 配置"
                  scopeLabel="仅保存本卡修改"
                  errorMessage={integrations.saveError || undefined}
                  successMessage="AI 配置已保存"
                  sticky={false}
                  onSettled={/* 成功提示结束后只复位本卡。 */ () => integrations.resetSaveState(AI_CARD_SCOPE)}
                />
              )}
            >
              <UserAIConnectionFields settings={integrations.settings} onChange={handleIntegrationChange} />
            </CollapsibleCard>

            <CollapsibleCard
              id="integration-qqbot"
              icon={qqBotConnector.icon}
              title="QQ 机器人"
              description={`${qqBotConnector.summary} 使用方：${qqChannelCount} 个 QQ 通知渠道${qqInboundOn ? ' + 运营 Agent 入站' : ''}；凭据缺失时这些使用方一起失效。`}
              tone={integrations.loading ? 'loading' : qqReady ? 'ready' : 'missing'}
              statusText={integrations.loading ? '读取中' : qqReady ? '凭据已就绪' : '未配置'}
              summary={qqReady ? `AppID：${String(integrations.settings['qqbot.app_id'] ?? '')}` : '填写 AppID 与 AppSecret 后可发送 QQ 通知'}
              footer={(
                <SaveBar
                  state={integrations.saveStateFor(QQ_CARD_SCOPE)}
                  onSave={/* 只提交 QQ 机器人凭据键，入站命令开关留在运营 Agent 页。 */ () => saveCard(QQ_CARD_SCOPE, QQ_BOT_INTEGRATION_KEYS)}
                  label="保存 QQ 机器人"
                  scopeLabel="仅保存本卡修改"
                  errorMessage={integrations.saveError || undefined}
                  successMessage="QQ 机器人配置已保存"
                  sticky={false}
                  onSettled={/* 成功提示结束后只复位本卡。 */ () => integrations.resetSaveState(QQ_CARD_SCOPE)}
                />
              )}
            >
              <ConnectorFields connector={qqBotConnector} settings={integrations.settings} onChange={handleIntegrationChange} />
            </CollapsibleCard>

            <CollapsibleCard
              id="integration-smtp"
              icon={Mail}
              title="邮件发送（SMTP）"
              description={`使用方：${emailChannelCount} 个邮件渠道；改这里会同时影响它们，邮件渠道只填收件邮箱。`}
              tone={integrations.loading ? 'loading' : smtpConfigured ? 'ready' : 'missing'}
              statusText={integrations.loading ? '读取中' : smtpConfigured ? '已配置' : '未配置'}
              summary={smtpConfigured ? `发件邮箱：${String(integrations.settings.smtp_from_address || integrations.settings.smtp_user || '')}` : '填写发件服务器、账号与授权码后，邮件渠道才能发信'}
              footer={(
                <SaveBar
                  state={integrations.saveStateFor(SMTP_CARD_SCOPE)}
                  onSave={/* 只提交 SMTP 卡声明的键。 */ () => saveCard(SMTP_CARD_SCOPE, SMTP_INTEGRATION_KEYS)}
                  label="保存 SMTP 配置"
                  scopeLabel="仅保存本卡修改"
                  errorMessage={integrations.saveError || undefined}
                  successMessage="SMTP 配置已保存"
                  sticky={false}
                  onSettled={/* 成功提示结束后只复位本卡。 */ () => integrations.resetSaveState(SMTP_CARD_SCOPE)}
                />
              )}
            >
              <NotificationSmtpFields
                smtp={integrations.settings}
                setSmtp={integrations.setSettings}
                showPassword={showSmtpPassword}
                setShowPassword={setShowSmtpPassword}
              />
            </CollapsibleCard>
          </div>
        </AsyncSection>
      </section>

      <NotificationChannelModal showModal={connectorState.showModal} editing={connectorState.editing} form={connectorState.form} setForm={connectorState.setForm} saving={connectorState.saving} savedCredentialKeys={connectorState.savedCredentialKeys} resetCredentialState={connectorState.resetCredentialState} onClose={connectorState.closeModal} onSave={connectorState.handleSave} />

      {connectorState.toast && <div className={`fixed bottom-8 left-1/2 -translate-x-1/2 z-[10000] px-5 py-3 rounded-xl shadow-lg font-bold text-sm flex items-center gap-2 animate-fade-in text-white ${connectorState.toast.type === 'success' ? 'bg-success-500' : 'bg-danger-500'}`}>{connectorState.toast.type === 'success' ? <Check className="w-4 h-4" /> : <X className="w-4 h-4" />}{connectorState.toast.text}</div>}
    </PageShell>
  );
};

export default Connectors;
