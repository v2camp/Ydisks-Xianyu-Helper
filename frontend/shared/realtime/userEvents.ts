import { useEffect,useRef } from 'react';

/** UserEventConnectionState 是统一事件连接的可展示状态。 */
export type UserEventConnectionState = 'connecting' | 'online' | 'offline';

/** UserEventFrame 是服务端统一事件流的最小帧；type 决定业务分发。 */
export interface UserEventFrame {
  /** type 是帧类型，例如 message.created、ops.message 或 ready。 */
  type: string;
  /** 其余字段由各业务订阅方按帧类型解释。 */
  [key: string]: unknown;
}

/** UserEventListener 是业务订阅方的帧接收回调。 */
export type UserEventListener = (frame: UserEventFrame) => void;

/** UserEventConnectionListener 是连接状态订阅回调。 */
export type UserEventConnectionListener = (state: UserEventConnectionState) => void;

// listeners 保存已挂载业务页面的事件订阅者。
const listeners = new Set<UserEventListener>();
// connectionListeners 保存连接状态订阅者。
const connectionListeners = new Set<UserEventConnectionListener>();
// currentConnectionState 保存最近一次连接状态，供晚订阅页面立即回放。
let currentConnectionState: UserEventConnectionState = 'connecting';

/** subscribeUserEvents 注册帧监听并返回幂等取消函数。 */
export const subscribeUserEvents = (/** listener 是业务页面接收统一事件帧的回调。 */ listener: UserEventListener): (() => void) => {
  listeners.add(listener);
  return () => listeners.delete(listener);
};

/** subscribeUserConnectionState 注册状态监听并立即回放当前状态。 */
export const subscribeUserConnectionState = (/** listener 是接收连接状态变化的回调。 */ listener: UserEventConnectionListener): (() => void) => {
  listener(currentConnectionState);
  connectionListeners.add(listener);
  return () => connectionListeners.delete(listener);
};

/** publishUserEvent 向全部业务订阅者广播一帧。 */
export const publishUserEvent = (/** frame 是已解析的统一事件帧。 */ frame: UserEventFrame): void => {
  for (const listener /* listener 是当前遍历到的业务订阅回调。 */ of listeners) listener(frame);
};

/** publishUserConnectionState 更新并广播连接状态。 */
export const publishUserConnectionState = (/** state 是连接的最新可展示状态。 */ state: UserEventConnectionState): void => {
  currentConnectionState = state;
  for (const listener /* listener 是当前遍历到的连接状态订阅回调。 */ of connectionListeners) listener(state);
};

/** useUserEventConnection 是统一 WebSocket 的唯一所有者；只能在认证应用壳调用一次。 */
export const useUserEventConnection = (): void => {
  useEffect(/* 当前副作用拥有统一事件连接的建立、退避重连与卸载清理生命周期。 */ () => {
    // disposed 标记组件是否已卸载；卸载后禁止重连。
    let disposed = false;
    // reconnectTimer 保存退避重连定时器；仅此副作用可以清理它。
    let reconnectTimer = 0;
    // retryCount 保存连续断开次数，用于限制退避延迟的最大值。
    let retryCount = 0;
    // socket 保存当前统一事件连接；卸载时由本 Hook 关闭。
    let socket: WebSocket | null = null;
    /** connect 建立认证 Cookie 自动携带的统一事件连接，并在异常关闭后安排有限退避重连。 */
    const connect = (): void => {
      if (disposed) return;
      publishUserConnectionState('connecting');
      // protocol 根据页面协议选择 ws/wss，避免 HTTPS 页面混合内容失败。
      const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
      socket = new WebSocket(`${protocol}//${window.location.host}/api/v1/events`);
      socket.onopen = /* 当前回调在连接成功后重置退避次数并发布在线状态。 */ () => {
        retryCount = 0;
        publishUserConnectionState('online');
      };
      socket.onmessage = /* 当前回调只解析合法 JSON 帧，损坏帧不影响后续连接。 */ event => {
        try {
          // frame 是解析后的统一事件帧。
          const frame = JSON.parse(event.data) as UserEventFrame;
          if (frame && typeof frame.type === 'string') publishUserEvent(frame);
        } catch {
          // 忽略损坏帧，后续合法帧仍可分发。
        }
      };
      socket.onclose = /* 当前回调区分会话失效与普通断开，并决定是否重连。 */ event => {
        if (disposed) return;
        if (event.code === 1008 && event.reason === 'session_invalid') {
          // authLogoutEvent 通知认证壳停止使用失效会话并清理管理登录。
          window.dispatchEvent(new Event('auth:logout'));
          publishUserConnectionState('offline');
          return;
        }
        publishUserConnectionState('offline');
        // delayMs 是最长 15 秒的指数退避，单位为毫秒。
        const delayMs = Math.min(15_000, 1_000 * 2 ** Math.min(retryCount++, 4));
        reconnectTimer = window.setTimeout(connect, delayMs);
      };
      socket.onerror = /* 当前回调将错误统一转换为关闭事件，以复用唯一重连策略。 */ () => socket?.close();
    };
    connect();
    return /* 当前清理函数停止待执行重连并关闭连接，确保卸载后不保留后台任务。 */ () => {
      disposed = true;
      window.clearTimeout(reconnectTimer);
      socket?.close();
      publishUserConnectionState('offline');
    };
  }, []);
};

/** useUserEventsByPrefix 按帧类型前缀订阅事件；handler 用 ref 保持稳定。 */
export const useUserEventsByPrefix = (
  /** prefixes 是业务方关注的帧类型前缀集合，例如 ['ops.']。 */ prefixes: readonly string[],
  /** handler 是命中前缀后执行的帧处理回调。 */ handler: UserEventListener,
): void => {
  // handlerRef 保存最新回调，避免前缀数组或内联函数变化导致重复订阅。
  const handlerRef = useRef(handler);
  handlerRef.current = handler;
  // prefixKey 是前缀数组的稳定比较键。
  const prefixKey = prefixes.join('|');
  useEffect(/* 当前副作用按前缀订阅统一事件，前缀集合变化时重建订阅。 */ () => {
    return subscribeUserEvents(/* frame 是统一事件连接广播的当前帧。 */ frame => {
      // matched 表示当前帧类型是否命中任一前缀。
      const matched = prefixes.some(/* prefix 是当前比较的帧类型前缀。 */ prefix => frame.type.startsWith(prefix));
      if (matched) handlerRef.current(frame);
    });
  }, [prefixKey]);
};
