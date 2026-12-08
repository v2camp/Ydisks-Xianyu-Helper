import { ChevronRight, Link2, SlidersHorizontal, X } from 'lucide-react';
import React, { Suspense } from 'react';
import type { OpsChannelView } from '../models';
import { ChannelSelector } from './ChannelSelector';
import { OpsPushSettings } from './OpsPushSettings';
import type { UseOpsPushSettingsResult } from '../hooks';

/** OpsSidePanelProps 是运营工作区右侧设置抽屉的输入契约。 */
export interface OpsSidePanelProps {
  /** open 表示抽屉是否展开。 */
  open: boolean;
  /** onClose 在遮罩点击或 Escape 时关闭抽屉。 */
  onClose: () => void;
  /** channels 是服务端下发的通道状态列表。 */
  channels: OpsChannelView[];
  /** channelsLoading 表示通道状态是否正在读取。 */
  channelsLoading?: boolean;
  /** channelsError 保存通道读取失败信息；空串表示无错误。 */
  channelsError?: string;
  /** QQInbound 是应用壳按需注入的 QQ 接入配置区，保持路由级动态导入边界。 */
  QQInbound?: React.ComponentType<{ onNavigate?: (tab: string) => void }>;
  /** onNavigate 由外层提供时透传给 QQ 接入区，用于跳转接入与通知页。 */
  onNavigate?: (tab: string) => void;
  /** pushSettings 是出站推送绑定的读写状态；缺省时不渲染推送区。 */
  pushSettings?: UseOpsPushSettingsResult;
}

/** SECTION_NUMBERS 是抽屉内的阅读顺序标记：先看入站能不能用，再决定推送去哪，最后才是通道支持状态。 */
const SECTION_NUMBERS = ['①', '②', '③'] as const;

/** OpsSidePanel 在消息区右侧滑出设置抽屉，按「入站 → 出站 → 状态」排列通道配置。 */
export const OpsSidePanel: React.FC<OpsSidePanelProps> = ({
  open,
  onClose,
  channels,
  channelsLoading = false,
  channelsError = '',
  QQInbound,
  onNavigate,
  pushSettings,
}) => {
  // statusExpanded 表示通道状态区是否展开；状态是参考信息，默认收起让配置占满首屏。
  const [statusExpanded, setStatusExpanded] = React.useState(false);

  React.useEffect(/* 抽屉展开时监听 Escape 关闭，收起后移除监听。 */ () => {
    if (!open) return undefined;
    /** handleKeyDown 在按 Escape 时关闭抽屉。 */
    const handleKeyDown = (event: KeyboardEvent): void => {
      if (event.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', handleKeyDown);
    return /* 清理回调移除键盘监听。 */ () => window.removeEventListener('keydown', handleKeyDown);
  }, [open, onClose]);

  if (!open) return null;

  return (
    <div className="absolute inset-0 z-30 flex justify-end">
      <button
        type="button"
        aria-label="关闭设置面板"
        onClick={/* 点击遮罩关闭抽屉。 */ onClose}
        className="absolute inset-0 animate-dialog-overlay bg-slate-900/20"
      />
      <section
        role="dialog"
        aria-modal="true"
        aria-label="通道与接入设置"
        className="relative flex h-full w-full max-w-[440px] animate-dialog-panel flex-col border-l border-slate-200 bg-white shadow-panel"
      >
        <header className="flex items-center justify-between gap-2 border-b border-slate-200 px-4 py-3">
          <div className="flex items-center gap-2">
            <SlidersHorizontal className="h-4 w-4 text-slate-500" />
            <div>
              <h2 className="text-sm font-bold text-slate-900">通道与接入</h2>
              <p className="text-[11px] text-slate-400">QQ 入站 → 出站推送 → 通道状态</p>
            </div>
          </div>
          <button
            type="button"
            aria-label="关闭"
            onClick={/* 点击关闭抽屉。 */ onClose}
            className="flex h-7 w-7 items-center justify-center rounded-lg text-slate-400 transition-colors hover:bg-slate-100 hover:text-slate-700"
          >
            <X className="h-4 w-4" />
          </button>
        </header>

        <div className="min-h-0 flex-1 space-y-5 overflow-y-auto px-4 py-4">
          <p className="flex items-start gap-1.5 rounded-lg bg-surface-subtle px-2.5 py-1.5 text-[10px] leading-4 text-slate-500">
            <Link2 className="mt-0.5 h-3 w-3 shrink-0 text-slate-400" />
            本抽屉只保存「要不要接、推给谁」；AppID、发件邮箱等凭据在接入与通知页「共享凭据」维护。
          </p>

          <section aria-label="QQ 机器人接入" className="space-y-2">
            <div className="flex items-center gap-1.5">
              <span className="rounded bg-slate-100 px-1.5 py-0.5 text-[10px] font-bold text-slate-500">{SECTION_NUMBERS[0]}</span>
              <h3 className="text-[11px] font-bold text-slate-500">QQ 机器人（入站）</h3>
            </div>
            {QQInbound ? (
              <Suspense fallback={<div className="text-xs text-slate-400" role="status">QQ 接入配置加载中...</div>}>
                <QQInbound onNavigate={onNavigate} />
              </Suspense>
            ) : null}
          </section>

          <section aria-label="出站推送" className="space-y-2">
            <div className="flex items-center gap-1.5">
              <span className="rounded bg-slate-100 px-1.5 py-0.5 text-[10px] font-bold text-slate-500">{SECTION_NUMBERS[1]}</span>
              <h3 className="text-[11px] font-bold text-slate-500">出站推送（运营事件）</h3>
            </div>
            {pushSettings ? <OpsPushSettings settings={pushSettings} onNavigate={onNavigate} /> : null}
          </section>

          <section aria-label="通道状态" className="space-y-2 border-t border-slate-100 pt-3">
            <button
              type="button"
              aria-expanded={statusExpanded}
              onClick={/* 点击展开或收起通道支持状态。 */ () => setStatusExpanded(/* current 是当前展开状态。 */ current => !current)}
              className="flex w-full items-center gap-1.5 text-left"
            >
              <span className="rounded bg-slate-100 px-1.5 py-0.5 text-[10px] font-bold text-slate-500">{SECTION_NUMBERS[2]}</span>
              <h3 className="text-[11px] font-bold text-slate-500">通道状态</h3>
              <ChevronRight className={`ml-auto h-3.5 w-3.5 text-slate-400 transition-transform ${statusExpanded ? 'rotate-90' : ''}`} />
            </button>
            {statusExpanded ? <ChannelSelector channels={channels} loading={channelsLoading} error={channelsError} /> : null}
          </section>
        </div>

        <footer className="border-t border-slate-200 px-4 py-3 text-[10px] leading-4 text-slate-400">
          确认卡片只在待确认且未过期时可操作；执行结果以服务端返回状态为准。
        </footer>
      </section>
    </div>
  );
};

export default OpsSidePanel;
