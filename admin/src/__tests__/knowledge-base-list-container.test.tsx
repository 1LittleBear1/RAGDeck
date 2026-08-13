import { render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { KnowledgeBaseListContainer } from '@/components/workspace/knowledge-base-list-container';

const mocks = vi.hoisted(() => ({
  push: vi.fn(),
  summaries: [] as Array<{
    data?: {
      kbId: number;
      documents: { items: Array<Record<string, unknown>>; total: number };
      ingestJobs: { items: Array<Record<string, unknown>>; total: number };
    };
    error: Error | null;
    isLoading: boolean;
    refetch: ReturnType<typeof vi.fn>;
  }>,
  context: {
    bases: [
      {
        id: 1,
        name: '产品知识库',
        status: 'active',
        created_at: '2026-07-15T00:00:00Z',
        updated_at: '2026-07-16T08:00:00Z',
      },
      {
        id: 2,
        name: '客服知识库',
        status: 'active',
        created_at: '2026-07-14T00:00:00Z',
        updated_at: '2026-07-16T09:00:00Z',
      },
    ],
    isLoading: false,
    error: null as string | null,
    isPermissionDenied: false,
    refreshBases: vi.fn(),
    createBase: vi.fn(),
    deleteBase: vi.fn(),
    setSelectedBaseId: vi.fn(),
  },
}));

vi.mock('next/navigation', () => ({
  useRouter: () => ({ push: mocks.push }),
}));

vi.mock('@/services/auth/store', () => ({
  useAuth: () => ({ user: { role: 'owner' } }),
}));

vi.mock('@/components/admin/knowledge-base-provider', () => ({
  useKnowledgeBaseContext: () => mocks.context,
}));

vi.mock('@/services/knowledge-bases', () => ({
  useKnowledgeBaseSummaryQueries: () => mocks.summaries,
}));

function completedDocument() {
  return {
    id: 11,
    kb_id: 1,
    file_name: 'guide.md',
    file_type: 'md',
    file_size: 100,
    file_hash: 'hash',
    storage_path: '/guide.md',
    status: 'completed',
    chunk_count: 3,
    deleted: 0,
    created_at: '2026-07-16T00:00:00Z',
    updated_at: '2026-07-16T00:00:00Z',
  };
}

function failedJob() {
  return {
    id: 21,
    kb_id: 2,
    document_id: 12,
    user_id: 1,
    status: 'failed',
    retry_count: 1,
    created_at: '2026-07-16T00:00:00Z',
    updated_at: '2026-07-16T00:00:00Z',
  };
}

describe('KnowledgeBaseListContainer', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mocks.context.error = null;
    mocks.context.isPermissionDenied = false;
    mocks.summaries = [
      {
        data: {
          kbId: 1,
          documents: { items: [completedDocument()], total: 1 },
          ingestJobs: { items: [], total: 0 },
        },
        error: null,
        isLoading: false,
        refetch: vi.fn(),
      },
      {
        data: {
          kbId: 2,
          documents: { items: [], total: 0 },
          ingestJobs: { items: [failedJob()], total: 1 },
        },
        error: null,
        isLoading: false,
        refetch: vi.fn(),
      },
    ];
  });

  it('基于真实文档与任务生成可用和需处理状态', () => {
    render(<KnowledgeBaseListContainer />);

    expect(screen.getByRole('link', { name: '查看证据' })).toHaveAttribute(
      'href',
      '/retrieval-lab?kb_id=1'
    );
    expect(screen.getByRole('link', { name: '处理失败' })).toHaveAttribute(
      'href',
      '/knowledge-bases/2?section=tasks'
    );
    expect(screen.getByText('1 份文档')).toBeInTheDocument();
    expect(screen.getByText('1 个失败任务')).toBeInTheDocument();
  });

  it('单个 KB 汇总失败时保留其他真实卡片并显示 partial', () => {
    mocks.summaries[1] = {
      error: new Error('客服知识库状态加载失败'),
      isLoading: false,
      refetch: vi.fn(),
    };

    render(<KnowledgeBaseListContainer />);

    expect(screen.getByRole('alert')).toHaveTextContent('客服知识库状态加载失败');
    expect(screen.getByText('产品知识库')).toBeInTheDocument();
    expect(screen.queryByText('客服知识库')).not.toBeInTheDocument();
  });
});
