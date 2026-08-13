import { describe, expect, it, vi } from 'vitest';
import { proxyAgentDiagnosis } from '@/services/agent-diagnostics/server';

describe('Agent 检索诊断服务端代理', () => {
  const payload = { question: '测试问题', kbId: 9, topK: 3 };

  it('拒绝没有 RAGDeck 登录态的请求', async () => {
    const fetchImpl = vi.fn();
    const result = await proxyAgentDiagnosis(null, payload, { fetchImpl });

    expect(result.status).toBe(401);
    expect(fetchImpl).not.toHaveBeenCalled();
  });

  it('校验登录态后调用本机 Pi，且不向 Pi 转发浏览器凭据', async () => {
    const fetchImpl = vi
      .fn<typeof fetch>()
      .mockResolvedValueOnce(new Response(JSON.stringify({ data: { token: 'internal-token' } }), { status: 200 }))
      .mockResolvedValueOnce(
        new Response(JSON.stringify({ data: { mode: 'real', requestId: 'req-1' } }), {
          status: 200,
        })
      );

    const result = await proxyAgentDiagnosis('Bearer jwt-token', payload, {
      fetchImpl,
      ragDeckUrl: 'http://ragdeck.local',
      piDemoUrl: 'http://127.0.0.1:8765',
    });

    expect(result.status).toBe(200);
    expect(fetchImpl).toHaveBeenNthCalledWith(
      1,
      'http://ragdeck.local/v1/auth/agent-token',
      expect.objectContaining({
        method: 'POST',
        headers: { Authorization: 'Bearer jwt-token', 'Content-Type': 'application/json' },
        body: JSON.stringify({ kb_ids: [9] }),
      })
    );
    const piInit = fetchImpl.mock.calls[1][1] as RequestInit;
    expect(piInit.headers).toEqual({
      'Content-Type': 'application/json',
      Authorization: 'Bearer internal-token',
    });
    expect(JSON.stringify(piInit)).not.toContain('RAGDECK_API_KEY');
  });

  it('Pi 服务不可用时返回清晰的 503', async () => {
    const fetchImpl = vi
      .fn<typeof fetch>()
      .mockResolvedValueOnce(new Response(JSON.stringify({ data: { token: 'internal-token' } }), { status: 200 }))
      .mockRejectedValueOnce(new Error('connect failed'));

    const result = await proxyAgentDiagnosis('Bearer jwt-token', payload, { fetchImpl });

    expect(result).toEqual({
      status: 503,
      body: { error: 'PI_UNAVAILABLE', message: 'Pi Agent 本地演示服务不可用' },
    });
  });

  it('Pi 超时时返回 504，且不会无限重试', async () => {
    const fetchImpl = vi
      .fn<typeof fetch>()
      .mockResolvedValueOnce(new Response(JSON.stringify({ data: { token: 'internal-token' } }), { status: 200 }))
      .mockImplementationOnce((_input, init) => {
        return new Promise<Response>((_resolve, reject) => {
          init?.signal?.addEventListener('abort', () => reject(new Error('aborted')), {
            once: true,
          });
        });
      });

    const result = await proxyAgentDiagnosis('Bearer jwt-token', payload, {
      fetchImpl,
      timeoutMs: 1,
    });

    expect(result.status).toBe(504);
    expect(fetchImpl).toHaveBeenCalledTimes(2);
  });
});
