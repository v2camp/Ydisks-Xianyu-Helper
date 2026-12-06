// @vitest-environment jsdom
import { cleanup,render,screen,waitFor } from '@testing-library/react';
import { afterEach,describe,expect,test,vi } from 'vitest';
import AISimulatePanel from './AISimulatePanel';

// simulateChatReplyMock 是试跑请求替身，按用例返回不同结果。
const simulateChatReplyMock = vi.fn();

vi.mock('../api', /* 用替身替换试跑请求，避免真实模型调用。 */ () => ({
  simulateChatReply: /* 试跑请求委托给替身 */ (...args: unknown[]) => simulateChatReplyMock(...args),
}));

afterEach(/* 每个用例结束后卸载渲染树并重置替身。 */ () => {
  cleanup();
  simulateChatReplyMock.mockReset();
});

describe('AISimulatePanel', /* 用例组验证未接管结论、守卫改写与未跑环境提示。 */ () => {
  test('未接管时只展示判定，不展示模型原稿', /* 验证省下模型调用的分支。 */ async () => {
    simulateChatReplyMock.mockResolvedValue({
      takeover: false, hit_intents: [], intent: '', model: '', system_prompt: 'sys', reply: '',
      guarded_reply: '', guard_reason: '', guard_hit: false, latency_ms: 0, warnings: [],
      not_run: ['防抖', '真实投递'],
    });
    render(<AISimulatePanel accountID="acc" chatID="chat" itemID="item-1" />);
    // input 是试跑问题输入框。
    const input = screen.getByLabelText('试跑问题');
    input.textContent = '能便宜点吗';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    // 直接触发点击，验证请求与渲染路径。
    screen.getByText('试跑一次').click();
    await waitFor(/* 等待试跑结论渲染。 */ () => expect(screen.getByTestId('ai-simulate-result')).toBeTruthy());
    expect(screen.getByText('不会接管')).toBeTruthy();
    expect(screen.queryByText('模型原稿')).toBeNull();
    expect(screen.getByText(/未经过：防抖、真实投递/)).toBeTruthy();
  });

  test('守卫改写时同时展示原稿与改写结果', /* 验证双文本分支。 */ async () => {
    simulateChatReplyMock.mockResolvedValue({
      takeover: true, hit_intents: ['shipping'], intent: 'shipping', model: 'gpt-test',
      system_prompt: 'sys', reply: '我们全店都发顺丰', guarded_reply: '发货方式以商品详情为准',
      guard_reason: 'delivery-channel', guard_hit: true, latency_ms: 120, warnings: [],
      not_run: ['报价绑定'],
    });
    render(<AISimulatePanel accountID="acc" chatID="chat" itemID="item-1" />);
    // input 是试跑问题输入框。
    const input = screen.getByLabelText('试跑问题');
    input.textContent = '发什么快递';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    screen.getByText('试跑一次').click();
    await waitFor(/* 等待守卫改写结果渲染。 */ () => expect(screen.getByText(/守卫改写（delivery-channel）/)).toBeTruthy());
    expect(screen.getByText('我们全店都发顺丰')).toBeTruthy();
    expect(screen.getByText('发货方式以商品详情为准')).toBeTruthy();
  });
});
