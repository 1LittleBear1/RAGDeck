import { fireEvent, render, screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';

import {
  KnowledgeBaseListPage,
  type KnowledgeBaseListPageProps,
} from '@/components/workspace/knowledge-base-list-page';
import {
  filterAndSortKnowledgeBases,
  getKnowledgeBaseAvailabilityPresentation,
  type WorkspaceKnowledgeBaseItem,
} from '@/components/workspace/knowledge-base.helpers';

function createItem(
  id: number,
  name: string,
  availability: WorkspaceKnowledgeBaseItem['availability'],
  updatedAt: string,
  facts: Partial<
    Pick<WorkspaceKnowledgeBaseItem, 'documentCount' | 'activeJobCount' | 'failedJobCount'>
  > = {}
): WorkspaceKnowledgeBaseItem {
  return {
    knowledgeBase: {
      id,
      name,
      description: `${name}说明`,
      status: 'active',
      created_at: '2026-07-01T08:00:00+08:00',
      updated_at: updatedAt,
    },
    availability,
    activeJobCount: 0,
    failedJobCount: 0,
    ...facts,
  };
}

const items: WorkspaceKnowledgeBaseItem[] = [
  createItem(1, 'Empty KB', 'empty', '2026-07-13T08:00:00+08:00', { documentCount: 0 }),
  createItem(2, 'Processing KB', 'processing', '2026-07-14T08:00:00+08:00', {
    documentCount: 2,
    activeJobCount: 1,
  }),
  createItem(3, 'Ready KB', 'ready', '2026-07-16T08:00:00+08:00', { documentCount: 3 }),
  createItem(4, 'Failed KB', 'needs_attention', '2026-07-15T08:00:00+08:00', {
    failedJobCount: 1,
  }),
];

function renderPage(overrides: Partial<KnowledgeBaseListPageProps> = {}) {
  const props: KnowledgeBaseListPageProps = {
    status: 'initial',
    items,
    chatAvailable: false,
    ...overrides,
  };

  return render(<KnowledgeBaseListPage {...props} />);
}

describe('KnowledgeBaseListPage', () => {
  it('将四种 availability 映射为明确状态和主要操作', () => {
    const expected = [
      ['待上传资料', '上传资料'],
      ['处理中', '查看进度'],
      ['可用', '查看证据'],
      ['需要处理', '处理失败'],
    ];

    items.forEach((item, index) => {
      const presentation = getKnowledgeBaseAvailabilityPresentation(item, false);
      expect([presentation.label, presentation.actionLabel]).toEqual(expected[index]);
    });

    renderPage();
    expected.forEach(([label, action]) => {
      expect(screen.getByText(label)).toBeInTheDocument();
      expect(screen.getByRole('link', { name: action })).toBeInTheDocument();
    });
  });

  it('名称搜索会去除首尾空白并忽略大小写', () => {
    expect(filterAndSortKnowledgeBases(items, '  rEaDy kB  ', 'all')).toEqual([items[2]]);

    renderPage();
    fireEvent.change(screen.getByRole('textbox', { name: '按名称搜索知识库' }), {
      target: { value: '  fAiLeD kB  ' },
    });
    expect(screen.getByText('Failed KB')).toBeInTheDocument();
    expect(screen.queryByText('Ready KB')).not.toBeInTheDocument();
  });

  it('支持状态筛选并默认按最近更新时间排序', () => {
    const sortedNames = filterAndSortKnowledgeBases(items, '', 'all').map(
      (item) => item.knowledgeBase.name
    );
    expect(sortedNames).toEqual(['Ready KB', 'Failed KB', 'Processing KB', 'Empty KB']);
    expect(filterAndSortKnowledgeBases(items, '', 'processing')).toEqual([items[1]]);

    renderPage();
    const cards = screen.getAllByLabelText(/知识库：/);
    expect(
      cards.map((card) => within(card).getByRole('heading', { level: 4 }).textContent)
    ).toEqual(sortedNames);
    fireEvent.mouseDown(screen.getByRole('combobox', { name: '按可用状态筛选知识库' }));
    fireEvent.click(screen.getByText('处理中', { selector: '.ant-select-item-option-content' }));
    expect(screen.getByText('Processing KB')).toBeInTheDocument();
    expect(screen.queryByText('Ready KB')).not.toBeInTheDocument();
  });

  it('状态 CTA 指向真实页面，Chat 未开放时 ready 明确降级为证据预览', () => {
    const { rerender } = renderPage();
    expect(screen.getByRole('link', { name: '上传资料' })).toHaveAttribute(
      'href',
      '/knowledge-bases/1'
    );
    expect(screen.getByRole('link', { name: '查看进度' })).toHaveAttribute(
      'href',
      '/knowledge-bases/2?section=tasks'
    );
    expect(screen.getByRole('link', { name: '查看证据' })).toHaveAttribute(
      'href',
      '/retrieval-lab?kb_id=3'
    );
    expect(screen.getByRole('link', { name: '处理失败' })).toHaveAttribute(
      'href',
      '/knowledge-bases/4?section=tasks'
    );

    rerender(<KnowledgeBaseListPage chatAvailable items={[items[2]]} status="initial" />);
    expect(screen.getByRole('link', { name: '去提问' })).toHaveAttribute('href', '/chat?kb_id=3');
  });

  it('空列表展示创建路径，并保留创建、详情和删除回调入口', () => {
    const onCreate = vi.fn();
    const onOpen = vi.fn();
    const onDelete = vi.fn();
    const { rerender } = renderPage({ items: [], status: 'empty', onCreate });

    expect(screen.getByText('还没有知识库')).toBeInTheDocument();
    fireEvent.click(screen.getAllByRole('button', { name: /创建知识库/ })[0]);
    expect(onCreate).toHaveBeenCalledOnce();

    rerender(
      <KnowledgeBaseListPage
        chatAvailable={false}
        items={[items[2]]}
        onDelete={onDelete}
        onOpen={onOpen}
        status="initial"
      />
    );
    const detailLink = screen.getByRole('link', { name: '查看详情' });
    detailLink.addEventListener('click', (event) => event.preventDefault());
    fireEvent.click(detailLink);
    fireEvent.click(screen.getByRole('button', { name: '删除' }));
    expect(onOpen).toHaveBeenCalledWith(3);
    expect(onDelete).toHaveBeenCalledWith(3);
  });

  it('后端未提供文档数量时不显示虚假统计', () => {
    renderPage({ items: [items[3]] });
    const card = screen.getByLabelText('知识库：Failed KB');

    expect(within(card).queryByText(/份文档/)).not.toBeInTheDocument();
    expect(within(card).getByText('1 个失败任务')).toBeInTheDocument();
    expect(within(card).queryByText(/0 个|0%/)).not.toBeInTheDocument();
  });

  it('PageState 覆盖加载、部分失败和重试状态', () => {
    const onRetry = vi.fn();
    const { rerender } = renderPage({ status: 'loading' });
    expect(screen.getByRole('status', { name: '正在加载知识库' })).toBeInTheDocument();

    rerender(
      <KnowledgeBaseListPage
        chatAvailable={false}
        error={{
          category: 'network',
          title: '部分内容暂时不可用',
          message: '任务统计加载失败，已保留知识库列表。',
          actionLabel: '重新加载',
          retryable: true,
        }}
        items={items}
        onRetry={onRetry}
        status="partial"
      />
    );
    expect(screen.getByText('Ready KB')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: '重新加载' }));
    expect(onRetry).toHaveBeenCalledOnce();
  });
});
