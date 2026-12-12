import React,{ lazy,Suspense,useEffect,useState } from 'react';
import type { Item } from '../features/items/api';
import Sidebar from '../../shared/ui/Sidebar';
import type { NotificationBadgeLevel } from '../../shared/ui/NotificationBadges';
import { useChatTitleNotification } from '../features/chat/titleNotification';
import type { NotificationFilterTarget } from '../features/connectors/notificationLevels';
import { useNotificationBadges } from '../features/connectors/useNotificationBadges';
import { getHealth } from '../features/system/api';
import type { BuildInfo } from '../features/system/types';

// DeliveryRuleTarget 描述商品页跳转到自动化规则页时需要携带的目标信息。
export interface DeliveryRuleTarget {
  // cookieId 表示目标闲鱼账号标识。
  cookieId: string;
  // itemId 表示目标商品标识。
  itemId: string;
  // requestId 用于区分连续发起的跳转请求。
  requestId: number;
}

// ChatFocusTarget 描述规则页跳转到在线聊天并聚焦指定会话的目标信息。
export interface ChatFocusTarget {
  // cookieId 表示目标闲鱼账号标识。
  cookieId: string;
  // chatId 表示目标会话标识。
  chatId: string;
  // requestId 用于区分连续发起的跳转请求。
  requestId: number;
}

// ChatFocusRequest 描述规则页发起的会话聚焦目标，不含应用壳附加的请求序号。
export interface ChatFocusRequest {
  // cookieId 表示目标闲鱼账号标识。
  cookieId: string;
  // chatId 表示目标会话标识。
  chatId: string;
}

// AuthenticatedShellProps 描述认证后应用壳需要的导航、权限和联动回调。
export interface AuthenticatedShellProps {
  // activeTab 表示当前正在展示的业务页面标识。
  activeTab: string;
  // isAdmin 表示当前会话是否拥有管理员权限。
  isAdmin: boolean;
  // collapsed 表示侧边栏是否处于折叠状态。
  collapsed: boolean;
  // deliveryRuleTarget 表示待传递给规则页的商品发货目标。
  deliveryRuleTarget?: DeliveryRuleTarget;
  // notificationFilterTarget 表示 logo 徽章发起的通知分类跳转目标。
  notificationFilterTarget?: NotificationFilterTarget;
  // chatFocusTarget 表示规则页死信卡片发起的会话聚焦跳转目标。
  chatFocusTarget?: ChatFocusTarget;
  // onToggleCollapsed 负责切换侧边栏折叠状态。
  onToggleCollapsed: () => void;
  // onNavigate 负责切换业务页面并同步外部路由。
  onNavigate: (tab: string) => void;
  // onLogout 负责注销当前会话并清理认证状态。
  onLogout: () => void;
  // onConfigureDelivery 负责接收商品页发起的规则配置目标。
  onConfigureDelivery: (target: DeliveryRuleTarget) => void;
  // onDeliveryTargetHandled 负责确认规则页已经消费跳转目标。
  onDeliveryTargetHandled: () => void;
  // onSelectNotificationLevel 负责接收 logo 徽章点击并跳转到对应通知分类。
  onSelectNotificationLevel: (level: NotificationBadgeLevel) => void;
  // onNotificationFilterHandled 负责确认通知页已经消费分类跳转目标。
  onNotificationFilterHandled: () => void;
  // onOpenChat 负责接收规则页发起的会话聚焦跳转目标。
  onOpenChat: (target: ChatFocusTarget) => void;
  // onChatFocusHandled 负责确认聊天页已经消费会话聚焦目标。
  onChatFocusHandled: () => void;
}

// Dashboard 是按需加载的仪表盘页面，避免首屏同步载入图表依赖。
const Dashboard = lazy(/* Dashboard 页面按路由激活时加载。 */ () => import('../features/dashboard/pages/Dashboard'));
// AccountList 是按需加载的账号管理页面，避免未访问时载入账号弹窗和二维码代码。
const AccountList = lazy(/* AccountList 页面按路由激活时加载。 */ () => import('../features/accounts/pages/AccountList'));
// OrderList 是按需加载的订单页面，避免首屏载入订单导入与刷新代码。
const OrderList = lazy(/* OrderList 页面按路由激活时加载。 */ () => import('../features/orders/pages/OrderList'));
// CardList 是按需加载的卡密页面，避免首屏载入卡密批量处理代码。
const CardList = lazy(/* CardList 页面按路由激活时加载。 */ () => import('../features/cards/pages/CardList'));
// ItemList 是按需加载的商品页面，避免首屏载入商品发布编辑器代码。
const ItemList = lazy(/* ItemList 页面按路由激活时加载。 */ () => import('../features/items/pages/ItemList'));
// PublishSpecsEditor 在商品页面中按需加载，保持规格编辑器与商品主分片解耦。
const PublishSpecsEditor = lazy(/* 规格编辑器随商品页面路由加载。 */ () => import('../features/items/components/PublishSpecsEditor').then(/* module 提供规格编辑器的具名导出。 */ module => ({ default: module.PublishSpecsEditor })));
// PublishImagesEditor 在商品页面中按需加载，避免图片编辑交互增大商品主分片。
const PublishImagesEditor = lazy(/* 图片编辑器随商品页面路由加载。 */ () => import('../features/items/components/PublishImagesEditor').then(/* module 提供图片编辑器的具名导出。 */ module => ({ default: module.PublishImagesEditor })));
// Settings 是按需加载的系统设置页面，仅在管理员访问时加载。
const Settings = lazy(/* Settings 页面按路由激活时加载。 */ () => import('../features/settings/pages/Settings'));
// CustomerAgentPanel 是聊天抽屉内的客服配置面板，按需加载以免进入聊天主分片。
const CustomerAgentPanel = lazy(/* 客服配置面板在抽屉切到配置页签时加载。 */ () => import('../features/settings/components/CustomerAgentPanel'));
// OpsAgent 是按需加载的运营 Agent 页面，仅在管理员访问时加载。
const OpsAgent = lazy(/* OpsAgent 页面按路由激活时加载。 */ () => import('../features/ops-agent/pages/OpsAgent'));
// QQInboundSection 在运营页打开通道抽屉后按需加载，避免 QQ 接入与会话代码进入运营主分片。
const QQInboundSection = lazy(/* QQ 接入配置区随通道抽屉打开后加载。 */ () => import('../features/ops-agent/components/QQInboundSection'));
// Rules 是按需加载的自动化规则页面，避免首屏载入规则编辑器代码。
const Rules = lazy(/* Rules 页面按路由激活时加载。 */ () => import('../features/rules/pages/Rules'));
// DeliveryTemplates 是按需加载的发货模板管理页面。
const DeliveryTemplates = lazy(/* DeliveryTemplates 页面按路由激活时加载。 */ () => import('../features/delivery-templates/pages/DeliveryTemplates'));
// ProductProfiles 是按需加载的货品档案管理页面。
const ProductProfiles = lazy(/* ProductProfiles 页面按路由激活时加载。 */ () => import('../features/product-profiles/pages/ProductProfiles'));
// Knowledge 是按需加载的知识库管理页面。
const Knowledge = lazy(/* Knowledge 页面按路由激活时加载。 */ () => import('../features/knowledge/pages/Knowledge'));
// Connectors 是按需加载的接入与通知页面（平台凭据 + 通知渠道），避免首屏载入连接器配置代码。
const Connectors = lazy(/* Connectors 页面按路由激活时加载。 */ () => import('../features/connectors/pages/Connectors'));
// NotificationCenter 是按需加载的租户站内通知中心。
const NotificationCenter = lazy(/* NotificationCenter 页面按路由激活时加载。 */ () => import('../features/connectors/pages/NotificationCenter'));
// SystemAlerts 是按需加载的管理员系统告警页面。
const SystemAlerts = lazy(/* SystemAlerts 页面按路由激活时加载。 */ () => import('../features/connectors/pages/SystemAlerts'));
// Chat 是按需加载的聊天页面，避免未访问时载入聊天历史和 WebSocket 视图。
const Chat = lazy(/* Chat 页面按路由激活时加载。 */ () => import('../features/chat/pages/Chat'));

// PageLoading 展示路由页面代码加载期间的统一占位状态。
const PageLoading: React.FC = () => (
  <div className="flex min-h-[24rem] items-center justify-center" role="status" aria-label="正在加载页面">
    <div className="h-8 w-8 animate-spin rounded-full border-4 border-brand/20 border-t-brand" />
  </div>
);

// AppContentProps 描述页面组合器接收的路由和跨页面联动状态。
export interface AppContentProps {
  // activeTab 表示当前需要渲染的业务页面标识。
  activeTab: string;
  // isAdmin 表示当前会话是否允许访问管理员页面。
  isAdmin: boolean;
  // deliveryRuleTarget 表示商品页传递给规则页的目标信息。
  deliveryRuleTarget?: DeliveryRuleTarget;
  // notificationFilterTarget 表示 logo 徽章传给通知页的分类跳转目标。
  notificationFilterTarget?: NotificationFilterTarget;
  // chatFocusTarget 表示规则页传给聊天页的会话聚焦目标。
  chatFocusTarget?: ChatFocusTarget;
  // onConfigureDelivery 负责接收商品页面发起的规则配置目标。
  onConfigureDelivery: (target: DeliveryRuleTarget) => void;
  // onDeliveryTargetHandled 负责确认规则页已经消费跳转目标。
  onDeliveryTargetHandled: () => void;
  // onNotificationFilterHandled 负责确认通知页已经消费分类跳转目标。
  onNotificationFilterHandled?: () => void;
  // onOpenChat 负责接收规则页发起的会话聚焦跳转目标，由应用壳附加请求序号。
  onOpenChat?: (target: ChatFocusTarget) => void;
  // onChatFocusHandled 负责确认聊天页已经消费会话聚焦目标。
  onChatFocusHandled?: () => void;
  // onNavigate 是可选的跨页跳转入口，由壳层注入；页面据此渲染指向其他配置页的依赖跳转，缺省时页面只展示依赖状态。
  onNavigate?: (tab: string) => void;
  // productProfilePanel 是注入聊天抽屉的货品档案节点，以紧凑模式渲染全局事实源。
  productProfilePanel?: React.ReactNode;
  // knowledgePanel 是注入聊天抽屉的知识库节点，以紧凑模式渲染全局事实源。
  knowledgePanel?: React.ReactNode;
}

// AppContent 按当前导航标识选择业务页面，并隔离页面代码的动态加载边界。
export const AppContent: React.FC<AppContentProps> = ({
  activeTab,
  isAdmin,
  deliveryRuleTarget,
  notificationFilterTarget,
  chatFocusTarget,
  onConfigureDelivery,
  onDeliveryTargetHandled,
  onNotificationFilterHandled,
  onOpenChat,
  onChatFocusHandled,
  onNavigate,
  productProfilePanel,
  knowledgePanel,
}) => {
  // handleConfigureDelivery 将商品页面对象转换成路由壳使用的最小联动载荷。
  const handleConfigureDelivery = (item /* item 表示用户选择的商品。 */: Item) => {
    onConfigureDelivery({
      cookieId: item.cookie_id,
      itemId: item.item_id,
      requestId: Date.now(),
    });
  };

  // handleOpenChat 为规则页会话目标附加请求序号后交给应用壳导航。
  const handleOpenChat = (target: ChatFocusRequest): void => {
    onOpenChat?.({ ...target, requestId: Date.now() });
  };

  // renderPage 根据当前页面标识选择唯一的业务页面组件。
  const renderPage = () => {
    switch (activeTab) {
      case 'dashboard': return <Dashboard />;
      case 'accounts': return <AccountList />;
      case 'chat': return (
        <Chat
          focusTarget={chatFocusTarget}
          onFocusHandled={onChatFocusHandled}
          customerAgentConfig={isAdmin ? (
            <Suspense fallback={<div className="py-6 text-center text-xs text-slate-400" role="status">客服配置加载中…</div>}>
              <CustomerAgentPanel onNavigate={onNavigate} />
            </Suspense>
          ) : undefined}
          productProfilePanel={productProfilePanel}
          knowledgePanel={knowledgePanel}
        />
      );
      case 'orders': return <OrderList />;
      case 'cards': return <CardList />;
      case 'items': return <ItemList onConfigureDelivery={handleConfigureDelivery} publishSpecsEditor={PublishSpecsEditor} publishImagesEditor={PublishImagesEditor} />;
      case 'rules': return <Rules
        initialDeliveryTarget={deliveryRuleTarget}
        onDeliveryTargetHandled={onDeliveryTargetHandled}
        onOpenChat={onOpenChat ? handleOpenChat : undefined}
      />;
      case 'delivery-templates': return <DeliveryTemplates />;
      case 'connectors': return <Connectors />;
      case 'notifications': return <NotificationCenter initialTarget={notificationFilterTarget} onInitialTargetHandled={onNotificationFilterHandled} />;
      case 'system-alerts': return isAdmin ? <SystemAlerts /> : <Dashboard />;
      case 'settings': return isAdmin ? <Settings /> : <Dashboard />;
      case 'ops-agent': return isAdmin ? <OpsAgent onNavigate={onNavigate} QQInbound={QQInboundSection} /> : <Dashboard />;
      default: return <Dashboard />;
    }
  };

  return (
    <Suspense fallback={<PageLoading />}>
      {renderPage()}
    </Suspense>
  );
};

// IMMERSIVE_TABS 是自带两栏工作区、需要铺满主区的页面标识：这类页面不需要外层留白与底部留白。
const IMMERSIVE_TABS = new Set(['chat', 'ops-agent']);

// AuthenticatedShell 组合认证后的侧边栏、主内容区域和页面动态加载边界。
const AuthenticatedShell: React.FC<AuthenticatedShellProps> = ({
  activeTab,
  isAdmin,
  collapsed,
  deliveryRuleTarget,
  notificationFilterTarget,
  chatFocusTarget,
  onToggleCollapsed,
  onNavigate,
  onLogout,
  onConfigureDelivery,
  onDeliveryTargetHandled,
  onSelectNotificationLevel,
  onNotificationFilterHandled,
  onOpenChat,
  onChatFocusHandled,
}) => {
  // buildInfo 保存壳层加载的公开构建版本，侧边栏保持为无请求的共享展示组件。
  const [buildInfo, setBuildInfo] = useState<BuildInfo>({ version: 'dev', commit: 'unknown' });
  // hasUnreadChatMessage 保存侧边栏在线聊天入口的服务端/实时聚合未读状态，不因导航动作改变。
  const { hasUnreadChatMessage } = useChatTitleNotification();
  // badges 保存壳层加载的租户通知三档未读数，供 logo 徽章展示并在通知变更后刷新。
  const badges = useNotificationBadges();

  useEffect(/* effect 在壳层挂载时读取版本信息，并在卸载时中止尚未完成的请求。 */ () => {
    // controller 取消壳层卸载后不再需要的健康检查请求。
    const controller = new AbortController();
    getHealth({ signal: controller.signal })
      .then(/* response 是健康接口返回的公开构建标识。 */ response => setBuildInfo({
        version: String(response.version || 'dev'),
        commit: String(response.commit || 'unknown'),
      }))
      .catch(/* error 是健康检查失败原因，取消请求不需要改变默认展示版本。 */ error => {
        if (error instanceof DOMException && error.name === 'AbortError') return;
      });
    return /* cleanup 在壳层卸载时释放健康检查请求。 */ () => controller.abort();
  }, []);

  return (
    <div className="flex min-h-screen bg-canvas text-ink">
    <Sidebar
      activeTab={activeTab}
      isAdmin={isAdmin}
      collapsed={collapsed}
      onToggleCollapsed={onToggleCollapsed}
      onNavigate={onNavigate}
      onLogout={onLogout}
      buildInfo={buildInfo}
      hasUnreadChatMessage={hasUnreadChatMessage}
      notificationCounts={badges.counts}
      onSelectNotificationLevel={onSelectNotificationLevel}
    />

    <main className={`h-screen min-w-0 flex-1 overflow-x-hidden overflow-y-auto scroll-smooth transition-[margin] duration-300 ${collapsed ? 'ml-16' : 'ml-64'} ${IMMERSIVE_TABS.has(activeTab) ? 'p-4 md:p-6' : 'p-8 md:p-12'}`}>
      {/* 主内容区域的背景装饰不参与交互，避免遮挡业务页面。 */}
      <div className="fixed top-0 right-0 -z-10 h-[800px] w-[800px] pointer-events-none rounded-full bg-gradient-to-bl from-blue-50 to-transparent opacity-60 blur-[120px]" />

      <div className={`${IMMERSIVE_TABS.has(activeTab) ? 'mx-auto max-w-[1680px]' : 'mx-auto max-w-[1400px] pb-10'}`}>
        <AppContent
          activeTab={activeTab}
          isAdmin={isAdmin}
          deliveryRuleTarget={deliveryRuleTarget}
          notificationFilterTarget={notificationFilterTarget}
          chatFocusTarget={chatFocusTarget}
          onConfigureDelivery={onConfigureDelivery}
          onDeliveryTargetHandled={onDeliveryTargetHandled}
          onNotificationFilterHandled={onNotificationFilterHandled}
          onOpenChat={onOpenChat}
          onChatFocusHandled={onChatFocusHandled}
          onNavigate={onNavigate}
          productProfilePanel={
            <Suspense fallback={<div className="py-6 text-center text-xs text-slate-400" role="status">货品档案加载中…</div>}>
              <ProductProfiles embedded />
            </Suspense>
          }
          knowledgePanel={
            <Suspense fallback={<div className="py-6 text-center text-xs text-slate-400" role="status">知识库加载中…</div>}>
              <Knowledge embedded />
            </Suspense>
          }
        />
      </div>
    </main>
    </div>
  );
};

export default AuthenticatedShell;
