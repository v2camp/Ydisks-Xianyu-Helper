import ReactDOMServer from 'react-dom/server';
import { describe,expect,test } from 'vitest';
import type { NotificationChannel } from './connectors/api';
import type { SystemSettings } from './settings/api';
import { CardIcon } from './cards/components/CardIcon';
import { BatchPhaseIndicator } from './items/components/BatchPhaseIndicator';
import { NotificationChannelList } from './connectors/components/NotificationChannelList';
import { NotificationEventSelector } from './connectors/components/NotificationEventSelector';
import { NotificationSmtpFields } from './connectors/components/NotificationSmtpFields';
import { OrderFilterBar } from './orders/components/OrderFilterBar';
import type { AutomationRunIssue,DeferredAutomationIssue } from './rules/api';
import { AutomationIssuePanel } from './rules/components/AutomationIssuePanel';

// render 将 React 展示组件转换为静态 HTML，验证不依赖浏览器 DOM 的渲染分支。
const render = (element: React.ReactElement): string => ReactDOMServer.renderToStaticMarkup(element);

// noopEventToggle 是静态渲染测试使用的通知事件回调占位实现。
const noopEventToggle = (): void => undefined;

// noopFilterChange 是静态渲染测试使用的订单状态回调占位实现。
const noopFilterChange = (): void => undefined;

// resolveAccountName 是静态渲染测试使用的账号展示名称解析器。
const resolveAccountName = (id: string): string => id === 'account-1' ? '测试账号' : id;

// noopSearchChange 是静态渲染测试使用的订单搜索回调占位实现。
const noopSearchChange = (): void => undefined;

// noopChannelAction 是静态渲染测试使用的通知渠道操作占位实现。
const noopChannelAction = (): void => undefined;

// noopRunResolution 是静态渲染测试使用的自动化运行处理占位实现。
const noopRunResolution = (): void => undefined;

// noopDeferredResolution 是静态渲染测试使用的延迟任务处理占位实现。
const noopDeferredResolution = (): void => undefined;

// noopDismissAll 是静态渲染测试使用的批量忽略占位实现。
const noopDismissAll = (): void => undefined;

// noopSmtpUpdate 是静态渲染测试使用的 SMTP 配置更新占位实现。
const noopSmtpUpdate = (): void => undefined;

// noopPasswordToggle 是静态渲染测试使用的密码显隐更新占位实现。
const noopPasswordToggle = (): void => undefined;

describe('前端纯展示组件', /* 当前回调处理无浏览器依赖的展示组件断言。 */ () => {
  test('卡密图标覆盖各交付类型', /* 当前回调处理库存图标类型分支。 */ () => {
    expect(render(<CardIcon type="text" />)).toContain('text-brand-500');
    expect(render(<CardIcon type="image" />)).toContain('text-accent-500');
    expect(render(<CardIcon type="api" />)).toContain('text-brand-500');
    expect(render(<CardIcon type={'unknown' as never} />)).toContain('text-gray-500');
  });

  test('批量阶段指示器只高亮当前阶段', /* 当前回调处理批量发布步骤样式分支。 */ () => {
    // markup 是预检阶段批量指示器生成的静态 HTML。
    const markup = render(<BatchPhaseIndicator phase="preview" />);
    expect(markup).toContain('1 上传');
    expect(markup).toContain('2 预检');
    expect(markup).toContain('bg-brand-600 text-white');
    expect(markup.match(/bg-brand-600 text-white/g)).toHaveLength(1);
  });

  test('通知事件选择器渲染已选与未选事件', /* 当前回调处理通知事件列表的选择状态。 */ () => {
    // selected 是包含一个已选事件的通知选择器静态 HTML。
    const selected = render(<NotificationEventSelector selectedEvents={['account_offline']} onToggleEvent={noopEventToggle} />);
    expect(selected).toContain('掉线通知');
    expect(selected).toContain('border-brand bg-brand-50');
    expect(selected).toContain('账号异常（未分类）');
    expect(selected).toContain('border-gray-100 hover:border-gray-300');
  });

  test('通知渠道列表覆盖空列表、停用和测试中状态', /* 当前回调处理通知渠道摘要和操作状态。 */ () => {
    // empty 是没有配置渠道时的空状态静态 HTML。
    const empty = render(<NotificationChannelList channels={[]} testingId="" onEdit={noopChannelAction} onDelete={noopChannelAction} onToggleEnabled={noopChannelAction} onTest={noopChannelAction} />);
    expect(empty).toContain('还没有配置任何通知渠道');
    // embeddedEmpty 是折叠卡内的空列表，空态由卡片正文承担，列表本身不渲染。
    const embeddedEmpty = render(<NotificationChannelList channels={[]} testingId="" variant="embedded" onEdit={noopChannelAction} onDelete={noopChannelAction} onToggleEnabled={noopChannelAction} onTest={noopChannelAction} />);
    expect(embeddedEmpty).toBe('');
    // channel 是覆盖配置摘要和停用展示的最小渠道对象。
    const channel: NotificationChannel = { id: 'channel-1', name: '测试 Bark', type: 'bark', config: { server_url: 'https://api.day.app', device_key: 'device-key' }, event_types: ['system_error'], enabled: false };
    // list 是渠道列表生成的静态 HTML。
    const list = render(<NotificationChannelList channels={[channel]} testingId="channel-1" onEdit={noopChannelAction} onDelete={noopChannelAction} onToggleEnabled={noopChannelAction} onTest={noopChannelAction} />);
    expect(list).toContain('测试 Bark');
    expect(list).toContain('已停用');
    expect(list).toContain('账号异常（未分类）');
    expect(list).toContain('animate-spin');
  });

  test('SMTP 字段覆盖密码显隐、端口与传输方式回显', /* 当前回调处理当前用户邮件配置的展示分支。 */ () => {
    // smtp 是覆盖 TLS/SSL 和发件人回填的用户级邮件配置；服务端以字符串返回布尔与端口，这里按归一后的类型构造。
    const smtp: SystemSettings = { smtp_server: 'smtp.example.com', smtp_port: 465, smtp_user: 'sender@example.com', smtp_password: 'secret', smtp_use_tls: false, smtp_use_ssl: true };
    // hiddenMarkup 是密码隐藏时的静态 HTML。
    const hiddenMarkup = render(<NotificationSmtpFields smtp={smtp} setSmtp={noopSmtpUpdate} showPassword={false} setShowPassword={noopPasswordToggle} />);
    expect(hiddenMarkup).toContain('type="password"');
    expect(hiddenMarkup).toContain('value="465"');
    expect(hiddenMarkup).toContain('smtp.example.com');
    // savingMarkup 是密码显示时的静态 HTML。
    const savingMarkup = render(<NotificationSmtpFields smtp={smtp} setSmtp={noopSmtpUpdate} showPassword setShowPassword={noopPasswordToggle} />);
    expect(savingMarkup).toContain('type="text"');
    // 归一后的布尔值必须真实回显：STARTTLS 关闭、SSL 直连开启。
    expect(hiddenMarkup).toContain('aria-label="启用 STARTTLS"');
    expect(hiddenMarkup).not.toContain('aria-label="启用 STARTTLS" checked');
    expect(hiddenMarkup).toContain('aria-label="启用 SSL 直连" checked');
  });

  test('自动化异常面板渲染运行异常和延迟任务操作', /* 当前回调处理人工核对面板的异常分支。 */ () => {
    // runIssue 是允许继续、重试和终止的运行异常。
    const runIssue: AutomationRunIssue = { id: 1, cookie_id: 'account-1', order_id: 'order-1', trigger_type: 'order_paid', error_message: '发送结果未知', issue_kind: 'external_result_unknown', allowed_resolutions: ['continue', 'retry', 'cancel'], action_cursor: 1, sent_count: 1, updated_at: '2026-08-15T00:00:00Z' };
    // deferredIssue 是达到重试上限的延迟任务异常，携带定位用的业务上下文与会话标识。
    const deferredIssue: DeferredAutomationIssue = { id: 2, cookie_id: 'account-1', trigger_type: 'order_created', error_message: '未知角色事件暂缺本地卖家事实', attempt_count: 5, updated_at: '2026-08-15T00:00:00Z', chat_id: 'chat-1', order_id: '', item_id: '', buyer_id: 'buyer-1', buyer_name: '书语听阁', item_title: '有声小说', event_text: '等待买家付款' };
    // noopOpenChat 是静态渲染测试使用的会话跳转占位实现。
    const noopOpenChat = (): void => undefined;
    // panel 是自动化异常面板生成的静态 HTML。
    const panel = render(<AutomationIssuePanel runs={[runIssue]} pendingTasks={[deferredIssue]} onResolveRun={noopRunResolution} onResolveDeferredTask={noopDeferredResolution} onDismissAllPendingTasks={noopDismissAll} dismissingAllPendingTasks={false} onOpenChat={noopOpenChat} />);
    expect(panel).toContain('需要人工处理的自动化任务');
    expect(panel).toContain('外部动作结果未知');
    expect(panel).toContain('已执行，继续下一步');
    expect(panel).toContain('未执行，安全重试');
    expect(panel).toContain('终止');
    expect(panel).toContain('重新入队');
    expect(panel).toContain('忽略');
    expect(panel).toContain('全部忽略');
    // 死信卡片暴露买家、商品、事件与失败原因，并提供会话跳转入口。
    expect(panel).toContain('书语听阁');
    expect(panel).toContain('有声小说');
    expect(panel).toContain('等待买家付款');
    expect(panel).toContain('拍下');
    expect(panel).toContain('原因：未知角色事件暂缺本地卖家事实');
    expect(panel).toContain('查看会话');
    // 没有跳转回调时不渲染会话入口，避免不可点击的按钮。
    const noJumpPanel = render(<AutomationIssuePanel runs={[]} pendingTasks={[deferredIssue]} onResolveRun={noopRunResolution} onResolveDeferredTask={noopDeferredResolution} onDismissAllPendingTasks={noopDismissAll} dismissingAllPendingTasks={false} />);
    expect(noJumpPanel).not.toContain('查看会话');
    // busyPanel 是批量忽略执行中的静态 HTML，用于验证按钮禁用状态。
    const busyPanel = render(<AutomationIssuePanel runs={[]} pendingTasks={[deferredIssue]} onResolveRun={noopRunResolution} onResolveDeferredTask={noopDeferredResolution} onDismissAllPendingTasks={noopDismissAll} dismissingAllPendingTasks />);
    expect(busyPanel).toContain('disabled');
    // clearPanel 是没有延迟任务异常的静态 HTML，用于验证批量忽略按钮不展示。
    const clearPanel = render(<AutomationIssuePanel runs={[runIssue]} pendingTasks={[]} onResolveRun={noopRunResolution} onResolveDeferredTask={noopDeferredResolution} onDismissAllPendingTasks={noopDismissAll} dismissingAllPendingTasks={false} />);
    expect(clearPanel).not.toContain('全部忽略');
  });

  test('订单筛选栏渲染状态、账号和关键词输入', /* 当前回调处理订单筛选工具栏的静态结构。 */ () => {
    // markup 是订单筛选栏生成的静态 HTML。
    const markup = render(<OrderFilterBar
      filter="paid"
      onFilterChange={noopFilterChange}
      accountFilter="account-1"
      onAccountFilterChange={noopFilterChange}
      accounts={[{ id: 'account-1', nickname: '测试账号', enabled: true, auto_confirm: false }]}
      accountName={resolveAccountName}
      searchText="订单"
      onSearchChange={noopSearchChange}
    />);
    expect(markup).toContain('已发货');
    expect(markup).toContain('测试账号');
    expect(markup).toContain('订单号/商品/买家');
    expect(markup).toContain('aria-label="按账号筛选订单"');
  });
});
