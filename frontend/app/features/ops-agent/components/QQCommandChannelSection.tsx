import React from 'react';
import { DependencyRow } from '../../../../shared/ui/DependencyRow';
import { SaveBar } from '../../../../shared/ui/SaveBar';
import { useUserIntegrations } from '../../../../shared/async/useUserIntegrations';
import { isQQConnectorReady } from '../api';
import { QQConversationPanel } from './QQConversationPanel';

/** QQCommandChannelSectionProps 描述旧 QQ 命令通道区的外部依赖。 */
export interface QQCommandChannelSectionProps {
  /** onNavigate 由外层提供时，凭据依赖行可跳转到连接器页；缺省时只展示就绪状态。 */
  onNavigate?: (tab: string) => void;
}

/** QQCommandChannelSection 承载旧 QQ 会话面板与入站命令开关；只在用户展开折叠区后按需加载。 */
const QQCommandChannelSection: React.FC<QQCommandChannelSectionProps> = ({ onNavigate }) => {
  // integrations 提供当前用户的集成配置草稿，用于旧 QQ 入站命令开关与白名单。
  const integrations = useUserIntegrations();
  // settings 是当前用户的集成配置草稿。
  const settings = integrations.settings;

  // commandsEnabled 表示 QQ 入站命令开关是否已打开；未配置按关闭处理。
  const commandsEnabled = settings['qqbot.commands_enabled'] === true;
  // openidAllowlist 是命令发送者白名单的草稿原文，支持换行或逗号分隔。
  const openidAllowlist = String(settings['qqbot.command_openids'] ?? '');
  // credentialsReady 表示 QQ 机器人凭据是否就绪，决定旧 QQ 会话区能否发送人工消息。
  const credentialsReady = isQQConnectorReady(settings);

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
  );
};

export default QQCommandChannelSection;
