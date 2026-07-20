import { render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';

import { CitationDrawer, getCitationDrawerPlacement } from '@/components/knowledge/citation-drawer';
import {
  numberChatCitations,
  splitCitationText,
  type ChatCitation,
} from '@/components/knowledge/citation.helpers';

const citations: ChatCitation[] = [
  {
    kb_id: 1,
    document_id: 11,
    chunk_id: 'chunk-a',
    chunk_index: 2,
    file_name: 'Go 调度器.md',
    content: 'G、M、P 分别表示 Goroutine、Machine 和 Processor。',
  },
  {
    kb_id: 1,
    document_id: 11,
    chunk_id: 'chunk-a',
    chunk_index: 2,
    file_name: '重复项.md',
    content: '这一项不应覆盖首次出现的证据。',
  },
  {
    kb_id: 1,
    document_id: 12,
    chunk_id: 'chunk-b',
    chunk_index: 0,
    file_name: '运行时.pdf',
    content: 'P 负责承载待执行的 Goroutine。',
    page_number: 3,
    section_title: '调度模型',
  },
];

describe('CitationDrawer', () => {
  it('按 document_id 和 chunk_id 稳定去重并编号', () => {
    const numbered = numberChatCitations(citations);

    expect(numbered).toHaveLength(2);
    expect(numbered.map((citation) => citation.number)).toEqual([1, 2]);
    expect(numbered[0].file_name).toBe('Go 调度器.md');
  });

  it('拆分正文引用编号并保留普通文本顺序', () => {
    expect(splitCitationText('结论一[1]，结论二[2]。')).toEqual([
      { kind: 'text', value: '结论一' },
      { kind: 'citation', value: '[1]', number: 1 },
      { kind: 'text', value: '，结论二' },
      { kind: 'citation', value: '[2]', number: 2 },
      { kind: 'text', value: '。' },
    ]);
  });

  it('移动端使用底部 Drawer，桌面端使用右侧 Drawer', () => {
    expect(getCitationDrawerPlacement(false)).toBe('bottom');
    expect(getCitationDrawerPlacement(true)).toBe('right');
  });

  it('只展示真实可选字段并明确内容是证据片段', () => {
    render(<CitationDrawer open citations={citations} selectedNumber={1} onClose={vi.fn()} />);

    expect(screen.getByText('引用 [1]')).toBeInTheDocument();
    expect(screen.getByText('Go 调度器.md')).toBeInTheDocument();
    expect(screen.getByText('证据片段')).toBeInTheDocument();
    expect(screen.getByText(/不代表完整文档内容/)).toBeInTheDocument();
    expect(screen.queryByText('页码')).not.toBeInTheDocument();
    expect(screen.queryByText('章节')).not.toBeInTheDocument();
    expect(screen.queryByText(/原文预览|完整原文/)).not.toBeInTheDocument();
  });
});
