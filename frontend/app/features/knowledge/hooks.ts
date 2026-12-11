import { useCallback, useEffect, useRef, useState } from 'react';
import { listKnowledgeEntries } from './api';
import type { KnowledgeEntry } from './models';

// KnowledgeEntriesState 暴露条目列表、加载状态与刷新动作。
export interface KnowledgeEntriesState {
  // entries 是当前条目列表。
  entries: KnowledgeEntry[];
  // loading 表示列表是否正在加载。
  loading: boolean;
  // error 是最近一次加载失败原因。
  error: string;
  // reload 刷新条目列表并丢弃过期响应。
  reload: () => Promise<void>;
}

// useKnowledgeEntries 管理条目列表的首次加载、刷新与请求取消。
export const useKnowledgeEntries = (): KnowledgeEntriesState => {
  // entries 保存当前条目列表。
  const [entries, setEntries] = useState<KnowledgeEntry[]>([]);
  // loading 表示列表加载状态。
  const [loading, setLoading] = useState(true);
  // error 保存最近一次加载失败原因。
  const [error, setError] = useState('');
  // generation 用于隔离连续刷新产生的旧响应。
  const generation = useRef(0);
  // abort 保存当前请求的取消控制器。
  const abort = useRef<AbortController | null>(null);

  // reload 读取最新条目列表。
  const reload = useCallback(/* 列表刷新回调读取最新条目。 */ async () => {
    // current 标记本次请求代次。
    const current = ++generation.current;
    abort.current?.abort();
    // controller 允许新刷新取消旧请求。
    const controller = new AbortController();
    abort.current = controller;
    setLoading(true);
    setError('');
    try {
      // result 是当前请求返回的条目列表。
      const result = await listKnowledgeEntries({ signal: controller.signal });
      if (current !== generation.current) return;
      setEntries(result);
    } catch (loadError /* 列表加载错误 */) {
      if (current === generation.current && !controller.signal.aborted) {
        console.error('加载知识条目失败:', loadError);
        setError('加载知识条目失败，请重试。');
      }
    } finally {
      if (current === generation.current) setLoading(false);
    }
  }, []);

  useEffect(/* 首次加载与卸载取消副作用。 */ () => {
    void reload();
    // cleanup 在页面卸载时终止当前请求。
    return /* 卸载清理 */ () => {
      generation.current += 1;
      abort.current?.abort();
    };
  }, [reload]);

  return { entries, loading, error, reload };
};
