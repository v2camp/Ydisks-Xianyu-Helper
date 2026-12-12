// @vitest-environment jsdom
import { cleanup,fireEvent,render,screen } from '@testing-library/react';
import { afterEach,expect,test,vi } from 'vitest';
import type { NotificationEvent } from '../models';
import { emptyNotificationForm } from '../state';
import type { NotificationEventsState } from '../useNotificationEvents';
import NotificationCenter from './NotificationCenter';

// testMocks 在模块求值前创建事件与渠道 Hook 替身。
const { useNotificationEventsMock,useSystemAlertChannelsMock } = vi.hoisted(
  // hoistedMocksFactory 在模块求值前创建两个 Hook 替身。
  () => ({
    useNotificationEventsMock: vi.fn(),
    useSystemAlertChannelsMock: vi.fn(),
  }),
);

vi.mock('../useNotificationEvents', /* eventsModuleMock 替换真实请求逻辑。 */ () => ({
  useNotificationEvents: /* useEventsStub 返回当前替身实现。 */ () => useNotificationEventsMock(),
}));

vi.mock('../hooks', /* hooksModuleMock 只替换页面测试用到的渠道 Hook。 */ () => ({
  useSystemAlertChannels: /* useChannelsStub 返回当前渠道替身实现。 */ () => useSystemAlertChannelsMock(),
}));

// channelState 是系统告警渠道 Hook 的确定性空状态，避免管理员作用域测试发起真实请求。
const channelState = {
  channels: [], loading: false, toast: null, testingId: null, showModal: false,
  form: emptyNotificationForm(), editing: null, saving: false, savedCredentialKeys: [], loadError: null,
  loadChannels: vi.fn(/* loadChannelsStub 是渠道加载的空动作替身。 */ async () => undefined), openCreate: vi.fn(), openEdit: vi.fn(),
  closeModal: vi.fn(), handleSave: vi.fn(/* handleSaveStub 是渠道保存的空动作替身。 */ async () => undefined), handleDelete: vi.fn(),
  handleToggleEnabled: vi.fn(), handleTest: vi.fn(), resetCredentialState: vi.fn(),
  setForm: vi.fn(),
};

afterEach(/* cleanupDom 隔离每个用例创建的 DOM 与调用记录。 */ () => {
  cleanup();
  useNotificationEventsMock.mockReset();
  useSystemAlertChannelsMock.mockReset();
});

// resolveNothing 是页面测试共用的空异步动作实现。
const resolveNothing = async (): Promise<void> => undefined;

// makeEvent 构造一条用于筛选断言的通知事件。
const makeEvent = (id: string, level: string, title: string): NotificationEvent => ({
  id, scope: 'tenant', event_type: 'system_error', level, title, body: '原因：测试\n建议：处理', read: true, created_at: 0,
});

// createState 构造一份完整的通知事件状态，items 由用例指定。
const createState = (items: NotificationEvent[]): NotificationEventsState => ({
  items, unreadCount: 0, loading: false, error: null, marking: false,
  load: vi.fn(resolveNothing), markRead: vi.fn(resolveNothing), markAllRead: vi.fn(resolveNothing),
});

// setupMocks 让事件与渠道替身在所有用例中返回可用默认状态。
const setupMocks = (items: NotificationEvent[] = []): void => {
  useNotificationEventsMock.mockReturnValue(createState(items));
  useSystemAlertChannelsMock.mockReturnValue(channelState);
};

test('通知中心默认显示全部事件，并可切换到仅看严重', /* 当前测试验证 info 噪音可被筛选、critical 与 warn 始终可见。 */ () => {
  setupMocks([
    makeEvent('1', 'info', '求评价超时'),
    makeEvent('2', 'warn', '账号掉线'),
    makeEvent('3', 'critical', '需要人工处理'),
  ]);
  render(<NotificationCenter />);
  expect(screen.getByText('求评价超时')).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: '仅看严重' }));
  expect(screen.queryByText('求评价超时')).toBeNull();
  expect(screen.getByText('账号掉线')).toBeTruthy();
  expect(screen.getByText('需要人工处理')).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: '显示全部事件' }));
  expect(screen.getByText('求评价超时')).toBeTruthy();
});

test('仅看严重在没有任何严重事件时展示空态提示', /* 当前测试验证筛选空态有明确文案，而不是误导为「暂无通知事件」。 */ () => {
  setupMocks([makeEvent('1', 'info', '求评价超时')]);
  render(<NotificationCenter />);
  fireEvent.click(screen.getByRole('button', { name: '仅看严重' }));
  expect(screen.getByText('没有严重告警')).toBeTruthy();
});

test('四档分类标签按级别过滤事件', /* 当前测试验证点击警告标签后只显示警告级别事件。 */ () => {
  setupMocks([
    makeEvent('1', 'info', '提示事件'),
    makeEvent('2', 'warn', '警告事件'),
    makeEvent('3', 'critical', '严重事件'),
  ]);
  render(<NotificationCenter />);
  fireEvent.click(screen.getByRole('tab', { name: /警告/ }));
  expect(screen.queryByText('提示事件')).toBeNull();
  expect(screen.queryByText('严重事件')).toBeNull();
  expect(screen.getByText('警告事件')).toBeTruthy();
});

test('跳转载荷自动选中对应分类并回调消费确认', /* 当前测试验证 logo 徽章跳转载荷落到选中标签。 */ () => {
  setupMocks([
    makeEvent('1', 'info', '提示事件'),
    makeEvent('2', 'critical', '严重事件'),
  ]);
  // handledHandler 记录跳转载荷已被页面消费。
  const handledHandler = vi.fn();
  render(<NotificationCenter initialTarget={{ level: 'critical', requestId: 1 }} onInitialTargetHandled={handledHandler} />);
  expect(screen.getByRole('tab', { name: /严重/ }).getAttribute('aria-selected')).toBe('true');
  expect(screen.queryByText('提示事件')).toBeNull();
  expect(screen.getByText('严重事件')).toBeTruthy();
  expect(handledHandler).toHaveBeenCalledTimes(1);
});

test('非管理员看不到系统告警作用域入口', /* 当前测试验证系统作用域标签只对管理员可见。 */ () => {
  setupMocks();
  render(<NotificationCenter />);
  expect(screen.getByRole('tab', { name: /我的通知/ })).toBeTruthy();
  expect(screen.queryByRole('tab', { name: /系统告警/ })).toBeNull();
});

test('管理员可切到系统作用域并看到系统事件与渠道分区', /* 当前测试验证单页内的作用域切换承载原系统告警页内容。 */ () => {
  setupMocks();
  render(<NotificationCenter isAdmin />);
  fireEvent.click(screen.getByRole('tab', { name: /系统告警/ }));
  expect(screen.getByText('系统事件')).toBeTruthy();
  expect(screen.getByText('系统告警渠道')).toBeTruthy();
  expect(screen.queryByText('最近事件')).toBeNull();
});

test('系统作用域切回租户后仍展示租户事件', /* 当前测试验证往返切换不会丢失租户视图。 */ () => {
  setupMocks([makeEvent('1', 'info', '租户事件')]);
  render(<NotificationCenter isAdmin />);
  fireEvent.click(screen.getByRole('tab', { name: /系统告警/ }));
  fireEvent.click(screen.getByRole('tab', { name: /我的通知/ }));
  expect(screen.getByText('租户事件')).toBeTruthy();
  expect(screen.getByText('最近事件')).toBeTruthy();
});
