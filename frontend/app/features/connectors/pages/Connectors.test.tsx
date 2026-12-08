// @vitest-environment jsdom
import { cleanup,fireEvent,render,screen,within } from '@testing-library/react';
import { afterEach,beforeEach,describe,expect,test,vi } from 'vitest';
import type { ConnectorsState } from '../types';
import type { UserIntegrationsState } from '../../../../shared/async/useUserIntegrations';
import Connectors from './Connectors';

// useConnectorsMock 是页面测试使用的通知 Hook 替身，让页面只依赖受控的状态输入。
const { useConnectorsMock,useUserIntegrationsMock } = vi.hoisted(/* hoistedHookMock 在模块求值前创建两个 Hook 替身。 */ () => ({
  useConnectorsMock: vi.fn(),
  useUserIntegrationsMock: vi.fn(),
}));

vi.mock('../hooks', /* useConnectorsModuleMock 用替身替换真实请求逻辑。 */ () => ({
  useConnectors: /* useConnectorsStub 返回当前替身实现。 */ () => useConnectorsMock(),
}));

vi.mock('../../../../shared/async/useUserIntegrations', /* userIntegrationsModuleMock 用替身替换用户集成请求逻辑。 */ () => ({
  useUserIntegrations: /* userIntegrationsStub 返回当前替身实现。 */ () => useUserIntegrationsMock(),
}));

afterEach(/* cleanupDom 隔离每个用例创建的 DOM。 */ () => cleanup());

// emptyForm 是渠道弹窗使用的空表单，页面测试不修改它。
const emptyForm: ConnectorsState['form'] = { name: '', type: 'bark', enabled: true, config: {}, event_types: [] };

// resolveNothing 是页面测试共用的空异步动作实现，避免每个替身各写一个匿名函数。
const resolveNothing = async (): Promise<void> => undefined;

// createState 构造一份完整的通知页面状态，overrides 用于覆盖当前用例关心的字段。
const createState = (overrides: Partial<ConnectorsState> = {}): ConnectorsState => ({
  channels: [], loading: false, loadError: '', showModal: false, editing: null, saving: false, testingId: '', toast: null, testedTypes: {},
  savedCredentialKeys: [], form: emptyForm,
  setForm: vi.fn(),
  loadChannels: vi.fn(resolveNothing),
  openCreate: vi.fn(), openEdit: vi.fn(resolveNothing), closeModal: vi.fn(), resetCredentialState: vi.fn(), showToast: vi.fn(),
  handleSave: vi.fn(resolveNothing), handleDelete: vi.fn(resolveNothing),
  handleToggleEnabled: vi.fn(resolveNothing), handleTest: vi.fn(resolveNothing),
  ...overrides,
});

// createIntegrations 构造一份完整的用户集成配置状态。
const createIntegrations = (overrides: Partial<UserIntegrationsState> = {}): UserIntegrationsState => ({
  settings: {}, loading: false, loadError: '', saveState: 'idle', saveScope: 'default', saving: false, saveError: '',
  setSettings: vi.fn(), load: vi.fn(resolveNothing), save: vi.fn(resolveNothing), saveStateFor: vi.fn<UserIntegrationsState['saveStateFor']>(/* scope 是配置卡标识，替身默认一律空闲。 */ () => 'idle'), resetSaveState: vi.fn(),
  ...overrides,
});

describe('Connectors 页面', /* 当前测试组验证连接器页面的收起布局、状态回显、读取态、错误态与单卡保存。 */ () => {
  beforeEach(/* resetHookMock 清空上一条用例的调用记录。 */ () => {
    useConnectorsMock.mockReset();
    useUserIntegrationsMock.mockReset();
    useUserIntegrationsMock.mockReturnValue(createIntegrations());
  });

  test('页面使用统一外壳并把全部渠道类型与集成配置渲染为收起卡', /* 当前测试验证默认展示所有可配置项，而不是只给「还没有渠道」的空态。 */ () => {
    useConnectorsMock.mockReturnValue(createState());
    render(<Connectors />);
    expect(useConnectorsMock).toHaveBeenCalledWith();
    expect(screen.getByRole('heading', { name: '连接器' })).toBeTruthy();
    expect(screen.getByText('通知渠道')).toBeTruthy();
    expect(screen.getByText('当前用户的集成配置')).toBeTruthy();
    // 八类通知渠道各自成卡，收起时全部展示「未配置」，入口不再隐藏在空态后面。
    for (const /* type 是当前待断言的渠道类型标识。 */ type of ['bark', 'dingtalk', 'feishu', 'wechat', 'webhook', 'telegram', 'email', 'qq']) {
      expect(screen.getByTestId(`collapsible-status-channel-${type}`).textContent).toBe('未配置');
    }
    expect(screen.getByTestId('collapsible-status-integration-ai').textContent).toBe('未配置');
    expect(screen.getByTestId('collapsible-status-integration-qqbot').textContent).toBe('未配置');
    expect(screen.getByTestId('collapsible-status-integration-smtp').textContent).toBe('未配置');
    // 收起状态下保存条不渲染，避免未展开就先出现一排保存按钮。
    expect(screen.queryByRole('button', { name: '保存 AI 配置' })).toBeNull();
    expect(screen.getByRole('button', { name: /刷新/ })).toBeTruthy();
  });

  test('渠道与集成配置首次读取中时展示加载态且刷新按钮禁用', /* 当前测试验证读取中先于就绪判定，避免误报未配置。 */ () => {
    useConnectorsMock.mockReturnValue(createState({ loading: true }));
    useUserIntegrationsMock.mockReturnValue(createIntegrations({ loading: true }));
    render(<Connectors />);
    expect(screen.getAllByText('加载中...').length).toBeGreaterThanOrEqual(2);
    // refreshButton 是读取中的页头刷新按钮，必须禁用以免重复触发。
    expect((screen.getByRole('button', { name: /刷新/ }) as HTMLButtonElement).disabled).toBe(true);
  });

  test('读取失败时错误可见并可分别重新读取', /* 当前测试验证静默失败已被可见错误与重试入口替代。 */ () => {
    // state 是渠道列表读取失败场景的页面状态。
    const state = createState({ loadError: '读取通知渠道失败，请重试' });
    // integrations 是集成配置读取失败场景的页面状态。
    const integrations = createIntegrations({ loadError: '读取集成配置失败，请重试' });
    useConnectorsMock.mockReturnValue(state);
    useUserIntegrationsMock.mockReturnValue(integrations);
    render(<Connectors />);
    expect(screen.getByText('读取通知渠道失败，请重试')).toBeTruthy();
    expect(screen.getByText('读取集成配置失败，请重试')).toBeTruthy();
    // retryButtons 是按顺序排列的两个「重新读取」入口。
    const retryButtons = screen.getAllByRole('button', { name: '重新读取' });
    fireEvent.click(retryButtons[0]);
    expect(state.loadChannels).toHaveBeenCalledTimes(1);
    fireEvent.click(retryButtons[1]);
    expect(integrations.load).toHaveBeenCalledTimes(1);
  });

  test('页头刷新同时重载通知渠道与集成配置', /* 当前测试验证刷新按钮绑定两个数据源。 */ () => {
    // state 是可点击刷新场景的通知状态。
    const state = createState();
    // integrations 是可点击刷新场景的集成配置状态。
    const integrations = createIntegrations();
    useConnectorsMock.mockReturnValue(state);
    useUserIntegrationsMock.mockReturnValue(integrations);
    render(<Connectors />);
    fireEvent.click(screen.getByRole('button', { name: /刷新/ }));
    expect(state.loadChannels).toHaveBeenCalledTimes(1);
    expect(integrations.load).toHaveBeenCalledTimes(1);
  });

  test('渠道卡按实例数量展示已启用状态并以本类型打开新建', /* 当前测试验证收起态状态与类型化新建入口。 */ () => {
    // state 是含一条启用 Bark 渠道的通知状态。
    const state = createState({
      channels: [{ id: 'channel-1', name: '我的 Bark', type: 'bark', config: {}, event_types: [], enabled: true }],
    });
    useConnectorsMock.mockReturnValue(state);
    render(<Connectors />);
    expect(screen.getByTestId('collapsible-status-channel-bark').textContent).toBe('已启用 1 条');
    expect(screen.getByText('我的 Bark')).toBeTruthy();
    // 其他类型仍显示未配置，说明状态按类型独立推导。
    expect(screen.getByTestId('collapsible-status-channel-dingtalk').textContent).toBe('未配置');
    fireEvent.click(within(screen.getByTestId('collapsible-card-channel-bark')).getByRole('button', { name: /展开/ }));
    fireEvent.click(screen.getByRole('button', { name: '新建Bark渠道' }));
    expect(state.openCreate).toHaveBeenCalledWith('bark');
  });

  test('本次会话测试成功的渠道类型在收起态显示已验证', /* 当前测试验证测试反馈会升级收起状态。 */ () => {
    useConnectorsMock.mockReturnValue(createState({
      channels: [{ id: 'channel-1', name: '我的 Bark', type: 'bark', config: {}, event_types: [], enabled: true }],
      testedTypes: { bark: true },
    }));
    render(<Connectors />);
    expect(screen.getByTestId('collapsible-status-channel-bark').textContent).toBe('已验证');
  });

  test('集成配置卡展开后只提交本卡键并走本卡保存状态', /* 当前测试验证单卡保存的载荷收敛与反馈归属。 */ () => {
    // integrations 是带 AI 草稿与已保存密钥标记的集成配置状态。
    const integrations = createIntegrations({
      settings: { ai_api_url: 'https://api.example.com/v1', ai_model: 'demo-model', ai_api_key_configured: true, smtp_server: 'smtp.example.com' },
      saveStateFor: vi.fn(/* scope 是当前待读取状态的配置卡标识。 */ scope => scope === 'integration-ai' ? 'saving' : 'idle'),
    });
    useConnectorsMock.mockReturnValue(createState());
    useUserIntegrationsMock.mockReturnValue(integrations);
    render(<Connectors />);
    expect(screen.getByTestId('collapsible-status-integration-ai').textContent).toBe('已就绪');
    // 展开 AI 卡后才出现该卡自己的保存条。
    fireEvent.click(within(screen.getByTestId('collapsible-card-integration-ai')).getByRole('button', { name: /展开/ }));
    // card 是展开后的 AI 配置卡容器，用于限定保存条的查找范围。
    const card = screen.getByTestId('collapsible-card-integration-ai');
    expect(within(card).getByText('模型：demo-model · https://api.example.com/v1')).toBeTruthy();
    // savingState 表明保存条只反映本卡发起的保存。
    expect(within(card).getByText('保存中...')).toBeTruthy();
    // 由于替身把状态强制为保存中，主按钮禁用且不再重复提交。
    expect((within(card).getByRole('button', { name: /保存中/ }) as HTMLButtonElement).disabled).toBe(true);
  });

  test('未保存的集成配置卡点击保存只带本卡白名单键', /* 当前测试验证载荷不会把别的卡或多出的键一起提交。 */ () => {
    // integrations 是可点击保存的集成配置状态。
    const integrations = createIntegrations({
      settings: { ai_api_url: 'https://api.example.com/v1', ai_model: 'demo-model', smtp_server: 'smtp.example.com' },
    });
    useConnectorsMock.mockReturnValue(createState());
    useUserIntegrationsMock.mockReturnValue(integrations);
    render(<Connectors />);
    fireEvent.click(within(screen.getByTestId('collapsible-card-integration-ai')).getByRole('button', { name: /展开/ }));
    fireEvent.click(screen.getByRole('button', { name: '保存 AI 配置' }));
    expect(integrations.save).toHaveBeenCalledWith(
      { ai_api_url: 'https://api.example.com/v1', ai_model: 'demo-model' },
      'integration-ai',
    );
  });
});
