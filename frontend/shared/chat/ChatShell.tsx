import { Loader2 } from 'lucide-react';
import React from 'react';

/** ChatShellProps 描述两栏聊天页面的通用布局。 */
export interface ChatShellProps {
  /** title 是页面主标题。 */
  title: string;
  /** subtitle 是标题下的说明。 */
  subtitle: string;
  /** actions 是右上角操作区。 */
  actions?: React.ReactNode;
  /** tabs 是标题下方的页签区。 */
  tabs?: React.ReactNode;
  /** sidebar 是左侧列表内容；为空时退化为单栏布局。 */
  sidebar: React.ReactNode;
  /** children 是右侧主内容。 */
  children: React.ReactNode;
  /** loading 为真时只展示居中加载态。 */
  loading?: boolean;
  /** sidebarWidthClassName 是两栏网格列宽配置。 */
  sidebarWidthClassName?: string;
}

/** ChatShell 提供聊天页统一的标题、页签、左侧列表与右侧消息区布局。 */
export const ChatShell: React.FC<ChatShellProps> = ({
  title,
  subtitle,
  actions,
  tabs,
  sidebar,
  children,
  loading = false,
  sidebarWidthClassName = 'grid-cols-[320px_minmax(0,1fr)]',
}) => {
  if (loading) {
    return (
      <div className="flex h-[calc(100vh-4rem)] items-center justify-center" role="status" aria-label="加载中">
        <Loader2 className="h-8 w-8 animate-spin text-brand-500" />
      </div>
    );
  }

  return (
    <section className="flex h-[calc(100vh-4rem)] min-h-[560px] flex-col overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-chat">
      <header className="border-b border-slate-200 bg-slate-50/70 px-5 pt-4">
        <div className="mb-3 flex items-center justify-between gap-4">
          <div>
            <h2 className="text-xl font-black tracking-tight text-slate-950">{title}</h2>
            <p className="mt-0.5 text-xs font-medium text-slate-500">{subtitle}</p>
          </div>
          <div className="flex items-center gap-2">{actions}</div>
        </div>
        {tabs ? (
          <div className="flex gap-1 overflow-x-auto pb-0" role="tablist" aria-label={title}>
            {tabs}
          </div>
        ) : null}
      </header>

      {sidebar ? (
        <div className={`grid min-h-0 flex-1 overflow-hidden ${sidebarWidthClassName}`}>
          <aside className="flex min-h-0 flex-col border-r border-slate-200 bg-slate-50/40">{sidebar}</aside>
          <main className="relative flex min-h-0 min-w-0 flex-col overflow-hidden bg-surface-subtle">{children}</main>
        </div>
      ) : (
        <div className="flex min-h-0 flex-1 flex-col overflow-hidden">{children}</div>
      )}
    </section>
  );
};

export default ChatShell;
