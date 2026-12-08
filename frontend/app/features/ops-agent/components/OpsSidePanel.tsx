import { ChevronRight, MessageSquare, SlidersHorizontal, X } from 'lucide-react';
import React, { Suspense } from 'react';
import type { OpsChannelView } from '../models';
import { ChannelSelector } from './ChannelSelector';
import { OpsAgentSettings } from './OpsAgentSettings';
import type { UseOpsAgentSettingsResult } from '../hooks';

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
  /** QQCommandChannel 是应用壳按需注入的旧 QQ 命令通道组件。 */
  QQCommandChannel?: React.ComponentType<{ onNavigate?: (tab: string) => void }>;
  /** onNavigate 由外层提供时透传给旧通道区，用于跳转连接器页。 */
  onNavigate?: (tab: string) => void;
  /** agentSettings 是 Agent 通道绑定的读写状态；缺省时不渲染设置区。 */
  agentSettings?: UseOpsAgentSettingsResult;
}

/** OpsSidePanel 在消息区右侧滑出设置抽屉，收纳对话通道状态与旧 QQ 命令通道。 */
export const OpsSidePanel: React.FC<OpsSidePanelProps> = ({
  open,
  onClose,
  channels,
  channelsLoading = false,
  channelsError = '',
  QQCommandChannel,
  onNavigate,
  agentSettings,
}) => {
  // qqExpanded 表示旧 QQ 命令通道是否已展开，展开后才加载对应分片。
  const [qqExpanded, setQqExpanded] = React.useState(false);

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
        className="relative flex h-full w-full max-w-[420px] animate-dialog-panel flex-col border-l border-slate-200 bg-white shadow-panel"
      >
        <header className="flex items-center justify-between gap-2 border-b border-slate-200 px-4 py-3">
          <div className="flex items-center gap-2">
            <SlidersHorizontal className="h-4 w-4 text-slate-500" />
            <div>
              <h2 className="text-sm font-bold text-slate-900">Agent 设置</h2>
              <p className="text-[11px] text-slate-400">远程对话、推送通道与接入状态</p>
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
          <section aria-label="对话通道" className="space-y-2">
            <h3 className="text-[11px] font-bold text-slate-400">对话通道</h3>
            <ChannelSelector channels={channels} loading={channelsLoading} error={channelsError} />
          </section>

          {agentSettings ? <OpsAgentSettings settings={agentSettings} onNavigate={onNavigate} /> : null}

          <section aria-label="旧命令通道" className="space-y-2">
            <h3 className="text-[11px] font-bold text-slate-400">旧命令通道</h3>
            <details className="rounded-lg border border-slate-200 bg-surface-subtle" open={qqExpanded}>
              <summary
                className="flex cursor-pointer select-none items-center gap-2 px-3 py-2 text-xs font-bold text-slate-700"
                onClick={/* 点击切换折叠区；展开后才按需加载旧 QQ 分片。 */ event => {
                  event.preventDefault();
                  setQqExpanded(/* current 是当前展开状态。 */ current => !current);
                }}
              >
                <MessageSquare className="h-3.5 w-3.5 text-slate-400" />
                QQ 命令通道
                <ChevronRight className={`ml-auto h-3.5 w-3.5 text-slate-400 transition-transform ${qqExpanded ? 'rotate-90' : ''}`} />
              </summary>
              {qqExpanded && QQCommandChannel ? (
                <div className="border-t border-slate-200 bg-white p-3">
                  <Suspense fallback={<div className="text-xs text-slate-400" role="status">QQ 命令通道加载中...</div>}>
                    <QQCommandChannel onNavigate={onNavigate} />
                  </Suspense>
                </div>
              ) : null}
            </details>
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
