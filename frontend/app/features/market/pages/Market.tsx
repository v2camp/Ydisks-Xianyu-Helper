import { Filter, Radar, RefreshCw, Settings, Upload } from 'lucide-react';
import React, { useEffect, useState } from 'react';
import { getMarketCandidate, marketErrorText, scanMarket } from '../api';
import CandidateDetailDrawer from '../components/CandidateDetailDrawer';
import CandidateTable from '../components/CandidateTable';
import ImportDialog from '../components/ImportDialog';
import MarketSettingsDrawer from '../components/MarketSettingsDrawer';
import { useMarketCandidates, useMarketImport, useMarketSettings } from '../hooks';
import {
  MARKET_CANDIDATE_STATUS_LABELS, type MarketCandidate, type MarketCandidateDetail,
  type MarketCandidateStatus, type MarketSettingsDraft,
} from '../models';

// StatusOption 是筛选栏的状态选项。
interface StatusOption {
  // value 是状态值；空串表示全部状态。
  value: MarketCandidateStatus | '';
  // label 是选项中文标签。
  label: string;
}

// statusOptions 是筛选栏可选的人工状态；空串表示全部。
const statusOptions: StatusOption[] = [
  { value: '', label: '全部状态' },
  ...Object.entries(MARKET_CANDIDATE_STATUS_LABELS).map(/* 状态选项 */ ([value, label]) => ({
    value: value as MarketCandidateStatus,
    label,
  })),
];

// Market 渲染选品情报页：候选清单、详情抽屉、导入弹窗与市场设置。
const Market: React.FC = () => {
  // status 是状态筛选条件。
  const [status, setStatus] = useState<MarketCandidateStatus | ''>('');
  // minScore 是最低分筛选条件。
  const [minScore, setMinScore] = useState(0);
  // candidatesState 是候选列表 Hook 状态。
  const { candidates, total, loading, error, actionError, reload, updateStatus } = useMarketCandidates(status, minScore);
  // importState 是链接导入 Hook 状态。
  const importState = useMarketImport();
  // settingsState 是市场设置 Hook 状态。
  const settingsState = useMarketSettings();
  // selectedId 是详情抽屉对应的候选主键；0 表示未打开。
  const [selectedId, setSelectedId] = useState(0);
  // detail 是候选详情与同簇对比。
  const [detail, setDetail] = useState<MarketCandidateDetail | null>(null);
  // detailLoading 表示详情是否正在加载。
  const [detailLoading, setDetailLoading] = useState(false);
  // detailError 是详情加载失败原因。
  const [detailError, setDetailError] = useState('');
  // importOpen 表示导入弹窗是否可见。
  const [importOpen, setImportOpen] = useState(false);
  // settingsOpen 表示设置抽屉是否可见。
  const [settingsOpen, setSettingsOpen] = useState(false);
  // message 是刷新与保存等动作的结果提示。
  const [message, setMessage] = useState('');
  // scanning 表示过期刷新请求进行中。
  const [scanning, setScanning] = useState(false);

  useEffect(/* 详情抽屉打开时按候选主键加载详情。 */ () => {
    if (selectedId <= 0) {
      setDetail(null);
      setDetailError('');
      return;
    }
    // controller 允许切换候选时取消上一次详情请求。
    const controller = new AbortController();
    setDetail(null);
    setDetailLoading(true);
    setDetailError('');
    getMarketCandidate(selectedId, { signal: controller.signal })
      .then(/* 详情加载成功 */ next => {
        if (!controller.signal.aborted) setDetail(next);
      })
      .catch(/* 详情加载失败 */ loadError => {
        if (!controller.signal.aborted) setDetailError(marketErrorText(loadError));
      })
      .finally(/* 详情加载收口 */ () => {
        if (!controller.signal.aborted) setDetailLoading(false);
      });
    return /* 卸载或切换候选时取消请求 */ () => controller.abort();
  }, [selectedId]);

  // openImport 打开导入弹窗并清空上一次结果。
  const openImport = () => {
    importState.reset();
    setImportOpen(true);
  };

  // submitImport 提交链接；存在成功项时刷新候选列表。
  const submitImport = async (links: string[]) => {
    // accepted 表示本批是否存在成功项。
    const accepted = await importState.submit(links);
    if (accepted) await reload();
  };

  // handleScan 刷新过期商品并重算候选。
  const handleScan = async () => {
    setScanning(true);
    setMessage('');
    try {
      // result 是本次刷新计数。
      const result = await scanMarket();
      setMessage(`刷新完成：成功 ${result.refreshed} 条，失败 ${result.failed} 条。`);
      await reload();
    } catch (scanError /* 刷新失败原因 */) {
      setMessage(marketErrorText(scanError));
    } finally {
      setScanning(false);
    }
  };

  // handleUpdateStatus 更新候选状态；只有成功时才同步详情抽屉里的同一条候选。
  const handleUpdateStatus = async (candidate: MarketCandidate, nextStatus: MarketCandidateStatus) => {
    // updated 表示服务端是否已确认状态变更。
    const updated = await updateStatus(candidate, nextStatus);
    if (!updated) return;
    setDetail(/* previous 是更新前的详情。 */ previous => (
      previous && previous.candidate.id === candidate.id
        ? { ...previous, candidate: { ...previous.candidate, status: nextStatus } }
        : previous
    ));
  };

  // handleSaveSettings 保存设置并给出结果提示。
  const handleSaveSettings = async (draft: MarketSettingsDraft) => {
    // saved 表示保存是否成功。
    const saved = await settingsState.save(draft);
    if (saved) {
      setSettingsOpen(false);
      setMessage('市场设置已保存。');
    }
  };

  return (
    <div className="space-y-6 animate-fade-in">
      <div className="flex flex-col gap-4 md:flex-row md:items-end md:justify-between">
        <div>
          <h2 className="flex items-center gap-2 text-4xl font-extrabold tracking-tight text-slate-900">
            <Radar className="h-8 w-8 text-brand" />
            选品情报
          </h2>
          <p className="mt-2 font-medium text-slate-500">人工喂入竞品链接，按市场价、机会分与虚拟资源利润测算筛出值得采购的候选。</p>
        </div>
        <div className="flex flex-wrap items-center gap-3">
          <button type="button" onClick={openImport} className="flex items-center gap-2 rounded-2xl bg-slate-900 px-4 py-3 font-bold text-white hover:bg-slate-800">
            <Upload className="h-5 w-5" />导入链接
          </button>
          <button type="button" onClick={/* 打开设置抽屉 */ () => setSettingsOpen(true)} className="flex items-center gap-2 rounded-2xl bg-slate-100 px-4 py-3 font-bold text-slate-700 hover:bg-slate-200">
            <Settings className="h-5 w-5" />市场设置
          </button>
          <button type="button" disabled={scanning} onClick={handleScan} className="flex items-center gap-2 rounded-2xl bg-slate-100 px-4 py-3 font-bold text-slate-700 hover:bg-slate-200 disabled:opacity-50">
            <RefreshCw className="h-5 w-5" />{scanning ? '刷新中…' : '刷新过期商品'}
          </button>
        </div>
      </div>

      <div className="rounded-2xl bg-warning-50 px-4 py-3 text-sm font-medium text-warning-800">
        热度为代理指标，不等于成交；授权与侵权风险需自行核实。M1 尚未接入想要数与上架时间，热度增速与新鲜度维度暂记 0 分。
      </div>

      {message && <div className="rounded-2xl bg-slate-100 px-4 py-3 text-sm text-slate-700">{message}</div>}
      {error && <div className="rounded-2xl bg-danger-50 px-4 py-3 text-sm text-danger-700">{error}</div>}
      {actionError && <div className="rounded-2xl bg-danger-50 px-4 py-3 text-sm text-danger-700">{actionError}</div>}

      <div className="flex flex-wrap items-center gap-3 rounded-3xl border border-slate-200 bg-white px-4 py-3">
        <span className="flex items-center gap-1 text-sm font-bold text-slate-500"><Filter className="h-4 w-4" />筛选</span>
        <select
          aria-label="候选状态"
          className="rounded-xl border border-slate-200 px-3 py-2 text-sm"
          value={status}
          onChange={/* 处理状态筛选变更 */ event => setStatus(event.target.value as MarketCandidateStatus | '')}
        >
          {statusOptions.map(/* 状态筛选项 */ option => <option key={option.value} value={option.value}>{option.label}</option>)}
        </select>
        <label className="flex items-center gap-2 text-sm text-slate-500">最低分
          <input
            aria-label="最低分"
            type="number"
            min={0}
            max={100}
            className="w-24 rounded-xl border border-slate-200 px-3 py-2"
            value={minScore}
            onChange={/* 处理最低分变更 */ event => setMinScore(Math.min(100, Math.max(0, Number(event.target.value) || 0)))}
          />
        </label>
        <button type="button" onClick={/* 手动刷新列表 */ () => void reload()} className="ml-auto rounded-xl bg-slate-100 px-3 py-2 text-sm font-bold text-slate-700 hover:bg-slate-200">刷新列表</button>
        <span className="text-xs text-slate-400">共 {total} 条</span>
      </div>

      {loading ? <p className="text-sm text-slate-500">加载中…</p> : (
        <CandidateTable
          candidates={candidates}
          onOpen={/* 打开候选详情 */ candidate => setSelectedId(candidate.id)}
          onUpdateStatus={/* 更新候选状态 */ (candidate, nextStatus) => void handleUpdateStatus(candidate, nextStatus)}
        />
      )}

      <CandidateDetailDrawer
        open={selectedId > 0}
        detail={detail}
        loading={detailLoading}
        error={detailError}
        onClose={/* 关闭详情 */ () => setSelectedId(0)}
      />
      <ImportDialog
        open={importOpen}
        importing={importState.importing}
        results={importState.results}
        error={importState.error}
        onSubmit={/* 提交导入 */ links => void submitImport(links)}
        onClose={/* 关闭导入弹窗 */ () => setImportOpen(false)}
      />
      <MarketSettingsDrawer
        open={settingsOpen}
        settings={settingsState.settings}
        loading={settingsState.loading}
        saving={settingsState.saving}
        loadError={settingsState.loadError}
        saveError={settingsState.saveError}
        onSave={/* 保存设置 */ draft => void handleSaveSettings(draft)}
        onClose={/* 关闭设置抽屉 */ () => setSettingsOpen(false)}
      />
    </div>
  );
};

export default Market;
