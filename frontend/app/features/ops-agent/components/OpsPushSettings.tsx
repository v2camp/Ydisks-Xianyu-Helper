import { AlertTriangle, CheckCircle2, Loader2, Send } from 'lucide-react';
import React from 'react';
import type { UseOpsPushSettingsResult } from '../hooks';

/** OpsPushSettingsProps 是出站推送设置区的输入契约。 */
export interface OpsPushSettingsProps {
  /** settings 是推送绑定的读写状态与动作。 */
  settings: UseOpsPushSettingsResult;
  /** onNavigate 存在时可跳转到接入与通知页新增通知渠道。 */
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

/**
 * OpsPushSettings 渲染运营 Agent 的出站推送绑定。
 *
 * 边界：这里只决定「推给哪个渠道、推哪几类事件」，渠道本身在接入与通知页维护；
 * QQ 入站（命令与对话）不在此处配置，见 QQInboundSection。
 */
export const OpsPushSettings: React.FC<OpsPushSettingsProps> = ({ settings, onNavigate }) => (
  <div className="space-y-3" data-testid="ops-push-settings">
    <div className="flex items-baseline justify-between gap-2">
      <h4 className="text-[11px] font-bold text-slate-500">推送到哪些渠道（可多选）</h4>
      <span className="text-[10px] text-slate-400">已选 {settings.push.pushChannelIDs.length}</span>
    </div>

    {settings.channels.length === 0 ? (
      <p className="rounded-lg border border-dashed border-slate-200 px-3 py-2 text-[11px] leading-4 text-slate-400">
        还没有通知渠道
        {onNavigate ? (
          <button type="button" onClick={/* 点击跳转接入与通知页新增通知渠道。 */ () => onNavigate('connectors')} className="ml-1 font-bold text-brand-600 underline">
            去接入与通知页新增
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

    <h4 className="pt-1 text-[11px] font-bold text-slate-500">推送哪些内容</h4>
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
        onClick={/* 点击保存推送渠道与推送类别。 */ () => void settings.save()}
        disabled={!settings.dirty || settings.saving}
        className="inline-flex items-center gap-1.5 rounded-lg bg-brand-500 px-3 py-1.5 text-xs font-bold text-white transition-colors hover:bg-brand-600 disabled:cursor-not-allowed disabled:bg-slate-300"
      >
        {settings.saving ? <Loader2 className="h-3 w-3 animate-spin" /> : <Send className="h-3 w-3" />}
        保存推送设置
      </button>
      {settings.dirty ? (
        <span className="inline-flex items-center gap-1 text-[10px] text-warning-700">
          <AlertTriangle className="h-3 w-3" />
          有未保存改动
        </span>
      ) : null}
    </div>
  </div>
);

export default OpsPushSettings;
