import { Loader2, Send, Square } from 'lucide-react';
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
  /** busy 表示当前回合仍在生成；为真且提供 onStop 时发送键改为停止键。 */
  busy?: boolean;
  /** onStop 请求中断当前在途回合；缺省时忙碌态只禁用发送。 */
  onStop?: () => void;
  /** placeholder 是占位文案。 */
  placeholder?: string;
  /** maxLength 是正文字符上限。 */
  maxLength?: number;
  /** rows 是文本域初始行数。 */
  rows?: number;
  /** autoGrow 为真时文本域随内容增高，超过上限后内部滚动。 */
  autoGrow?: boolean;
  /** innerClassName 是输入行与提示行的宽度约束，供页面把输入区对齐到消息列宽。 */
  innerClassName?: string;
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

/** TEXTAREA_MAX_HEIGHT_PX 是自动增高文本域的高度上限，超过后改为内部滚动。 */
const TEXTAREA_MAX_HEIGHT_PX = 160;

/** Composer 提供 Enter 发送、Shift+Enter 换行、自动增高与生成中停止的通用输入框。 */
export const Composer: React.FC<ComposerProps> = ({
  value,
  onChange,
  onSend,
  disabled = false,
  sending = false,
  busy = false,
  onStop,
  placeholder = '输入消息，Enter 发送，Shift + Enter 换行',
  maxLength = 2000,
  rows = 2,
  autoGrow = false,
  innerClassName = '',
  toolbar,
  extraToolbar,
  hint,
  onPaste,
  sendLabel = '发送消息',
}) => {
  // textareaRef 指向正文输入框，供自动增高读取内容高度。
  const textareaRef = React.useRef<HTMLTextAreaElement | null>(null);
  // stopMode 表示当前是否用发送键承载「停止生成」。
  const stopMode = busy && typeof onStop === 'function';
  // canSend 表示当前正文与交互状态允许提交发送。
  const canSend = !disabled && !sending && !busy && value.trim().length > 0;
  // counterVisible 表示正文字数接近上限时才展示计数，避免常驻噪音。
  const counterVisible = value.length > maxLength * 0.8;

  React.useEffect(/* 正文变化后按内容高度重新计算文本域高度，达到上限后停止增高。 */ () => {
    if (!autoGrow) return;
    // textarea 是当前文本域节点。
    const textarea = textareaRef.current;
    if (!textarea) return;
    textarea.style.height = 'auto';
    textarea.style.height = `${Math.min(textarea.scrollHeight, TEXTAREA_MAX_HEIGHT_PX)}px`;
  }, [value, autoGrow]);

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
      <div className={innerClassName || undefined}>
      <div className="flex items-end gap-3 rounded-2xl border border-slate-200 bg-slate-50 p-2 transition focus-within:border-brand-400 focus-within:ring-2 focus-within:ring-brand-100">
        <textarea
          ref={textareaRef}
          value={value}
          onChange={/* 当前回调把正文变化交给调用方。 */ event => onChange(event.target.value)}
          rows={rows}
          maxLength={maxLength}
          onKeyDown={handleKeyDown}
          onPaste={onPaste}
          disabled={disabled}
          placeholder={placeholder}
          className="max-h-40 min-h-12 flex-1 resize-none bg-transparent px-2 py-2 text-sm leading-6 outline-none disabled:cursor-not-allowed"
        />
        {stopMode ? (
          <button
            type="button"
            onClick={/* 点击中断当前在途回合。 */ () => onStop?.()}
            className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-slate-800 text-white shadow-md transition hover:bg-slate-900"
            aria-label="停止生成"
          >
            <Square className="h-3.5 w-3.5 fill-current" />
          </button>
        ) : (
          <button
            type="button"
            onClick={/* 当前回调在状态允许时提交发送。 */ () => onSend()}
            disabled={!canSend}
            className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-brand-500 text-white shadow-md shadow-brand-100 transition hover:bg-brand-600 disabled:cursor-not-allowed disabled:bg-slate-300 disabled:shadow-none"
            aria-label={sendLabel}
          >
            {sending ? <Loader2 className="h-4 w-4 animate-spin" /> : <Send className="h-4 w-4" />}
          </button>
        )}
      </div>
      <div className="mt-1.5 flex items-center gap-2 px-1 text-[10px] text-slate-400">
        <span>{stopMode ? '生成中，可随时停止' : 'Enter 发送 · Shift+Enter 换行'}</span>
        {counterVisible ? <span className="ml-auto tabular-nums">{value.length}/{maxLength}</span> : null}
      </div>
      </div>
    </div>
  );
};

export default Composer;
