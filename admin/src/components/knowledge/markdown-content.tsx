'use client';

import type { ReactNode } from 'react';
import { Tooltip } from 'antd';

import { splitCitationText, type ChatCitation } from './citation.helpers';

export interface MarkdownContentProps {
  content: string;
  citationByNumber: Map<number, ChatCitation>;
  numberedCitations: ChatCitation[];
  onCitationClick?: (number: number, citations: ChatCitation[]) => void;
}

const INLINE_TOKEN_RE = /(\*\*[^*\n]+?\*\*|`[^`\n]+?`|\*[^*\n]+?\*)/g;
const TABLE_SEPARATOR_RE = /^\s*\|?(\s*:?-{3,}:?\s*\|)+\s*:?-{3,}:?\s*\|?\s*$/;

function parseTableRow(line: string): string[] {
  const trimmed = line.trim().replace(/^\|/, '').replace(/\|$/, '');
  return trimmed.split('|').map((cell) => cell.trim());
}

function isTableStart(lines: string[], index: number): boolean {
  if (index + 1 >= lines.length) {
    return false;
  }
  return lines[index].includes('|') && TABLE_SEPARATOR_RE.test(lines[index + 1]);
}

function isHeading(line: string): boolean {
  return /^#{1,4}\s+/.test(line.trim());
}

function isUnorderedItem(line: string): boolean {
  return /^\s*[-*•]\s+/.test(line);
}

function isOrderedItem(line: string): boolean {
  return /^\s*\d+[.、]\s+/.test(line);
}

function isBlockquote(line: string): boolean {
  return /^\s*>\s?/.test(line);
}

function isHorizontalRule(line: string): boolean {
  return /^\s*([-*_])\1{2,}\s*$/.test(line);
}

/**
 * 渲染纯文本片段中的 [1] 引用角标为可悬停、可点击胶囊。
 */
function renderCitationSegments(
  text: string,
  keyPrefix: string,
  citationByNumber: Map<number, ChatCitation>,
  numberedCitations: ChatCitation[],
  onCitationClick?: (number: number, citations: ChatCitation[]) => void
): ReactNode[] {
  return splitCitationText(text).map((segment, index) => {
    const key = `${keyPrefix}-cit-${index}`;
    if (segment.kind === 'citation' && onCitationClick) {
      const matched = citationByNumber.get(segment.number);
      if (matched) {
        const preview =
          matched.content.length > 80 ? `${matched.content.slice(0, 80)}…` : matched.content;
        return (
          <Tooltip
            key={key}
            title={
              <div className="max-w-xs space-y-1">
                <div className="font-medium">{matched.file_name}</div>
                <div className="text-xs opacity-90">{preview}</div>
              </div>
            }
          >
            <button
              type="button"
              aria-label={`查看引用 ${segment.number}`}
              className="mx-0.5 inline-flex cursor-pointer items-center rounded bg-blue-500/15 px-1.5 py-0.5 text-xs font-semibold text-blue-600 transition-colors hover:bg-blue-500/25"
              onClick={() => onCitationClick(segment.number, numberedCitations)}
            >
              {segment.value}
            </button>
          </Tooltip>
        );
      }
    }
    return <span key={key}>{segment.value}</span>;
  });
}

/**
 * 渲染行内 Markdown（加粗、行内代码、斜体）并兼容嵌套在加粗里的 [1] 引用角标。
 */
function renderInline(
  text: string,
  keyPrefix: string,
  citationByNumber: Map<number, ChatCitation>,
  numberedCitations: ChatCitation[],
  onCitationClick?: (number: number, citations: ChatCitation[]) => void
): ReactNode[] {
  const nodes: ReactNode[] = [];
  let lastIndex = 0;
  let match: RegExpExecArray | null;
  const regex = new RegExp(INLINE_TOKEN_RE.source, 'g');

  while ((match = regex.exec(text)) !== null) {
    if (match.index > lastIndex) {
      nodes.push(
        ...renderCitationSegments(
          text.slice(lastIndex, match.index),
          `${keyPrefix}-p-${lastIndex}`,
          citationByNumber,
          numberedCitations,
          onCitationClick
        )
      );
    }

    const token = match[0];
    const tokenKey = `${keyPrefix}-t-${match.index}`;
    if (token.startsWith('**') && token.endsWith('**')) {
      nodes.push(
        <strong key={tokenKey} className="font-semibold text-slate-900 dark:text-slate-100">
          {renderCitationSegments(
            token.slice(2, -2),
            tokenKey,
            citationByNumber,
            numberedCitations,
            onCitationClick
          )}
        </strong>
      );
    } else if (token.startsWith('`') && token.endsWith('`')) {
      nodes.push(
        <code
          key={tokenKey}
          className="rounded bg-slate-200/70 px-1.5 py-0.5 font-mono text-[13px] text-slate-800 dark:bg-slate-700/70 dark:text-slate-100"
        >
          {token.slice(1, -1)}
        </code>
      );
    } else if (token.startsWith('*') && token.endsWith('*')) {
      nodes.push(
        <em key={tokenKey}>
          {renderCitationSegments(
            token.slice(1, -1),
            tokenKey,
            citationByNumber,
            numberedCitations,
            onCitationClick
          )}
        </em>
      );
    }
    lastIndex = match.index + token.length;
  }

  if (lastIndex < text.length) {
    nodes.push(
      ...renderCitationSegments(
        text.slice(lastIndex),
        `${keyPrefix}-tail-${lastIndex}`,
        citationByNumber,
        numberedCitations,
        onCitationClick
      )
    );
  }

  return nodes;
}

/**
 * 轻量安全的聊天回答 Markdown 渲染器（纯 React 元素输出，不依赖 dangerouslySetInnerHTML）：
 * 支持标题、段落、无序/有序列表、Markdown 对比表格、引用块、代码块以及行内 [1] 引用胶囊。
 */
export function MarkdownContent({
  content,
  citationByNumber,
  numberedCitations,
  onCitationClick,
}: MarkdownContentProps) {
  const lines = content.replace(/\r\n/g, '\n').split('\n');
  const blocks: ReactNode[] = [];
  let i = 0;

  while (i < lines.length) {
    const rawLine = lines[i];
    const trimmed = rawLine.trim();

    if (!trimmed) {
      i += 1;
      continue;
    }

    // 围栏代码块
    if (trimmed.startsWith('```')) {
      const start = i;
      const codeLines: string[] = [];
      i += 1;
      while (i < lines.length && !lines[i].trim().startsWith('```')) {
        codeLines.push(lines[i]);
        i += 1;
      }
      if (i < lines.length) {
        i += 1;
      }
      blocks.push(
        <pre
          key={`code-${start}`}
          className="overflow-x-auto rounded-lg bg-slate-900/90 p-3 font-mono text-xs leading-6 text-slate-100"
        >
          <code>{codeLines.join('\n')}</code>
        </pre>
      );
      continue;
    }

    // Markdown 表格
    if (isTableStart(lines, i)) {
      const start = i;
      const headerCells = parseTableRow(lines[i]);
      i += 2;
      const bodyRows: string[][] = [];
      while (i < lines.length && lines[i].trim() && lines[i].includes('|')) {
        bodyRows.push(parseTableRow(lines[i]));
        i += 1;
      }
      blocks.push(
        <div
          key={`table-${start}`}
          className="overflow-x-auto rounded-lg border border-slate-300/60 dark:border-slate-600/60"
        >
          <table className="w-full border-collapse text-left text-sm">
            <thead className="bg-slate-100/80 dark:bg-slate-800/70">
              <tr>
                {headerCells.map((cell, cellIdx) => (
                  <th
                    key={`th-${start}-${cellIdx}`}
                    className="border-b border-slate-300/60 px-3 py-2 font-semibold dark:border-slate-600/60"
                  >
                    {renderInline(
                      cell,
                      `th-${start}-${cellIdx}`,
                      citationByNumber,
                      numberedCitations,
                      onCitationClick
                    )}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {bodyRows.map((row, rowIdx) => (
                <tr
                  key={`tr-${start}-${rowIdx}`}
                  className="border-b border-slate-200/60 last:border-b-0 dark:border-slate-700/60"
                >
                  {headerCells.map((_, cellIdx) => (
                    <td
                      key={`td-${start}-${rowIdx}-${cellIdx}`}
                      className="px-3 py-2 align-top leading-6"
                    >
                      {renderInline(
                        row[cellIdx] ?? '',
                        `td-${start}-${rowIdx}-${cellIdx}`,
                        citationByNumber,
                        numberedCitations,
                        onCitationClick
                      )}
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      );
      continue;
    }

    // 分隔线
    if (isHorizontalRule(rawLine)) {
      blocks.push(
        <hr key={`hr-${i}`} className="my-2 border-slate-300/60 dark:border-slate-600/60" />
      );
      i += 1;
      continue;
    }

    // 标题
    if (isHeading(rawLine)) {
      const match = trimmed.match(/^(#{1,4})\s+(.*)$/);
      const level = match ? match[1].length : 3;
      const titleText = match ? match[2] : trimmed;
      const cls =
        level <= 2
          ? 'mt-2 text-base font-semibold leading-7'
          : 'mt-1.5 text-[15px] font-semibold leading-7';
      blocks.push(
        <div key={`h-${i}`} className={cls}>
          {renderInline(titleText, `h-${i}`, citationByNumber, numberedCitations, onCitationClick)}
        </div>
      );
      i += 1;
      continue;
    }

    // 引用块
    if (isBlockquote(rawLine)) {
      const start = i;
      const quoteLines: string[] = [];
      while (i < lines.length && isBlockquote(lines[i])) {
        quoteLines.push(lines[i].replace(/^\s*>\s?/, ''));
        i += 1;
      }
      blocks.push(
        <blockquote
          key={`quote-${start}`}
          className="border-l-2 border-blue-400/70 bg-blue-500/5 py-1 pl-3 text-sm leading-6 text-slate-700 dark:text-slate-300"
        >
          {quoteLines.map((line, idx) => (
            <div key={`ql-${start}-${idx}`}>
              {renderInline(
                line,
                `ql-${start}-${idx}`,
                citationByNumber,
                numberedCitations,
                onCitationClick
              )}
            </div>
          ))}
        </blockquote>
      );
      continue;
    }

    // 无序列表
    if (isUnorderedItem(rawLine)) {
      const start = i;
      const items: string[] = [];
      while (i < lines.length && isUnorderedItem(lines[i])) {
        items.push(lines[i].replace(/^\s*[-*•]\s+/, ''));
        i += 1;
      }
      blocks.push(
        <ul key={`ul-${start}`} className="list-disc space-y-1 pl-5 leading-7">
          {items.map((item, idx) => (
            <li key={`uli-${start}-${idx}`}>
              {renderInline(
                item,
                `uli-${start}-${idx}`,
                citationByNumber,
                numberedCitations,
                onCitationClick
              )}
            </li>
          ))}
        </ul>
      );
      continue;
    }

    // 有序列表
    if (isOrderedItem(rawLine)) {
      const start = i;
      const items: string[] = [];
      while (i < lines.length && isOrderedItem(lines[i])) {
        items.push(lines[i].replace(/^\s*\d+[.、]\s+/, ''));
        i += 1;
      }
      blocks.push(
        <ol key={`ol-${start}`} className="list-decimal space-y-1 pl-5 leading-7">
          {items.map((item, idx) => (
            <li key={`oli-${start}-${idx}`}>
              {renderInline(
                item,
                `oli-${start}-${idx}`,
                citationByNumber,
                numberedCitations,
                onCitationClick
              )}
            </li>
          ))}
        </ol>
      );
      continue;
    }

    // 普通段落（合并连续普通文本行）
    const start = i;
    const paraLines: string[] = [];
    while (
      i < lines.length &&
      lines[i].trim() !== '' &&
      !lines[i].trim().startsWith('```') &&
      !isTableStart(lines, i) &&
      !isHorizontalRule(lines[i]) &&
      !isHeading(lines[i]) &&
      !isBlockquote(lines[i]) &&
      !isUnorderedItem(lines[i]) &&
      !isOrderedItem(lines[i])
    ) {
      paraLines.push(lines[i]);
      i += 1;
    }
    blocks.push(
      <p key={`p-${start}`} className="m-0 leading-7">
        {paraLines.map((line, idx) => (
          <span key={`pl-${start}-${idx}`}>
            {idx > 0 ? <br /> : null}
            {renderInline(
              line,
              `pl-${start}-${idx}`,
              citationByNumber,
              numberedCitations,
              onCitationClick
            )}
          </span>
        ))}
      </p>
    );
  }

  return <div className="space-y-2.5 break-words text-[15px]">{blocks}</div>;
}
