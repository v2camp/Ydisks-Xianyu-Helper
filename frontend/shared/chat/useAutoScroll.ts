import React from 'react';

/** AUTO_SCROLL_THRESHOLD_PX 是判定用户仍贴底的像素容差。 */
const AUTO_SCROLL_THRESHOLD_PX = 32;

/** UseAutoScrollResult 是自动滚动 Hook 的引用与动作。 */
export interface UseAutoScrollResult {
  /** ref 是消息滚动容器引用。 */
  ref: React.MutableRefObject<HTMLDivElement | null>;
  /** handleScroll 在滚动时更新是否贴底。 */
  handleScroll: () => void;
  /** scrollToBottom 强制滚到底部。 */
  scrollToBottom: () => void;
  /** preserveOnPrepend 在插入更早消息前保存高度，回调后恢复视口。 */
  preserveOnPrepend: (mutate: () => void) => void;
}

/**
 * useAutoScroll 维护聊天消息区的贴底状态。
 * dependency 是触发贴底判断的消息依赖，通常传消息数量或最后一条消息键。
 */
export const useAutoScroll = (dependency: unknown): UseAutoScrollResult => {
  // ref 是调用方挂到滚动容器上的引用。
  const ref = React.useRef<HTMLDivElement | null>(null);
  // pinnedRef 标记用户是否停留在底部附近；默认视为贴底。
  const pinnedRef = React.useRef(true);
  // suppressAutoScrollRef 标记一次由调用方自行保持视口的变化，避免插入更早消息时跳到底部。
  const suppressAutoScrollRef = React.useRef(false);

  /** scrollToBottom 把滚动容器对齐到底部并恢复贴底标记。 */
  const scrollToBottom = React.useCallback(/* 当前回调同步滚动到底部并更新贴底标记。 */ (): void => {
    // container 是当前消息滚动容器。
    const container = ref.current;
    if (!container) return;
    container.scrollTop = container.scrollHeight;
    pinnedRef.current = true;
  }, []);

  /** handleScroll 根据距底部距离更新是否继续自动滚动。 */
  const handleScroll = React.useCallback(/* 当前回调根据滚动位置刷新贴底标记。 */ (): void => {
    // container 是当前消息滚动容器。
    const container = ref.current;
    if (!container) return;
    // distanceToBottom 是视口底部与内容底部的像素距离。
    const distanceToBottom = container.scrollHeight - container.scrollTop - container.clientHeight;
    pinnedRef.current = distanceToBottom <= AUTO_SCROLL_THRESHOLD_PX;
  }, []);

  /** preserveOnPrepend 在插入更早消息前保存高度，并在渲染后恢复视口位置。 */
  const preserveOnPrepend = React.useCallback(/* 当前回调按新增内容高度回补滚动位置。 */ (mutate: () => void): void => {
    // container 是插入前的消息滚动容器。
    const container = ref.current;
    if (!container) {
      mutate();
      return;
    }
    // previousScrollHeight 是插入更早消息前的完整内容高度。
    const previousScrollHeight = container.scrollHeight;
    // previousScrollTop 是插入前的滚动位置。
    const previousScrollTop = container.scrollTop;
    suppressAutoScrollRef.current = true;
    mutate();
    /** restoreViewport 在下一帧按内容高度差恢复用户当前阅读位置。 */
    const restoreViewport = (): void => {
      // current 是恢复时可能已被卸载或替换的滚动容器。
      const current = ref.current;
      if (!current) return;
      // addedHeight 是插入更早消息带来的内容高度增量。
      const addedHeight = current.scrollHeight - previousScrollHeight;
      if (addedHeight > 0) current.scrollTop = previousScrollTop + addedHeight;
      suppressAutoScrollRef.current = false;
    };
    // React 状态更新在下一帧提交，恢复动作必须晚于 DOM 变化。
    if (typeof requestAnimationFrame === 'function') {
      requestAnimationFrame(restoreViewport);
    } else {
      void Promise.resolve().then(restoreViewport);
    }
  }, []);

  React.useEffect(/* 当前副作用在消息依赖变化且用户贴底时自动滚动到底部。 */ () => {
    if (suppressAutoScrollRef.current) {
      suppressAutoScrollRef.current = false;
      return;
    }
    if (pinnedRef.current) scrollToBottom();
  }, [dependency, scrollToBottom]);

  return { ref, handleScroll, scrollToBottom, preserveOnPrepend };
};

export default useAutoScroll;
