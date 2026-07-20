import { beforeEach, describe, expect, it, vi } from 'vitest';

import {
  createIntegrationAPIKey,
  listIntegrationAPIKeys,
  rotateIntegrationAPIKey,
  updateIntegrationAPIKey,
} from '@/services/integrations/keys';
import apiClient from '@/services/api/client';

vi.mock('@/services/api/client', () => ({
  default: {
    get: vi.fn(),
    post: vi.fn(),
    put: vi.fn(),
  },
}));

describe('integration keys service', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('列表 DTO 保留 permissions 和 kb_ids，且不要求完整 key', async () => {
    vi.mocked(apiClient.get).mockResolvedValue({
      items: [
        {
          id: 1,
          name: '客服 Agent',
          app_id: 'support-agent',
          key_prefix: 'rag_abcd',
          permissions: ['retrieve'],
          kb_ids: [1, 2],
          status: 'active',
          created_at: '2026-07-17T00:00:00Z',
        },
      ],
    });

    const items = await listIntegrationAPIKeys();

    expect(apiClient.get).toHaveBeenCalledWith('/v1/api-keys');
    expect(items[0]).toMatchObject({ permissions: ['retrieve'], kb_ids: [1, 2] });
    expect(items[0]).not.toHaveProperty('key');
  });

  it('创建和更新都提交 permissions 与 kb_ids', async () => {
    vi.mocked(apiClient.post).mockResolvedValue({ id: 1, key: 'rag_secret' });
    vi.mocked(apiClient.put).mockResolvedValue({ id: 1 });
    const createRequest = {
      name: '客服 Agent',
      app_id: 'support-agent',
      permissions: ['retrieve'],
      kb_ids: [1, 2],
    };
    const updateRequest = {
      name: '客服 Agent v2',
      permissions: ['retrieve', 'kb:read'],
      kb_ids: [2],
    };

    await createIntegrationAPIKey(createRequest);
    await updateIntegrationAPIKey(1, updateRequest);

    expect(apiClient.post).toHaveBeenCalledWith('/v1/api-keys', createRequest);
    expect(apiClient.put).toHaveBeenCalledWith('/v1/api-keys/1', updateRequest);
  });

  it('只有创建与轮换响应类型承接一次性完整 key', async () => {
    vi.mocked(apiClient.post)
      .mockResolvedValueOnce({ id: 1, key: 'rag_created' })
      .mockResolvedValueOnce({ id: 1, key: 'rag_rotated', key_prefix: 'rag_rota' });

    const created = await createIntegrationAPIKey({
      name: 'Agent',
      app_id: 'agent',
      permissions: ['retrieve'],
      kb_ids: [1],
    });
    const rotated = await rotateIntegrationAPIKey(1);

    expect(created.key).toBe('rag_created');
    expect(rotated.key).toBe('rag_rotated');
    expect(apiClient.post).toHaveBeenLastCalledWith('/v1/api-keys/1/rotate', {});
  });
});
