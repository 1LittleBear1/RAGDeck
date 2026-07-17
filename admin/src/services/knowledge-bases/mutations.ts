'use client';

import { useMutation, useQueryClient } from '@tanstack/react-query';
import { KB_ADMIN_API } from '@/config/api';
import apiClient from '@/services/api/client';
import type { KBIngestJob, KnowledgeBase } from '@/types/kb';
import { documentKeys, ingestJobKeys, knowledgeBaseKeys } from './keys';

export interface CreateKnowledgeBaseInput {
  name: string;
  description?: string;
}

export interface DeleteKnowledgeBaseInput {
  kbId: number;
  operationReason?: string;
}

export interface DeleteKnowledgeBaseResult {
  kb_id: number;
  deleted: boolean;
  vector_collection: string;
}

export interface UploadDocumentInput {
  kbId: number;
  file: File;
}

export interface UploadDocumentResult {
  document_id: number;
  job_id: number;
  status: string;
  reused?: boolean;
}

export interface DeleteDocumentInput {
  kbId: number;
  documentId: number;
  operationReason?: string;
}

export interface DeleteDocumentResult {
  document_id: number;
  deleted: boolean;
}

export interface IngestJobMutationInput {
  kbId: number;
  jobId: number;
  operationReason?: string;
}

export interface AcceptedIngestJobOperation {
  job_id: number;
  status: string;
  message: string;
}

export type IngestJobMutationResult = KBIngestJob | AcceptedIngestJobOperation;

function operationParams(operationReason?: string) {
  return operationReason ? { params: { operation_reason: operationReason } } : undefined;
}

export function createKnowledgeBase(input: CreateKnowledgeBaseInput): Promise<KnowledgeBase> {
  return apiClient.post<KnowledgeBase, KnowledgeBase, CreateKnowledgeBaseInput>(
    KB_ADMIN_API.CREATE_BASE,
    input
  );
}

export function deleteKnowledgeBase(
  input: DeleteKnowledgeBaseInput
): Promise<DeleteKnowledgeBaseResult> {
  return apiClient.delete<DeleteKnowledgeBaseResult, DeleteKnowledgeBaseResult, never>(
    KB_ADMIN_API.DELETE_BASE(input.kbId),
    operationParams(input.operationReason)
  );
}

export function uploadDocument(input: UploadDocumentInput): Promise<UploadDocumentResult> {
  const formData = new FormData();
  formData.append('kb_id', String(input.kbId));
  formData.append('file', input.file);

  return apiClient.post<UploadDocumentResult, UploadDocumentResult, FormData>(
    KB_ADMIN_API.UPLOAD_DOCUMENT,
    formData
  );
}

export function deleteDocument(input: DeleteDocumentInput): Promise<DeleteDocumentResult> {
  return apiClient.delete<DeleteDocumentResult, DeleteDocumentResult, never>(
    KB_ADMIN_API.DELETE_DOCUMENT(input.documentId),
    operationParams(input.operationReason)
  );
}

export function retryIngestJob(input: IngestJobMutationInput): Promise<IngestJobMutationResult> {
  return apiClient.post<IngestJobMutationResult, IngestJobMutationResult, undefined>(
    KB_ADMIN_API.RETRY_JOB(input.jobId),
    undefined,
    operationParams(input.operationReason)
  );
}

export function cancelIngestJob(input: IngestJobMutationInput): Promise<IngestJobMutationResult> {
  return apiClient.post<IngestJobMutationResult, IngestJobMutationResult, undefined>(
    KB_ADMIN_API.CANCEL_JOB(input.jobId),
    undefined,
    operationParams(input.operationReason)
  );
}

export function useCreateKnowledgeBaseMutation() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: createKnowledgeBase,
    onSuccess: () => queryClient.invalidateQueries({ queryKey: knowledgeBaseKeys.lists() }),
  });
}

export function useDeleteKnowledgeBaseMutation() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: deleteKnowledgeBase,
    onSuccess: (_result, input) => {
      queryClient.removeQueries({ queryKey: knowledgeBaseKeys.detail(input.kbId) });
      queryClient.removeQueries({ queryKey: documentKeys.byKnowledgeBase(input.kbId) });
      queryClient.removeQueries({ queryKey: ingestJobKeys.byKnowledgeBase(input.kbId) });
      return queryClient.invalidateQueries({ queryKey: knowledgeBaseKeys.lists() });
    },
  });
}

export function useUploadDocumentMutation() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: uploadDocument,
    onSuccess: (_result, input) =>
      Promise.all([
        queryClient.invalidateQueries({ queryKey: documentKeys.byKnowledgeBase(input.kbId) }),
        queryClient.invalidateQueries({ queryKey: ingestJobKeys.byKnowledgeBase(input.kbId) }),
      ]),
  });
}

export function useDeleteDocumentMutation() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: deleteDocument,
    onSuccess: (_result, input) =>
      Promise.all([
        queryClient.invalidateQueries({ queryKey: documentKeys.byKnowledgeBase(input.kbId) }),
        queryClient.invalidateQueries({ queryKey: ingestJobKeys.byKnowledgeBase(input.kbId) }),
      ]),
  });
}

function useIngestJobMutation(
  mutationFn: (input: IngestJobMutationInput) => Promise<IngestJobMutationResult>
) {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn,
    onSuccess: (_result, input) =>
      Promise.all([
        queryClient.invalidateQueries({ queryKey: ingestJobKeys.detail(input.jobId) }),
        queryClient.invalidateQueries({ queryKey: ingestJobKeys.byKnowledgeBase(input.kbId) }),
        queryClient.invalidateQueries({ queryKey: documentKeys.byKnowledgeBase(input.kbId) }),
      ]),
  });
}

export function useRetryIngestJobMutation() {
  return useIngestJobMutation(retryIngestJob);
}

export function useCancelIngestJobMutation() {
  return useIngestJobMutation(cancelIngestJob);
}
