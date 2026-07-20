'use client';

import { useMemo, useState } from 'react';
import { useRouter } from 'next/navigation';
import { CreateKnowledgeBaseModal } from '@/components/admin/create-knowledge-base-modal';
import { useKnowledgeBaseContext } from '@/components/admin/knowledge-base-provider';
import { useDocumentsQuery, useIngestJobsQuery } from '@/services/knowledge-bases';
import { canCreateKB } from '@/services/auth/permissions';
import { useAuth } from '@/services/auth/store';
import { useWorkspaceDashboardStatsQuery } from '@/services/workspace/queries';
import { useWorkspaceGuide } from '@/services/workspace/use-workspace-guide';
import {
  calculateNextWorkspaceAction,
  classifyActionableError,
} from '@/services/workspace/workspace.helpers';
import type { KBDocument, KBIngestJob } from '@/types/kb';
import type { ActionableError, PageStatus, WorkspaceNextAction } from '@/types/workspace';
import { HomePage } from './home-page';
import { WorkspaceGuide } from './workspace-guide';

const ACTIVE_JOB_STATUSES = new Set<KBIngestJob['status']>(['pending', 'processing', 'retrying']);
const FAILED_JOB_STATUSES = new Set<KBIngestJob['status']>(['failed', 'dead']);

function getPrimaryActionHref(
  action: WorkspaceNextAction,
  selectedKnowledgeBaseId?: number
): string | undefined {
  const knowledgeBaseHref = selectedKnowledgeBaseId
    ? `/knowledge-bases/${selectedKnowledgeBaseId}`
    : '/knowledge-bases';

  if (
    action === 'upload_document' ||
    action === 'resolve_failed_job' ||
    action === 'view_processing' ||
    action === 'continue_knowledge_base'
  ) {
    return knowledgeBaseHref;
  }
  if (action === 'start_question') {
    return selectedKnowledgeBaseId
      ? `/retrieval-lab?kb_id=${selectedKnowledgeBaseId}`
      : '/retrieval-lab';
  }
  if (action === 'connect_agent') {
    return '/integrations';
  }
  return action === 'create_knowledge_base' ? undefined : '/knowledge-bases';
}

export function WorkspaceHomeContainer() {
  const router = useRouter();
  const { user } = useAuth();
  const {
    bases,
    selectedBase,
    isLoading: basesLoading,
    error: basesError,
    isPermissionDenied,
    refreshBases,
    createBase,
  } = useKnowledgeBaseContext();
  const [createModalOpen, setCreateModalOpen] = useState(false);
  const [creating, setCreating] = useState(false);
  const guide = useWorkspaceGuide();
  const selectedKnowledgeBaseId = selectedBase?.id ?? 0;
  const statsQuery = useWorkspaceDashboardStatsQuery();
  const documentsQuery = useDocumentsQuery({
    kbId: selectedKnowledgeBaseId,
    page: 1,
    pageSize: 100,
  });
  const jobsQuery = useIngestJobsQuery({
    kbId: selectedKnowledgeBaseId || undefined,
    page: 1,
    pageSize: 100,
  });

  const documents = useMemo<KBDocument[]>(
    () => documentsQuery.data?.items ?? [],
    [documentsQuery.data?.items]
  );
  const jobs = useMemo<KBIngestJob[]>(() => jobsQuery.data?.items ?? [], [jobsQuery.data?.items]);
  const failedJobCount = selectedBase
    ? jobs.filter((job) => FAILED_JOB_STATUSES.has(job.status)).length
    : (statsQuery.data?.failed_job_count ?? 0);
  const activeJobCount = selectedBase
    ? jobs.filter((job) => ACTIVE_JOB_STATUSES.has(job.status)).length
    : (statsQuery.data?.processing_job_count ?? 0);
  const readyDocumentCount = documents.filter(
    (document) => document.status === 'completed' && document.chunk_count > 0
  ).length;
  const documentCount = selectedBase
    ? (documentsQuery.data?.total ?? documents.length)
    : (statsQuery.data?.document_count ?? 0);
  const progress = {
    knowledgeBaseCount: statsQuery.data?.kb_count ?? bases.length,
    documentCount,
    failedJobCount,
    activeJobCount,
    readyDocumentCount,
    chatAvailable: false,
    hasCompletedQuestion: false,
    hasAgentKey: false,
  };
  const nextAction = calculateNextWorkspaceAction(progress);
  const firstQueryError = statsQuery.error ?? documentsQuery.error ?? jobsQuery.error;
  const actionableError: ActionableError | undefined = basesError
    ? {
        category: isPermissionDenied ? 'forbidden' : 'unknown',
        title: isPermissionDenied ? '没有访问权限' : '知识库列表加载失败',
        message: basesError,
        actionLabel: isPermissionDenied ? '联系管理员' : '重新加载',
        retryable: !isPermissionDenied,
        ...(isPermissionDenied ? { status: 403 } : {}),
      }
    : firstQueryError
      ? classifyActionableError(firstQueryError)
      : undefined;
  const initialLoading =
    basesLoading ||
    statsQuery.isLoading ||
    Boolean(selectedBase && (documentsQuery.isLoading || jobsQuery.isLoading));
  const hasAvailableData =
    bases.length > 0 || Boolean(statsQuery.data || documentsQuery.data || jobsQuery.data);
  let status: PageStatus = 'initial';
  if (isPermissionDenied) {
    status = 'forbidden';
  } else if (initialLoading && !hasAvailableData) {
    status = 'loading';
  } else if (actionableError) {
    status = hasAvailableData ? 'partial' : 'error';
  } else if (bases.length === 0) {
    status = 'empty';
  }

  const retry = () => {
    void Promise.all([
      refreshBases(),
      statsQuery.refetch(),
      ...(selectedBase ? [documentsQuery.refetch(), jobsQuery.refetch()] : []),
    ]);
  };
  const canOpenCreateModal = nextAction === 'create_knowledge_base' && canCreateKB(user?.role);

  return (
    <>
      <div className="mx-auto mb-4 flex w-full max-w-7xl justify-end">
        <WorkspaceGuide
          open={guide.open}
          onComplete={guide.completeGuide}
          onDismiss={guide.dismissGuide}
          onOpen={guide.openGuide}
        />
      </div>
      <HomePage
        chatAvailable={false}
        error={actionableError}
        knowledgeBases={bases}
        nextAction={nextAction}
        onPrimaryAction={
          canOpenCreateModal
            ? () => {
                guide.dismissGuide();
                setCreateModalOpen(true);
              }
            : undefined
        }
        onRetry={retry}
        primaryActionHref={
          canOpenCreateModal ? undefined : getPrimaryActionHref(nextAction, selectedBase?.id)
        }
        progress={progress}
        status={status}
        tasks={jobs}
      />

      <CreateKnowledgeBaseModal
        loading={creating}
        open={createModalOpen}
        onCancel={() => setCreateModalOpen(false)}
        onSubmit={async (values) => {
          try {
            setCreating(true);
            const created = await createBase(values);
            setCreateModalOpen(false);
            router.push(`/knowledge-bases/${created.id}`);
          } finally {
            setCreating(false);
          }
        }}
      />
    </>
  );
}
