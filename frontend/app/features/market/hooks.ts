import { useCallback, useEffect, useRef, useState } from 'react';
import {
  getMarketSettings, importMarketLinks, listMarketCandidates, marketErrorText,
  saveMarketSettings, updateMarketCandidate,
} from './api';
import type {
  MarketCandidate, MarketCandidateStatus, MarketImportItem, MarketSettings, MarketSettingsDraft,
} from './models';

// MarketCandidatesState 暴露候选列表、分页、加载状态与刷新动作。
export interface MarketCandidatesState {
  // candidates 是当前页候选。
  candidates: MarketCandidate[];
  // total 是满足过滤条件的总条数。
  total: number;
  // loading 表示列表是否正在加载。
  loading: boolean;
  // error 是最近一次加载失败原因。
  error: string;
  // actionError 是状态更新失败原因。
  actionError: string;
  // reload 按当前过滤条件刷新列表，并丢弃过期响应。
  reload: () => Promise<void>;
  // updateStatus 更新单条候选状态，成功后只改本地行；返回是否成功。
  updateStatus: (candidate: MarketCandidate, status: MarketCandidateStatus) => Promise<boolean>;
}

// useMarketCandidates 管理候选列表的首次加载、过滤刷新与人工状态更新。
export const useMarketCandidates = (status: MarketCandidateStatus | '', minScore: number): MarketCandidatesState => {
  // candidates 保存当前页候选。
  const [candidates, setCandidates] = useState<MarketCandidate[]>([]);
  // total 保存当前过滤条件下的总条数。
  const [total, setTotal] = useState(0);
  // loading 表示列表加载状态。
  const [loading, setLoading] = useState(true);
  // error 保存最近一次加载失败原因。
  const [error, setError] = useState('');
  // actionError 保存状态更新失败原因。
  const [actionError, setActionError] = useState('');
  // generation 用于隔离连续刷新产生的旧响应。
  const generation = useRef(0);
  // abort 保存当前请求的取消控制器。
  const abort = useRef<AbortController | null>(null);

  // reload 按当前过滤条件读取候选列表。
  const reload = useCallback(/* 候选刷新回调读取最新列表。 */ async () => {
    // current 标记本次请求代次。
    const current = ++generation.current;
    abort.current?.abort();
    // controller 允许新刷新取消旧请求。
    const controller = new AbortController();
    abort.current = controller;
    setLoading(true);
    setError('');
    try {
      // page 是服务端归一后的候选分页。
      const page = await listMarketCandidates({ status, minScore }, { signal: controller.signal });
      if (current !== generation.current) return;
      setCandidates(page.candidates);
      setTotal(page.total);
    } catch (loadError /* 列表加载错误 */) {
      if (current === generation.current && !controller.signal.aborted) {
        console.error('加载选品候选失败:', loadError);
        setError(marketErrorText(loadError));
      }
    } finally {
      if (current === generation.current) setLoading(false);
    }
  }, [status, minScore]);

  useEffect(/* 过滤条件变化与卸载取消副作用。 */ () => {
    void reload();
    // cleanup 在条件变化或卸载时终止当前请求。
    return /* 卸载清理 */ () => {
      generation.current += 1;
      abort.current?.abort();
    };
  }, [reload]);

  // updateStatus 更新单条候选的人工状态。
  const updateStatus = useCallback(/* 状态更新回调只改本地对应行。 */ async (candidate: MarketCandidate, nextStatus: MarketCandidateStatus): Promise<boolean> => {
    setActionError('');
    try {
      await updateMarketCandidate(candidate.id, nextStatus, candidate.note);
      setCandidates(previous /* previous 是更新前的候选列表。 */ => previous.map(/* 单条候选更新 */ row => (
        row.id === candidate.id ? { ...row, status: nextStatus } : row
      )));
      return true;
    } catch (updateError /* 状态更新错误 */) {
      console.error('更新选品候选失败:', updateError);
      setActionError(marketErrorText(updateError));
      return false;
    }
  }, []);

  return { candidates, total, loading, error, actionError, reload, updateStatus };
};

// MarketSettingsState 暴露设置读取、保存与校验错误。
export interface MarketSettingsState {
  // settings 是当前设置；null 表示尚未加载。
  settings: MarketSettings | null;
  // loading 表示设置是否正在读取。
  loading: boolean;
  // saving 表示设置是否正在保存。
  saving: boolean;
  // loadError 是设置读取失败原因。
  loadError: string;
  // saveError 是设置保存失败原因。
  saveError: string;
  // reload 重新读取设置。
  reload: () => Promise<void>;
  // save 保存草稿；返回是否保存成功。
  save: (draft: MarketSettingsDraft) => Promise<boolean>;
}

// useMarketSettings 管理市场设置的读取与保存。
export const useMarketSettings = (): MarketSettingsState => {
  // settings 保存当前设置。
  const [settings, setSettings] = useState<MarketSettings | null>(null);
  // loading 表示设置读取状态。
  const [loading, setLoading] = useState(true);
  // saving 表示设置保存状态。
  const [saving, setSaving] = useState(false);
  // loadError 保存设置读取失败原因。
  const [loadError, setLoadError] = useState('');
  // saveError 保存设置保存失败原因。
  const [saveError, setSaveError] = useState('');
  // abort 保存设置读取的取消控制器。
  const abort = useRef<AbortController | null>(null);

  // reload 读取最新设置。
  const reload = useCallback(/* 设置刷新回调读取最新配置。 */ async () => {
    abort.current?.abort();
    // controller 允许卸载时取消设置读取。
    const controller = new AbortController();
    abort.current = controller;
    setLoading(true);
    setLoadError('');
    try {
      // next 是服务端归一后的设置。
      const next = await getMarketSettings({ signal: controller.signal });
      if (!controller.signal.aborted) setSettings(next);
    } catch (loadErr /* 设置读取错误 */) {
      if (!controller.signal.aborted) {
        console.error('读取市场设置失败:', loadErr);
        setLoadError(marketErrorText(loadErr));
      }
    } finally {
      if (!controller.signal.aborted) setLoading(false);
    }
  }, []);

  useEffect(/* 设置首次加载与卸载取消副作用。 */ () => {
    void reload();
    // cleanup 在卸载时终止设置读取。
    return /* 卸载清理 */ () => abort.current?.abort();
  }, [reload]);

  // save 保存设置草稿。
  const save = useCallback(/* 设置保存回调写回服务端结果。 */ async (draft: MarketSettingsDraft): Promise<boolean> => {
    setSaving(true);
    setSaveError('');
    try {
      // saved 是服务端归一后的设置。
      const saved = await saveMarketSettings(draft);
      setSettings(saved);
      return true;
    } catch (saveErr /* 设置保存错误 */) {
      console.error('保存市场设置失败:', saveErr);
      setSaveError(marketErrorText(saveErr));
      return false;
    } finally {
      setSaving(false);
    }
  }, []);

  return { settings, loading, saving, loadError, saveError, reload, save };
};

// MarketImportState 暴露链接导入动作与逐条结果。
export interface MarketImportState {
  // importing 表示导入请求进行中。
  importing: boolean;
  // results 是与输入链接一一对应的逐条结果。
  results: MarketImportItem[];
  // error 是整批导入失败原因。
  error: string;
  // submit 提交一批链接；返回是否存在成功项。
  submit: (links: string[]) => Promise<boolean>;
  // reset 清空逐条结果与错误。
  reset: () => void;
}

// useMarketImport 管理人工链接导入。
export const useMarketImport = (): MarketImportState => {
  // importing 表示导入请求状态。
  const [importing, setImporting] = useState(false);
  // results 保存逐条导入结果。
  const [results, setResults] = useState<MarketImportItem[]>([]);
  // error 保存整批导入失败原因。
  const [error, setError] = useState('');

  // submit 提交一批链接并保留逐条结果。
  const submit = useCallback(/* 导入回调提交链接并保留逐条结果。 */ async (links: string[]): Promise<boolean> => {
    setImporting(true);
    setError('');
    setResults([]);
    try {
      // items 是逐条导入结果。
      const items = await importMarketLinks(links);
      setResults(items);
      return items.some(/* 成功项判断 */ item => item.status !== 'failed');
    } catch (importError /* 整批导入错误 */) {
      console.error('导入商品链接失败:', importError);
      setError(marketErrorText(importError));
      return false;
    } finally {
      setImporting(false);
    }
  }, []);

  // reset 清空逐条结果与错误，供重新打开弹窗时使用。
  const reset = useCallback(/* 重置回调清空导入结果。 */ () => {
    setResults([]);
    setError('');
  }, []);

  return { importing, results, error, submit, reset };
};
