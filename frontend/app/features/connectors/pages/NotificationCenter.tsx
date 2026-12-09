import { AlertTriangle,Bell,CheckCheck,Loader2,RefreshCw } from 'lucide-react';
import React,{ useEffect,useMemo,useState } from 'react';
import { PageHeader } from '../../../../shared/ui/PageHeader';
import { PageShell } from '../../../../shared/ui/PageShell';
import { SectionHeader } from '../../../../shared/ui/SectionHeader';
import { NotificationEventList } from '../components/NotificationEventList';
import { NotificationLevelTabs } from '../components/NotificationLevelTabs';
import { countUnreadByLevel,filterEventsByLevel } from '../notificationLevels';
import type { NotificationFilterTarget,NotificationLevelFilter } from '../notificationLevels';
import { useNotificationEvents } from '../useNotificationEvents';

/** NotificationCenterProps 描述通知中心接收的跨页分类跳转载荷。 */
export interface NotificationCenterProps {
  /** initialTarget 是 logo 徽章带来的分类跳转目标，消费后由父级清除。 */
  initialTarget?: NotificationFilterTarget;
  /** onInitialTargetHandled 在分类载荷已应用到选中态后通知父级清除一次性载荷。 */
  onInitialTargetHandled?: () => void;
}

// NotificationCenter 展示当前用户的租户站内通知事件、未读状态与已读动作。
const NotificationCenter: React.FC<NotificationCenterProps> = ({ initialTarget, onInitialTargetHandled }) => {
  // events 提供当前用户的租户事件列表与已读动作。
  const events = useNotificationEvents('tenant');
  // filter 是当前选中的级别分类。
  const [filter, setFilter] = useState<NotificationLevelFilter>('all');
  // importantOnly 表示是否只显示需要关注的严重与警告事件，与分类标签互斥。
  const [importantOnly, setImportantOnly] = useState(false);

  useEffect(
    // initialTargetEffect 把 logo 徽章带来的分类应用到选中态并清除一次性载荷。
    () => {
      if (!initialTarget) return;
      setFilter(initialTarget.level);
      setImportantOnly(false);
      onInitialTargetHandled?.();
    },
    [initialTarget, onInitialTargetHandled],
  );

  // counts 按级别统计当前事件列表中的未读条数。
  const counts = useMemo(/* countsFactory 基于最新事件列表重算各档未读。 */ () => countUnreadByLevel(events.items), [events.items]);
  // visibleItems 是按当前分类或严重快捷筛选后的事件列表。
  const visibleItems = useMemo(
    // visibleFactory 在两种互斥筛选模式下生成可见列表。
    () => importantOnly
      ? events.items.filter(/* item 是当前待筛选的事件。 */ item => item.level === 'critical' || item.level === 'warn')
      : filterEventsByLevel(events.items, filter),
    [events.items, filter, importantOnly],
  );

  // handleFilterChange 切换分类标签并退出严重快捷筛选，保证两种筛选互斥。
  const handleFilterChange = (next: NotificationLevelFilter): void => {
    setFilter(next);
    setImportantOnly(false);
  };

  return (
    <PageShell>
      <PageHeader
        icon={Bell}
        title="通知中心"
        subtitle="当前用户的闲鱼账号事件；外发渠道在接入与通知页配置"
        actions={(
          <button
            type="button"
            onClick={/* 点击后重读当前用户事件。 */ () => void events.load()}
            disabled={events.loading}
            className="flex items-center gap-2 rounded-xl bg-gray-100 px-4 py-2 font-bold text-gray-700 transition-colors hover:bg-gray-200 disabled:cursor-not-allowed disabled:opacity-50"
          >
            <RefreshCw className={`h-4 w-4${events.loading ? ' animate-spin' : ''}`} />
            刷新
          </button>
        )}
      />

      <section className="space-y-4">
        <SectionHeader
          icon={Bell}
          tone="brand"
          title="最近事件"
          description="站内历史不受账号静音影响；静音只停止外部渠道推送。"
        />

        <NotificationLevelTabs value={filter} counts={counts} onChange={handleFilterChange} />

        <div className="flex flex-wrap items-center justify-between gap-3">
          <span className="text-sm text-gray-600">未读 {events.unreadCount} 条</span>
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={/* 点击后切换严重告警快捷筛选并回到全部分类。 */ () => {
                setImportantOnly(/* current 是切换前的筛选状态。 */ current => !current);
                setFilter('all');
              }}
              className={`inline-flex items-center gap-2 rounded-xl px-4 py-2 text-sm font-bold transition-colors ${importantOnly ? 'bg-warning-100 text-warning-700' : 'bg-gray-100 text-gray-700 hover:bg-gray-200'}`}
            >
              <AlertTriangle className="h-4 w-4" />
              {importantOnly ? '显示全部事件' : '仅看严重'}
            </button>
            <button
              type="button"
              onClick={/* 点击后标记全部事件已读。 */ () => void events.markAllRead()}
              disabled={events.marking || events.unreadCount === 0}
              className="inline-flex items-center gap-2 rounded-xl bg-brand px-4 py-2 text-sm font-bold text-white transition-opacity disabled:cursor-not-allowed disabled:opacity-50"
            >
              <CheckCheck className="h-4 w-4" />
              全部标记已读
            </button>
          </div>
        </div>

        {events.error && <div className="rounded-xl bg-danger-50 px-4 py-3 text-sm text-danger-700">{events.error}</div>}

        {events.loading ? (
          <div className="flex justify-center py-20"><Loader2 className="h-8 w-8 animate-spin text-brand" /></div>
        ) : (
          <NotificationEventList
            items={visibleItems}
            marking={events.marking}
            onMarkRead={/* 单条事件已读入口。 */ eventID => void events.markRead(eventID)}
            emptyText={importantOnly ? '没有严重告警' : filter === 'all' ? '暂无通知事件' : '该分类下暂无通知事件'}
          />
        )}
      </section>
    </PageShell>
  );
};

export default NotificationCenter;
