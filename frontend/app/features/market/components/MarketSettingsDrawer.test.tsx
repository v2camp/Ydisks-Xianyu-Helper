// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, test, vi } from 'vitest';
import MarketSettingsDrawer from './MarketSettingsDrawer';
import type { MarketSettingsDraft } from '../models';

afterEach(/* 当前回调卸载抽屉并清理 DOM。 */ () => {
  cleanup();
});

// drawerSettings 是抽屉渲染使用的完整设置。
const drawerSettings = {
  sourceCookieId: 'acc1', sourceSellerId: 'seller-1', enabled: true,
  dailyRequestDate: '2026-12-12', dailyRequestCount: 0, dailyRequestBudget: 200,
  blockedUntil: 0, blockedReason: '', digestTime: '09:00',
  feeRateBp: 160, refundRateBp: 500, bargainRateBp: 800, targetDiscountBp: 9500,
};

describe('MarketSettingsDrawer', /* 当前测试组验证设置表单的百分比输入与保存。 */ () => {
  test('百分比输入保留原文并按基点提交', /* 当前回调验证小数费率可输入且转换正确。 */ () => {
    // onSave 是保存动作替身。
    const onSave = vi.fn();
    render(
      <MarketSettingsDrawer
        open
        settings={drawerSettings}
        loading={false}
        saving={false}
        loadError=""
        saveError=""
        onSave={onSave}
        onClose={vi.fn()}
      />,
    );
    // feeInput 是平台服务费率输入框。
    const feeInput = screen.getByLabelText('平台服务费率') as HTMLInputElement;
    fireEvent.change(feeInput, { target: { value: '1.6' } });
    expect(feeInput.value).toBe('1.6');
    fireEvent.click(screen.getByText('保存设置'));
    expect(onSave).toHaveBeenCalledWith(expect.objectContaining({ feeRateBp: 160 }) as MarketSettingsDraft);
  });

  test('读取失败时禁止保存', /* 当前回调验证失败态不会覆盖服务端配置。 */ () => {
    // onSave 是保存动作替身。
    const onSave = vi.fn();
    render(
      <MarketSettingsDrawer
        open
        settings={null}
        loading={false}
        saving={false}
        loadError="读取失败"
        saveError=""
        onSave={onSave}
        onClose={vi.fn()}
      />,
    );
    expect((screen.getByText('保存设置').closest('button') as HTMLButtonElement).disabled).toBe(true);
  });
});
