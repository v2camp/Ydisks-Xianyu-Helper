import { AlertTriangle, CheckCircle2, Loader2, MessageCircle, Send, ShieldAlert } from 'lucide-react';
import React from 'react';
import type { UseOpsAgentSettingsResult } from '../hooks';

/** OpsAgentSettingsProps 是 Agent 设置面板的输入契约。 */
export interface OpsAgentSettingsProps {
  /** settings 是通道绑定的读写状态与动作。 */
  settings: UseOpsAgentSettingsResult;
  /** onNavigate 存在时可跳转到连接器页补齐凭据或新增渠道。 */
  onNavigate?: (tab: string) => void;
}

/** CHANNEL_TYPE_LABELS 把通知渠道协议类型映射为中文名称；未知类型回退原文。 */
const CHANNEL_TYPE_LABELS: Record<string, string> = {
  qq: 'QQ 机器人',
  bark: 'Bark',
  dingtalk: '钉钉',
  feishu: '飞书',
  webhook: 'Webhook',
  wechat: '企业微信',
  telegram: 'Telegram',
  email: '邮件',
};

/** channelTypeLabel 返回渠道类型的中文名称。 */
const channelTypeLabel = (type: string): string => CHANNEL_TYPE_LABELS[type] ?? (type || '未知类型');

/** OpsAgentSettings 渲染 Agent 通道设置：QQ 远程对话、推送通道多选与推送内容。 */
export const OpsAgentSettings: React.FC<OpsAgentSettingsProps> = ({ settings, onNavigate }) => {
  // blocked 表示 QQ 远程对话已开启但缺少凭据或白名单，此时保存后也不会真正生效。
  const blocked = settings.qqConversation && (!settings.qqReady || !settings.allowlistConfigured);

  return (
    <div className="space-y-4" data-testid="ops-agent-settings">
      <section aria-label="QQ 远程对话" className="space-y-2">
        <div className="flex items-center justify-between gap-2 rounded-lg border border-slate-200 bg-white px-3 py-2">
          <div className="flex items-start gap-2">
            <MessageCircle className="mt-0.5 h-3.5 w-3.5 shrink-0 text-slate-400" />
            <div>
              <p className="text-xs font-bold text-slate-800">QQ 远程对话</p>
              <p className="text-[10px] leading-4 text-slate-400">白名单内的 QQ 消息直接进入运营 Agent，回复同步回 QQ</p>
            </div>
          </div>
          <button
            type="button"
            role="switch"
            aria-checked={settings.qqConversation}
            aria-label="QQ 远程对话"
            onClick={/* 点击切换 QQ 远程对话开关草稿。 */ () => settings.setQQConversation(!settings.qqConversation)}
            className={`flex h-5 w-9 shrink-0 items-center rounded-full p-0.5 transition-colors ${settings.qqConversation ? 'justify-end bg-brand-500' : 'justify-start bg-slate-300'}`}
          >
            <span className="h-4 w-4 rounded-full bg-white shadow-sm" />
          </button>
        </div>

        {!settings.qqReady ? (
          <p className="flex items-center gap-1.5 rounded-lg bg-warning-50 px-2.5 py-1.5 text-[11px] font-semibold text-warning-800">
            <AlertTriangle className="h-3 w-3 shrink-0" />
            机器人凭据未配置，通道不会生效
            {onNavigate ? (
              <button type="button" onClick={/* 点击跳转连接器页补齐 QQ 凭据。 */ () => onNavigate('connectors')} className="ml-auto shrink-0 font-bold underline">
                去连接器
              </button>
            ) : null}
          </p>
        ) : null}
        {settings.qqReady && !settings.allowlistConfigured ? (
          <p className="flex items-center gap-1.5 rounded-lg bg-warning-50 px-2.5 py-1.5 text-[11px] font-semibold text-warning-800">
            <ShieldAlert className="h-3 w-3 shrink-0" />
            白名单为空，所有发送者都会被拒绝
          </p>
        ) : null}
        {blocked ? (
          <p className="rounded-lg bg-danger-50 px-2.5 py-1.5 text-[11px] font-bold text-danger-700" role="alert">
            开关已开启但条件不足，保存后仍不会接收 QQ 消息
          </p>
        ) : null}
      </section>

      <section aria-label="推送通道" className="space-y-2">
        <div className="flex items-baseline justify-between gap-2">
          <h3 className="text-[11px] font-bold text-slate-500">推送通道（可多选）</h3>
          <span className="text-[10px] text-slate-400">已选 {settings.push.pushChannelIDs.length}</span>
        </div>
        {settings.channels.length === 0 ? (
          <p className="rounded-lg border border-dashed border-slate-200 px-3 py-2 text-[11px] text-slate-400">
            还没有通知渠道
            {onNavigate ? (
              <button type="button" onClick={/* 点击跳转连接器页新增通知渠道。 */ () => onNavigate('connectors')} className="ml-1 font-bold text-brand-600 underline">
                去新增
              </button>
            ) : null}
          </p>
        ) : (
          <ul className="space-y-1">
            {settings.channels.map(/* channel 是当前渲染的可选渠道。 */ channel => {
              // checked 表示该渠道是否已被选为推送目标。
              const checked = settings.push.pushChannelIDs.includes(channel.id);
              return (
                <li key={channel.id}>
                  <label className={`flex cursor-pointer items-center gap-2 rounded-lg border px-2.5 py-1.5 transition-colors ${checked ? 'border-brand-200 bg-brand-50' : 'border-slate-200 bg-white hover:border-brand-200'}`}>
                    <input
                      type="checkbox"
                      checked={checked}
                      onChange={/* 勾选变化直接写入推送渠道集合。 */ event => settings.setPushChannel(channel.id, event.target.checked)}
                      aria-label={`推送通道 ${channel.name}`}
                      className="h-3.5 w-3.5 accent-brand"
                    />
                    <span className="min-w-0 flex-1 truncate text-xs font-semibold text-slate-800">{channel.name}</span>
                    <span className="shrink-0 rounded bg-slate-100 px-1.5 py-0.5 text-[10px] font-bold text-slate-500">{channelTypeLabel(channel.type)}</span>
                    {!channel.enabled ? <span className="shrink-0 text-[10px] font-bold text-warning-700">已停用</span> : null}
                  </label>
                </li>
              );
            })}
          </ul>
        )}
        <p className="text-[10px] leading-4 text-slate-400">未启用的渠道即使勾选也不会收到推送。</p>
      </section>

      <section aria-label="推送内容" className="space-y-1.5">
        <h3 className="text-[11px] font-bold text-slate-500">推送内容</h3>
        {([
          { key: 'reply' as const, label: 'Agent 回复', hint: '每次回合的最终回复正文（截断到 600 字）', checked: settings.push.pushReply },
          { key: 'actions' as const, label: '待确认动作', hint: '写操作提案与编号，可在任意端回复「确认 编号」', checked: settings.push.pushActions },
          { key: 'failures' as const, label: '回合失败', hint: '模型超时、预算耗尽等失败原因', checked: settings.push.pushFailures },
        ]).map(/* item 是当前渲染的推送类别。 */ item => (
          <label key={item.key} className="flex cursor-pointer items-start gap-2 rounded-lg px-1 py-1 hover:bg-slate-50">
            <input
              type="checkbox"
              checked={item.checked}
              onChange={/* 勾选变化直接写入对应类别。 */ event => settings.setPushKind(item.key, event.target.checked)}
              aria-label={`推送 ${item.label}`}
              className="mt-0.5 h-3.5 w-3.5 accent-brand"
            />
            <span>
              <span className="block text-xs font-semibold text-slate-800">{item.label}</span>
              <span className="block text-[10px] leading-4 text-slate-400">{item.hint}</span>
            </span>
          </label>
        ))}
      </section>

      {settings.error ? (
        <p className="rounded-lg border border-danger-100 bg-danger-50 px-2.5 py-1.5 text-[11px] font-semibold text-danger-700" role="alert">{settings.error}</p>
      ) : null}
      {settings.notice ? (
        <p className="flex items-center gap-1 rounded-lg border border-success-100 bg-success-50 px-2.5 py-1.5 text-[11px] font-semibold text-success-700" role="status">
          <CheckCircle2 className="h-3 w-3" />
          {settings.notice}
        </p>
      ) : null}

      <div className="flex items-center gap-2">
        <button
          type="button"
          onClick={/* 点击保存推送绑定与 QQ 开关。 */ () => void settings.save()}
          disabled={!settings.dirty || settings.saving}
          className="inline-flex items-center gap-1.5 rounded-lg bg-brand-500 px-3 py-1.5 text-xs font-bold text-white transition-colors hover:bg-brand-600 disabled:cursor-not-allowed disabled:bg-slate-300"
        >
          {settings.saving ? <Loader2 className="h-3 w-3 animate-spin" /> : <Send className="h-3 w-3" />}
          保存 Agent 设置
        </button>
        {settings.dirty ? <span className="text-[10px] text-slate-400">有未保存改动</span> : null}
      </div>
    </div>
  );
};

export default OpsAgentSettings;
