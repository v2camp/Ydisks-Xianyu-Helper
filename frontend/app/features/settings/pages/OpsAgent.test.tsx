// @vitest-environment jsdom
import { cleanup,fireEvent,render,screen,waitFor } from '@testing-library/react';
import { afterEach,beforeEach,describe,expect,test,vi } from 'vitest';
import OpsAgent from './OpsAgent';
import { getUserIntegrations,updateUserIntegrations } from '../../../../shared/api-contract/userIntegrations';

vi.mock('../../../../shared/api-contract/userIntegrations', /* userIntegrationsMockFactory 替换用户集成配置请求。 */ () => ({
  getUserIntegrations: vi.fn(),
  updateUserIntegrations: vi.fn(),
}));

// getIntegrationsMock 是用户集成配置读取的替身，负责让运营配置离开加载态。
const getIntegrationsMock = vi.mocked(getUserIntegrations);
// updateIntegrationsMock 是用户集成配置保存的替身，用于断言只提交两个 ops 键。
const updateIntegrationsMock = vi.mocked(updateUserIntegrations);

// READY_SETTINGS 是 QQ 凭据齐全且入站开关已关闭的运营配置快照。
const READY_SETTINGS: Record<string, string | number | boolean | undefined> = {
  'qqbot.app_id': '102012345',
  'qqbot.app_secret_configured': true,
  'qqbot.commands_enabled': false,
  'qqbot.command_openids': '',
};

// MISSING_CREDENTIALS_SETTINGS 是尚未配置 QQ 凭据的运营配置快照。
const MISSING_CREDENTIALS_SETTINGS: Record<string, string | number | boolean | undefined> = {
  'qqbot.commands_enabled': false,
  'qqbot.command_openids': '',
};

afterEach(/* 当前回调隔离每个用例创建的 DOM。 */ () => cleanup());

beforeEach(/* 当前回调为每个用例重置适配器替身的默认成功响应。 */ () => {
  vi.clearAllMocks();
  getIntegrationsMock.mockResolvedValue(READY_SETTINGS);
  updateIntegrationsMock.mockResolvedValue({ success: true });
});

describe('OpsAgent', /* 当前测试组验证运营 Agent 设置页页头、入站配置保存与凭据依赖。 */ () => {
  test('页头展示运营 Agent 与职责说明', /* 当前测试验证页面结构与配置区入口。 */ async () => {
    render(<OpsAgent />);
    expect(await screen.findByRole('heading', { name: '运营 Agent' })).toBeTruthy();
    expect(screen.getByText('走 QQ 通道；开关与白名单在此，凭据在连接器')).toBeTruthy();
    expect(await screen.findByRole('button', { name: /QQ 入站命令/ })).toBeTruthy();
  });

  test('保存只提交入站开关与白名单两个键', /* 当前测试验证运营页保存范围隔离。 */ async () => {
    render(<OpsAgent />);
    // 设置区默认收起，先展开 QQ 入站命令。
    fireEvent.click(await screen.findByRole('button', { name: /QQ 入站命令/ }));
    // toggle 是入站命令开关复选框。
    const toggle = await screen.findByLabelText('启用运营 Agent（QQ 入站）') as HTMLInputElement;
    expect(toggle.checked).toBe(false);
    fireEvent.click(toggle);
    // allowlist 是命令发送者白名单输入框。
    const allowlist = screen.getByLabelText('命令发送者白名单（openid）') as HTMLTextAreaElement;
    fireEvent.change(allowlist, { target: { value: 'openid-a' } });
    fireEvent.click(screen.getByRole('button', { name: '保存运营配置' }));
    await waitFor(/* 当前回调等待保存请求发出。 */ () => expect(updateIntegrationsMock).toHaveBeenCalledTimes(1));
    // payload 是本次提交的运营配置载荷。
    const payload = updateIntegrationsMock.mock.calls[0][0] as Record<string, unknown>;
    expect(payload).toEqual({ 'qqbot.commands_enabled': true, 'qqbot.command_openids': 'openid-a' });
    expect(await screen.findByText('运营 Agent 配置已保存')).toBeTruthy();
  });

  test('QQ 凭据就绪时依赖行显示已配置', /* 当前测试验证凭据状态来自用户集成配置快照。 */ async () => {
    render(<OpsAgent />);
    // 设置区默认收起，先展开 QQ 入站命令。
    fireEvent.click(await screen.findByRole('button', { name: /QQ 入站命令/ }));
    // row 是 QQ 机器人凭据依赖行。
    const row = await screen.findByTestId('dependency-qq-connector');
    expect(row.textContent).toContain('已配置');
  });

  test('QQ 凭据未就绪时依赖行显示未配置', /* 当前测试验证凭据缺失时页面给出明确依赖状态。 */ async () => {
    getIntegrationsMock.mockResolvedValue(MISSING_CREDENTIALS_SETTINGS);
    render(<OpsAgent />);
    // 设置区默认收起，先展开 QQ 入站命令。
    fireEvent.click(await screen.findByRole('button', { name: /QQ 入站命令/ }));
    // row 是 QQ 机器人凭据依赖行，缺失时应显示未配置。
    const row = await screen.findByTestId('dependency-qq-connector');
    expect(row.textContent).toContain('未配置');
  });
});
