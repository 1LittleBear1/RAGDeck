import { beforeEach, describe, expect, it, vi } from 'vitest';
import apiClient from '@/services/api/client';
import {
  deleteAgentDiagnosisSnapshot,
  getAgentDiagnosisSnapshot,
  listAgentDiagnosisSnapshots,
  saveAgentDiagnosisSnapshot,
} from '@/services/agent-diagnostics/history';
import type { AgentDiagnosisDemoResult } from '@/types/agent-diagnostics';

vi.mock('@/services/api/client', () => ({
  default: { get: vi.fn(), post: vi.fn(), delete: vi.fn() },
}));

describe('Agent 诊断历史服务', () => {
  beforeEach(() => vi.clearAllMocks());

  it('保存完整诊断结果作为快照', async () => {
    const result = { kbId: 3, requestId: 'req-1', question: '测试问题', report: { reliability: 'reliable' } } as AgentDiagnosisDemoResult;
    vi.mocked(apiClient.post).mockResolvedValue({ id: 1 });
    await saveAgentDiagnosisSnapshot(result);
    expect(apiClient.post).toHaveBeenCalledWith('/v1/me/agent-diagnosis-snapshots', {
      kb_id: 3, request_id: 'req-1', question: '测试问题', reliability: 'reliable', snapshot: result,
    });
  });

  it('转换历史摘要并读取、删除指定快照', async () => {
    vi.mocked(apiClient.get).mockResolvedValueOnce({ items: [{ id: 1, kb_id: 3, request_id: 'req-1', question: '测试问题', reliability: 'warning', snapshot_version: 'agent-diagnosis-snapshot-v1', created_at: '2026-08-13T00:00:00Z' }] });
    await expect(listAgentDiagnosisSnapshots()).resolves.toEqual([{ id: 1, kbId: 3, requestId: 'req-1', question: '测试问题', reliability: 'warning', snapshotVersion: 'agent-diagnosis-snapshot-v1', createdAt: '2026-08-13T00:00:00Z' }]);

    const snapshot = { requestId: 'req-1' } as AgentDiagnosisDemoResult;
    vi.mocked(apiClient.get).mockResolvedValueOnce({ id: 1, snapshot_version: 'agent-diagnosis-snapshot-v1', created_at: '2026-08-13T00:00:00Z', snapshot });
    await expect(getAgentDiagnosisSnapshot(1)).resolves.toMatchObject({ id: 1, snapshot });
    await deleteAgentDiagnosisSnapshot(1);
    expect(apiClient.delete).toHaveBeenCalledWith('/v1/me/agent-diagnosis-snapshots/1');
  });
});
