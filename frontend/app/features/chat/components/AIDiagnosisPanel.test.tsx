// @vitest-environment jsdom
import { cleanup, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, test, vi } from 'vitest';
import AIDiagnosisPanel from './AIDiagnosisPanel';

// getChatAIDiagnosisMock 是诊断请求替身，按用例返回不同结论。
const getChatAIDiagnosisMock = vi.fn();

vi.mock('../api', /* 用替身替换诊断请求，避免真实网络。 */ () => ({
  getChatAIDiagnosis: (...args: unknown[]) => getChatAIDiagnosisMock(...args),
}));

afterEach(/* 每个用例结束后卸载渲染树并重置替身。 */ () => {
  cleanup();
  getChatAIDiagnosisMock.mockReset();
});

describe('AIDiagnosisPanel', /* 用例组验证三态结论、失败重试与保留期脚注。 */ () => {
  test('已接管时展示接管结论与记录', /* 验证成功结论与决策记录同时渲染。 */ async () => {
    getChatAIDiagnosisMock.mockResolvedValue({
      state: 'taken', reason: 'taken', item_id: 'item-1', role_source: 'local_item', retention_days: 30,
      decisions: [{ kind: 'decision', reason: 'taken', takeover: true, message_preview: '能便宜点吗', reply_preview: '', answer_source: '', guarded: false, guard_reason: '', grounding_source: '', model: '', latency_ms: 0, created_at: 1 }],
      generations: [],
    });
    render(<AIDiagnosisPanel accountID="acc" chatID="chat" />);
    await waitFor(/* 等待诊断结论渲染完成。 */ () => expect(screen.getByTestId('ai-diagnosis-headline').textContent).toContain('已接管'));
    expect(screen.getByText(/能便宜点吗/)).toBeTruthy();
  });

  test('意图未命中时给出补白名单动作', /* 验证 no-intent 被翻译成可执行下一步。 */ async () => {
    getChatAIDiagnosisMock.mockResolvedValue({
      state: 'rejected', reason: 'no-intent', item_id: 'item-1', role_source: '', retention_days: 30,
      decisions: [], generations: [],
    });
    render(<AIDiagnosisPanel accountID="acc" chatID="chat" />);
    await waitFor(/* 等待未接管结论渲染完成。 */ () => expect(screen.getByTestId('ai-diagnosis-headline').textContent).toContain('意图未命中'));
    expect(screen.getByTestId('ai-diagnosis-headline').textContent).toContain('去补 intents');
  });

  test('未关联商品时说明准入层跳过', /* 验证会话未关联商品的专门文案。 */ async () => {
    getChatAIDiagnosisMock.mockResolvedValue({
      state: 'no-item', reason: '', item_id: '', role_source: '', retention_days: 30, decisions: [], generations: [],
    });
    render(<AIDiagnosisPanel accountID="acc" chatID="chat" />);
    await waitFor(/* 等待未关联商品文案渲染完成。 */ () => expect(screen.getByTestId('ai-diagnosis-headline').textContent).toContain('不产生决策记录'));
    expect(screen.getByText(/仅展示近 30 天/)).toBeTruthy();
  });

  test('读取失败只影响诊断区并提供重试', /* 验证错误分支渲染重试入口且不抛异常。 */ async () => {
    getChatAIDiagnosisMock.mockRejectedValue(new Error('boom'));
    render(<AIDiagnosisPanel accountID="acc" chatID="chat" />);
    await waitFor(/* 等待错误提示渲染完成。 */ () => expect(screen.getByText('读取 AI 诊断失败，请稍后重试')).toBeTruthy());
    expect(screen.getByText('重试')).toBeTruthy();
  });
});
