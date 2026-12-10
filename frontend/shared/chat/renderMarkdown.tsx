import React from 'react';

/**
 * InlineSegment 是一行文本解析后的片段：普通文本、粗体或行内代码。
 * 只支持这三种行内语法，避免引入第三方 Markdown 依赖挤压页面分片预算。
 */
interface InlineTextSegment {
  /** kind 固定为 text，表示普通文本。 */
  kind: 'text';
  /** value 是原始文本内容。 */
  value: string;
}

interface InlineStrongSegment {
  /** kind 固定为 strong，表示粗体。 */
  kind: 'strong';
  /** value 是粗体包裹的文本内容。 */
  value: string;
}

interface InlineCodeSegment {
  /** kind 固定为 code，表示行内代码。 */
  kind: 'code';
  /** value 是反引号包裹的代码内容。 */
  value: string;
}

/** InlineSegment 是一行文本解析后的三种片段之一。 */
type InlineSegment = InlineTextSegment | InlineStrongSegment | InlineCodeSegment;

/** INLINE_PATTERN 匹配行内代码与粗体；两者都不跨行。 */
const INLINE_PATTERN = /`([^`]+)`|\*\*([^*]+)\*\*/g;

/** BLOCK_START_PATTERN 匹配会打断段落的块级起始行。 */
const BLOCK_START_PATTERN = /^(#{1,3}\s|```|\s*[-*]\s|\s*\d+\.\s)/;

/** TABLE_DELIMITER_CELL_PATTERN 匹配单个 GFM 表格分隔单元格，允许两侧的对齐冒号。 */
const TABLE_DELIMITER_CELL_PATTERN = /^:?-{3,}:?$/;

/** TableAlign 是表格列的文本对齐方向，由分隔单元格的冒号位置推导。 */
type TableAlign = 'left' | 'center' | 'right';

/** ALIGN_CLASS 把对齐方向映射为 Tailwind 文本对齐类，避免内联样式注入。 */
const ALIGN_CLASS: Record<TableAlign, string> = {
  left: 'text-left',
  center: 'text-center',
  right: 'text-right',
};

/** splitTableRow 按未转义的竖线切分表格行，去掉可选首尾竖线并还原转义竖线。 */
const splitTableRow = (line: string): string[] => {
  // text 是去掉首尾空白与首尾可选竖线后的行文本。
  let text = line.trim();
  if (text.startsWith('|')) text = text.slice(1);
  if (text.endsWith('|') && !text.endsWith('\\|')) text = text.slice(0, -1);
  return text.split(/(?<!\\)\|/).map(/* cell 是还原转义竖线并去掉首尾空白的单元格文本。 */ cell => cell.replace(/\\\|/g, '|').trim());
};

/** isTableDelimiter 判断一行是否全由 GFM 表格分隔单元格组成。 */
const isTableDelimiter = (line: string): boolean => {
  // cells 是该行切分后的单元格文本。
  const cells = splitTableRow(line);
  return cells.length > 0 && cells.every(/* 分隔行要求每个单元格都是带可选冒号的连字符段。 */ cell => TABLE_DELIMITER_CELL_PATTERN.test(cell));
};

/** isTableStart 判断 lines[index] 是否为表格表头行，列数须与紧随的分隔行一致。 */
const isTableStart = (lines: string[], index: number): boolean => {
  if (index + 1 >= lines.length || !lines[index].includes('|')) return false;
  if (!isTableDelimiter(lines[index + 1])) return false;
  return splitTableRow(lines[index]).length === splitTableRow(lines[index + 1]).length;
};

/** tableAlign 由分隔单元格两侧的冒号推导该列对齐方向。 */
const tableAlign = (cell: string): TableAlign => {
  // left 表示分隔单元格左侧是否存在对齐冒号。
  const left = cell.startsWith(':');
  // right 表示分隔单元格右侧是否存在对齐冒号。
  const right = cell.endsWith(':');
  if (left && right) return 'center';
  if (right) return 'right';
  return 'left';
};

/** parseInline 把一行文本解析为文本、粗体与行内代码片段。 */
const parseInline = (line: string): InlineSegment[] => {
  // segments 是按出现顺序收集的片段。
  const segments: InlineSegment[] = [];
  // cursor 是已消费到的字符位置。
  let cursor = 0;
  INLINE_PATTERN.lastIndex = 0;
  // match 是当前命中的语法片段。
  let match: RegExpExecArray | null = INLINE_PATTERN.exec(line);
  while (match !== null) {
    if (match.index > cursor) {
      segments.push({ kind: 'text', value: line.slice(cursor, match.index) });
    }
    if (match[1] !== undefined) {
      segments.push({ kind: 'code', value: match[1] });
    } else {
      segments.push({ kind: 'strong', value: match[2] ?? '' });
    }
    cursor = match.index + match[0].length;
    match = INLINE_PATTERN.exec(line);
  }
  if (cursor < line.length) {
    segments.push({ kind: 'text', value: line.slice(cursor) });
  }
  return segments;
};

/** renderInline 把一行文本渲染为 React 节点数组；不注入任何 HTML。 */
const renderInline = (line: string, keyPrefix: string): React.ReactNode[] =>
  parseInline(line).map(/* segment 是当前渲染的行内片段。 */ (segment, index) => {
    // key 是该片段在本行内的稳定标识。
    const key = `${keyPrefix}-${index}`;
    if (segment.kind === 'code') {
      return <code key={key} className="rounded bg-slate-100 px-1 py-0.5 font-mono text-[0.92em] text-slate-800">{segment.value}</code>;
    }
    if (segment.kind === 'strong') {
      return <strong key={key} className="font-bold">{segment.value}</strong>;
    }
    return <React.Fragment key={key}>{segment.value}</React.Fragment>;
  });

/**
 * renderMarkdown 把纯文本按极简 Markdown 子集渲染为 React 节点。
 * 支持段落、标题（# 到 ###）、无序与有序列表、围栏代码块、GFM 管道表格、粗体与行内代码。
 * 不支持的语法按原文输出；HTML 标签一律当纯文本，避免注入。
 */
export const renderMarkdown = (text: string): React.ReactNode => {
  if (!text) return null;
  // lines 是按行切分后的原文，统一换行符。
  const lines = text.replace(/\r\n/g, '\n').split('\n');
  // blocks 是按顺序收集的块级节点。
  const blocks: React.ReactNode[] = [];
  // blockKey 为块级节点生成稳定 key。
  let blockKey = 0;
  // index 是当前处理到的行号。
  let index = 0;

  while (index < lines.length) {
    // line 是当前处理的行。
    const line = lines[index];

    if (line.trimStart().startsWith('```')) {
      // codeLines 是围栏内的原始代码行，不解析任何 Markdown。
      const codeLines: string[] = [];
      index += 1;
      while (index < lines.length && !lines[index].trimStart().startsWith('```')) {
        codeLines.push(lines[index]);
        index += 1;
      }
      index += 1;
      blocks.push(
        <pre key={`block-${blockKey++}`} className="overflow-x-auto rounded-lg bg-slate-100 p-2 font-mono text-xs text-slate-800">
          <code>{codeLines.join('\n')}</code>
        </pre>,
      );
      continue;
    }

    // heading 是标题行的层级与正文。
    const heading = /^(#{1,3})\s+(.*)$/.exec(line);
    if (heading) {
      // level 是标题层级，1 到 3。
      const level = heading[1].length;
      // Tag 是对应的标题元素名。
      const Tag = (level === 1 ? 'h1' : level === 2 ? 'h2' : 'h3') as 'h1' | 'h2' | 'h3';
      blocks.push(
        <Tag key={`block-${blockKey++}`} className="text-sm font-bold text-slate-800">
          {renderInline(heading[2], `heading-${blockKey}`)}
        </Tag>,
      );
      index += 1;
      continue;
    }

    if (isTableStart(lines, index)) {
      // headers 是表头单元格文本，列数决定数据行的有效宽度。
      const headers = splitTableRow(lines[index]);
      // aligns 是逐列的对齐方向，由分隔行单元格的冒号推导。
      const aligns = splitTableRow(lines[index + 1]).map(tableAlign);
      // body 是紧随分隔行的连续表格数据行；缺列补空、多列截断。
      const body: string[][] = [];
      // cursor 是数据行扫描位置，从分隔行之后开始。
      let cursor = index + 2;
      while (cursor < lines.length && lines[cursor].trim() !== '' && lines[cursor].includes('|') && !BLOCK_START_PATTERN.test(lines[cursor])) {
        // cells 是当前数据行切分后的单元格文本。
        const cells = splitTableRow(lines[cursor]);
        body.push(headers.map(/* 列序号决定从该行取哪一格，缺列时输出空串。 */ (_, column) => cells[column] ?? ''));
        cursor += 1;
      }
      index = cursor;
      // tableKey 是本表格的节点 key 前缀。
      const tableKey = `block-${blockKey++}`;
      blocks.push(
        <div key={tableKey} className="my-1 overflow-x-auto">
          <table className="w-full border-collapse text-left text-xs">
            <thead>
              <tr>
                {headers.map(/* header 是当前列的表头文本。 */ (header, column) => (
                  <th key={`${tableKey}-h-${column}`} className={`border-b border-slate-200 px-2 py-1 font-bold text-slate-700 ${ALIGN_CLASS[aligns[column] ?? 'left']}`}>
                    {renderInline(header, `${tableKey}-h-${column}`)}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {body.map(/* row 是当前数据行的各列文本。 */ (row, rowIndex) => (
                <tr key={`${tableKey}-r-${rowIndex}`} className="border-b border-slate-100 last:border-0">
                  {row.map(/* cell 是当前列的单元格文本。 */ (cell, column) => (
                    <td key={`${tableKey}-r-${rowIndex}-${column}`} className={`px-2 py-1 align-top text-slate-700 ${ALIGN_CLASS[aligns[column] ?? 'left']}`}>
                      {renderInline(cell, `${tableKey}-r-${rowIndex}-${column}`)}
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>,
      );
      continue;
    }

    if (/^\s*[-*]\s+/.test(line)) {
      // items 是连续的无需列表项原文。
      const items: string[] = [];
      while (index < lines.length && /^\s*[-*]\s+/.test(lines[index])) {
        items.push(lines[index].replace(/^\s*[-*]\s+/, ''));
        index += 1;
      }
      // listKey 是本列表的 key 前缀。
      const listKey = `block-${blockKey++}`;
      blocks.push(
        <ul key={listKey} className="list-disc space-y-0.5 pl-5">
          {items.map(/* item 是当前列表项原文。 */ (item, position) => (
            <li key={`${listKey}-${position}`}>{renderInline(item, `${listKey}-${position}`)}</li>
          ))}
        </ul>,
      );
      continue;
    }

    if (/^\s*\d+\.\s+/.test(line)) {
      // items 是连续的有序列表项原文。
      const items: string[] = [];
      while (index < lines.length && /^\s*\d+\.\s+/.test(lines[index])) {
        items.push(lines[index].replace(/^\s*\d+\.\s+/, ''));
        index += 1;
      }
      // listKey 是本列表的 key 前缀。
      const listKey = `block-${blockKey++}`;
      blocks.push(
        <ol key={listKey} className="list-decimal space-y-0.5 pl-5">
          {items.map(/* item 是当前列表项原文。 */ (item, position) => (
            <li key={`${listKey}-${position}`}>{renderInline(item, `${listKey}-${position}`)}</li>
          ))}
        </ol>,
      );
      continue;
    }

    if (line.trim() === '') {
      index += 1;
      continue;
    }

    // paragraph 是连续的非空、非块级起始行。
    const paragraph: string[] = [];
    while (index < lines.length && lines[index].trim() !== '' && !BLOCK_START_PATTERN.test(lines[index]) && !isTableStart(lines, index)) {
      paragraph.push(lines[index]);
      index += 1;
    }
    // paragraphKey 是本段落的 key 前缀。
    const paragraphKey = `block-${blockKey++}`;
    blocks.push(
      <p key={paragraphKey} className="whitespace-pre-wrap break-words">
        {paragraph.map(/* text 是段落内的一行原文。 */ (text, position) => (
          <React.Fragment key={`${paragraphKey}-${position}`}>
            {position > 0 ? <br /> : null}
            {renderInline(text, `${paragraphKey}-${position}`)}
          </React.Fragment>
        ))}
      </p>,
    );
  }

  return <>{blocks}</>;
};

export default renderMarkdown;
