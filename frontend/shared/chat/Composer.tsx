import { Loader2, Send } from 'lucide-react';
import React from 'react';

/** ComposerProps 描述聊天输入框的正文、动作与附加工具栏。 */
export interface ComposerProps {
  /** value 是输入正文。 */
  value: string;
  /** onChange 接收新正文。 */
  onChange: (value: string) => void;
  /** onSend 提交发送。 */
  onSend: () => void;
  /** disabled 禁用整个输入与发送。 */
  disabled?: boolean;
  /** sending 表示发送进行中。 */
  sending?: boolean;
  /** placeholder 是占位文案。 */
  placeholder?: string;
  /** maxLength 是正文字符上限。 */
  maxLength?: number;
  /** rows 是文本域初始行数。 */
  rows?: number;
  /** toolbar 是输入框上方的左侧工具栏。 */
  toolbar?: React.ReactNode;
  /** extraToolbar 是输入框上方的右侧工具栏。 */
  extraToolbar?: React.ReactNode;
  /** hint 是输入框上方的提示区，例如免授权红色横幅。 */
  hint?: React.ReactNode;
  /** onPaste 透传粘贴事件，供调用方接管图片粘贴。 */
  onPaste?: (event: React.ClipboardEvent<HTMLTextAreaElement>) => void;
  /** sendLabel 是发送按钮无障碍标签。 */
  sendLabel?: string;
}

/** Composer 提供 Enter 发送、Shift+Enter 换行与发送中禁用的通用输入框。 */
export const Composer: React.FC<ComposerProps> = ({
  value,
  onChange,
  onSend,
  disabled = false,
  sending = false,
  placeholder = '输入消息，Enter 发送，Shift + Enter 换行',
  maxLength = 2000,
  rows = 2,
  toolbar,
  extraToolbar,
  hint,
  onPaste,
  sendLabel = '发送消息',
}) => {
  // canSend 表示当前正文与交互状态允许提交发送。
  const canSend = !disabled && !sending && value.trim().length > 0;

  /** handleKeyDown 在 Enter 发送、Shift+Enter 换行，并跳过中文输入法组合态。 */
  const handleKeyDown = (event: React.KeyboardEvent<HTMLTextAreaElement>): void => {
    if (event.key !== 'Enter' || event.shiftKey) return;
    if (event.nativeEvent.isComposing) return;
    event.preventDefault();
    if (canSend) onSend();
  };

  return (
    <div className="relative z-10 shrink-0 border-t border-slate-200 bg-white p-4 shadow-chat-input">
      {hint ? <div className="mb-2">{hint}</div> : null}
      {toolbar || extraToolbar ? (
        <div className="mb-2 flex items-center gap-1">
          {toolbar}
          {extraToolbar ? <div className="ml-auto flex items-center gap-1">{extraToolbar}</div> : null}
        </div>
      ) : null}
      <div className="flex items-end gap-3 rounded-2xl border border-slate-200 bg-slate-50 p-2 transition focus-within:border-brand-400 focus-within:ring-2 focus-within:ring-brand-100">
        <textarea
          value={value}
          onChange={/* 当前回调把正文变化交给调用方。 */ event => onChange(event.target.value)}
          rows={rows}
          maxLength={maxLength}
          onKeyDown={handleKeyDown}
          onPaste={onPaste}
          disabled={disabled}
          placeholder={placeholder}
          className="max-h-32 min-h-12 flex-1 resize-none bg-transparent px-2 py-2 text-sm leading-6 outline-none disabled:cursor-not-allowed"
        />
        <button
          type="button"
          onClick={/* 当前回调在状态允许时提交发送。 */ () => onSend()}
          disabled={!canSend}
          className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-brand-500 text-white shadow-md shadow-brand-100 transition hover:bg-brand-600 disabled:cursor-not-allowed disabled:bg-slate-300 disabled:shadow-none"
          aria-label={sendLabel}
        >
          {sending ? <Loader2 className="h-4 w-4 animate-spin" /> : <Send className="h-4 w-4" />}
        </button>
      </div>
    </div>
  );
};

export default Composer;
