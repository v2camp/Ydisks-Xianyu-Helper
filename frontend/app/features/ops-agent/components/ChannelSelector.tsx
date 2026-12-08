import { Globe, MessageCircle } from 'lucide-react';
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

/** ChannelSelector 以列表呈现 Web 与后续接入通道的状态，供通道设置抽屉使用。 */
export const ChannelSelector: React.FC<ChannelSelectorProps> = ({ channels, loading = false, error = '' }) => (
  <div className="space-y-1.5" data-testid="channel-selector">
    {loading && channels.length === 0 ? <p className="text-xs text-slate-400" role="status">读取中...</p> : null}
    {error ? <p className="text-xs text-danger-600">{error}</p> : null}
    {channels.map(/* channel 是当前渲染的通道状态。 */ channel => {
      // isWeb 表示当前通道是否为 Web 后台对话。
      const isWeb = channel.channel === 'web';
      // available 表示该通道当前是否可用。
      const available = isWeb && channel.available;
      return (
        <div
          key={channel.channel}
          data-testid={`channel-${channel.channel}`}
          className="flex items-center gap-2.5 rounded-lg border border-slate-200 bg-white px-3 py-2"
        >
          <span className={`flex h-7 w-7 shrink-0 items-center justify-center rounded-lg ${available ? 'bg-success-100 text-success-700' : 'bg-slate-100 text-slate-500'}`}>
            {isWeb ? <Globe className="h-3.5 w-3.5" /> : <MessageCircle className="h-3.5 w-3.5" />}
          </span>
          <div className="min-w-0 flex-1">
            <p className="truncate text-xs font-bold text-slate-800">{channel.label || channel.channel}</p>
            <p className="truncate text-[10px] text-slate-400">{isWeb ? '后台对话通道' : '后续接入'}</p>
          </div>
          <span className={`shrink-0 rounded-full px-2 py-0.5 text-[10px] font-bold ${available ? 'bg-success-100 text-success-700' : 'bg-slate-100 text-slate-500'}`}>
            {isWeb ? (channel.available ? '可用' : channelStatusLabel(channel.status)) : `${channelStatusLabel(channel.status)} · 后续接入`}
          </span>
        </div>
      );
    })}
  </div>
);

export default ChannelSelector;
