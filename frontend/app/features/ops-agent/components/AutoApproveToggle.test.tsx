// @vitest-environment jsdom
import { cleanup,fireEvent,render,screen } from '@testing-library/react';
import { afterEach,describe,expect,test,vi } from 'vitest';
import { AutoApproveToggle } from './AutoApproveToggle';

afterEach(/* 当前回调隔离每个用例创建的 DOM。 */ () => cleanup());

describe('AutoApproveToggle', /* 当前测试组验证免授权二次确认与开启后的红色提示。 */ () => {
  test('关闭时点击开启先出现确认行，确认后才提交', /* 当前测试验证开启前的二次确认。 */ () => {
    // onChange 是开关变更回调替身。
    const onChange = vi.fn();
    render(<AutoApproveToggle enabled={false} onChange={onChange} />);
    fireEvent.click(screen.getByRole('switch', { name: '免授权执行' }));
    expect(onChange).not.toHaveBeenCalled();
    expect(screen.getByTestId('auto-approve-confirm')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: '确认开启' }));
    expect(onChange).toHaveBeenCalledWith(true);
  });

  test('确认行可取消且不提交', /* 当前测试验证取消开启意图。 */ () => {
    // onChange 是开关变更回调替身。
    const onChange = vi.fn();
    render(<AutoApproveToggle enabled={false} onChange={onChange} />);
    fireEvent.click(screen.getByRole('switch', { name: '免授权执行' }));
    fireEvent.click(screen.getByRole('button', { name: '取消' }));
    expect(screen.queryByTestId('auto-approve-confirm')).toBeNull();
    expect(onChange).not.toHaveBeenCalled();
  });

  test('开启时展示红色常驻提示并可直接关闭', /* 当前测试验证开启态提示与关闭路径。 */ () => {
    // onChange 是开关变更回调替身。
    const onChange = vi.fn();
    render(<AutoApproveToggle enabled onChange={onChange} />);
    expect(screen.getByText('免授权已开启：所有风险动作将直接执行并写入审计')).toBeTruthy();
    fireEvent.click(screen.getByRole('switch', { name: '免授权执行' }));
    expect(onChange).toHaveBeenCalledWith(false);
  });
});
