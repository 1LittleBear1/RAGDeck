import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { KnowledgeBaseDetailWorkspaceContainer } from '@/components/workspace/knowledge-base-detail-workspace-container';

const mocks = vi.hoisted(() => ({
  push: vi.fn(),
  setSelectedBaseId: vi.fn(),
  refreshBases: vi.fn(),
  retryJob: vi.fn(),
  cancelJob: vi.fn(),
  deleteDocument: vi.fn(),
  uploadDocument: vi.fn(),
  documentsRefetch: vi.fn(),
  jobsRefetch: vi.fn(),
}));

vi.mock('next/navigation', () => ({
  useRouter: () => ({ push: mocks.push }),
}));

vi.mock('@/components/admin/knowledge-base-provider', () => ({
  useKnowledgeBaseContext: () => ({
    bases: [
      {
        id: 7,
        name: '客服知识库',
        status: 'active',
        created_at: '2026-07-16T00:00:00Z',
        updated_at: '2026-07-16T00:00:00Z',
      },
    ],
    isLoading: false,
    error: null,
    isPermissionDenied: false,
    refreshBases: mocks.refreshBases,
    setSelectedBaseId: mocks.setSelectedBaseId,
  }),
}));

vi.mock('@/services/knowledge-bases', () => ({
  useDocumentsQuery: () => ({
    data: {
      items: [
        {
          id: 11,
          kb_id: 7,
          file_name: 'faq.md',
          file_type: 'md',
          file_size: 100,
          file_hash: 'hash',
          storage_path: '/faq.md',
          status: 'failed',
          chunk_count: 0,
          deleted: 0,
          last_ingest_job_id: 21,
          created_at: '2026-07-16T00:00:00Z',
          updated_at: '2026-07-16T00:00:00Z',
        },
      ],
    },
    error: null,
    isLoading: false,
    refetch: mocks.documentsRefetch,
  }),
  useIngestJobsQuery: () => ({
    data: {
      items: [
        {
          id: 21,
          kb_id: 7,
          document_id: 11,
          user_id: 1,
          status: 'failed',
          retry_count: 1,
          error_msg: 'parse failed',
          created_at: '2026-07-16T00:00:00Z',
          updated_at: '2026-07-16T00:00:00Z',
        },
      ],
    },
    error: null,
    isLoading: false,
    refetch: mocks.jobsRefetch,
  }),
  useDeleteDocumentMutation: () => ({ mutateAsync: mocks.deleteDocument }),
  useRetryIngestJobMutation: () => ({ mutateAsync: mocks.retryJob }),
  useCancelIngestJobMutation: () => ({ mutateAsync: mocks.cancelJob }),
  useUploadDocumentMutation: () => ({
    isPending: false,
    mutateAsync: mocks.uploadDocument,
  }),
}));

describe('KnowledgeBaseDetailWorkspaceContainer', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mocks.retryJob.mockResolvedValue({ job_id: 21, status: 'retrying' });
    mocks.uploadDocument.mockResolvedValue({ document_id: 31, job_id: 41, status: 'pending' });
  });

  it('关联真实文档任务并通过 mutation 确认重试', async () => {
    render(<KnowledgeBaseDetailWorkspaceContainer kbId={7} />);

    expect(screen.getByText('faq.md')).toBeInTheDocument();
    expect(screen.getByText('处理失败')).toBeInTheDocument();
    await waitFor(() => expect(mocks.setSelectedBaseId).toHaveBeenCalledWith(7));

    fireEvent.click(screen.getByRole('button', { name: '重试' }));
    expect((await screen.findAllByText('重试入库任务')).length).toBeGreaterThan(0);
    fireEvent.click(screen.getByRole('button', { name: '确认重试' }));

    await waitFor(() => expect(mocks.retryJob).toHaveBeenCalledWith({ kbId: 7, jobId: 21 }));
  });

  it('上传入口提交单文件并进入处理成功态', async () => {
    const { container } = render(<KnowledgeBaseDetailWorkspaceContainer kbId={7} />);

    fireEvent.click(screen.getByRole('button', { name: /上传资料/ }));
    const input = container.ownerDocument.querySelector('input[type="file"]');
    const file = new File(['FAQ 内容'], 'faq.md', { type: 'text/markdown' });
    expect(input).not.toBeNull();
    fireEvent.change(input as HTMLInputElement, { target: { files: [file] } });
    fireEvent.click(screen.getByRole('button', { name: '提交处理' }));

    await waitFor(() => expect(mocks.uploadDocument).toHaveBeenCalledWith({ kbId: 7, file }));
    expect(await screen.findByText('已提交处理')).toBeInTheDocument();
    expect(screen.queryByText('已可提问')).not.toBeInTheDocument();
  });
});
