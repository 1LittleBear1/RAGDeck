'use client';

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import apiClient from '@/services/api/client';
import type { AgentDiagnosisDemoResult, AgentDiagnosisSnapshotDetail, AgentDiagnosisSnapshotSummary } from '@/types/agent-diagnostics';

const SNAPSHOT_ENDPOINT = '/v1/me/agent-diagnosis-snapshots';
const snapshotQueryKey = ['agent-diagnosis-snapshots'] as const;

interface SnapshotSummaryWire {
  id: number; kb_id: number; request_id: string; question: string;
  reliability: AgentDiagnosisSnapshotSummary['reliability'];
  snapshot_version: AgentDiagnosisSnapshotSummary['snapshotVersion']; created_at: string;
}

function toSummary(item: SnapshotSummaryWire): AgentDiagnosisSnapshotSummary {
  return { id: item.id, kbId: item.kb_id, requestId: item.request_id, question: item.question, reliability: item.reliability, snapshotVersion: item.snapshot_version, createdAt: item.created_at };
}

export async function saveAgentDiagnosisSnapshot(result: AgentDiagnosisDemoResult) {
  return apiClient.post(SNAPSHOT_ENDPOINT, { kb_id: result.kbId, request_id: result.requestId, question: result.question, reliability: result.report.reliability, snapshot: result });
}

export async function listAgentDiagnosisSnapshots(): Promise<AgentDiagnosisSnapshotSummary[]> {
  const response = (await apiClient.get(SNAPSHOT_ENDPOINT)) as unknown as { items: SnapshotSummaryWire[] };
  return response.items.map(toSummary);
}

export async function getAgentDiagnosisSnapshot(id: number): Promise<AgentDiagnosisSnapshotDetail> {
  const response = (await apiClient.get(`${SNAPSHOT_ENDPOINT}/${id}`)) as unknown as { id: number; snapshot_version: AgentDiagnosisSnapshotDetail['snapshotVersion']; created_at: string; snapshot: AgentDiagnosisDemoResult };
  return { id: response.id, snapshotVersion: response.snapshot_version, createdAt: response.created_at, snapshot: response.snapshot };
}

export async function deleteAgentDiagnosisSnapshot(id: number) { return apiClient.delete(`${SNAPSHOT_ENDPOINT}/${id}`); }

export function useAgentDiagnosisSnapshots() { return useQuery({ queryKey: snapshotQueryKey, queryFn: listAgentDiagnosisSnapshots }); }

export function useSaveAgentDiagnosisSnapshot() {
  const queryClient = useQueryClient();
  return useMutation({ mutationFn: saveAgentDiagnosisSnapshot, onSuccess: () => queryClient.invalidateQueries({ queryKey: snapshotQueryKey }) });
}

export function useDeleteAgentDiagnosisSnapshot() {
  const queryClient = useQueryClient();
  return useMutation({ mutationFn: deleteAgentDiagnosisSnapshot, onSuccess: () => queryClient.invalidateQueries({ queryKey: snapshotQueryKey }) });
}
