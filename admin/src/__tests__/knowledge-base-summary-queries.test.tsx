import type { ReactNode } from 'react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { renderHook, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { KB_ADMIN_API } from '@/config/api';
import apiClient from '@/services/api/client';
import {
  useKnowledgeBaseSummaryQueries,
  type KnowledgeBaseSummary,
} from '@/services/knowledge-bases/summary-queries';
import type { KBDocument, KBIngestJob, ListResponse } from '@/types/kb';

vi.mock('@/services/api/client', () => ({
  default: {
    get: vi.fn(),
  },
}));

const mockedGet = vi.mocked(apiClient.get);

function createWrapper(queryClient: QueryClient) {
  return function Wrapper({ children }: { children: ReactNode }) {
    return <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>;
  };
}

function createQueryClient() {
  return new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
}

function createListResponse<T>(items: T[]): ListResponse<T> {
  return {
    items,
    total: items.length,
    page: 1,
    page_size: 100,
  };
}

const documentFact = {
  id: 11,
  kb_id: 1,
  file_name: 'guide.md',
  file_type: 'text/markdown',
  file_size: 128,
  file_hash: 'hash-11',
  storage_path: '/documents/guide.md',
  status: 'completed',
  chunk_count: 3,
  deleted: 0,
  created_at: '2026-07-16T10:00:00Z',
  updated_at: '2026-07-16T10:00:00Z',
} satisfies KBDocument;

const ingestJobFact = {
  id: 21,
  kb_id: 1,
  document_id: 11,
  user_id: 1,
  status: 'completed',
  retry_count: 0,
  created_at: '2026-07-16T10:00:00Z',
  updated_at: '2026-07-16T10:00:00Z',
} satisfies KBIngestJob;

describe('knowledge base summary queries', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('为每个知识库并行读取真实文档和任务事实', async () => {
    mockedGet.mockImplementation((url, config) => {
      const kbId = config?.params?.kb_id as number;

      if (url === KB_ADMIN_API.LIST_DOCUMENTS) {
        return Promise.resolve(
          createListResponse([{ ...documentFact, id: kbId * 10 + 1, kb_id: kbId }])
        );
      }

      if (url === KB_ADMIN_API.LIST_JOBS) {
        return Promise.resolve(
          createListResponse([{ ...ingestJobFact, id: kbId * 10 + 2, kb_id: kbId }])
        );
      }

      return Promise.reject(new Error(`unexpected URL: ${url}`));
    });
    const { result } = renderHook(() => useKnowledgeBaseSummaryQueries([1, 2]), {
      wrapper: createWrapper(createQueryClient()),
    });

    expect(result.current).toHaveLength(2);
    expect(result.current.every((query) => query.isPending)).toBe(true);

    await waitFor(() => expect(result.current.every((query) => query.isSuccess)).toBe(true));

    expect(result.current.map((query) => query.data?.kbId)).toEqual([1, 2]);
    expect(result.current[0]?.data?.documents.items).toEqual([
      expect.objectContaining({ id: 11, kb_id: 1 }),
    ]);
    expect(result.current[1]?.data?.ingestJobs.items).toEqual([
      expect.objectContaining({ id: 22, kb_id: 2 }),
    ]);
    expect(mockedGet).toHaveBeenCalledTimes(4);
    expect(mockedGet).toHaveBeenCalledWith(KB_ADMIN_API.LIST_DOCUMENTS, {
      params: { kb_id: 1, page: 1, page_size: 100 },
    });
    expect(mockedGet).toHaveBeenCalledWith(KB_ADMIN_API.LIST_JOBS, {
      params: { kb_id: 2, page: 1, page_size: 100 },
    });
  });

  it('按知识库隔离错误并保留原始错误', async () => {
    const requestError = new Error('KB 2 summary unavailable');
    mockedGet.mockImplementation((url, config) => {
      const kbId = config?.params?.kb_id as number;

      if (kbId === 2 && url === KB_ADMIN_API.LIST_DOCUMENTS) {
        return Promise.reject(requestError);
      }

      return Promise.resolve(
        url === KB_ADMIN_API.LIST_DOCUMENTS
          ? createListResponse([{ ...documentFact, kb_id: kbId }])
          : createListResponse([{ ...ingestJobFact, kb_id: kbId }])
      );
    });
    const { result } = renderHook(() => useKnowledgeBaseSummaryQueries([1, 2]), {
      wrapper: createWrapper(createQueryClient()),
    });

    await waitFor(() => expect(result.current.every((query) => !query.isPending)).toBe(true));

    expect(result.current[0]?.data).toMatchObject<Partial<KnowledgeBaseSummary>>({ kbId: 1 });
    expect(result.current[0]?.isSuccess).toBe(true);
    expect(result.current[1]?.isError).toBe(true);
    expect(result.current[1]?.error).toBe(requestError);
    expect(result.current[1]?.data).toBeUndefined();
  });

  it('忽略无效和重复 ID，避免发出无意义请求', async () => {
    mockedGet.mockResolvedValue(createListResponse([]));
    const { result } = renderHook(() => useKnowledgeBaseSummaryQueries([3, 0, 3, -1]), {
      wrapper: createWrapper(createQueryClient()),
    });

    expect(result.current).toHaveLength(1);
    await waitFor(() => expect(result.current[0]?.isSuccess).toBe(true));
    expect(result.current[0]?.data?.kbId).toBe(3);
    expect(mockedGet).toHaveBeenCalledTimes(2);
  });
});
