import { useCallback,useEffect,useRef,useState } from 'react';
import { getNotificationEvents } from './api';
import { subscribeNotificationBadgeRefresh } from './notificationBadgeLive';
import { countUnreadByLevel,emptyNotificationUnreadCounts } from './notificationLevels';
import type { NotificationUnreadCounts } from './notificationLevels';
import { notificationErrorMessage } from './state';

/** NotificationBadgesState 描述应用壳加载的租户通知分级未读徽章状态。 */
export interface NotificationBadgesState {
  /** counts 保存严重、警告、提示三档未读条数。 */
  counts: NotificationUnreadCounts;
  /** error 保存最近一次统计失败的可读提示；失败时保留上一次计数。 */
  error: string | null;
  /** load 重新读取租户事件并重算各档未读。 */
  load: () => Promise<void>;
}

// useNotificationBadges 在应用壳内加载一次租户通知，按级别统计未读并订阅通知变更刷新。
export const useNotificationBadges = (): NotificationBadgesState => {
  // counts 保存当前三档未读数；初始为零，读取失败时保持上一次成功值。
  const [counts, setCounts] = useState<NotificationUnreadCounts>(emptyNotificationUnreadCounts);
  // error 保存最近一次读取失败提示。
  const [error, setError] = useState<string | null>(null);
  // loadGeneration 隔离刷新与卸载产生的旧响应。
  const loadGeneration = useRef(0);
  // loadAbort 保存当前统计请求的取消控制器。
  const loadAbort = useRef<AbortController | null>(null);

  // load 读取租户事件并按级别统计未读，丢弃过期或被取消的响应。
  const load = useCallback(
    // loadCallback 执行一次徽章未读统计。
    async () => {
      // generation 标记本次统计代次。
      const generation = ++loadGeneration.current;
      loadAbort.current?.abort();
      // controller 允许后续刷新或卸载取消本次请求。
      const controller = new AbortController();
      loadAbort.current = controller;
      setError(null);
      try {
        // result 是当前用户的租户事件列表。
        const result = await getNotificationEvents(100, { signal: controller.signal });
        if (generation !== loadGeneration.current || controller.signal.aborted) return;
        setCounts(countUnreadByLevel(result.items));
      } catch (loadError: unknown /* loadError 是本次徽章统计失败原因。 */) {
        if (generation === loadGeneration.current && !controller.signal.aborted) {
          setError(notificationErrorMessage(loadError, '读取通知未读数失败'));
        }
      }
    },
    [],
  );

  useEffect(
    // subscriptionEffect 负责首次统计、订阅通知变更并在卸载时取消请求与订阅。
    () => {
      void load();
      // unsubscribe 取消徽章刷新订阅。
      const unsubscribe = subscribeNotificationBadgeRefresh(/* refresh 在通知变更后重新统计未读。 */ () => void load());
      return /* cleanup 使旧代次失效、取消在途请求并解除订阅。 */ () => {
        loadGeneration.current += 1;
        loadAbort.current?.abort();
        unsubscribe();
      };
    },
    [load],
  );

  return { counts, error, load };
};
