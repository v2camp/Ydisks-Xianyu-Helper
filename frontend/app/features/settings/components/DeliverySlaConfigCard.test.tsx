// @vitest-environment jsdom
import { useState } from 'react';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, test, vi } from 'vitest';
import { useSlaAccountOptions } from '../slaHooks';
import type { SystemSettings } from '../api';
import { DeliverySlaConfigCard } from './DeliverySlaConfigCard';

vi.mock('../slaHooks', /* accountHookMock 用确定性替身替代账号下拉 Hook，避免测试触网。 */ () => ({ useSlaAccountOptions: vi.fn() }));
// accountsMock 是账号下拉 Hook 的可断言替身。
const accountsMock = vi.mocked(useSlaAccountOptions);
// accountsValue 是账号下拉的确定性替身。
const accountsValue = { accounts: [{ cookie_id: 'acc1', label: '账号一' }, { cookie_id: 'acc2', label: '账号二' }], loading: false, error: '' };

afterEach(/* 每个用例后清理 DOM 并重置替身。 */ () => { cleanup(); vi.clearAllMocks(); });

// ControlledCardHostProps 描述测试宿主持有的系统配置草稿与变更回调。
interface ControlledCardHostProps {
  /** settings 是宿主初始的系统配置草稿。 */
  settings: SystemSettings;
  /** onChange 接收卡片写回的草稿补丁，供用例断言。 */
  onChange: (patch: Partial<SystemSettings>) => void;
}

// ControlledCardHost 模拟 Settings 页的单一状态源，让受控卡片能在补丁写回后重新渲染。
const ControlledCardHost = ({ settings, onChange }: ControlledCardHostProps) => {
  // draftSettings 是宿主持有的系统配置草稿，模拟页级 setSettings。
  const [draftSettings, setDraftSettings] = useState(settings);
  return <DeliverySlaConfigCard settings={draftSettings} onChange={/* patch 以函数式更新合并进草稿，再转交用例断言。 */ patch => {
    setDraftSettings(/* current 是当前系统配置草稿，本次补丁只覆盖提交的字段。 */ current => ({ ...current, ...patch }));
    onChange(patch);
  }} />;
};

// renderCard 用给定系统配置草稿和变更回调挂载受控 SLA 卡，可覆盖账号下拉状态。
const renderCard = (settings: SystemSettings, onChange: (patch: Partial<SystemSettings>) => void, accountState = accountsValue) => {
  accountsMock.mockReturnValue(accountState);
  return render(<ControlledCardHost settings={settings} onChange={onChange} />);
};

// expandOverrides 展开默认收起的账号覆盖区，便于用例检查逐行编辑控件。
const expandOverrides = (): void => {
  fireEvent.click(screen.getByRole('button', { name: '展开账号覆盖' }));
};

describe('DeliverySlaConfigCard', /* 本组验证受控 SLA 卡的回填、补丁写回与降级行为。 */ () => {
  test('回填默认分钟数与账号覆盖，编辑只发补丁不自行保存', /* 本用例验证卡片只发草稿补丁且不渲染独立保存按钮。 */ () => {
    // onChange 是系统配置草稿变更回调的替身。
    const onChange = vi.fn();
    renderCard({ delivery_sla_config: JSON.stringify({ default_minutes: 30, per_account: { acc1: 45 } }) }, onChange);
    expect((screen.getByLabelText('默认分钟数') as HTMLInputElement).value).toBe('30');
    expect(screen.getByText('1 个账号已覆盖')).toBeTruthy();
    expect(screen.queryByLabelText('覆盖分钟数 acc1')).toBeNull();
    expandOverrides();
    expect((screen.getByLabelText('覆盖分钟数 acc1') as HTMLInputElement).value).toBe('45');
    fireEvent.change(screen.getByLabelText('默认分钟数'), { target: { value: '60' } });
    expect(JSON.parse(onChange.mock.calls.at(-1)?.[0]?.delivery_sla_config ?? '{}')).toEqual({
      default_minutes: 60, per_account: { acc1: 45 },
    });
    expect(screen.queryByText('保存 SLA 配置')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: '收起账号覆盖' }));
    expect(screen.queryByLabelText('覆盖分钟数 acc1')).toBeNull();
  });

  test('非法 JSON 回写合法草稿并保留提示', /* 本用例验证非法原文展示告警并写回合法默认草稿。 */ () => {
    // onChange 是系统配置草稿变更回调的替身。
    const onChange = vi.fn();
    renderCard({ delivery_sla_config: '{not json' }, onChange);
    expect(screen.getByText(/配置 JSON 非法/)).toBeTruthy();
    expect((screen.getByLabelText('默认分钟数') as HTMLInputElement).value).toBe('0');
    expect(JSON.parse(onChange.mock.calls[0][0].delivery_sla_config ?? '{}')).toEqual({ default_minutes: 0, per_account: {} });
  });

  test('账号接口失败只禁用覆盖区，默认分钟仍可编辑', /* 本用例验证账号读取失败不阻断默认分钟编辑。 */ () => {
    // onChange 是系统配置草稿变更回调的替身。
    const onChange = vi.fn();
    renderCard({ delivery_sla_config: '{}' }, onChange, { accounts: [], loading: false, error: '账号读取失败' });
    expandOverrides();
    fireEvent.change(screen.getByLabelText('默认分钟数'), { target: { value: '20' } });
    expect(JSON.parse(onChange.mock.calls.at(-1)?.[0]?.delivery_sla_config ?? '{}').default_minutes).toBe(20);
    expect((screen.getByText('添加账号覆盖') as HTMLButtonElement).disabled).toBe(true);
  });

  test('覆盖行支持新增与删除', /* 本用例验证账号覆盖行可以按账号增减。 */ () => {
    // onChange 是系统配置草稿变更回调的替身。
    const onChange = vi.fn();
    renderCard({ delivery_sla_config: JSON.stringify({ default_minutes: 30, per_account: { acc1: 30 } }) }, onChange);
    expandOverrides();
    fireEvent.click(screen.getByText('添加账号覆盖'));
    expect(screen.getByLabelText('覆盖分钟数 acc2')).toBeTruthy();
    expect(screen.getByText('2 个账号已覆盖')).toBeTruthy();
    fireEvent.click(screen.getByLabelText('删除账号覆盖 acc1'));
    expect(screen.queryByLabelText('覆盖分钟数 acc1')).toBeNull();
    expect(screen.getByText('1 个账号已覆盖')).toBeTruthy();
  });
});
