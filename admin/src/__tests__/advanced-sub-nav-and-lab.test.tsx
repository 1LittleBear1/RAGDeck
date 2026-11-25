import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { AdvancedSubNav } from '@/components/admin/advanced-sub-nav';
import { RetrievalLabPage } from '@/components/admin/retrieval-lab-page';
import apiClient from '@/services/api/client';

vi.mock('next/navigation', () => ({
  useRouter: () => ({ push: vi.fn() }),
}));

vi.mock('@/components/admin/knowledge-base-provider', () => ({
  useKnowledgeBaseContext: () => ({
    bases: [{ id: 3, name: '技术规范库' }],
    selectedBase: { id: 3, name: '技术规范库' },
    setSelectedBaseId: vi.fn(),
  }),
}));

vi.mock('@/services/api/client', () => ({
  default: {
    get: vi.fn(),
    post: vi.fn(),
  },
}));

describe('Phase C 专业控制台子视图与检索实验室', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('AdvancedSubNav 高亮当前页并在少于 2 个标签时自动隐藏', () => {
    const { rerender } = render(
      <AdvancedSubNav
        pathname="/trace-logs/ingest"
        tabs={[
          { key: '/trace-logs/retrieval', label: '检索链路日志', href: '/trace-logs/retrieval' },
          { key: '/trace-logs/ingest', label: '入库处理日志', href: '/trace-logs/ingest' },
          { key: '/agent-diagnostics', label: 'Agent 诊断台', href: '/agent-diagnostics' },
        ]}
      />
    );

    expect(screen.getByRole('link', { name: '入库处理日志' })).toHaveAttribute(
      'aria-current',
      'page'
    );
    expect(screen.getByRole('link', { name: 'Agent 诊断台' })).not.toHaveAttribute('aria-current');

    rerender(
      <AdvancedSubNav
        pathname="/retrieval-lab"
        tabs={[{ key: '/retrieval-lab', label: '检索实验室', href: '/retrieval-lab' }]}
      />
    );
    expect(
      screen.queryByRole('navigation', { name: '专业控制台子视图切换' })
    ).not.toBeInTheDocument();
  });

  it('检索实验室聚焦召回结果与分数展示，不再渲染内部验收告警表', async () => {
    vi.mocked(apiClient.post).mockResolvedValue({
      request_id: 'req-lab-01',
      items: [
        {
          content: '支持 7 天无理由退货条款说明',
          score: 0.9123,
          citation: { file_name: '售后手册.pdf', chunk_index: 4, chunk_id: 'c-4' },
          source: { route: 'hybrid', collection: 'kb_3', retriever_version: 'v2' },
        },
      ],
    });

    render(<RetrievalLabPage />);

    expect(screen.getByRole('heading', { name: '检索实验室' })).toBeInTheDocument();
    fireEvent.change(screen.getByPlaceholderText('输入需要验证召回效果的问题'), {
      target: { value: '退货条款' },
    });
    fireEvent.click(screen.getByRole('button', { name: /开始检索验证/ }));

    expect(await screen.findByText('支持 7 天无理由退货条款说明')).toBeInTheDocument();
    expect(screen.getByText('相关度分数：0.9123')).toBeInTheDocument();
    expect(screen.queryByText('阻塞验收')).not.toBeInTheDocument();
    expect(screen.queryByText('缺失字段')).not.toBeInTheDocument();
    await waitFor(() => expect(apiClient.post).toHaveBeenCalledTimes(1));
  });
});
