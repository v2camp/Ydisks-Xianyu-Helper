import { MessageSquare, X } from 'lucide-react';
import React from 'react';
import { createPortal } from 'react-dom';
import { QQConversationPanel } from './QQConversationPanel';

/** QQConversationModalProps 是 QQ 会话弹窗的输入契约。 */
export interface QQConversationModalProps {
  /** open 表示弹窗是否展开。 */
  open: boolean;
  /** onClose 在关闭按钮、遮罩点击或 Escape 时收起弹窗。 */
  onClose: () => void;
  /** credentialsReady 表示 QQ 机器人凭据是否就绪；未就绪时面板禁用发送。 */
  credentialsReady: boolean;
}

/**
 * QQConversationModal 把双栏 QQ 会话面板放进独立大弹窗。
 *
 * 通道设置抽屉宽度只有 420px，双栏面板在抽屉内会被压成竖排文字；
 * 会话是「查看与人工补发」的工作区，不属于设置项，因此改用弹窗承载。
 */
export const QQConversationModal: React.FC<QQConversationModalProps> = ({ open, onClose, credentialsReady }) => {
  React.useEffect(/* 弹窗展开时监听 Escape 关闭，收起后移除监听。 */ () => {
    if (!open) return undefined;
    /** handleKeyDown 在按 Escape 时收起弹窗。 */
    const handleKeyDown = (event: KeyboardEvent): void => {
      if (event.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', handleKeyDown);
    return /* 清理回调移除键盘监听。 */ () => window.removeEventListener('keydown', handleKeyDown);
  }, [open, onClose]);

  if (!open) return null;

  return createPortal(
    <div className="modal-overlay" role="presentation">
      <button
        type="button"
        aria-label="关闭 QQ 会话"
        onClick={/* 点击遮罩收起会话弹窗。 */ onClose}
        className="absolute inset-0 h-full w-full cursor-default bg-transparent"
      />
      <div
        role="dialog"
        aria-modal="true"
        aria-label="QQ 会话"
        className="modal-container modal-container-lg relative"
        style={{ maxWidth: '60rem', maxHeight: '86vh' }}
      >
        <header className="flex shrink-0 items-center justify-between gap-3 border-b border-slate-200 px-5 py-3">
          <div className="flex items-center gap-2">
            <MessageSquare className="h-4 w-4 text-slate-500" />
            <div>
              <h2 className="text-sm font-bold text-slate-900">QQ 会话</h2>
              <p className="text-[11px] text-slate-400">查看群聊与单聊消息，必要时在 Web 端人工补发</p>
            </div>
          </div>
          <button
            type="button"
            aria-label="关闭"
            onClick={/* 点击关闭按钮收起会话弹窗。 */ onClose}
            className="flex h-8 w-8 items-center justify-center rounded-lg text-slate-400 transition-colors hover:bg-slate-100 hover:text-slate-700"
          >
            <X className="h-4 w-4" />
          </button>
        </header>
        <div className="min-h-0 flex-1 overflow-hidden p-4">
          <QQConversationPanel credentialsReady={credentialsReady} />
        </div>
      </div>
    </div>,
    document.body,
  );
};

export default QQConversationModal;
