export type IntegrationAPIKeyStatus = 'active' | 'revoked' | 'expired' | string;

export interface IntegrationAPIKeyRecord {
  id: number;
  name: string;
  app_id: string;
  key_prefix: string;
  permissions: string[];
  kb_ids: number[];
  status: IntegrationAPIKeyStatus;
  last_used_at?: string;
  expires_at?: string;
  created_at: string;
  updated_at?: string;
}

export interface ListIntegrationAPIKeysResponse {
  items: IntegrationAPIKeyRecord[];
}

export interface CreateIntegrationAPIKeyRequest {
  name: string;
  app_id: string;
  permissions: string[];
  kb_ids: number[];
  expires_in?: number;
}

export interface UpdateIntegrationAPIKeyRequest {
  name?: string;
  permissions: string[];
  kb_ids: number[];
}

export interface CreateIntegrationAPIKeyResponse extends IntegrationAPIKeyRecord {
  key: string;
}

export interface RotateIntegrationAPIKeyResponse {
  id: number;
  key: string;
  key_prefix: string;
  created_at: string;
}

export type IntegrationConnectionStatus =
  | 'success'
  | 'invalid'
  | 'revoked'
  | 'expired'
  | 'forbidden'
  | 'quota'
  | 'timeout'
  | 'service_error';

export interface TestIntegrationConnectionInput {
  key: string;
  kbIds: number[];
  query: string;
  signal?: AbortSignal;
}

export interface IntegrationConnectionResult {
  success: boolean;
  status: IntegrationConnectionStatus;
  request_id: string;
  accessible_kb_ids: number[];
  latency_ms: number;
  error_code: string;
  error_message: string;
}

export interface IntegrationConfigInput {
  httpBaseURL: string;
  mcpURL: string;
  apiKey: string;
  kbIds: number[];
}

export interface IntegrationConfigTemplates {
  mcp: string;
  http: string;
  go: string;
  python: string;
}
