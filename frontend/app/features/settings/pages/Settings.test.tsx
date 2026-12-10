// @vitest-environment jsdom
import { cleanup,fireEvent,render,screen,waitFor } from '@testing-library/react';
import { afterEach,beforeEach,describe,expect,test,vi } from 'vitest';
import Settings from './Settings';
import { getMCPAudit,getMCPServiceStatus,getSlaAccountOptions,getSystemSettings,updateMCPServiceSettings,updateSystemSettings,verifySession } from '../api';
import type { MCPAuditPage,MCPServiceStatus,SystemSettings } from '../api';

vi.mock('../api', /* mockSettingsApi 用可断言的替身替换系统设置页依赖的适配层，避免测试触网。 */ () => ({
  fetchAIModels: vi.fn(),
  generateMCPToken: vi.fn(),
  getMCPAudit: vi.fn(),
  getMCPServiceStatus: vi.fn(),
  getSlaAccountOptions: vi.fn(),
  getSystemSettings: vi.fn(),
  revokeMCPToken: vi.fn(),
  testAIConnection: vi.fn(),
  updateLoginCredentials: vi.fn(),
  updateMCPServiceSettings: vi.fn(),
  updateSystemSettings: vi.fn(),
  verifySession: vi.fn(),
}));

// getSettingsMock 是系统设置读取的替身，负责让页面离开加载态。
const getSettingsMock = vi.mocked(getSystemSettings);
// updateSettingsMock 是系统设置保存的替身，用于断言保存条确实触发了提交。
const updateSettingsMock = vi.mocked(updateSystemSettings);
// verifySessionMock 是会话校验的替身，系统设置页只消费其中的用户名。
const verifySessionMock = vi.mocked(verifySession);
// mcpStatusMock 是 MCP 服务状态读取的替身，MCP 卡片挂载时会立即拉取。
const mcpStatusMock = vi.mocked(getMCPServiceStatus);
// mcpAuditMock 是 MCP 调用审计分页的替身，MCP 卡片挂载时会立即拉取首页。
const mcpAuditMock = vi.mocked(getMCPAudit);
// mcpSettingsMock 是 MCP 设置保存的替身，用于断言发布档开关随点击即时提交。
const mcpSettingsMock = vi.mocked(updateMCPServiceSettings);
// slaAccountsMock 是发货 SLA 账号下拉读取的替身，卡片挂载时会立即拉取。
const slaAccountsMock = vi.mocked(getSlaAccountOptions);

// DISABLED_MCP_STATUS 是未启用 MCP 服务时卡片读取到的最小状态。
const DISABLED_MCP_STATUS: MCPServiceStatus = {
  enabled: false,
  allowNonLoopback: false,
  tiers: { core: true, optional: false, restricted: false, publish: true },
  hasToken: false,
  tokenCreatedAt: 0,
  tokenLastUsedAt: 0,
  hasPreviousToken: false,
  previousTokenExpiresAt: 0,
  endpoint: '',
};

// EMPTY_MCP_AUDIT 是尚无调用记录时的审计首页，用于让 MCP 卡片渲染空态。
const EMPTY_MCP_AUDIT: MCPAuditPage = { records: [], total: 0, page: 1, pageSize: 20, totalPages: 0 };

// SYSTEM_SETTINGS_FIXTURE 是系统设置页渲染所需的最小配置快照。
const SYSTEM_SETTINGS_FIXTURE: SystemSettings = {
  log_level: 'info',
  log_format: 'text',
  renewal_log_retention_days: 10,
  // 总闸属于 AI 设置页的白名单字段，系统设置页必须把它排除在外。
  ai_master_enabled: true,
  backup_interval_hours: '24',
  global_send_daily_limit: 5,
  silence_alert_minutes: 180,
  'captcha.remote_service_url': 'https://captcha.example.com',
  delivery_sla_config: '{"default_minutes":30,"per_account":{}}',
};

afterEach(/* 当前回调恢复被替换的弹窗并隔离 DOM。 */ () => {
  vi.restoreAllMocks();
  cleanup();
});

beforeEach(/* 当前回调为每个用例重置适配器替身与弹窗监视。 */ () => {
  vi.clearAllMocks();
  getSettingsMock.mockResolvedValue(SYSTEM_SETTINGS_FIXTURE);
  verifySessionMock.mockResolvedValue({ authenticated: true, username: 'admin' });
  updateSettingsMock.mockResolvedValue({ success: true });
  mcpStatusMock.mockResolvedValue(DISABLED_MCP_STATUS);
  mcpAuditMock.mockResolvedValue(EMPTY_MCP_AUDIT);
  mcpSettingsMock.mockResolvedValue({ success: true });
  slaAccountsMock.mockResolvedValue([{ cookie_id: 'acc1', label: '账号一' }]);
  vi.spyOn(window, 'alert').mockImplementation(/* 当前回调屏蔽并记录可能的浏览器弹窗。 */ () => undefined);
});

describe('Settings 保存范式', /* 当前测试组验证系统配置保存改由页级保存条反馈而不是模态弹窗。 */ () => {
  test('保存成功后由保存条提示且不再弹窗', /* 当前测试验证页级保存条接管成功反馈。 */ async () => {
    render(<Settings />);
    // saveButton 是页级保存条的主按钮，文案说明本次保存的对象。
    const saveButton = await screen.findByRole('button', { name: '保存系统配置' });
    fireEvent.click(saveButton);
    expect(await screen.findByText('系统配置已保存')).toBeTruthy();
    // 保存载荷仍只包含系统白名单字段，保存范式变化不影响范围隔离。
    await waitFor(/* 当前回调等待保存请求发出。 */ () => expect(updateSettingsMock).toHaveBeenCalledTimes(1));
    // payload 是本次提交的设置载荷。
    const payload = updateSettingsMock.mock.calls[0][0] as Record<string, unknown>;
    expect(payload.log_level).toBe('info');
    expect(payload.ai_api_url).toBeUndefined();
    expect(payload.ai_master_enabled).toBeUndefined();
    expect(window.alert).not.toHaveBeenCalled();
  });

  test('保存失败时保存条常驻错误与重试入口', /* 当前测试验证失败反馈不再依赖页面顶部的内联横幅。 */ async () => {
    updateSettingsMock.mockRejectedValue(new Error('配置保存失败'));
    render(<Settings />);
    fireEvent.click(await screen.findByRole('button', { name: '保存系统配置' }));
    expect(await screen.findByText('配置保存失败')).toBeTruthy();
    // 失败态按钮复用同一提交回调，点击后重新发起保存。
    fireEvent.click(screen.getByRole('button', { name: '重试' }));
    await waitFor(/* 当前回调等待重试再次提交。 */ () => expect(updateSettingsMock).toHaveBeenCalledTimes(2));
    expect(window.alert).not.toHaveBeenCalled();
  });

  test('发货 SLA 卡随系统配置一起保存', /* 当前测试验证 SLA 草稿通过页级保存条提交。 */ async () => {
    render(<Settings />);
    expect(await screen.findByText('发货 SLA')).toBeTruthy();
    fireEvent.change(screen.getByLabelText('默认分钟数'), { target: { value: '75' } });
    fireEvent.click(screen.getByRole('button', { name: '保存系统配置' }));
    await waitFor(/* 当前回调等待页级保存条发出一次保存请求。 */ () => expect(updateSettingsMock).toHaveBeenCalledTimes(1));
    // payload 是本次提交的系统配置载荷。
    const payload = updateSettingsMock.mock.calls[0][0] as Record<string, unknown>;
    expect(JSON.parse(String(payload.delivery_sla_config))).toEqual({ default_minutes: 75, per_account: {} });
  });

  test('回收对外 MCP 服务（入站）区块并说明保存语义', /* 当前测试验证 MCP 卡片回到系统设置页且即时保存语义可见。 */ async () => {
    render(<Settings />);
    // card 是系统设置页唯一挂载的 MCP 服务卡；状态读取完成前只渲染标题，因此等待开关文案出现。
    const card = await screen.findByTestId('mcp-service-card');
    expect(card.textContent).not.toBe('');
    expect(await screen.findByText('启用 MCP 服务')).toBeTruthy();
    expect(screen.getByText('对外 MCP 服务（入站）')).toBeTruthy();
    expect(screen.getByText('操作即时保存；出站外部工具在客服 Agent 页。')).toBeTruthy();
  });

  test('发布档开关默认开放并即时保存', /* 当前测试验证发布档开关默认值与点击后的保存在载荷中的透传。 */ async () => {
    render(<Settings />);
    // publishToggle 是发布档开关，可访问名包含档位名称与说明文案。
    const publishToggle = await screen.findByRole('checkbox', { name: /发布档（上架\/批量发布）/ }) as HTMLInputElement;
    expect(publishToggle.checked).toBe(true);
    fireEvent.click(publishToggle);
    await waitFor(/* 当前回调等待发布档保存请求发出。 */ () => expect(mcpSettingsMock).toHaveBeenCalledTimes(1));
    // payload 是本次即时保存的 MCP 设置载荷。
    const payload = mcpSettingsMock.mock.calls[0][0];
    expect(payload.tiers.publish).toBe(false);
    expect(payload.enabled).toBe(false);
  });
});
