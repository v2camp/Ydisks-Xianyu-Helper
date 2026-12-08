import { Plus } from 'lucide-react';
import React from 'react';
import { CollapsibleCard } from '../../../../shared/ui/CollapsibleCard';
import type { NotificationChannel,NotificationChannelType } from '../api';
import { channelTypeStatus,notificationChannelTypes } from '../state';
import { NotificationChannelList } from './NotificationChannelList';

// NotificationChannelTypeCardProps 描述单类通知渠道折叠卡的受控输入。
export interface NotificationChannelTypeCardProps {
  // type 是该卡承载的渠道类型，同一类型下可以有多个实例。
  type: NotificationChannelType;
  // channels 是已按类型过滤的渠道实例。
  channels: NotificationChannel[];
  // loading 表示渠道列表仍在读取；为真时状态展示读取中，避免误报未配置。
  loading: boolean;
  // testingId 是当前正在测试发送的渠道 ID。
  testingId: string;
  // tested 表示本次会话内该类型已成功发送过测试通知。
  tested: boolean;
  // onCreate 以指定类型打开新建渠道弹窗。
  onCreate: (type: NotificationChannelType) => void;
  // onEdit 打开指定渠道的编辑弹窗。
  onEdit: (channel: NotificationChannel) => void;
  // onDelete 删除指定渠道。
  onDelete: (channel: NotificationChannel) => void | Promise<void>;
  // onToggleEnabled 切换指定渠道的启用状态。
  onToggleEnabled: (channel: NotificationChannel) => void | Promise<void>;
  // onTest 发送指定渠道的测试通知。
  onTest: (channel: NotificationChannel) => void | Promise<void>;
}

// NotificationChannelTypeCard 渲染一类通知渠道：收起时展示状态与实例摘要，展开后可编辑实例或新建。
export const NotificationChannelTypeCard: React.FC<NotificationChannelTypeCardProps> = ({
  type, channels, loading, testingId, tested, onCreate, onEdit, onDelete, onToggleEnabled, onTest,
}) => {
  // meta 是该渠道类型的静态字段、图标与指南。
  const meta = notificationChannelTypes[type];
  // status 是该类型在收起状态下展示的状态与摘要。
  const status = channelTypeStatus(channels, tested);

  return (
    <CollapsibleCard
      id={`channel-${type}`}
      icon={meta.icon}
      title={meta.label}
      description={meta.guide.note}
      tone={loading ? 'loading' : status.tone}
      statusText={loading ? '读取中' : status.text}
      summary={loading ? '正在读取已配置的渠道' : status.summary}
    >
      {channels.length === 0 ? (
        <p className="text-xs leading-5 text-gray-500">
          该类渠道尚未创建。展开后点击下方按钮即可新建；同一类型可创建多条，分别绑定不同群或收件人。
        </p>
      ) : (
        <NotificationChannelList
          channels={channels}
          testingId={testingId}
          variant="embedded"
          onEdit={onEdit}
          onDelete={onDelete}
          onToggleEnabled={onToggleEnabled}
          onTest={onTest}
        />
      )}
      <button
        type="button"
        onClick={/* 以当前卡的类型打开新建弹窗，省去重复选择类型。 */ () => onCreate(type)}
        className="inline-flex items-center gap-2 px-4 py-2 rounded-xl bg-brand-50 text-brand hover:bg-brand-100 font-bold text-sm transition-colors"
      >
        <Plus className="w-4 h-4" />
        新建{meta.label}渠道
      </button>
    </CollapsibleCard>
  );
};
