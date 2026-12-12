import { Bell,Check,CheckCheck,Loader2,Plus,RefreshCw,ShieldAlert,X } from 'lucide-react';
import React,{ useMemo,useState } from 'react';
import { SectionHeader } from '../../../../shared/ui/SectionHeader';
import { NotificationChannelList } from './NotificationChannelList';
import { NotificationChannelModal } from './NotificationChannelModal';
import { NotificationEventList } from './NotificationEventList';
import { NotificationLevelTabs } from './NotificationLevelTabs';
import { useSystemAlertChannels } from '../hooks';
import { countUnreadByLevel,filterEventsByLevel } from '../notificationLevels';
import type { NotificationLevelFilter } from '../notificationLevels';
import { systemAlertEvents } from '../state';
import { useNotificationEvents } from '../useNotificationEvents';

// SystemScopePanel 承载系统作用域的系统事件列表与管理员共享的系统告警渠道配置。
export const SystemScopePanel: React.FC = () => {
  // events 提供系统级事件列表与已读动作。
  const events = useNotificationEvents('system');
  // channels 提供系统告警渠道的列表、编辑弹窗与渠道动作。
  const channels = useSystemAlertChannels();
  // filter 是当前选中的级别分类。
  const [filter, setFilter] = useState<NotificationLevelFilter>('all');
  // counts 按级别统计当前系统事件列表中的未读条数。
  const counts = useMemo(/* countsFactory 基于最新事件列表重算各档未读。 */ () => countUnreadByLevel(events.items), [events.items]);
  // visibleItems 是按当前分类过滤后的系统事件列表。
  const visibleItems = useMemo(/* visibleFactory 基于最新事件与分类生成可见列表。 */ () => filterEventsByLevel(events.items, filter), [events.items, filter]);
  // refreshAll 同时刷新系统事件与系统告警渠道。
  const refreshAll = async () => {
    await Promise.all([events.load(), channels.loadChannels()]);
  };
  // refreshing 表示任一数据源仍在读取。
  const refreshing = events.loading || channels.loading;

  return (
    <div className="space-y-10">
      <section className="space-y-4">
        <div className="inline-flex items-center gap-1.5 rounded-lg bg-slate-100 px-2.5 py-1 text-xs font-bold text-slate-700">
          <ShieldAlert className="h-3.5 w-3.5" />
          归属 · 实例
        </div>
        <SectionHeader
          icon={ShieldAlert}
          tone="slate"
          title="系统事件"
          description="进程与实例级告警；不归属任何租户账号。"
          actions={(
            <button
              type="button"
              onClick={/* 点击后并行重载系统事件与渠道。 */ () => void refreshAll()}
              disabled={refreshing}
              className="flex items-center gap-2 rounded-xl bg-gray-100 px-4 py-2 font-bold text-gray-700 transition-colors hover:bg-gray-200 disabled:cursor-not-allowed disabled:opacity-50"
            >
              <RefreshCw className={`h-4 w-4${refreshing ? ' animate-spin' : ''}`} />
              刷新
            </button>
          )}
        />
        <NotificationLevelTabs value={filter} counts={counts} onChange={setFilter} />

        <div className="flex flex-wrap items-center justify-between gap-3">
          <span className="text-sm text-gray-600">未读 {events.unreadCount} 条</span>
          <button
            type="button"
            onClick={/* 点击后标记全部系统事件已读。 */ () => void events.markAllRead()}
            disabled={events.marking || events.unreadCount === 0}
            className="inline-flex items-center gap-2 rounded-xl bg-brand px-4 py-2 text-sm font-bold text-white transition-opacity disabled:cursor-not-allowed disabled:opacity-50"
          >
            <CheckCheck className="h-4 w-4" />
            全部标记已读
          </button>
        </div>
        {events.error && <div className="rounded-xl bg-danger-50 px-4 py-3 text-sm text-danger-700">{events.error}</div>}
        {events.loading ? (
          <div className="flex justify-center py-12"><Loader2 className="h-8 w-8 animate-spin text-brand" /></div>
        ) : (
          <NotificationEventList
            items={visibleItems}
            marking={events.marking}
            onMarkRead={/* 单条系统事件已读入口。 */ eventID => void events.markRead(eventID)}
            emptyText={filter === 'all' ? '暂无系统告警' : '该分类下暂无系统告警'}
          />
        )}
      </section>

      <section className="space-y-4">
        <SectionHeader
          icon={Bell}
          tone="slate"
          title="系统告警渠道"
          description="仅管理员可见；只订阅实例级事件，不影响租户通知渠道。"
        />
        <div className="flex justify-end">
          <button type="button" onClick={/* 打开系统告警渠道新建弹窗。 */ () => channels.openCreate()} className="ios-btn-primary flex items-center gap-2 rounded-xl px-5 py-2.5 font-bold">
            <Plus className="h-4 w-4" />
            新建渠道
          </button>
        </div>
        {channels.loading ? (
          <div className="flex justify-center py-12"><Loader2 className="h-8 w-8 animate-spin text-brand" /></div>
        ) : (
          <NotificationChannelList
            channels={channels.channels}
            testingId={channels.testingId}
            onEdit={channels.openEdit}
            onDelete={channels.handleDelete}
            onToggleEnabled={channels.handleToggleEnabled}
            onTest={channels.handleTest}
          />
        )}
      </section>

      <NotificationChannelModal
        showModal={channels.showModal}
        editing={channels.editing}
        form={channels.form}
        setForm={channels.setForm}
        saving={channels.saving}
        savedCredentialKeys={channels.savedCredentialKeys}
        resetCredentialState={channels.resetCredentialState}
        onClose={channels.closeModal}
        onSave={channels.handleSave}
        events={systemAlertEvents}
      />

      {channels.toast && (
        <div className={`fixed bottom-8 left-1/2 z-[10000] flex -translate-x-1/2 items-center gap-2 rounded-xl px-5 py-3 text-sm font-bold text-white shadow-lg animate-fade-in ${channels.toast.type === 'success' ? 'bg-success-500' : 'bg-danger-500'}`}>
          {channels.toast.type === 'success' ? <Check className="h-4 w-4" /> : <X className="h-4 w-4" />}
          {channels.toast.text}
        </div>
      )}
    </div>
  );
};

export default SystemScopePanel;
