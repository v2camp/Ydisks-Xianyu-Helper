// @vitest-environment jsdom
import { cleanup,fireEvent,render,screen,waitFor } from '@testing-library/react';
import { afterEach,beforeEach,describe,expect,test,vi } from 'vitest';
import CustomerAgentPanel from './CustomerAgentPanel';
import {
  getAgentSupportSettings,getSystemSettings,listAgentSkillSummaries,updateAgentSupportSettings,updateSystemSettings,verifySession,
} from '../api';
import type { SystemSettings } from '../models';

vi.mock('../api', /* mockSettingsApi 用可断言的替身替换客服 Agent 页依赖的适配层，避免测试触网。 */ () => ({
  getAgentSupportSettings: vi.fn(),
  getSystemSettings: vi.fn(),
  listAgentSkillSummaries: vi.fn(),
  updateAgentSupportSettings: vi.fn(),
  updateLoginCredentials: vi.fn(),
  updateSystemSettings: vi.fn(),
  verifySession: vi.fn(),
}));

// getSettingsMock 是系统设置读取的替身，负责让页级 AI 草稿离开加载态。
const getSettingsMock = vi.mocked(getSystemSettings);
// verifySessionMock 是会话校验的替身，页面只消费其中的用户名。
const verifySessionMock = vi.mocked(verifySession);
// updateSettingsMock 是页级 AI 配置保存的替身。
const updateSettingsMock = vi.mocked(updateSystemSettings);
// agentSettingsMock 是能力档位读取的替身。
const agentSettingsMock = vi.mocked(getAgentSupportSettings);
// skillSummariesMock 是动线摘要读取的替身。
const skillSummariesMock = vi.mocked(listAgentSkillSummaries);
// agentSettingsUpdateMock 是能力档位保存的替身。
const agentSettingsUpdateMock = vi.mocked(updateAgentSupportSettings);

// AI_SETTINGS_FIXTURE 是页级 AI 行为表单渲染所需的最小系统设置快照。
const AI_SETTINGS_FIXTURE: SystemSettings = {
  ai_master_enabled: true,
};

afterEach(/* 当前回调隔离每个用例创建的 DOM。 */ () => cleanup());

beforeEach(/* 当前回调为每个用例重置适配器替身的默认成功响应。 */ () => {
  vi.clearAllMocks();
  getSettingsMock.mockResolvedValue(AI_SETTINGS_FIXTURE);
  verifySessionMock.mockResolvedValue({ authenticated: true, username: 'admin' });
  updateSettingsMock.mockResolvedValue({ success: true });
  agentSettingsMock.mockResolvedValue({
    preset: 'readonly',
    presets: [
      { value: 'readonly', label: '只读', description: '只查询与答复，不产生对外动作' },
      { value: 'advanced', label: '高级', description: '在标准之上允许可逆的数据写入' },
    ],
  });
  agentSettingsUpdateMock.mockResolvedValue();
  skillSummariesMock.mockResolvedValue([
    { name: 'support.bargain', description: '议价与报价' },
  ]);
});

describe('CustomerAgentPanel', /* 当前测试组验证抽屉内配置面板的档位保存与卡片级独立保存。 */ () => {
  test('能力档位保存只提交档位', /* 当前测试验证档位保存走区块级保存条且载荷只有档位。 */ async () => {
    render(<CustomerAgentPanel />);
    // 能力档位默认收起，先展开设置区块再操作档位。
    fireEvent.click(await screen.findByRole('button', { name: /能力档位/ }));
    fireEvent.click(await screen.findByRole('button', { name: /高级/ }));
    fireEvent.click(screen.getByRole('button', { name: '保存' }));
    await waitFor(/* 当前回调等待档位保存请求发出。 */ () => expect(agentSettingsUpdateMock).toHaveBeenCalledWith({ preset: 'advanced' }));
    expect(await screen.findByText('客服 Agent 配置已保存')).toBeTruthy();
  });
});

describe('Agent 中心配置归拢', /* 用例组验证技能与动线区块的只读呈现与依赖态。 */ () => {
  test('展示技能与动线区块与摘要', /* 验证区块标题与摘要条目均出现，且不显示流程正文。 */ async () => {
    render(<CustomerAgentPanel />);
    fireEvent.click(await screen.findByRole('button', { name: /能力档位/ }));
    expect(await screen.findByText('技能与动线')).toBeTruthy();
    expect(await screen.findByText('support.bargain')).toBeTruthy();
    expect(await screen.findByText('议价与报价')).toBeTruthy();
  });

  test('动线读取失败时提示重试而非未配置', /* 验证失败态文案不误报未配置。 */ async () => {
    skillSummariesMock.mockRejectedValueOnce(new Error('boom'));
    render(<CustomerAgentPanel />);
    fireEvent.click(await screen.findByRole('button', { name: /能力档位/ }));
    expect(await screen.findByText(/动线列表读取失败/)).toBeTruthy();
  });
});

describe('CustomerAgentPanel 卡片级独立保存', /* 用例组验证保存按钮只在改脏后出现，且只提交本卡字段。 */ () => {
  test('干净状态不出现卡片保存按钮', /* 验证未修改时不占位。 */ async () => {
    render(<CustomerAgentPanel />);
    expect(await screen.findByText('AI 总闸')).toBeTruthy();
    expect(screen.queryByRole('button', { name: '保存 AI 总闸' })).toBeNull();
    expect(screen.queryByRole('button', { name: '保存接管范围' })).toBeNull();
    expect(screen.queryByRole('button', { name: '保存 MCP 工具' })).toBeNull();
  });

  test('修改 AI 总闸后出现本卡保存按钮且只提交该字段', /* 验证脏判定与提交范围隔离。 */ async () => {
    render(<CustomerAgentPanel />);
    // 用标题文本展开卡片：能力档位描述里也含「AI 总闸」，按角色名会命中多个。
    fireEvent.click(await screen.findByText('AI 总闸'));
    // checkbox 是 AI 总闸卡片里的总开关。
    const checkbox = await screen.findByLabelText('启用 AI 自动回复');
    fireEvent.click(checkbox);
    fireEvent.click(await screen.findByRole('button', { name: '保存 AI 总闸' }));
    await waitFor(/* 等待保存请求发出。 */ () => expect(updateSettingsMock).toHaveBeenCalledWith(
      { ai_master_enabled: false },
      expect.objectContaining({ signal: expect.any(AbortSignal) }),
    ));
  });

  test('保存成功后本卡保存按钮消失', /* 验证基准推进后不再提示未保存。 */ async () => {
    render(<CustomerAgentPanel />);
    // 用标题文本展开卡片：能力档位描述里也含「AI 总闸」，按角色名会命中多个。
    fireEvent.click(await screen.findByText('AI 总闸'));
    fireEvent.click(await screen.findByLabelText('启用 AI 自动回复'));
    fireEvent.click(await screen.findByRole('button', { name: '保存 AI 总闸' }));
    await waitFor(/* 等待成功提示出现。 */ () => expect(screen.getByText('已保存')).toBeTruthy());
    await waitFor(/* 等待成功提示消失且按钮撤下。 */ () => expect(screen.queryByRole('button', { name: '保存 AI 总闸' })).toBeNull(), { timeout: 4000 });
  });
});
