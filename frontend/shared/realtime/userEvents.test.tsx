// @vitest-environment jsdom
import { act,renderHook } from '@testing-library/react';
import { afterEach,beforeEach,describe,expect,test,vi } from 'vitest';
import type { UserEventConnectionState,UserEventFrame } from './userEvents';
import { subscribeUserConnectionState,subscribeUserEvents,useUserEventConnection,useUserEventsByPrefix } from './userEvents';

/** FakeWebSocket 是可手动驱动事件的 WebSocket 替身，避免测试连接真实服务端。 */
class FakeWebSocket {
  /** instances 按创建顺序汇总全部替身，供测试取用当前连接。 */
  static instances: FakeWebSocket[] = [];

  /** url 保存构造时传入的连接地址。 */
  readonly url: string;
  /** onopen 是连接建立成功回调。 */
  onopen: (() => void) | null = null;
  /** onmessage 是服务端文本帧回调。 */
  onmessage: ((event: { /** data 保存服务端推送的原始文本。 */ data: string }) => void) | null = null;
  /** onclose 是连接关闭回调，区分关闭码与原因。 */
  onclose: ((event: { /** code 是关闭码。 */ code: number; /** reason 是关闭原因。 */ reason: string }) => void) | null = null;
  /** onerror 是连接异常回调。 */
  onerror: (() => void) | null = null;
  /** closed 记录测试侧是否调用过主动关闭。 */
  closed = false;

  /** 构造替身并登记到静态列表，便于断言重连次数与地址。 */
  constructor(url: string) {
    this.url = url;
    FakeWebSocket.instances.push(this);
  }

  /** close 记录主动关闭，不自动触发 onclose，以区分组件卸载与服务端断开。 */
  close(): void {
    this.closed = true;
  }

  /** emitOpen 模拟握手成功。 */
  emitOpen(): void {
    this.onopen?.();
  }

  /** emitMessage 模拟服务端下发一条原始文本帧。 */
  emitMessage(data: string): void {
    this.onmessage?.({ data });
  }

  /** emitClose 模拟服务端或网络关闭连接。 */
  emitClose(code: number, reason = ''): void {
    this.onclose?.({ code, reason });
  }
}

describe('shared user events', /* 当前测试组验证统一实时事件总线的连接、分发与过滤行为。 */ () => {
  beforeEach(/* 当前回调重置连接替身并启用假定时器，隔离每个场景的全局状态。 */ () => {
    FakeWebSocket.instances = [];
    vi.stubGlobal('WebSocket', FakeWebSocket);
    vi.useFakeTimers();
  });

  afterEach(/* 当前回调恢复真实计时器与全局对象，避免泄漏到其他前端测试。 */ () => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  test('连接 Hook 连接统一事件端点并在断开后退避重连', /* 当前回调验证唯一 WebSocket 所有者、指数退避与卸载关闭。 */ () => {
    // hook 是统一事件连接 Hook 的渲染结果。
    const hook = renderHook(
      // connectionHookFactory 挂载唯一 WebSocket 所有者。
      () => useUserEventConnection(),
    );
    expect(FakeWebSocket.instances).toHaveLength(1);
    // firstSocket 保存首次建立的连接替身。
    const firstSocket = FakeWebSocket.instances[0];
    expect(firstSocket.url).toMatch(/\/api\/v1\/events$/);
    act(
      // disconnectAction 模拟普通网络断开，应安排退避重连。
      () => firstSocket.emitClose(1000, ''),
    );
    expect(FakeWebSocket.instances).toHaveLength(1);
    act(
      // backoffAction 推进首个退避周期，验证重连被创建。
      () => vi.advanceTimersByTime(1_000),
    );
    expect(FakeWebSocket.instances).toHaveLength(2);
    hook.unmount();
    expect(FakeWebSocket.instances[1].closed).toBe(true);
  });

  test('合法帧广播给订阅者且损坏帧被忽略', /* 当前回调验证 JSON 解析成功才分发给业务订阅方。 */ () => {
    // hook 是统一事件连接 Hook 的渲染结果。
    const hook = renderHook(
      // connectionHookFactory 挂载唯一 WebSocket 所有者。
      () => useUserEventConnection(),
    );
    // receivedFrames 保存业务订阅方实际收到的帧。
    const receivedFrames: UserEventFrame[] = [];
    // unsubscribe 是帧订阅的取消函数。
    const unsubscribe = subscribeUserEvents(
      // frameCollector 记录每一个分发给业务方的帧。
      frame => receivedFrames.push(frame),
    );
    // socket 保存当前连接替身。
    const socket = FakeWebSocket.instances[0];
    act(
      // brokenFrameAction 模拟无法解析的损坏帧，应被静默忽略。
      () => socket.emitMessage('{not-json'),
    );
    act(
      // validFrameAction 模拟合法聊天帧，应广播给订阅方。
      () => socket.emitMessage(JSON.stringify({ type: 'message.created', message: { id: 1 } })),
    );
    expect(receivedFrames).toHaveLength(1);
    expect(receivedFrames[0].type).toBe('message.created');
    unsubscribe();
    hook.unmount();
  });

  test('连接状态订阅立即回放并收到 connecting、online、offline', /* 当前回调验证状态订阅的即时回放与后续变化通知。 */ () => {
    // observedStates 保存连接状态订阅按序收到的状态。
    const observedStates: UserEventConnectionState[] = [];
    // unsubscribe 是连接状态订阅的取消函数。
    const unsubscribe = subscribeUserConnectionState(
      // stateCollector 记录每一次连接状态通知。
      state => observedStates.push(state),
    );
    expect(observedStates).toHaveLength(1);
    // hook 是统一事件连接 Hook 的渲染结果。
    const hook = renderHook(
      // connectionHookFactory 挂载唯一 WebSocket 所有者。
      () => useUserEventConnection(),
    );
    expect(observedStates).toContain('connecting');
    // socket 保存当前连接替身。
    const socket = FakeWebSocket.instances[0];
    act(
      // openAction 模拟握手成功。
      () => socket.emitOpen(),
    );
    expect(observedStates).toContain('online');
    act(
      // closeAction 模拟普通断开，应发布离线状态。
      () => socket.emitClose(1000, ''),
    );
    expect(observedStates.at(-1)).toBe('offline');
    unsubscribe();
    hook.unmount();
  });

  test('会话失效关闭会派发登出事件且不再重连', /* 当前回调验证 1008 session_invalid 的认证处理。 */ () => {
    // logoutListener 是应用壳登出事件的监听替身。
    const logoutListener = vi.fn();
    window.addEventListener('auth:logout', logoutListener);
    // hook 是统一事件连接 Hook 的渲染结果。
    const hook = renderHook(
      // connectionHookFactory 挂载唯一 WebSocket 所有者。
      () => useUserEventConnection(),
    );
    act(
      // sessionInvalidAction 模拟服务端以会话失效关闭连接。
      () => FakeWebSocket.instances[0].emitClose(1008, 'session_invalid'),
    );
    expect(logoutListener).toHaveBeenCalledTimes(1);
    act(
      // noReconnectAction 推进退避时间，验证会话失效后不再重连。
      () => vi.advanceTimersByTime(30_000),
    );
    expect(FakeWebSocket.instances).toHaveLength(1);
    hook.unmount();
    window.removeEventListener('auth:logout', logoutListener);
  });

  test('前缀订阅只接收运营帧', /* 当前回调验证 useUserEventsByPrefix 按帧类型前缀过滤。 */ () => {
    // connectionHook 是统一事件连接 Hook 的渲染结果。
    const connectionHook = renderHook(
      // connectionHookFactory 挂载唯一 WebSocket 所有者。
      () => useUserEventConnection(),
    );
    // opsHandler 是运营前缀订阅的回调替身。
    const opsHandler = vi.fn();
    // prefixHook 是前缀订阅 Hook 的渲染结果。
    const prefixHook = renderHook(
      // prefixHookFactory 只订阅运营前缀帧。
      () => useUserEventsByPrefix(['ops.'], opsHandler),
    );
    // socket 保存当前连接替身。
    const socket = FakeWebSocket.instances[0];
    act(
      // opsFrameAction 模拟运营消息帧，应命中运营订阅。
      () => socket.emitMessage(JSON.stringify({ type: 'ops.message', thread_id: 7 })),
    );
    expect(opsHandler).toHaveBeenCalledTimes(1);
    act(
      // chatFrameAction 模拟聊天帧，不应命中运营订阅。
      () => socket.emitMessage(JSON.stringify({ type: 'message.created', message: { id: 1 } })),
    );
    expect(opsHandler).toHaveBeenCalledTimes(1);
    prefixHook.unmount();
    connectionHook.unmount();
  });
});
