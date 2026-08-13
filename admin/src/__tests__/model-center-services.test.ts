import { beforeEach, describe, expect, it, vi } from 'vitest';
import apiClient from '@/services/api/client';
import {
  deleteUserModel,
  listUserModels,
  saveModelBinding,
  updateUserModel,
} from '@/services/model-center';

vi.mock('@/services/api/client', () => ({
  default: { get: vi.fn(), put: vi.fn(), post: vi.fn(), delete: vi.fn() },
}));

describe('模型中心服务', () => {
  beforeEach(() => vi.clearAllMocks());

  it('按类型读取当前用户模型', async () => {
    vi.mocked(apiClient.get).mockResolvedValue({ items: [{ id: 1, type: 'llm' }] });
    await expect(listUserModels('llm')).resolves.toEqual([{ id: 1, type: 'llm' }]);
    expect(apiClient.get).toHaveBeenCalledWith('/v1/me/models?type=llm');
  });

  it('支持修改和删除自己的模型', async () => {
    vi.mocked(apiClient.put).mockResolvedValueOnce({ id: 8 });
    await updateUserModel(8, { display_name: '新名称', model_id: 'new-model', parameters: {} });
    expect(apiClient.put).toHaveBeenCalledWith('/v1/me/models/8', {
      display_name: '新名称',
      model_id: 'new-model',
      parameters: {},
    });
    await deleteUserModel(8);
    expect(apiClient.delete).toHaveBeenCalledWith('/v1/me/models/8');
  });

  it('显式保存 Pi Agent 场景绑定', async () => {
    vi.mocked(apiClient.put).mockResolvedValue({ scene: 'pi_agent_diagnosis' });
    await saveModelBinding({ scene: 'pi_agent_diagnosis', primary_model_id: 3, settings: {} });
    expect(apiClient.put).toHaveBeenCalledWith('/v1/me/model-bindings', {
      scene: 'pi_agent_diagnosis',
      primary_model_id: 3,
      settings: {},
    });
  });
});
