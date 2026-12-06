// @vitest-environment jsdom
import { act, renderHook } from '@testing-library/react';
import { describe, expect, test } from 'vitest';
import type { UseAutoScrollResult } from './useAutoScroll';
import { useAutoScroll } from './useAutoScroll';

/** createScroller 构造可配置内容高度、视口高度与滚动位置的容器替身。 */
const createScroller = (scrollHeight: number, clientHeight: number, scrollTop: number): HTMLDivElement => {
  // scroller 是本用例使用的滚动容器替身。
  const scroller = document.createElement('div');
  Object.defineProperty(scroller, 'scrollHeight', { configurable: true, value: scrollHeight });
  Object.defineProperty(scroller, 'clientHeight', { configurable: true, value: clientHeight });
  scroller.scrollTop = scrollTop;
  return scroller;
};

/** attachScroller 把容器替身挂到 Hook 返回的引用上。 */
const attachScroller = (result: UseAutoScrollResult, scroller: HTMLDivElement): void => {
  result.ref.current = scroller;
};

/** renderAutoScroll 渲染以依赖值驱动的自动滚动 Hook。 */
const renderAutoScroll = (initialDependency: number) => renderHook(
  // autoScrollHook 把依赖值映射为自动滚动 Hook 的输入。
  (props: { /** dependency 是触发自动滚动判断的消息依赖。 */ dependency: number }) => useAutoScroll(props.dependency),
  { initialProps: { dependency: initialDependency } },
);

describe('useAutoScroll', /* 用例组验证贴底自动滚动、上滚保持与插入更早消息的视口保持。 */ () => {
  test('贴底时内容变化滚动到底部', /* 验证用户停留在底部时自动跟随新消息。 */ () => {
    // hook 是自动滚动 Hook 的渲染结果。
    const hook = renderAutoScroll(0);
    // scroller 是内容高度 1000、视口 400、已贴底的容器替身。
    const scroller = createScroller(1000, 400, 600);
    attachScroller(hook.result.current, scroller);
    act(/* 当前回调切换消息依赖以触发贴底判断。 */ () => hook.rerender({ dependency: 1 }));
    expect(scroller.scrollTop).toBe(1000);
  });

  test('用户上滚后内容变化不强制滚动', /* 验证上滚阅读历史时新消息不打断当前位置。 */ () => {
    // hook 是自动滚动 Hook 的渲染结果。
    const hook = renderAutoScroll(0);
    // scroller 是内容高度 1000、视口 400、已上滚到 100 的容器替身。
    const scroller = createScroller(1000, 400, 100);
    attachScroller(hook.result.current, scroller);
    act(/* 当前回调通知滚动容器用户已上滚。 */ () => hook.result.current.handleScroll());
    act(/* 当前回调切换消息依赖，验证不强制滚动。 */ () => hook.rerender({ dependency: 1 }));
    expect(scroller.scrollTop).toBe(100);
  });

  test('preserveOnPrepend 在插入更早消息时保持视口位置', /* 验证分页加载历史消息后阅读位置不跳动。 */ () => {
    // hook 是自动滚动 Hook 的渲染结果。
    const hook = renderAutoScroll(0);
    // scroller 是内容高度 1000、视口 400、已上滚到 50 的容器替身。
    const scroller = createScroller(1000, 400, 50);
    attachScroller(hook.result.current, scroller);
    act(/* 当前回调模拟插入更早消息并增加内容高度。 */ () => {
      hook.result.current.preserveOnPrepend(/* 当前回调在插入前调整容器内容高度。 */ () => {
        Object.defineProperty(scroller, 'scrollHeight', { configurable: true, value: 1300 });
      });
    });
    // 等待下一帧恢复视口后再断言滚动位置。
    return new Promise<void>(/* 当前回调在下一帧完成视口恢复的等待。 */ resolve => {
      requestAnimationFrame(/* 当前回调在视口恢复后结束等待。 */ () => resolve());
    }).then(/* 当前回调断言滚动位置回补了新增内容高度。 */ () => {
      expect(scroller.scrollTop).toBe(350);
    });
  });
});
