// @vitest-environment jsdom
import { cleanup,fireEvent,render,screen } from '@testing-library/react';
import { afterEach,describe,expect,test,vi } from 'vitest';
import { PendingActionCard } from './PendingActionCard';
import type { OpsPendingActionView } from '../models';

// pendingAction 是仍在等待管理员确认的动作。
const pendingAction: OpsPendingActionView = {
  id: 7, threadId: 1, toolName: 'confirm_shipment', summary: '订单 123 确认发货', risk: 'high',
  status: 'pending', resultSummary: '', createdAt: 1_700_000_000_000, expiresAt: 2_000, resolvedAt: 0,
};
// resolvedAction 是已经执行完成、只可查看结果的动作。
const resolvedAction: OpsPendingActionView = {
  ...pendingAction, id: 8, status: 'succeeded', resultSummary: '已确认发货',
};
// expiredAction 是仍标记 pending 但已超过过期时间的动作。
const expiredAction: OpsPendingActionView = {
  ...pendingAction, id: 9, expiresAt: 500,
};

afterEach(/* 当前回调隔离每个用例创建的 DOM。 */ () => cleanup());

describe('PendingActionCard', /* 当前测试组验证确认卡片的可操作性与结果展示。 */ () => {
  test('pending 且未过期时展示工具、摘要、风险并允许确认取消', /* 当前测试验证可操作态。 */ () => {
    // onConfirm 是确认回调替身。
    const onConfirm = vi.fn();
    // onCancel 是取消回调替身。
    const onCancel = vi.fn();
    render(<PendingActionCard action={pendingAction} onConfirm={onConfirm} onCancel={onCancel} now={1_000} />);
    expect(screen.getByText('confirm_shipment')).toBeTruthy();
    expect(screen.getByText('订单 123 确认发货')).toBeTruthy();
    expect(screen.getByText(/风险 · high/)).toBeTruthy();
    expect(screen.getByText('待确认')).toBeTruthy();
    // confirmButton 是确认执行按钮，pending 且未过期时必须可用。
    const confirmButton = screen.getByRole('button', { name: '确认执行' }) as HTMLButtonElement;
    expect(confirmButton.disabled).toBe(false);
    fireEvent.click(confirmButton);
    expect(onConfirm).toHaveBeenCalledWith(7);
    fireEvent.click(screen.getByRole('button', { name: '取消' }));
    expect(onCancel).toHaveBeenCalledWith(7);
  });

  test('已完成动作展示结果且禁用操作', /* 当前测试验证非 pending 状态不可操作。 */ () => {
    render(<PendingActionCard action={resolvedAction} onConfirm={vi.fn()} onCancel={vi.fn()} now={1_000} />);
    expect(screen.getByText('已执行')).toBeTruthy();
    expect(screen.getByText('已确认发货')).toBeTruthy();
    expect((screen.getByRole('button', { name: '确认执行' }) as HTMLButtonElement).disabled).toBe(true);
    expect((screen.getByRole('button', { name: '取消' }) as HTMLButtonElement).disabled).toBe(true);
  });

  test('过期动作禁用操作并标记已过期', /* 当前测试验证过期保护。 */ () => {
    render(<PendingActionCard action={expiredAction} onConfirm={vi.fn()} onCancel={vi.fn()} now={1_000} />);
    expect(screen.getByText('已过期')).toBeTruthy();
    expect((screen.getByRole('button', { name: '确认执行' }) as HTMLButtonElement).disabled).toBe(true);
    expect((screen.getByRole('button', { name: '取消' }) as HTMLButtonElement).disabled).toBe(true);
  });

  test('待确认动作展示剩余有效期', /* 当前测试验证倒计时文案随基准时间变化。 */ () => {
    render(<PendingActionCard action={{ ...pendingAction, expiresAt: 1_000 + 125_000 }} onConfirm={vi.fn()} onCancel={vi.fn()} now={1_000} />);
    expect(screen.getByText('2 分钟后过期')).toBeTruthy();
  });
});
