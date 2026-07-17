'use client';

import { useQueries } from '@tanstack/react-query';
import type { KBDocument, KBIngestJob, ListResponse } from '@/types/kb';
import { knowledgeBaseKeys } from './keys';
import { listDocuments, listIngestJobs } from './queries';

const SUMMARY_PAGE_SIZE = 100;

export interface KnowledgeBaseSummary {
  kbId: number;
  documents: ListResponse<KBDocument>;
  ingestJobs: ListResponse<KBIngestJob>;
}

function normalizeKnowledgeBaseIds(kbIds: readonly number[]) {
  return Array.from(new Set(kbIds.filter((kbId) => Number.isInteger(kbId) && kbId > 0)));
}

export function useKnowledgeBaseSummaryQueries(kbIds: readonly number[]) {
  const normalizedKbIds = normalizeKnowledgeBaseIds(kbIds);

  return useQueries({
    queries: normalizedKbIds.map((kbId) => ({
      queryKey: knowledgeBaseKeys.summary(kbId),
      queryFn: async (): Promise<KnowledgeBaseSummary> => {
        const [documents, ingestJobs] = await Promise.all([
          listDocuments({ kbId, pageSize: SUMMARY_PAGE_SIZE }),
          listIngestJobs({ kbId, pageSize: SUMMARY_PAGE_SIZE }),
        ]);

        return { kbId, documents, ingestJobs };
      },
    })),
  });
}
