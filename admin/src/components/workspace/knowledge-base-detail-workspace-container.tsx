'use client';

import { useEffect, useMemo, useState } from 'react';
import { useRouter } from 'next/navigation';
import { Modal, message } from 'antd';
import { useKnowledgeBaseContext } from '@/components/admin/knowledge-base-provider';
import { PageState } from '@/components/ui/page-state';
import {
  useCancelIngestJobMutation,
  useDeleteDocumentMutation,
  useDocumentsQuery,
  useIngestJobsQuery,
  useRetryIngestJobMutation,
  useUploadDocumentMutation,
  type UploadDocumentResult,
} from '@/services/knowledge-bases';
import {
  importDocumentByUrl,
  isContractPendingError,
} from '@/services/knowledge-bases/extended-contracts';
import { classifyActionableError } from '@/services/workspace/workspace.helpers';
import type { KBDocument, KBIngestJob } from '@/types/kb';
import type { ActionableError, PageStatus } from '@/types/workspace';
import { DocumentInspectorDrawer } from './document-inspector-drawer';
import { KnowledgeBaseShareModal } from './kb-share-modal';
import { KnowledgeBaseDetailWorkspacePage } from './knowledge-base-detail-workspace-page';
import { UploadDocumentWizard } from './upload-document-wizard';

/** 资料库详情容器：管理文档/任务查询、文件上传、网页 URL 导入、文档透视抽屉与只读分享弹窗。 */
export function KnowledgeBaseDetailWorkspaceContainer({ kbId }: { kbId: number }) {
  const router = useRouter();
  const {
    bases,
    isLoading: basesLoading,
    error: basesError,
    isPermissionDenied,
    refreshBases,
    setSelectedBaseId,
  } = useKnowledgeBaseContext();
  const documentsQuery = useDocumentsQuery({ kbId, page: 1, pageSize: 100 });
  const jobsQuery = useIngestJobsQuery({ kbId, page: 1, pageSize: 100 });
  const deleteDocumentMutation = useDeleteDocumentMutation();
  const retryJobMutation = useRetryIngestJobMutation();
  const cancelJobMutation = useCancelIngestJobMutation();
  const uploadDocumentMutation = useUploadDocumentMutation();
  const [uploadOpen, setUploadOpen] = useState(false);
  const [uploadResult, setUploadResult] = useState<UploadDocumentResult>();
  const [uploadError, setUploadError] = useState<unknown>();
  const [importingUrl, setImportingUrl] = useState(false);
  const [shareOpen, setShareOpen] = useState(false);
  const [inspectingDoc, setInspectingDoc] = useState<KBDocument | null>(null);

  const knowledgeBase = bases.find((base) => base.id === kbId);
  const documents = useMemo<KBDocument[]>(
    () => documentsQuery.data?.items ?? [],
    [documentsQuery.data?.items]
  );
  const jobs = useMemo<KBIngestJob[]>(() => jobsQuery.data?.items ?? [], [jobsQuery.data?.items]);

  useEffect(() => {
    if (knowledgeBase) {
      setSelectedBaseId(knowledgeBase.id);
    }
  }, [knowledgeBase, setSelectedBaseId]);

  const firstQueryError = documentsQuery.error ?? jobsQuery.error;
  const actionableError: ActionableError | undefined = basesError
    ? {
        category: isPermissionDenied ? 'forbidden' : 'unknown',
        title: isPermissionDenied ? '没有访问权限' : '知识库加载失败',
        message: basesError,
        actionLabel: isPermissionDenied ? '联系管理员' : '重新加载',
        retryable: !isPermissionDenied,
        ...(isPermissionDenied ? { status: 403 } : {}),
      }
    : firstQueryError
      ? classifyActionableError(firstQueryError)
      : undefined;
  const isLoading = basesLoading || documentsQuery.isLoading || jobsQuery.isLoading;
  let status: PageStatus = 'initial';
  if (isPermissionDenied) {
    status = 'forbidden';
  } else if (isLoading && !knowledgeBase) {
    status = 'loading';
  } else if (actionableError && (documents.length > 0 || jobs.length > 0)) {
    status = 'partial';
  } else if (actionableError) {
    status = 'error';
  } else if (isLoading) {
    status = 'loading';
  } else if (documents.length === 0 && jobs.length === 0) {
    status = 'empty';
  }

  const retry = () => {
    void Promise.all([refreshBases(), documentsQuery.refetch(), jobsQuery.refetch()]);
  };

  if (!knowledgeBase) {
    const knowledgeBaseNotFound = !isLoading && !actionableError;
    const notFoundError: ActionableError | undefined = knowledgeBaseNotFound
      ? {
          category: 'not_found',
          title: '知识库不存在',
          message: '该知识库可能已被删除，或当前账号无权访问。',
          actionLabel: '返回知识库列表',
          retryable: false,
          status: 404,
        }
      : actionableError;

    return (
      <PageState
        error={notFoundError}
        onErrorAction={knowledgeBaseNotFound ? () => router.push('/knowledge-bases') : retry}
        status={isLoading ? 'loading' : isPermissionDenied ? 'forbidden' : 'error'}
      />
    );
  }

  const showMutationError = (error: unknown) => {
    message.error(classifyActionableError(error).message);
  };

  const submitUpload = async (file: File) => {
    try {
      setUploadError(undefined);
      setUploadResult(undefined);
      const result = await uploadDocumentMutation.mutateAsync({ kbId, file });
      setUploadResult(result);
      message.success('文件已提交处理');
    } catch (error) {
      setUploadError(error);
    }
  };

  const handleImportUrl = async (payload: { url: string; title?: string }): Promise<boolean> => {
    setImportingUrl(true);
    try {
      await importDocumentByUrl({ kbId, ...payload });
      message.success('网页链接已提交抓取与整理');
      retry();
      return true;
    } catch (error) {
      if (isContractPendingError(error)) {
        message.info(
          '后端网页链接导入接口尚未开启（POST /api/admin/kb/:kb_id/docs/import-url），待后端补齐后即可自动抓取入库。'
        );
      } else {
        showMutationError(error);
      }
      return false;
    } finally {
      setImportingUrl(false);
    }
  };

  return (
    <>
      <KnowledgeBaseDetailWorkspacePage
        documents={documents}
        error={actionableError}
        importingUrl={importingUrl}
        jobs={jobs}
        knowledgeBase={knowledgeBase}
        quickUploading={uploadDocumentMutation.isPending}
        onCancelJob={(job) => {
          Modal.confirm({
            title: '取消入库任务',
            content: '确认取消当前任务？已完成的处理结果不会被伪装为回滚。',
            okText: '确认取消',
            cancelText: '返回',
            okButtonProps: { danger: true },
            onOk: async () => {
              try {
                await cancelJobMutation.mutateAsync({ kbId, jobId: job.id });
                message.success('任务已取消');
              } catch (error) {
                showMutationError(error);
                throw error;
              }
            },
          });
        }}
        onDeleteDocument={(document) => {
          Modal.confirm({
            title: '删除文档',
            content: `确认删除“${document.file_name}”？删除后该资料不再参与后续检索与问答。`,
            okText: '确认删除',
            cancelText: '取消',
            okButtonProps: { danger: true },
            onOk: async () => {
              try {
                await deleteDocumentMutation.mutateAsync({
                  kbId,
                  documentId: document.id,
                });
                message.success('文档已删除');
              } catch (error) {
                showMutationError(error);
                throw error;
              }
            },
          });
        }}
        onImportUrl={handleImportUrl}
        onInspectDocument={(document) => setInspectingDoc(document)}
        onOpenShare={() => setShareOpen(true)}
        onQuickUploadFile={(file) => void submitUpload(file)}
        onRetry={retry}
        onRetryJob={(job) => {
          Modal.confirm({
            title: '重试入库任务',
            content: '系统将基于当前资料重新执行入库处理，是否继续？',
            okText: '确认重试',
            cancelText: '取消',
            onOk: async () => {
              try {
                await retryJobMutation.mutateAsync({ kbId, jobId: job.id });
                message.success('任务已进入重试队列');
              } catch (error) {
                showMutationError(error);
                throw error;
              }
            },
          });
        }}
        onUpload={() => {
          setUploadError(undefined);
          setUploadResult(undefined);
          setUploadOpen(true);
        }}
        status={status}
      />

      <UploadDocumentWizard
        error={uploadError}
        loading={uploadDocumentMutation.isPending}
        open={uploadOpen}
        result={uploadResult}
        onClose={() => {
          setUploadOpen(false);
          setUploadError(undefined);
          setUploadResult(undefined);
        }}
        onRetry={(file) => void submitUpload(file)}
        onSubmit={(file) => void submitUpload(file)}
      />

      <DocumentInspectorDrawer
        document={inspectingDoc}
        open={Boolean(inspectingDoc)}
        onClose={() => setInspectingDoc(null)}
      />

      <KnowledgeBaseShareModal
        kbId={knowledgeBase.id}
        kbName={knowledgeBase.name}
        open={shareOpen}
        onClose={() => setShareOpen(false)}
      />
    </>
  );
}
