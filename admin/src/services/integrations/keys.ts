import apiClient from '@/services/api/client';
import type {
  CreateIntegrationAPIKeyRequest,
  CreateIntegrationAPIKeyResponse,
  IntegrationAPIKeyRecord,
  ListIntegrationAPIKeysResponse,
  RotateIntegrationAPIKeyResponse,
  UpdateIntegrationAPIKeyRequest,
} from '@/types/integration';

const API_KEY_PATH = '/v1/api-keys';

export async function listIntegrationAPIKeys(): Promise<IntegrationAPIKeyRecord[]> {
  const response = (await apiClient.get(API_KEY_PATH)) as ListIntegrationAPIKeysResponse;
  return response.items ?? [];
}

export async function createIntegrationAPIKey(
  request: CreateIntegrationAPIKeyRequest
): Promise<CreateIntegrationAPIKeyResponse> {
  return (await apiClient.post(API_KEY_PATH, request)) as CreateIntegrationAPIKeyResponse;
}

export async function updateIntegrationAPIKey(
  id: number,
  request: UpdateIntegrationAPIKeyRequest
): Promise<IntegrationAPIKeyRecord> {
  return (await apiClient.put(`${API_KEY_PATH}/${id}`, request)) as IntegrationAPIKeyRecord;
}

export async function rotateIntegrationAPIKey(
  id: number
): Promise<RotateIntegrationAPIKeyResponse> {
  return (await apiClient.post(
    `${API_KEY_PATH}/${id}/rotate`,
    {}
  )) as RotateIntegrationAPIKeyResponse;
}
