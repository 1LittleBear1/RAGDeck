'use client';

import { useQuery } from '@tanstack/react-query';
import { KB_ADMIN_API } from '@/config/api';
import apiClient from '@/services/api/client';
import type { KBIngestJob, KBDocument, KnowledgeBase, ListResponse } from '@/types/kb';
import {
  DEFAULT_PAGE,
  DEFAULT_PAGE_SIZE,
  documentKeys,
  ingestJobKeys,
  knowledgeBaseKeys,
  type DocumentListQuery,
  type IngestJobListQuery,
  type KnowledgeBaseListQuery,
} from './keys';

const ACTIVE_JOB_STATUSES = new Set<KBIngestJob['status']>(['pending', 'processing', 'retrying']);

function paginationParams(query: KnowledgeBaseListQuery) {
  return {
    page: query.page ?? DEFAULT_PAGE,
    page_size: query.pageSize ?? DEFAULT_PAGE_SIZE,
  };
}

export function listKnowledgeBases(
  query: KnowledgeBaseListQuery = {}
): Promise<ListResponse<KnowledgeBase>> {
  return apiClient.get<ListResponse<KnowledgeBase>, ListResponse<KnowledgeBase>>(
    KB_ADMIN_API.LIST_BASES,
    { params: paginationParams(query) }
  );
}

export function listDocuments(query: DocumentListQuery): Promise<ListResponse<KBDocument>> {
  return apiClient.get<ListResponse<KBDocument>, ListResponse<KBDocument>>(
    KB_ADMIN_API.LIST_DOCUMENTS,
    {
      params: {
        kb_id: query.kbId,
        ...paginationParams(query),
      },
    }
  );
}

export function listIngestJobs(query: IngestJobListQuery = {}): Promise<ListResponse<KBIngestJob>> {
  return apiClient.get<ListResponse<KBIngestJob>, ListResponse<KBIngestJob>>(
    KB_ADMIN_API.LIST_JOBS,
    {
      params: {
        ...(query.kbId !== undefined ? { kb_id: query.kbId } : {}),
        ...(query.status ? { status: query.status } : {}),
        ...paginationParams(query),
      },
    }
  );
}

export function getIngestJob(jobId: number): Promise<KBIngestJob> {
  return apiClient.get<KBIngestJob, KBIngestJob>(KB_ADMIN_API.GET_JOB(jobId));
}

export function useKnowledgeBasesQuery(query: KnowledgeBaseListQuery = {}) {
  return useQuery({
    queryKey: knowledgeBaseKeys.list(query),
    queryFn: () => listKnowledgeBases(query),
  });
}

export function useDocumentsQuery(query: DocumentListQuery) {
  return useQuery({
    queryKey: documentKeys.list(query),
    queryFn: () => listDocuments(query),
    enabled: query.kbId > 0,
  });
}

export function useIngestJobsQuery(query: IngestJobListQuery = {}) {
  return useQuery({
    queryKey: ingestJobKeys.list(query),
    queryFn: () => listIngestJobs(query),
    enabled: query.kbId === undefined || query.kbId > 0,
    // 仅有运行中任务时轮询；全部进入终态后自动停止。
    refetchInterval: (currentQuery) =>
      currentQuery.state.data?.items.some((job) => ACTIVE_JOB_STATUSES.has(job.status))
        ? 3_000
        : false,
  });
}

export function useIngestJobQuery(jobId: number) {
  return useQuery({
    queryKey: ingestJobKeys.detail(jobId),
    queryFn: () => getIngestJob(jobId),
    enabled: jobId > 0,
    refetchInterval: (currentQuery) =>
      currentQuery.state.data && ACTIVE_JOB_STATUSES.has(currentQuery.state.data.status)
        ? 3_000
        : false,
  });
}
