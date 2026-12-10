import { useCallback, useEffect, useRef, useState } from 'react';
import { listProductProfiles } from './api';
import type { ProductProfile } from './models';

// ProductProfilesState 暴露档案列表、加载状态与刷新动作。
export interface ProductProfilesState {
  // profiles 是当前档案列表。
  profiles: ProductProfile[];
  // loading 表示列表是否正在加载。
  loading: boolean;
  // error 是最近一次加载失败原因；空串表示无错误。
  error: string;
  // reload 刷新档案列表并丢弃过期响应。
  reload: () => Promise<void>;
}

// useProductProfiles 管理档案列表的首次加载、刷新与请求取消。
export const useProductProfiles = (): ProductProfilesState => {
  // profiles 保存当前档案列表。
  const [profiles, setProfiles] = useState<ProductProfile[]>([]);
  // loading 表示列表加载状态。
  const [loading, setLoading] = useState(true);
  // error 保存最近一次加载失败原因。
  const [error, setError] = useState('');
  // generation 用于隔离连续刷新产生的旧响应。
  const generation = useRef(0);
  // abort 保存当前请求的取消控制器。
  const abort = useRef<AbortController | null>(null);

  // reload 读取最新档案列表。
  const reload = useCallback(/* 列表刷新回调读取最新档案。 */ async () => {
    // current 标记本次请求代次。
    const current = ++generation.current;
    abort.current?.abort();
    // controller 允许新刷新取消旧请求。
    const controller = new AbortController();
    abort.current = controller;
    setLoading(true);
    setError('');
    try {
      // result 是当前请求返回的档案列表。
      const result = await listProductProfiles({ signal: controller.signal });
      if (current !== generation.current) return;
      setProfiles(result);
    } catch (loadError /* 列表加载错误 */) {
      if (current === generation.current && !controller.signal.aborted) {
        console.error('加载货品档案失败:', loadError);
        setError('加载货品档案失败，请重试。');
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

  return { profiles, loading, error, reload };
};
