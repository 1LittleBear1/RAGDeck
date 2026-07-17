import type {
  IntegrationConnectionResult,
  IntegrationConnectionStatus,
  TestIntegrationConnectionInput,
} from '@/types/integration';

const INTEGRATION_RETRIEVE_PATH = '/api/v1/retrieve';

type JSONRecord = Record<string, unknown>;

function isRecord(value: unknown): value is JSONRecord {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function readString(record: JSONRecord, key: string): string {
  const value = record[key];
  return typeof value === 'string' ? value : '';
}

function readNestedRecord(record: JSONRecord, key: string): JSONRecord | undefined {
  const value = record[key];
  return isRecord(value) ? value : undefined;
}

function getResponseFacts(payload: unknown): { requestID: string; code: string; message: string } {
  if (!isRecord(payload)) {
    return { requestID: '', code: '', message: '' };
  }

  const data = readNestedRecord(payload, 'data');
  const requestID =
    readString(payload, 'request_id') || (data ? readString(data, 'request_id') : '');
  const rawCode = payload.error_code ?? data?.error_code ?? payload.code ?? payload.error;
  const code = typeof rawCode === 'string' || typeof rawCode === 'number' ? String(rawCode) : '';
  const message =
    readString(payload, 'message') ||
    readString(payload, 'error') ||
    (data ? readString(data, 'message') || readString(data, 'error_message') : '');

  return { requestID, code, message };
}

function classifyConnectionFailure(
  httpStatus: number,
  code: string,
  message: string
): IntegrationConnectionStatus {
  const fact = `${code} ${message}`.toLowerCase();

  if (fact.includes('revoked') || fact.includes('吊销')) {
    return 'revoked';
  }
  if (fact.includes('expired') || fact.includes('过期')) {
    return 'expired';
  }
  if (httpStatus === 401 || fact.includes('invalid_api_key') || fact.includes('invalid api key')) {
    return 'invalid';
  }
  if (httpStatus === 403 || fact.includes('forbidden') || fact.includes('permission')) {
    return 'forbidden';
  }
  if (httpStatus === 402 || httpStatus === 429 || fact.includes('quota') || fact.includes('配额')) {
    return 'quota';
  }
  if (httpStatus === 408 || httpStatus === 504 || fact.includes('timeout')) {
    return 'timeout';
  }
  return 'service_error';
}

function normalizeKBIDs(kbIds: number[]): number[] {
  return Array.from(new Set(kbIds.filter((id) => Number.isInteger(id) && id > 0)));
}

function buildResult(
  startedAt: number,
  accessibleKBIDs: number[],
  status: IntegrationConnectionStatus,
  requestID = '',
  errorCode = '',
  errorMessage = ''
): IntegrationConnectionResult {
  return {
    success: status === 'success',
    status,
    request_id: requestID,
    accessible_kb_ids: accessibleKBIDs,
    latency_ms: Math.max(0, Date.now() - startedAt),
    error_code: errorCode,
    error_message: errorMessage,
  };
}

export async function testIntegrationConnection({
  key,
  kbIds,
  query,
  signal,
}: TestIntegrationConnectionInput): Promise<IntegrationConnectionResult> {
  const startedAt = Date.now();
  const accessibleKBIDs = normalizeKBIDs(kbIds);
  const normalizedQuery = query.trim();
  const normalizedKey = key.trim();

  if (!normalizedKey || !normalizedQuery || accessibleKBIDs.length === 0) {
    return buildResult(
      startedAt,
      [],
      'invalid',
      '',
      'invalid_request',
      'API Key、查询内容和知识库不能为空'
    );
  }

  try {
    const response = await fetch(INTEGRATION_RETRIEVE_PATH, {
      method: 'POST',
      headers: {
        Authorization: `Bearer ${normalizedKey}`,
        'Content-Type': 'application/json',
      },
      body: JSON.stringify({ query: normalizedQuery, kb_ids: accessibleKBIDs }),
      signal,
    });
    const payload: unknown = await response.json().catch(() => null);
    const facts = getResponseFacts(payload);

    if (response.ok && facts.requestID) {
      return buildResult(startedAt, accessibleKBIDs, 'success', facts.requestID);
    }

    const status = classifyConnectionFailure(response.status, facts.code, facts.message);
    return buildResult(
      startedAt,
      [],
      status,
      facts.requestID,
      facts.code || status,
      facts.message || '连接测试失败'
    );
  } catch (error) {
    if (signal?.aborted || (error instanceof DOMException && error.name === 'AbortError')) {
      return buildResult(startedAt, [], 'timeout', '', 'timeout', '连接测试已中止');
    }

    return buildResult(startedAt, [], 'service_error', '', 'service_error', '连接测试服务不可用');
  }
}
