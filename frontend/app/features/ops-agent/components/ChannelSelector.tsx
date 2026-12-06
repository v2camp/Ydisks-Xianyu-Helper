import { Globe,MessageCircle } from 'lucide-react';
import React from 'react';

import type { OpsChannelView } from '../models';

/** ChannelSelectorProps 是通道选择器的输入契约。 */
export interface ChannelSelectorProps {
  /** channels 是服务端下发的通道状态列表。 */
  channels: OpsChannelView[];
  /** loading 表示通道状态是否正在读取。 */
  loading?: boolean;
  /** error 保存通道读取失败信息；空串表示无错误。 */
  error?: string;
}

/** CHANNEL_STATUS_LABELS 把通道状态映射为界面文案；未知状态回退原文。 */
const CHANNEL_STATUS_LABELS: Record<string, string> = {
  ready: '可用',
  unconfigured: '未配置',
  error: '异常',
};

/** channelStatusLabel 返回通道状态的中文展示文案。 */
const channelStatusLabel = (status: string): string => CHANNEL_STATUS_LABELS[status] ?? status;

/** ChannelSelector 展示 Web 与后续接入通道的状态；非 Web 通道统一标记为后续接入。 */
export const ChannelSelector: React.FC<ChannelSelectorProps> = ({ channels, loading = false, error = '' }) => (
  <div className="flex flex-wrap items-center gap-2 border-b border-slate-200 bg-white px-4 py-2.5" data-testid="channel-selector">
    <span className="text-xs font-bold text-slate-500">通道</span>
    {loading && channels.length === 0 ? <span className="text-xs text-slate-400">读取中...</span> : null}
    {error ? <span className="text-xs text-danger-600">{error}</span> : null}
    {channels.map(/* channel 是当前渲染的通道状态。 */ channel => {
      // isWeb 表示当前通道是否为 Web 后台对话。
      const isWeb = channel.channel === 'web';
      return (
        <span
          key={channel.channel}
          data-testid={`channel-${channel.channel}`}
          className={`inline-flex items-center gap-1 rounded-full px-2.5 py-1 text-[11px] font-bold ${isWeb && channel.available ? 'bg-success-100 text-success-700' : 'bg-slate-100 text-slate-500'}`}
        >
          {isWeb ? <Globe className="h-3 w-3" /> : <MessageCircle className="h-3 w-3" />}
          {channel.label || channel.channel}
          <span className="font-normal">
            {isWeb
              ? (channel.available ? '可用' : channelStatusLabel(channel.status))
              : `${channelStatusLabel(channel.status)} · 后续接入`}
          </span>
        </span>
      );
    })}
  </div>
);

export default ChannelSelector;
