'use client';

import { useMemo, useState } from 'react';
import { useRouter } from 'next/navigation';
import { Modal } from 'antd';
import { CreateKnowledgeBaseModal } from '@/components/admin/create-knowledge-base-modal';
import { useKnowledgeBaseContext } from '@/components/admin/knowledge-base-provider';
import { canCreateKB, canDeleteKB } from '@/services/auth/permissions';
import { useAuth } from '@/services/auth/store';
import { useKnowledgeBaseSummaryQueries } from '@/services/knowledge-bases';
import {
  classifyActionableError,
  mapKnowledgeBaseAvailability,
} from '@/services/workspace/workspace.helpers';
import type { ActionableError, PageStatus } from '@/types/workspace';
import { KnowledgeBaseShareModal } from './kb-share-modal';
import { KnowledgeBaseListPage } from './knowledge-base-list-page';
import type { WorkspaceKnowledgeBaseItem } from './knowledge-base.helpers';

const ACTIVE_JOB_STATUSES = new Set(['pending', 'processing', 'retrying']);
const FAILED_JOB_STATUSES = new Set(['failed', 'dead']);

/** 「我的资料库」容器组件：聚合资料库状态摘要、创建、删除与分享弹窗。 */
export function KnowledgeBaseListContainer() {
  const router = useRouter();
  const { user } = useAuth();
  const {
    bases,
    isLoading: basesLoading,
    error: basesError,
    isPermissionDenied,
    refreshBases,
    createBase,
    deleteBase,
    setSelectedBaseId,
  } = useKnowledgeBaseContext();
  const summaryQueries = useKnowledgeBaseSummaryQueries(bases.map((base) => base.id));
  const [createModalOpen, setCreateModalOpen] = useState(false);
  const [creating, setCreating] = useState(false);
  const [deletingKnowledgeBaseId, setDeletingKnowledgeBaseId] = useState<number>();
  const [shareTarget, setShareTarget] = useState<{ id: number; name: string } | null>(null);

  const summariesByKnowledgeBaseId = useMemo(
    () =>
      new Map(
        summaryQueries.flatMap((query) =>
          query.data ? [[query.data.kbId, query.data] as const] : []
        )
      ),
    [summaryQueries]
  );
  const items = useMemo<WorkspaceKnowledgeBaseItem[]>(
    () =>
      bases.flatMap((knowledgeBase) => {
        const summary = summariesByKnowledgeBaseId.get(knowledgeBase.id);
        if (!summary) {
          return [];
        }

        const activeJobCount = summary.ingestJobs.items.filter((job) =>
          ACTIVE_JOB_STATUSES.has(job.status)
        ).length;
        const failedJobCount = summary.ingestJobs.items.filter((job) =>
          FAILED_JOB_STATUSES.has(job.status)
        ).length;

        return [
          {
            knowledgeBase,
            availability: mapKnowledgeBaseAvailability({
              documents: summary.documents.items.map((document) => ({
                status: document.status,
                chunkCount: document.chunk_count,
              })),
              jobStatuses: summary.ingestJobs.items.map((job) => job.status),
            }),
            documentCount: summary.documents.total,
            activeJobCount,
            failedJobCount,
          },
        ];
      }),
    [bases, summariesByKnowledgeBaseId]
  );
  const firstSummaryError = summaryQueries.find((query) => query.error)?.error;
  const actionableError: ActionableError | undefined = basesError
    ? {
        category: isPermissionDenied ? 'forbidden' : 'unknown',
        title: isPermissionDenied ? '没有访问权限' : '知识库列表加载失败',
        message: basesError,
        actionLabel: isPermissionDenied ? '联系管理员' : '重新加载',
        retryable: !isPermissionDenied,
        ...(isPermissionDenied ? { status: 403 } : {}),
      }
    : firstSummaryError
      ? classifyActionableError(firstSummaryError)
      : undefined;
  const hasPendingSummary = summaryQueries.some((query) => query.isLoading);
  let status: PageStatus = 'initial';
  if (isPermissionDenied) {
    status = 'forbidden';
  } else if (basesLoading || (hasPendingSummary && items.length === 0)) {
    status = 'loading';
  } else if (actionableError && items.length === 0) {
    status = 'error';
  } else if (actionableError || hasPendingSummary) {
    status = 'partial';
  } else if (bases.length === 0) {
    status = 'empty';
  }

  const retry = () => {
    void Promise.all([refreshBases(), ...summaryQueries.map((query) => query.refetch())]);
  };

  return (
    <>
      <KnowledgeBaseListPage
        canCreate={canCreateKB(user?.role)}
        canDelete={canDeleteKB(user?.role)}
        chatAvailable
        deletingKnowledgeBaseId={deletingKnowledgeBaseId}
        error={actionableError}
        items={items}
        onCreate={() => setCreateModalOpen(true)}
        onDelete={(knowledgeBaseId) => {
          const knowledgeBase = bases.find((base) => base.id === knowledgeBaseId);
          if (!knowledgeBase) {
            return;
          }

          Modal.confirm({
            title: '删除资料库',
            content: `确认删除“${knowledgeBase.name}”？资料库内的文档将不再参与后续检索与问答。`,
            okText: '确认删除',
            cancelText: '取消',
            okButtonProps: { danger: true },
            onOk: async () => {
              try {
                setDeletingKnowledgeBaseId(knowledgeBaseId);
                await deleteBase(knowledgeBaseId);
              } finally {
                setDeletingKnowledgeBaseId(undefined);
              }
            },
          });
        }}
        onOpen={setSelectedBaseId}
        onRetry={retry}
        onShare={(knowledgeBaseId) => {
          const knowledgeBase = bases.find((base) => base.id === knowledgeBaseId);
          if (knowledgeBase) {
            setShareTarget({ id: knowledgeBase.id, name: knowledgeBase.name });
          }
        }}
        status={status}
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

      {shareTarget ? (
        <KnowledgeBaseShareModal
          open
          kbId={shareTarget.id}
          kbName={shareTarget.name}
          onClose={() => setShareTarget(null)}
        />
      ) : null}
    </>
  );
}
