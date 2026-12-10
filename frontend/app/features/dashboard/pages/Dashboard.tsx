import { Activity,AlertCircle,DollarSign,ExternalLink,Package,PackageCheck,ShoppingCart,TrendingUp,Users,Zap } from 'lucide-react';
import React,{ useState } from 'react';
import { Cell,Legend,Pie,PieChart,ResponsiveContainer,Tooltip } from 'recharts';
import { getDateRange,type TimeRange } from '../../../../dateRange';
import { formatLocalDateTime } from '../../../../dateTime';
import { OrderStatus } from '../api';
import { DashboardFilterBar } from '../components/DashboardFilterBar';
import { DashboardTrendChart } from '../DashboardTrendChart';
import { useDashboard } from '../hooks';

// cssColor 状态颜色样式。
const cssColor = (token: string, alpha?: number) => (
  alpha === undefined
    ? `rgb(var(--color-${token}))`
    : `rgb(var(--color-${token}) / ${alpha})`
);

// 状态徽章组件
export const StatusBadge: React.FC<{ /** status 表示状态。 */ status: OrderStatus }> = ({ status }) => {
  // styles 样式表：与订单列表一致，待办状态用警告色强调，履约完成用成功色，退款与取消分别用危险色与中性色。
  const styles = {
    processing: 'bg-brand-100 text-brand-700',
    pending_ship: 'bg-warning-500 text-white',
    shipped: 'bg-success-100 text-success-700',
    completed: 'bg-success-600 text-white',
    cancelled: 'bg-gray-100 text-gray-500',
    refunding: 'bg-danger-100 text-danger-600',
    unknown: 'bg-gray-100 text-gray-500',
  };

  // labels labels，负责当前功能中的对应处理。
  const labels = {
    processing: '处理中',
    pending_ship: '待发货',
    shipped: '已发货',
    completed: '已完成',
    cancelled: '已取消',
    refunding: '退款中',
    unknown: '未知',
  };

  return (
    <span className={`inline-flex items-center justify-center whitespace-nowrap px-3 py-1.5 rounded-lg text-xs leading-none font-bold ${styles[status] || styles.cancelled}`}>
      {labels[status] || status}
    </span>
  );
};

// StatCard 渲染单个指标卡片，采用紧凑排版以适配单行六列布局。
const StatCard: React.FC<{
  /** title 是卡片主标签，说明该指标的含义。 */
  title: string;
  /** value 是已格式化好的指标正文，含单位时由调用方拼接。 */
  value: string | number;
  /** icon 是左上角的线性图标组件。 */
  icon: React.ElementType;
  /** colorClass 是主色类，同时派生图标前景色与背景光晕。 */
  colorClass: string;
  /** trend 是可选趋势徽章文案，缺省时不渲染徽章。 */
  trend?: string;
  /** scopeHint 是可选口径补充说明，窄卡片下按单行截断。 */
  scopeHint?: string;
}> = ({ title, value, icon: Icon, colorClass, trend, scopeHint }) => (
  <div className="ios-card min-w-0 p-4 rounded-xl flex flex-col justify-between hover:translate-y-[-4px] transition-all duration-300 h-full relative overflow-hidden group border-0">
    <div className={`absolute -right-6 -top-6 w-24 h-24 ${colorClass} opacity-10 rounded-full group-hover:scale-125 transition-transform duration-500 blur-2xl`}></div>
    <div className="flex justify-between items-start gap-2 mb-3">
      <div className={`p-2 rounded-xl shrink-0 ${colorClass} bg-opacity-10 backdrop-blur-sm`}>
        <Icon className={`w-5 h-5 ${colorClass.replace('bg-', 'text-')}`} />
      </div>
      {trend && <span className="text-[10px] leading-none font-bold text-white bg-brand px-1.5 py-1 rounded-full flex items-center gap-1 shadow-sm whitespace-nowrap">
        <TrendingUp className="w-2.5 h-2.5" /> {trend}
      </span>}
    </div>
    <div className="relative z-10 min-w-0">
      <h3 className="text-2xl font-extrabold text-gray-900 tracking-tight font-feature-settings-tnum truncate" title={String(value)}>{value}</h3>
      <p className="text-gray-500 text-xs font-medium mt-1 truncate" title={title}>{title}</p>
      {scopeHint && <p className="text-[11px] text-gray-400 mt-0.5 truncate" title={scopeHint}>{scopeHint}</p>}
    </div>
  </div>
);

// Dashboard 渲染仪表盘页面组件。
const Dashboard: React.FC = () => {
  // [timeRange, 解构得到当前 Hook 返回的状态和操作函数。
  const [timeRange, setTimeRange] = useState<TimeRange>('7days');
  // [customStartDate, 解构得到当前 Hook 返回的状态和操作函数。
  const [customStartDate, setCustomStartDate] = useState('');
  // [customEndDate, 解构得到当前 Hook 返回的状态和操作函数。
  const [customEndDate, setCustomEndDate] = useState('');
  // [searchTerm, 解构得到当前 Hook 返回的状态和操作函数。
  const [searchTerm, setSearchTerm] = useState('');
  // [customRangeVersion, 解构得到当前 Hook 返回的状态和操作函数。
  const [customRangeVersion, setCustomRangeVersion] = useState(0);
  // [cookieID, 当前选中的闲鱼账号标识，空串表示全部账号。
  const [cookieID, setCookieID] = useState('');
  // dashboard 仪表盘数据。
  const dashboard = useDashboard({ range: timeRange, customStartDate, customEndDate, cookieID, customRangeVersion });
  // { 解构得到当前 Hook 返回的状态和操作函数。
  const { data, status, accounts, chartData, productSalesData, sourceData: sourceDataData, categoryData: categoryDataData, maxProductSales, trendPercent, selectedRangeLabel, refresh } = dashboard;
  // stats 统计概览数据。
  const stats = data?.stats || null;
  // analytics 统计分析数据。
  const analytics = data?.analytics || null;
  // validOrders 有效订单列表。
  const validOrders = data?.validOrders.orders || [];
  // validOrdersTotal 有效数据订单列表总数，负责当前功能中的对应处理。
  const validOrdersTotal = data?.validOrders.total || 0;
  // validOrdersTruncated 有效数据订单列表Truncated，负责当前功能中的对应处理。
  const validOrdersTruncated = data?.validOrders.truncated || false;
  // ordersLoading 订单加载状态。
  const ordersLoading = status.range === 'loading';
  // loadError 加载当前数据（错误）。
  const loadError = status.error;

  // 颜色配置
  const COLORS = [
    cssColor('brand'),
    cssColor('brand-highlight'),
    cssColor('success-500'),
    cssColor('warning-500'),
    cssColor('accent-500'),
  ];
  // formatCurrency 格式化金额函数。
  const formatCurrency = (value: number) => `¥${Number(value || 0).toLocaleString('zh-CN', { maximumFractionDigits: 2 })}`;

  if (loadError && (!stats || !analytics)) {
    return (
      <div className="p-8 flex flex-col items-center gap-3 text-danger-600">
        <AlertCircle className="w-8 h-8" />
        <span>{loadError}</span>
        <button type="button" className="ios-btn-primary px-4 py-2 rounded-xl" onClick={refresh}>重新加载</button>
      </div>
    );
  }
  if (!stats || !analytics) return <div className="p-8 flex justify-center text-gray-400"><Activity className="w-8 h-8 animate-spin text-brand" /></div>;
  // totalOrders 总数订单列表，负责当前功能中的对应处理。
  const totalOrders = analytics.revenue_stats.total_orders || 0;
  // totalAmount 订单总金额。
  const totalAmount = analytics.revenue_stats.total_amount || 0;

  // currentRangeDates 当前统计日期范围。
  let currentRangeDates;
  try {
    currentRangeDates = getDateRange(timeRange, new Date(), customStartDate, customEndDate);
  } catch {
    currentRangeDates = { startDate: customStartDate, endDate: customEndDate };
  }
  // selectedAccountName 是当前筛选账号的展示名，空串表示未限定账号。
  const selectedAccountName = cookieID ? accounts.find(/* account 是当前待匹配的账号候选项。 */ account => account.id === cookieID)?.name || cookieID : '全部账号';
  // filterSummary 是过滤器右侧展示的当前统计口径摘要。
  const filterSummary = `${currentRangeDates.startDate} 至 ${currentRangeDates.endDate} · ${selectedAccountName}`;
  // normalizedSearchTerm 归一化当前数据（d搜索条件Term）。
  const normalizedSearchTerm = searchTerm.trim().toLowerCase();
  // filteredValidOrders 过滤后的有效订单列表。
  const filteredValidOrders = validOrders.filter(/* 当前回调处理集合中的单个元素。 */ (order) =>
    order.order_id?.toLowerCase().includes(normalizedSearchTerm) ||
    order.item_id?.toLowerCase().includes(normalizedSearchTerm) ||
    order.item_title?.toLowerCase().includes(normalizedSearchTerm) ||
    order.buyer_id?.toLowerCase().includes(normalizedSearchTerm)
  );

  return (
    <div className="space-y-8 animate-fade-in">
      {loadError && (
        <div className="flex items-center justify-between gap-3 rounded-xl border border-danger-100 bg-danger-50 px-4 py-3 text-sm text-danger-700">
          <span>{loadError}</span>
          <button type="button" className="font-bold underline" onClick={refresh}>重试</button>
        </div>
      )}
      <div className="flex flex-col md:flex-row justify-between md:items-end gap-4">
        <div>
          <h2 className="text-4xl font-extrabold text-gray-900 tracking-tight">运营概览</h2>
          <p className="text-gray-500 mt-2 text-base">欢迎回来，以下是闲鱼店铺的实时经营数据。</p>
        </div>
        <div className="flex items-center gap-3">
          <div className="text-sm font-bold text-gray-700 bg-white px-5 py-2.5 rounded-full shadow-sm border border-gray-100 flex items-center gap-2">
            <span className="w-2.5 h-2.5 bg-success-500 rounded-full animate-pulse"></span>
            系统正常运行
          </div>
        </div>
      </div>

      <DashboardFilterBar
        range={timeRange}
        customStartDate={customStartDate}
        customEndDate={customEndDate}
        cookieID={cookieID}
        accounts={accounts}
        summary={filterSummary}
        onRangeChange={/* 当前回调在用户切换快捷区间时立即改变统计口径。 */ nextRange => setTimeRange(nextRange)}
        onCustomRangeApply={/* 当前回调在用户确认自定义区间后切换范围并递增版本触发重新请求。 */ (startDate, endDate) => {
          setCustomStartDate(startDate);
          setCustomEndDate(endDate);
          setTimeRange('custom');
          setCustomRangeVersion(/* 当前回调递增版本以应用新的自定义区间。 */ value => value + 1);
        }}
        onCookieChange={/* 当前回调在用户切换账号时改变过滤范围，下游全部数据随之重新请求。 */ nextCookieID => setCookieID(nextCookieID)}
      />

      {/* 经营指标与资源统计：六项指标同排一行，窄屏依次降为三列、两列 */}
      <div className="grid grid-cols-2 md:grid-cols-3 xl:grid-cols-6 gap-4">
        <StatCard
          title="累计营收 (CNY)"
          value={`¥${analytics.revenue_stats.total_amount.toLocaleString('zh-CN', { minimumFractionDigits: 2 })}`}
          icon={DollarSign}
          colorClass="bg-success-500"
          trend={trendPercent || undefined}
        />
        <StatCard
          title="活跃账号 / 总数"
          value={`${stats.active_cookies} / ${stats.total_cookies}`}
          icon={Users}
          colorClass="bg-brand-500"
          scopeHint="不受筛选影响"
        />
        <StatCard
          title="订单数"
          value={analytics.revenue_stats.total_orders.toLocaleString()}
          icon={ShoppingCart}
          colorClass="bg-brand-500"
          scopeHint="随筛选变化"
        />
        <StatCard
          title="卡券数量"
          value={stats.total_card_groups}
          icon={Package}
          colorClass="bg-accent-500"
          scopeHint={`可用卡密行 ${stats.available_stock_lines}`}
        />
        <StatCard
          title="模板数量"
          value={stats.total_delivery_templates}
          icon={PackageCheck}
          colorClass="bg-success-500"
          scopeHint="不受筛选影响"
        />
        <StatCard
          title="规则数量"
          value={stats.total_automation_rules}
          icon={Zap}
          colorClass="bg-warning-500"
          scopeHint="不受筛选影响"
        />
      </div>

      <DashboardTrendChart chartData={chartData} selectedRangeLabel={selectedRangeLabel} totalAmount={totalAmount} />

      {/* 商品销量排行和订单来源分布 */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-8">
        {/* 商品销量排行 */}
        <div className="ios-card p-6 rounded-xl">
          <h3 className="font-bold text-lg text-gray-900 mb-6">商品销量排行</h3>
          <div className="h-[280px]">
            {productSalesData.length === 0 ? (
              <div className="flex items-center justify-center h-full text-gray-400">暂无数据</div>
            ) : (
              <div className="h-full space-y-4 overflow-y-auto pr-2">
                {productSalesData.map(/* 当前回调处理集合中的单个元素。 */ (item, index) => (
                  <div key={`${item.name}-${index}`} className="space-y-2">
                    <div className="flex items-center justify-between gap-4">
                      <div className="flex items-center gap-3 min-w-0">
                        <span className={`w-7 h-7 rounded-xl flex items-center justify-center text-xs font-extrabold ${index < 3 ? 'bg-brand-600 text-white' : 'bg-gray-100 text-gray-500'}`}>
                          {index + 1}
                        </span>
                        <span className="font-bold text-gray-800 text-sm truncate">{item.name}</span>
                      </div>
                      <span className="font-mono text-sm font-extrabold text-gray-900">{item.sales} 单</span>
                    </div>
                    <div className="h-3 rounded-full bg-gray-100 overflow-hidden">
                      <div
                        className="h-full rounded-full bg-brand"
                        style={{ width: `${Math.max(8, (item.sales / maxProductSales) * 100)}%` }}
                      />
                    </div>
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>

        {/* 商品下单占比 */}
        <div className="ios-card p-6 rounded-xl">
          <h3 className="font-bold text-lg text-gray-900 mb-6">商品下单占比</h3>
          <div
            className="dashboard-pie-chart h-[280px] relative"
            role="img"
            aria-label={`商品下单占比，共 ${totalOrders} 单`}
          >
            {sourceDataData.length === 0 ? (
              <div className="flex items-center justify-center h-full text-gray-400">暂无数据</div>
            ) : (
              <>
                <ResponsiveContainer width="100%" height="100%">
                  <PieChart accessibilityLayer={false}>
                    <Pie
                      data={sourceDataData}
                      cx="50%"
                      cy="45%"
                      innerRadius={60}
                      outerRadius={90}
                      paddingAngle={2}
                      dataKey="value"
                      activeShape={{
                        outerRadius: 96,
                        stroke: 'none',
                        strokeWidth: 0,
                      }}
                      rootTabIndex={-1}
                      label={false}
                      labelLine={false}
                    >
                      {sourceDataData.map(/* 当前回调处理集合中的单个元素。 */ (entry, index) => (
                        <Cell key={`cell-${index}`} fill={entry.color} />
                      ))}
                    </Pie>
                    <Tooltip
                      formatter={/* 当前回调处理用户交互或异步状态变化。 */ (value) => `${Number(value || 0)} 单`}
                      wrapperStyle={{ zIndex: 30, outline: 'none' }}
                      contentStyle={{
                        backgroundColor: cssColor('white'),
                        border: `1px solid ${cssColor('neutral-200')}`,
                        borderRadius: '10px',
                        boxShadow: 'var(--shadow-md)'
                      }}
                    />
                    <Legend
                      verticalAlign="bottom"
                      height={36}
                      iconType="circle"
                      formatter={/* 当前回调处理用户交互或异步状态变化。 */ (value) => <span style={{ color: cssColor('neutral-500'), fontWeight: 500 }}>{value}</span>}
                    />
                  </PieChart>
                </ResponsiveContainer>
                <div className="pointer-events-none absolute inset-0 z-10 flex flex-col items-center justify-center pb-9">
                  <span className="text-2xl font-extrabold text-gray-900 tabular-nums">{totalOrders}</span>
                  <span className="text-xs font-medium text-gray-400 mt-0.5">总订单</span>
                </div>
              </>
            )}
          </div>
        </div>
      </div>

      {/* 收支明细和品类营收 */}
      <div className="grid grid-cols-1 lg:grid-cols-3 gap-8">
        {/* 参与统计的订单列表 */}
        <div className="lg:col-span-2 ios-card p-0 rounded-xl border-0 bg-white overflow-hidden flex flex-col">
          <div className="p-6 border-b border-gray-50 flex justify-between items-center bg-surface-muted">
			<div>
			  <h3 className="font-bold text-lg text-gray-900">参与统计的订单</h3>
			  {validOrdersTruncated && (
				<p className="text-xs text-warning-700 mt-1">当前显示最近 {validOrders.length} / {validOrdersTotal} 条，搜索仅覆盖已加载明细。</p>
			  )}
			</div>
            <div className="relative">
              <input
                placeholder="搜索订单号/商品/买家..."
                value={searchTerm}
                onChange={/* 当前回调处理用户交互或异步状态变化。 */ (e) => setSearchTerm(e.target.value)}
                className="pl-4 pr-4 py-2 rounded-xl bg-white border border-gray-100 text-sm focus:border-brand-400 outline-none w-48"
                type="text"
              />
            </div>
          </div>
          <div className="overflow-x-auto flex-1 max-h-[400px]">
            {ordersLoading ? (
              <div className="flex items-center justify-center py-20 text-gray-400">
                <Activity className="w-6 h-6 animate-spin mr-2" />
                加载中...
              </div>
            ) : filteredValidOrders.length === 0 ? (
              <div className="flex flex-col items-center justify-center py-16 px-8 text-center">
                <div className="w-14 h-14 rounded-2xl bg-gray-100 flex items-center justify-center mb-4">
                  <PackageCheck className="w-7 h-7 text-gray-300" />
                </div>
                {normalizedSearchTerm ? (
                  <>
                    <div className="text-sm font-extrabold text-gray-900">没有匹配的订单</div>
                    <div className="text-xs text-gray-400 mt-2 max-w-md">
                      当前共有 {validOrders.length} 单参与统计，但没有订单号、商品、买家匹配“{searchTerm}”。
                    </div>
                  </>
                ) : (
                  <>
                    <div className="text-sm font-extrabold text-gray-900">当前范围内没有参与统计的订单</div>
                    <div className="text-xs text-gray-400 mt-2 max-w-lg leading-6">
                      日期范围：{currentRangeDates.startDate} 至 {currentRangeDates.endDate}；
                      账号：{selectedAccountName}；
                      统计口径：待发货、已发货、已完成，且订单金额不为空。
                      当前统计卡片订单数：{analytics.revenue_stats.total_orders} 单。
                    </div>
                  </>
                )}
              </div>
            ) : (
              <table className="w-full min-w-[760px] text-left border-collapse">
                <thead>
                  <tr className="bg-white text-gray-400 text-xs font-bold uppercase tracking-wider border-b border-gray-50">
                    <th className="px-6 py-4">订单信息</th>
                    <th className="px-6 py-4">买家信息</th>
                    <th className="px-6 py-4">金额</th>
                    <th className="px-6 py-4 whitespace-nowrap">状态</th>
                    <th className="px-6 py-4 text-right">操作</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-gray-50">
                  {filteredValidOrders.map(/* 当前回调处理集合中的单个元素。 */ (order) => (
                      <tr key={order.order_id} className="hover:bg-warning-50/50 transition-colors group">
                        <td className="px-6 py-4">
                          <div className="flex items-center gap-3">
                            <div className="w-12 h-12 rounded-xl bg-gray-100 overflow-hidden shadow-sm border border-gray-100 flex-shrink-0">
                              <PackageCheck className="w-full h-full text-gray-300 p-2" />
                            </div>
                            <div className="min-w-0">
                              <div className="font-bold text-gray-900 text-sm line-clamp-1">
                                {order.item_title || order.item_id || '未知商品'}
                              </div>
                              <div className="text-xs text-gray-500 mt-1 font-mono">{order.order_id}</div>
                              <div className="text-xs text-gray-400 mt-0.5">数量: {order.quantity || 1}</div>
                            </div>
                          </div>
                        </td>
                        <td className="px-6 py-4">
                          <div className="text-sm font-bold text-gray-800">{order.buyer_id}</div>
                          {order.created_at && (
                            <div className="text-xs text-gray-400 mt-1">{formatLocalDateTime(order.created_at)}</div>
                          )}
                        </td>
                        <td className="px-6 py-4 text-base font-extrabold text-gray-900 font-feature-settings-tnum">
                          ¥{order.amount || '0.00'}
                        </td>
                        <td className="px-6 py-4 whitespace-nowrap">
                          <StatusBadge status={order.status || order.order_status || 'unknown'} />
                        </td>
                        <td className="px-6 py-4 text-right">
                          <a
                            href={`https://www.goofish.com/order-detail?orderId=${order.order_id}&role=seller`}
                            target="_blank"
                            rel="noopener noreferrer"
                            className="inline-flex text-gray-400 hover:text-brand-600 p-2 rounded-xl hover:bg-brand-50 transition-colors"
                            title="查看闲鱼详情"
                          >
                            <ExternalLink className="w-4 h-4" />
                          </a>
                        </td>
                      </tr>
                    ))}
                </tbody>
              </table>
            )}
          </div>
        </div>

        {/* 商品金额分析 */}
        <div className="ios-card p-6 rounded-xl bg-white">
          <h3 className="font-bold text-lg text-gray-900 mb-6">商品金额分析 (TOP5)</h3>
          {categoryDataData.length === 0 ? (
            <div className="flex items-center justify-center h-[300px] text-gray-400">暂无数据</div>
          ) : (
            <>
              <div
                className="dashboard-pie-chart h-[280px] relative"
                role="img"
                aria-label={`商品金额分析，总金额 ${formatCurrency(totalAmount)}`}
              >
                <ResponsiveContainer width="100%" height="100%">
                  <PieChart accessibilityLayer={false}>
                    <Pie
                      data={categoryDataData}
                      cx="50%"
                      cy="50%"
                      innerRadius={60}
                      outerRadius={92}
                      paddingAngle={2}
                      dataKey="value"
                      activeShape={{
                        outerRadius: 98,
                        stroke: 'none',
                        strokeWidth: 0,
                      }}
                      rootTabIndex={-1}
                      label={false}
                      labelLine={false}
                    >
                      {categoryDataData.map(/* 当前回调处理集合中的单个元素。 */ (entry, index) => (
                        <Cell key={`cell-${index}`} fill={entry.color || COLORS[index % COLORS.length]} />
                      ))}
                    </Pie>
                    <Tooltip
                      wrapperStyle={{ zIndex: 30, outline: 'none' }}
                      contentStyle={{
                        backgroundColor: cssColor('white'),
                        border: `1px solid ${cssColor('neutral-200')}`,
                        borderRadius: '6px',
                        boxShadow: 'var(--shadow-md)'
                      }}
                      formatter={/* 当前回调处理用户交互或异步状态变化。 */ (value) => `¥${Number(value || 0).toLocaleString()}`}
                    />
                  </PieChart>
                </ResponsiveContainer>
                <div className="pointer-events-none absolute inset-0 z-10 flex flex-col items-center justify-center">
                  <span className="text-lg font-extrabold text-gray-900 tabular-nums">{formatCurrency(totalAmount)}</span>
                  <span className="text-xs font-medium text-gray-400 mt-0.5">总金额</span>
                </div>
              </div>
              <div className="space-y-3 mt-4">
                {categoryDataData.map(/* 当前回调处理集合中的单个元素。 */ (cat) => (
                  <div key={cat.name} className="flex justify-between items-center gap-3 text-sm">
                    <div className="flex items-center gap-2 min-w-0 flex-1">
                      <div
                        className="w-3 h-3 rounded-full shrink-0"
                        style={{ backgroundColor: cat.color || COLORS[categoryDataData.indexOf(cat) % COLORS.length] }}
                      ></div>
                      <span className="text-gray-600 font-medium truncate" title={cat.name}>{cat.name}</span>
                    </div>
                    <div className="flex items-center gap-3 shrink-0 whitespace-nowrap">
                      <span className="font-bold text-gray-900">¥{cat.value.toLocaleString()}</span>
                      <span className="text-xs text-gray-500 bg-gray-100 px-2 py-0.5 rounded">{cat.percentage}%</span>
                    </div>
                  </div>
                ))}
              </div>
            </>
          )}
        </div>
      </div>
    </div>
  );
};

export default Dashboard;
