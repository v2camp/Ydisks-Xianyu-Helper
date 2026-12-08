// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import type React from 'react';
import { afterEach, describe, expect, test, vi } from 'vitest';
import { Composer } from './Composer';

afterEach(/* 每个用例结束后卸载渲染树并恢复替身，避免跨用例污染。 */ () => {
  cleanup();
  vi.restoreAllMocks();
});

/** renderComposer 渲染带默认替身的输入框，返回文本域与发送按钮。 */
const renderComposer = (overrides: Partial<React.ComponentProps<typeof Composer>> = {}) => {
  // onChange 是正文变化的替身。
  const onChange = vi.fn();
  // onSend 是发送动作的替身。
  const onSend = vi.fn();
  render(<Composer value="你好" onChange={onChange} onSend={onSend} {...overrides} />);
  // textarea 是渲染出的正文输入框。
  const textarea = screen.getByRole('textbox') as HTMLTextAreaElement;
  // sendButton 是渲染出的发送按钮。
  const sendButton = screen.getByRole('button', { name: '发送消息' });
  return { onChange, onSend, textarea, sendButton };
};

describe('Composer', /* 用例组验证输入、快捷键、组合态与发送按钮禁用规则。 */ () => {
  test('输入正文触发 onChange', /* 验证文本域把最新正文交给调用方。 */ () => {
    // 渲染结果携带正文变化替身与输入框。
    const { onChange, textarea } = renderComposer();
    fireEvent.change(textarea, { target: { value: '新的正文' } });
    expect(onChange).toHaveBeenCalledWith('新的正文');
  });

  test('Enter 发送，Shift+Enter 不发送', /* 验证快捷键只拦截不带修饰键的回车。 */ () => {
    // 渲染结果携带发送替身与输入框。
    const { onSend, textarea } = renderComposer();
    fireEvent.keyDown(textarea, { key: 'Enter', shiftKey: true });
    expect(onSend).not.toHaveBeenCalled();
    fireEvent.keyDown(textarea, { key: 'Enter' });
    expect(onSend).toHaveBeenCalledTimes(1);
  });

  test('中文输入法组合态不发送', /* 验证 isComposing 为真时回车只用于确认候选词。 */ () => {
    // 渲染结果携带发送替身与输入框。
    const { onSend, textarea } = renderComposer();
    // composingEvent 是携带组合态标记的原生回车事件。
    const composingEvent = new KeyboardEvent('keydown', { key: 'Enter', isComposing: true, bubbles: true, cancelable: true });
    fireEvent(textarea, composingEvent);
    expect(onSend).not.toHaveBeenCalled();
  });

  test('空值、禁用与发送中都会禁用发送按钮', /* 验证发送按钮只在正文非空且可交互时启用。 */ () => {
    // 空白正文渲染出的发送按钮应保持禁用。
    const { sendButton } = renderComposer({ value: '   ' });
    expect((sendButton as HTMLButtonElement).disabled).toBe(true);

    cleanup();

    // disabledButton 是整体禁用状态下的发送按钮。
    const { sendButton: disabledButton } = renderComposer({ disabled: true });
    expect((disabledButton as HTMLButtonElement).disabled).toBe(true);

    cleanup();

    // sendingButton 是发送进行中的发送按钮。
    const { sendButton: sendingButton } = renderComposer({ sending: true });
    expect((sendingButton as HTMLButtonElement).disabled).toBe(true);

    cleanup();

    // enabledButton 是正文非空且可交互时的发送按钮。
    const { sendButton: enabledButton } = renderComposer();
    expect((enabledButton as HTMLButtonElement).disabled).toBe(false);
  });

  test('渲染 hint、toolbar 与 extraToolbar', /* 验证提示区与两侧工具栏位于输入框上方。 */ () => {
    render(
      <Composer
        value=""
        onChange={vi.fn()}
        onSend={vi.fn()}
        hint={<span>免授权已开启</span>}
        toolbar={<button type="button">表情</button>}
        extraToolbar={<button type="button">快捷回复</button>}
      />,
    );
    expect(screen.getByText('免授权已开启')).toBeTruthy();
    expect(screen.getByRole('button', { name: '表情' })).toBeTruthy();
    expect(screen.getByRole('button', { name: '快捷回复' })).toBeTruthy();
  });

  test('onPaste 透传剪贴板事件', /* 验证调用方可接管图片粘贴而不影响正文输入组件。 */ () => {
    // onPaste 是粘贴事件的替身。
    const onPaste = vi.fn();
    // 渲染结果携带输入框。
    const { textarea } = renderComposer({ onPaste });
    fireEvent.paste(textarea);
    expect(onPaste).toHaveBeenCalledTimes(1);
  });
  test('生成中把发送键换成停止键且回车不发送', /* 验证忙碌态只暴露中断入口。 */ () => {
    // onSend 是发送动作的替身。
    const onSend = vi.fn();
    // onStop 是中断动作的替身。
    const onStop = vi.fn();
    render(<Composer value="继续补充" onChange={vi.fn()} onSend={onSend} onStop={onStop} busy />);
    expect(screen.queryByRole('button', { name: '发送消息' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: '停止生成' }));
    expect(onStop).toHaveBeenCalledTimes(1);
    fireEvent.keyDown(screen.getByRole('textbox'), { key: 'Enter' });
    expect(onSend).not.toHaveBeenCalled();
    expect(screen.getByText('生成中，可随时停止')).toBeTruthy();
  });

  test('接近字数上限时展示计数', /* 验证计数只在接近上限时出现。 */ () => {
    // short 是远低于上限的正文渲染结果。
    renderComposer({ value: '短文本', maxLength: 100 });
    expect(screen.queryByText('4/100')).toBeNull();
    cleanup();
    render(<Composer value={'x'.repeat(90)} onChange={vi.fn()} onSend={vi.fn()} maxLength={100} />);
    expect(screen.getByText('90/100')).toBeTruthy();
  });
});
