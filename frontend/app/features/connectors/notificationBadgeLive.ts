// notificationBadgeLive 是站内通知变更的轻量广播通道：通知列表刷新或标记已读后发布，
// 应用壳的未读徽章订阅后重新统计，避免徽章与通知页各自持有过期快照。

/** NotificationBadgeListener 是徽章刷新信号的接收回调，不携带任何业务载荷。 */
type NotificationBadgeListener = () => void;

// listeners 保存当前挂载的徽章刷新订阅者。
const listeners = new Set<NotificationBadgeListener>();

/** subscribeNotificationBadgeRefresh 注册刷新订阅并返回幂等取消函数。 */
export const subscribeNotificationBadgeRefresh = (
  /** listener 是收到通知变更后重新统计未读的回调。 */
  listener: NotificationBadgeListener,
): (() => void) => {
  listeners.add(listener);
  return /* unsubscribe 取消当前徽章刷新订阅，重复调用安全。 */ () => {
    listeners.delete(listener);
  };
};

/** publishNotificationBadgeRefresh 向全部订阅者广播一次通知变更信号。 */
export const publishNotificationBadgeRefresh = (): void => {
  for (const /* listener 是当前待通知的徽章刷新订阅者。 */ listener of listeners) listener();
};
