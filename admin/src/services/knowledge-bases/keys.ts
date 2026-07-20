import type { KBIngestJob } from '@/types/kb';

export const DEFAULT_PAGE = 1;
export const DEFAULT_PAGE_SIZE = 10;

export interface PaginationQuery {
  page?: number;
  pageSize?: number;
}

export type KnowledgeBaseListQuery = PaginationQuery;

export interface DocumentListQuery extends PaginationQuery {
  kbId: number;
}

export interface IngestJobListQuery extends PaginationQuery {
  kbId?: number;
  status?: KBIngestJob['status'];
}

function normalizedPagination(query: PaginationQuery) {
  return {
    page: query.page ?? DEFAULT_PAGE,
    pageSize: query.pageSize ?? DEFAULT_PAGE_SIZE,
  } as const;
}

export const workspaceKeys = {
  all: ['workspace'] as const,
  current: () => [...workspaceKeys.all, 'current'] as const,
  dashboardStats: () => [...workspaceKeys.all, 'dashboard-stats'] as const,
};

export const knowledgeBaseKeys = {
  all: ['knowledge-bases'] as const,
  lists: () => [...knowledgeBaseKeys.all, 'list'] as const,
  list: (query: KnowledgeBaseListQuery = {}) =>
    [...knowledgeBaseKeys.lists(), normalizedPagination(query)] as const,
  details: () => [...knowledgeBaseKeys.all, 'detail'] as const,
  detail: (kbId: number) => [...knowledgeBaseKeys.details(), kbId] as const,
  summaries: () => [...knowledgeBaseKeys.all, 'summary'] as const,
  summary: (kbId: number) => [...knowledgeBaseKeys.summaries(), kbId] as const,
};

export const documentKeys = {
  all: ['documents'] as const,
  lists: () => [...documentKeys.all, 'list'] as const,
  byKnowledgeBase: (kbId: number) => [...documentKeys.lists(), kbId] as const,
  list: (query: DocumentListQuery) =>
    [...documentKeys.byKnowledgeBase(query.kbId), normalizedPagination(query)] as const,
};

export const ingestJobKeys = {
  all: ['ingest-jobs'] as const,
  lists: () => [...ingestJobKeys.all, 'list'] as const,
  byKnowledgeBase: (kbId: number) => [...ingestJobKeys.lists(), 'kb', kbId] as const,
  unscopedLists: () => [...ingestJobKeys.lists(), 'all'] as const,
  list: (query: IngestJobListQuery = {}) => {
    const prefix =
      query.kbId !== undefined
        ? ingestJobKeys.byKnowledgeBase(query.kbId)
        : ingestJobKeys.unscopedLists();

    return [
      ...prefix,
      {
        ...normalizedPagination(query),
        status: query.status ?? null,
      },
    ] as const;
  },
  details: () => [...ingestJobKeys.all, 'detail'] as const,
  detail: (jobId: number) => [...ingestJobKeys.details(), jobId] as const,
};

// 先冻结命名空间，后续功能接入时再扩展具体参数，避免业务页面自造 key。
export const conversationKeys = {
  all: ['conversations'] as const,
};

export const integrationKeys = {
  all: ['integrations'] as const,
};
