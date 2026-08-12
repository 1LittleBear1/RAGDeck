import type { ReactNode } from 'react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { renderHook } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { KB_ADMIN_API } from '@/config/api';
import apiClient from '@/services/api/client';
import { documentKeys, ingestJobKeys, knowledgeBaseKeys } from '@/services/knowledge-bases/keys';
import { useUploadDocumentMutation } from '@/services/knowledge-bases/mutations';
import { listDocuments, listIngestJobs } from '@/services/knowledge-bases/queries';

vi.mock('@/services/api/client', () => ({
  default: {
    get: vi.fn(),
    post: vi.fn(),
    delete: vi.fn(),
  },
}));

const mockedGet = vi.mocked(apiClient.get);
const mockedPost = vi.mocked(apiClient.post);

function createWrapper(queryClient: QueryClient) {
  return function Wrapper({ children }: { children: ReactNode }) {
    return <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>;
  };
}

describe('knowledge base query keys', () => {
  it('normalizes default pagination and separates page, KB and status filters', () => {
    expect(knowledgeBaseKeys.list()).toEqual(knowledgeBaseKeys.list({ page: 1, pageSize: 10 }));
    expect(knowledgeBaseKeys.list({ page: 1 })).not.toEqual(knowledgeBaseKeys.list({ page: 2 }));
    expect(documentKeys.list({ kbId: 7 })).not.toEqual(documentKeys.list({ kbId: 8 }));
    expect(ingestJobKeys.list({ kbId: 7, status: 'failed' })).not.toEqual(
      ingestJobKeys.list({ kbId: 7, status: 'processing' })
    );
  });
});

describe('knowledge base queries', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockedGet.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 10 });
  });

  it('maps document pagination to the existing API contract', async () => {
    await listDocuments({ kbId: 7, page: 2, pageSize: 20 });

    expect(mockedGet).toHaveBeenCalledWith(KB_ADMIN_API.LIST_DOCUMENTS, {
      params: { kb_id: 7, page: 2, page_size: 20 },
    });
  });

  it('only sends real ingest job filters', async () => {
    await listIngestJobs({ kbId: 7, status: 'failed', page: 3, pageSize: 25 });

    expect(mockedGet).toHaveBeenCalledWith(KB_ADMIN_API.LIST_JOBS, {
      params: { kb_id: 7, status: 'failed', page: 3, page_size: 25 },
    });
  });
});

describe('knowledge base mutations', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('refreshes only the uploaded KB document and job caches', async () => {
    const queryClient = new QueryClient({
      defaultOptions: { mutations: { retry: false } },
    });
    const invalidateQueries = vi
      .spyOn(queryClient, 'invalidateQueries')
      .mockResolvedValue(undefined);
    mockedPost.mockResolvedValue({ document_id: 11, job_id: 12, status: 'pending' });
    const { result } = renderHook(() => useUploadDocumentMutation(), {
      wrapper: createWrapper(queryClient),
    });
    const file = new File(['content'], 'guide.md', { type: 'text/markdown' });

    await result.current.mutateAsync({ kbId: 7, file });

    const requestBody = mockedPost.mock.calls[0]?.[1];
    expect(requestBody).toBeInstanceOf(FormData);
    expect((requestBody as FormData).get('kb_id')).toBe('7');
    expect((requestBody as FormData).get('file')).toBe(file);
    expect(invalidateQueries).toHaveBeenCalledTimes(2);
    expect(invalidateQueries).toHaveBeenCalledWith({
      queryKey: documentKeys.byKnowledgeBase(7),
    });
    expect(invalidateQueries).toHaveBeenCalledWith({
      queryKey: ingestJobKeys.byKnowledgeBase(7),
    });
    expect(invalidateQueries).not.toHaveBeenCalledWith({
      queryKey: knowledgeBaseKeys.lists(),
    });
  });
});
