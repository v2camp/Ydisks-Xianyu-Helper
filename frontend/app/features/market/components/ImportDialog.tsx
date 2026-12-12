import { Upload, X } from 'lucide-react';
import React, { useEffect, useState } from 'react';
import type { MarketImportItem } from '../models';

// ImportDialogProps 描述链接导入弹窗所需的状态与动作。
interface ImportDialogProps {
  // open 表示弹窗是否可见。
  open: boolean;
  // importing 表示导入请求进行中。
  importing: boolean;
  // results 是与输入链接一一对应的逐条结果。
  results: MarketImportItem[];
  // error 是整批导入失败原因。
  error: string;
  // onSubmit 提交解析后的链接列表。
  onSubmit: (links: string[]) => void;
  // onClose 关闭弹窗。
  onClose: () => void;
}

// parseLinks 把多行文本拆分为去空白、去空行的链接列表。
const parseLinks = (text: string): string[] => text
  .split('\n')
  .map(/* 单行链接 */ line => line.trim())
  .filter(/* 过滤空行 */ line => line.length > 0);

// ImportDialog 渲染人工喂入链接的弹窗与逐条结果。
const ImportDialog: React.FC<ImportDialogProps> = ({ open, importing, results, error, onSubmit, onClose }) => {
  // text 是用户粘贴的多行链接。
  const [text, setText] = useState('');
  useEffect(/* 每次打开弹窗时清空上一次输入的链接。 */ () => {
    if (open) setText('');
  }, [open]);
  if (!open) return null;
  // links 是待提交的链接列表。
  const links = parseLinks(text);
  // tooMany 表示超过单次导入上限。
  const tooMany = links.length > 20;
  return (
    <div className="fixed inset-0 z-40 flex items-center justify-center bg-slate-900/30 p-4" role="presentation" onClick={onClose}>
      <div
        role="dialog"
        aria-modal="true"
        aria-label="导入竞品链接"
        className="w-full max-w-2xl rounded-3xl bg-white p-6 shadow-2xl"
        onClick={/* 阻止点击面板时关闭弹窗 */ event => event.stopPropagation()}
      >
        <div className="flex items-start justify-between gap-3">
          <div>
            <h3 className="text-xl font-black text-slate-900">导入竞品链接</h3>
            <p className="mt-1 text-xs text-slate-500">每行一个商品链接或纯数字商品 ID，单次最多 20 条。</p>
          </div>
          <button type="button" aria-label="关闭导入弹窗" onClick={onClose} className="rounded-xl bg-slate-100 p-2 text-slate-600 hover:bg-slate-200">
            <X className="h-4 w-4" />
          </button>
        </div>

        <textarea
          aria-label="竞品链接"
          className="mt-4 h-40 w-full rounded-2xl border border-slate-200 px-3 py-2 font-mono text-sm"
          placeholder={'https://www.goofish.com/item?id=123456\nhttps://www.goofish.com/item?id=654321'}
          value={text}
          onChange={/* 处理链接文本变更 */ event => setText(event.target.value)}
        />
        <div className="mt-2 flex items-center justify-between text-xs text-slate-500">
          <span>已识别 {links.length} 条</span>
          {tooMany && <span className="font-bold text-danger-600">超过 20 条上限，请分批导入</span>}
        </div>

        {error && <p className="mt-3 rounded-2xl bg-danger-50 px-4 py-3 text-sm text-danger-700">{error}</p>}

        {results.length > 0 && (
          <div className="mt-4 max-h-56 overflow-y-auto rounded-2xl border border-slate-200" aria-live="polite">
            {results.map(/* 单条导入结果 */ (item, index) => (
              <div key={`${item.link}-${index}`} className="flex items-start justify-between gap-3 border-b border-slate-100 px-4 py-2 text-sm last:border-b-0">
                <span className="min-w-0 flex-1 truncate font-mono text-xs text-slate-500">{item.link}</span>
                <span className={`shrink-0 font-bold ${item.status === 'failed' ? 'text-danger-600' : 'text-success-700'}`}>
                  {item.status === 'failed' ? item.message : `${item.status === 'imported' ? '已导入' : '已更新'} ${item.itemId}`}
                </span>
              </div>
            ))}
          </div>
        )}

        <div className="mt-5 flex items-center justify-end gap-3">
          <button type="button" onClick={onClose} className="rounded-xl bg-slate-100 px-4 py-2.5 text-sm font-bold text-slate-700 hover:bg-slate-200">
            关闭
          </button>
          <button
            type="button"
            disabled={importing || links.length === 0 || tooMany}
            onClick={/* 提交导入 */ () => onSubmit(links)}
            className="flex items-center gap-2 rounded-xl bg-slate-900 px-4 py-2.5 text-sm font-bold text-white hover:bg-slate-800 disabled:opacity-50"
          >
            <Upload className="h-4 w-4" />
            {importing ? '导入中…' : '开始导入'}
          </button>
        </div>
      </div>
    </div>
  );
};

export default ImportDialog;
