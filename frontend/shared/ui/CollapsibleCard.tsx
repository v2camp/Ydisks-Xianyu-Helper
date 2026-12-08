import { ChevronDown,ChevronUp } from 'lucide-react';
import React,{ useState } from 'react';
import type { ElementType } from 'react';
import { StatusBadge } from './StatusBadge';
import type { StatusBadgeTone } from './tokens';

/** CollapsibleCardProps 描述可折叠配置卡的受控展示内容。 */
export interface CollapsibleCardProps {
  /** id 是卡片稳定标识，用于生成可访问关系的 body 标识与测试定位。 */
  id: string;
  /** icon 是标题前的图标组件。 */
  icon: ElementType;
  /** title 是卡片标题。 */
  title: string;
  /** description 是标题下的用途说明，收起时同样可见。 */
  description?: string;
  /** tone 是状态徽章的语义色。 */
  tone: StatusBadgeTone;
  /** statusText 是状态徽章文案，收起时用于说明当前配置程度。 */
  statusText: string;
  /** summary 是收起与展开都可见的摘要行，例如已配置实例名称。 */
  summary?: React.ReactNode;
  /** defaultExpanded 表示首次渲染是否展开；缺省收起，避免长表单淹没入口。 */
  defaultExpanded?: boolean;
  /** children 是展开后的配置内容。 */
  children: React.ReactNode;
  /** footer 是展开后的保存条或操作区。 */
  footer?: React.ReactNode;
}

/** CollapsibleCard 渲染「标题 + 状态」常显、配置内容默认收起的配置卡。 */
export const CollapsibleCard: React.FC<CollapsibleCardProps> = ({
  id,
  icon: Icon,
  title,
  description,
  tone,
  statusText,
  summary,
  defaultExpanded = false,
  children,
  footer,
}) => {
  // expanded 是当前展开状态，由卡片自身持有；页面不需要同步该状态。
  const [expanded, setExpanded] = useState(defaultExpanded);
  // bodyID 是展开内容区的稳定标识，供 aria-controls 关联。
  const bodyID = `${id}-body`;

  return (
    <section className="ios-card rounded-xl bg-white overflow-hidden" data-testid={`collapsible-card-${id}`}>
      <button
        type="button"
        aria-expanded={expanded}
        aria-controls={bodyID}
        onClick={/* 点击标题行切换折叠状态。 */ () => setExpanded(/* value 是当前展开状态，返回取反后的新状态。 */ value => !value)}
        className="w-full flex items-start gap-3 p-5 text-left hover:bg-gray-50/60 transition-colors"
      >
        <div className="p-1.5 rounded-lg bg-brand-500 text-white mt-0.5 flex-shrink-0">
          <Icon className="w-4 h-4" />
        </div>
        <div className="flex-1 min-w-0 space-y-1">
          <div className="flex items-center gap-2 flex-wrap">
            <h4 className="text-sm font-bold text-gray-800">{title}</h4>
            <StatusBadge tone={tone} testId={`collapsible-status-${id}`}>{statusText}</StatusBadge>
          </div>
          {description && <p className="text-xs text-gray-500 leading-5">{description}</p>}
          {summary !== undefined && <div className="text-xs text-gray-600 truncate">{summary}</div>}
        </div>
        <span className="text-xs font-bold text-gray-500 flex items-center gap-1 flex-shrink-0 mt-1">
          {expanded ? <ChevronUp className="w-3.5 h-3.5" /> : <ChevronDown className="w-3.5 h-3.5" />}
          {expanded ? '收起' : '展开'}
        </span>
      </button>

      {expanded && (
        <div id={bodyID} className="px-5 pb-5 pt-1 space-y-5 border-t border-gray-100">
          {children}
          {footer}
        </div>
      )}
    </section>
  );
};

export default CollapsibleCard;
