import apiClient from '@/services/api/client';
import type { ModelBinding, ModelProviderConnection, UserModelItem } from '@/types/model-center';

const BASE = '/v1/me';

function readItems<T>(value: unknown): T[] {
  if (!value || typeof value !== 'object' || !('items' in value)) return [];
  return Array.isArray(value.items) ? (value.items as T[]) : [];
}

export async function listModelProviders(): Promise<ModelProviderConnection[]> {
  return readItems(await apiClient.get(`${BASE}/model-providers`));
}

export async function createModelProvider(payload: {
  name: string;
  provider: string;
  base_url: string;
  api_key: string;
}): Promise<ModelProviderConnection> {
  return (await apiClient.post(`${BASE}/model-providers`, payload)) as ModelProviderConnection;
}

export async function listUserModels(type?: string): Promise<UserModelItem[]> {
  return readItems(await apiClient.get(`${BASE}/models${type ? `?type=${type}` : ''}`));
}

export async function createUserModel(payload: {
  provider_id: number;
  type: string;
  display_name: string;
  model_id: string;
  parameters: Record<string, unknown>;
}): Promise<UserModelItem> {
  return (await apiClient.post(`${BASE}/models`, payload)) as UserModelItem;
}

export async function testUserModel(id: number): Promise<UserModelItem> {
  return (await apiClient.post(`${BASE}/models/${id}/test`, {})) as UserModelItem;
}

export async function updateUserModel(
  id: number,
  payload: {
    display_name: string;
    model_id: string;
    parameters: Record<string, unknown>;
  }
): Promise<UserModelItem> {
  return (await apiClient.put(`${BASE}/models/${id}`, payload)) as UserModelItem;
}

export async function deleteUserModel(id: number): Promise<void> {
  await apiClient.delete(`${BASE}/models/${id}`);
}

export async function listModelBindings(): Promise<ModelBinding[]> {
  return readItems(await apiClient.get(`${BASE}/model-bindings`));
}

export async function saveModelBinding(payload: {
  scene: ModelBinding['scene'];
  primary_model_id: number;
  fallback_model_id?: number | null;
  settings: Record<string, unknown>;
}): Promise<ModelBinding> {
  return (await apiClient.put(`${BASE}/model-bindings`, payload)) as ModelBinding;
}
