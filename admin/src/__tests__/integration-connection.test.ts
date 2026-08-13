import { beforeEach, describe, expect, it, vi } from 'vitest';

import { testIntegrationConnection } from '@/services/integrations/connection';

function jsonResponse(payload: unknown, status = 200): Response {
  return new Response(JSON.stringify(payload), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

describe('testIntegrationConnection', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  it('通过 Authorization Header 临时使用 key，并解析 envelope request_id', async () => {
    const key = 'rag_secret_value';
    const storageSpy = vi.spyOn(Storage.prototype, 'setItem');
    const fetchMock = vi
      .spyOn(globalThis, 'fetch')
      .mockResolvedValue(
        jsonResponse({ code: 200, message: 'Success', data: { request_id: 'req-1', items: [] } })
      );

    const result = await testIntegrationConnection({
      key,
      kbIds: [2, 2, 1],
      query: '  连接测试  ',
    });

    expect(result).toMatchObject({
      success: true,
      status: 'success',
      request_id: 'req-1',
      accessible_kb_ids: [2, 1],
    });
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v1/retrieve',
      expect.objectContaining({
        method: 'POST',
        headers: {
          Authorization: `Bearer ${key}`,
          'Content-Type': 'application/json',
        },
        body: JSON.stringify({ query: '连接测试', kb_ids: [2, 1] }),
      })
    );
    expect(fetchMock.mock.calls[0][0]).not.toContain(key);
    expect(storageSpy).not.toHaveBeenCalled();
  });

  it.each([
    [401, 'invalid_api_key', 'invalid'],
    [401, 'api_key_revoked', 'revoked'],
    [401, 'api_key_expired', 'expired'],
    [403, 'forbidden', 'forbidden'],
    [429, 'quota_exceeded', 'quota'],
    [504, 'timeout', 'timeout'],
    [503, 'service_unavailable', 'service_error'],
  ] as const)('将 HTTP %s / %s 分类为 %s', async (httpStatus, code, expectedStatus) => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      jsonResponse({ code: httpStatus, message: code, data: { error_code: code } }, httpStatus)
    );

    const result = await testIntegrationConnection({
      key: 'rag_secret',
      kbIds: [1],
      query: '连接测试',
    });

    expect(result.status).toBe(expectedStatus);
    expect(result.success).toBe(false);
    expect(result.accessible_kb_ids).toEqual([]);
  });

  it('传递 AbortSignal，并把中止分类为 timeout', async () => {
    const controller = new AbortController();
    const fetchMock = vi.spyOn(globalThis, 'fetch').mockImplementation((_url, init) => {
      controller.abort();
      return Promise.reject(new DOMException('aborted', 'AbortError'));
    });

    const result = await testIntegrationConnection({
      key: 'rag_secret',
      kbIds: [1],
      query: '连接测试',
      signal: controller.signal,
    });

    expect(fetchMock.mock.calls[0][1]?.signal).toBe(controller.signal);
    expect(result).toMatchObject({ status: 'timeout', error_code: 'timeout' });
  });
});
