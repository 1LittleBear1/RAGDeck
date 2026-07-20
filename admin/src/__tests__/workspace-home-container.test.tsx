import { fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { WorkspaceHomeContainer } from '@/components/workspace/workspace-home-container';

const mocks = vi.hoisted(() => ({
  push: vi.fn(),
  createBase: vi.fn(),
  refreshBases: vi.fn(),
  knowledgeBaseContext: {
    bases: [] as Array<{
      id: number;
      name: string;
      status: string;
      created_at: string;
      updated_at: string;
    }>,
    selectedBase: null as null | {
      id: number;
      name: string;
      status: string;
      created_at: string;
      updated_at: string;
    },
    isLoading: false,
    error: null as string | null,
    isPermissionDenied: false,
  },
  statsQuery: {
    data: {
      kb_count: 0,
      document_count: 0,
      processing_job_count: 0,
      failed_job_count: 0,
    },
    error: null as Error | null,
    isLoading: false,
    refetch: vi.fn(),
  },
  documentsQuery: {
    data: { items: [] as Array<Record<string, unknown>>, total: 0 },
    error: null as Error | null,
    isLoading: false,
    refetch: vi.fn(),
  },
  jobsQuery: {
    data: { items: [] as Array<Record<string, unknown>>, total: 0 },
    error: null as Error | null,
    isLoading: false,
    refetch: vi.fn(),
  },
}));

vi.mock('next/navigation', () => ({
  useRouter: () => ({ push: mocks.push }),
}));

vi.mock('@/services/auth/store', () => ({
  useAuth: () => ({ user: { role: 'owner' } }),
}));

vi.mock('@/components/admin/knowledge-base-provider', () => ({
  useKnowledgeBaseContext: () => ({
    ...mocks.knowledgeBaseContext,
    createBase: mocks.createBase,
    refreshBases: mocks.refreshBases,
  }),
}));

vi.mock('@/services/workspace/queries', () => ({
  useWorkspaceDashboardStatsQuery: () => mocks.statsQuery,
}));

vi.mock('@/services/knowledge-bases', () => ({
  useDocumentsQuery: () => mocks.documentsQuery,
  useIngestJobsQuery: () => mocks.jobsQuery,
}));

describe('WorkspaceHomeContainer', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mocks.knowledgeBaseContext.bases = [];
    mocks.knowledgeBaseContext.selectedBase = null;
    mocks.knowledgeBaseContext.isLoading = false;
    mocks.knowledgeBaseContext.error = null;
    mocks.knowledgeBaseContext.isPermissionDenied = false;
    mocks.statsQuery.data = {
      kb_count: 0,
      document_count: 0,
      processing_job_count: 0,
      failed_job_count: 0,
    };
    mocks.statsQuery.error = null;
    mocks.statsQuery.isLoading = false;
    mocks.documentsQuery.data = { items: [], total: 0 };
    mocks.documentsQuery.error = null;
    mocks.documentsQuery.isLoading = false;
    mocks.jobsQuery.data = { items: [], total: 0 };
    mocks.jobsQuery.error = null;
    mocks.jobsQuery.isLoading = false;
  });

  it('无知识库时直接打开创建弹窗，不先跳转列表页', async () => {
    render(<WorkspaceHomeContainer />);

    fireEvent.click(screen.getByRole('button', { name: '主要行动：创建知识库' }));

    expect(await screen.findByRole('dialog')).toHaveTextContent('创建知识库');
    expect(mocks.push).not.toHaveBeenCalled();
  });

  it('存在真实可用文档时进入带 KB 的证据预览', () => {
    const selectedBase = {
      id: 7,
      name: '客服知识库',
      status: 'active',
      created_at: '2026-07-16T00:00:00Z',
      updated_at: '2026-07-16T00:00:00Z',
    };
    mocks.knowledgeBaseContext.bases = [selectedBase];
    mocks.knowledgeBaseContext.selectedBase = selectedBase;
    mocks.statsQuery.data = {
      kb_count: 1,
      document_count: 1,
      processing_job_count: 0,
      failed_job_count: 0,
    };
    mocks.documentsQuery.data = {
      items: [
        {
          id: 11,
          kb_id: 7,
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
        },
      ],
      total: 1,
    };

    render(<WorkspaceHomeContainer />);

    expect(screen.getByRole('link', { name: '主要行动：打开证据预览' })).toHaveAttribute(
      'href',
      '/retrieval-lab?kb_id=7'
    );
    expect(screen.queryByText('最近问答')).not.toBeInTheDocument();
  });
});
