import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { streamAnswer } from '@/services/knowledge/answer-stream';
import {
  clearStoredSession,
  getStoredSession,
  resetSessionCache,
  setStoredSession,
} from '@/services/auth/session';
import type { AnswerStreamEvent } from '@/types/chat';

const encoder = new TextEncoder();
const request = { conversation_id: 'conv-1', query: '什么是 GMP？', kb_ids: [1] };

function streamResponse(chunks: string[]): Response {
  return new Response(
    new ReadableStream<Uint8Array>({
      start(controller) {
        chunks.forEach((chunk) => controller.enqueue(encoder.encode(chunk)));
        controller.close();
      },
    }),
    { status: 200, headers: { 'Content-Type': 'text/event-stream; charset=utf-8' } }
  );
}

function jsonResponse(status: number, payload: unknown): Response {
  return new Response(JSON.stringify(payload), {
    status,
    statusText: status === 403 ? 'Forbidden' : 'Unauthorized',
    headers: { 'Content-Type': 'application/json' },
  });
}

function groundedStream(): string {
  return [
    'event: answer.started\ndata: {"request_id":"req-1","message_id":"msg-1"}\n\n',
    'event: answer.delta\ndata: {"request_id":"req-1","message_id":"msg-1","text":"GMP"}\n\n',
    'event: answer.citations\ndata: {"request_id":"req-1","message_id":"msg-1","citations":[{"kb_id":1,"document_id":2,"chunk_id":"chunk-1","chunk_index":0,"file_name":"go.md","content":"证据"}]}\n\n',
    'event: answer.completed\ndata: {"request_id":"req-1","message_id":"msg-1","answer_status":"grounded"}\n\n',
  ].join('');
}

describe('streamAnswer', () => {
  beforeEach(() => {
    resetSessionCache();
    window.localStorage.clear();
    setStoredSession({
      access_token: 'access-token',
      refresh_token: 'refresh-token',
      expires_in: 3600,
      user_id: 1,
      role: 'owner',
      tenant_id: 1,
    });
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    clearStoredSession();
    resetSessionCache();
  });

  it('解析 grounded 完整事件并携带当前 access token', async () => {
    const fetchMock = vi.fn().mockResolvedValue(streamResponse([groundedStream()]));
    vi.stubGlobal('fetch', fetchMock);
    const events: AnswerStreamEvent[] = [];

    await streamAnswer(request, { onEvent: (event) => events.push(event) });

    expect(events.map((event) => event.type)).toEqual([
      'answer.started',
      'answer.delta',
      'answer.citations',
      'answer.completed',
    ]);
    expect(events[1]).toMatchObject({ type: 'answer.delta', text: 'GMP' });
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/admin/kb/answers/stream',
      expect.objectContaining({
        method: 'POST',
        headers: expect.objectContaining({ Authorization: 'Bearer access-token' }),
      })
    );
  });

  it('接收服务端步骤、缓存账单并跳过注释心跳', async () => {
    const frame = (event: string, seq: number, fields: Record<string, unknown>) =>
      'event: ' +
      event +
      '\ndata: ' +
      JSON.stringify({ request_id: 'r', message_id: 'm', seq, ...fields }) +
      '\n\n';
    const usage = { prompt_tokens: 12, completion_tokens: 3, total_tokens: 15, cached_tokens: 5 };
    vi.stubGlobal(
      'fetch',
      vi
        .fn()
        .mockResolvedValue(
          streamResponse([
            frame('answer.started', 1, {}),
            ': ping\n\n',
            frame('meta', 2, { strategy_profile: 'standard', retrieval_mode: 'fast' }),
            frame('step', 3, { phase: 'route', summary: '已选择检索模式' }),
            frame('tool_start', 4, { action: 'search', summary: '开始检索' }),
            frame('tool_result', 5, { action: 'search', summary: '首轮完成', latency_ms: 8 }),
            frame('answer.citations', 6, { citations: [] }),
            frame('answer.completed', 7, { answer_status: 'grounded', usage }),
          ])
        )
    );
    const events: AnswerStreamEvent[] = [];
    await streamAnswer(request, { onEvent: (event) => events.push(event) });
    expect(events.map((event) => event.seq)).toEqual([1, 2, 3, 4, 5, 6, 7]);
    expect(events[1]).toMatchObject({ type: 'meta', retrieval_mode: 'fast' });
    expect(events[4]).toMatchObject({
      type: 'answer.step',
      tool_name: 'search',
      duration_ms: 8,
      status: 'completed',
    });
    expect(events[6]).toMatchObject({ usage });
  });

  it('支持跨网络 chunk、CRLF 与多行 data', async () => {
    const frames = [
      'event: answer.started\r\ndata: {"request_id":"req-1",\r\ndata: "message_id":"msg-1"}\r\n\r\n',
      'event: answer.citations\ndata: {"request_id":"req-1","message_id":"msg-1","citations":[]}\n\n',
      'event: answer.completed\ndata: {"request_id":"req-1","message_id":"msg-1","answer_status":"grounded"}\n\n',
    ].join('');
    vi.stubGlobal(
      'fetch',
      vi
        .fn()
        .mockResolvedValue(
          streamResponse([frames.slice(0, 19), frames.slice(19, 83), frames.slice(83)])
        )
    );
    const events: AnswerStreamEvent[] = [];

    await streamAnswer(request, { onEvent: (event) => events.push(event) });

    expect(events).toHaveLength(3);
    expect(events[0]).toMatchObject({ request_id: 'req-1', message_id: 'msg-1' });
  });

  it('解析 insufficient_evidence 且不要求正文或引用', async () => {
    vi.stubGlobal(
      'fetch',
      vi
        .fn()
        .mockResolvedValue(
          streamResponse([
            'event: answer.started\ndata: {"request_id":"req-i","message_id":"msg-i"}\n\n' +
              'event: answer.completed\ndata: {"request_id":"req-i","message_id":"msg-i","answer_status":"insufficient_evidence"}\n\n',
          ])
        )
    );
    const events: AnswerStreamEvent[] = [];

    await streamAnswer(request, { onEvent: (event) => events.push(event) });

    expect(events.map((event) => event.type)).toEqual(['answer.started', 'answer.completed']);
  });

  it('保留 mid-stream error，且不伪造 completed', async () => {
    vi.stubGlobal(
      'fetch',
      vi
        .fn()
        .mockResolvedValue(
          streamResponse([
            'event: answer.started\ndata: {"request_id":"req-e","message_id":"msg-e"}\n\n' +
              'event: answer.delta\ndata: {"request_id":"req-e","message_id":"msg-e","text":"半段"}\n\n' +
              'event: answer.error\ndata: {"request_id":"req-e","message_id":"msg-e","error_code":"generation_failed","message":"生成失败","retryable":false}\n\n',
          ])
        )
    );
    const events: AnswerStreamEvent[] = [];

    await streamAnswer(request, { onEvent: (event) => events.push(event) });

    expect(events.map((event) => event.type)).toEqual([
      'answer.started',
      'answer.delta',
      'answer.error',
    ]);
    expect(events[2]).toMatchObject({ error_code: 'generation_failed', retryable: false });
  });

  it('AbortSignal 中止读取并取消 reader，保留 AbortError', async () => {
    let canceled = false;
    const response = new Response(
      new ReadableStream<Uint8Array>({
        start(controller) {
          controller.enqueue(
            encoder.encode(
              'event: answer.started\ndata: {"request_id":"req-a","message_id":"msg-a"}\n\n'
            )
          );
        },
        cancel() {
          canceled = true;
        },
      }),
      { status: 200, headers: { 'Content-Type': 'text/event-stream' } }
    );
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(response));
    const controller = new AbortController();
    const promise = streamAnswer(request, {
      signal: controller.signal,
      onEvent: () => controller.abort(new DOMException('用户停止', 'AbortError')),
    });

    await expect(promise).rejects.toMatchObject({ name: 'AbortError' });
    expect(canceled).toBe(true);
  });

  it('401 时刷新 session 并只重试回答请求一次', async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(jsonResponse(401, { code: 401, message: 'expired' }))
      .mockResolvedValueOnce(
        jsonResponse(200, {
          code: 200,
          data: {
            access_token: 'new-access',
            refresh_token: 'new-refresh',
            expires_in: 7200,
            user_id: 1,
            role: 'owner',
            tenant_id: 1,
          },
        })
      )
      .mockResolvedValueOnce(streamResponse([groundedStream()]));
    vi.stubGlobal('fetch', fetchMock);

    await streamAnswer(request, { onEvent: () => undefined });

    expect(fetchMock).toHaveBeenCalledTimes(3);
    expect(fetchMock.mock.calls[1][0]).toBe('/api/v1/auth/refresh');
    expect(fetchMock.mock.calls[2][1]).toEqual(
      expect.objectContaining({
        headers: expect.objectContaining({ Authorization: 'Bearer new-access' }),
      })
    );
    expect(getStoredSession()?.access_token).toBe('new-access');
  });

  it('403 JSON 映射为 forbidden 且保留 request_id', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        jsonResponse(403, {
          code: 403,
          message: '没有读取权限',
          data: { error_code: 'forbidden', request_id: 'req-forbidden' },
        })
      )
    );

    await expect(streamAnswer(request, { onEvent: () => undefined })).rejects.toMatchObject({
      code: 'forbidden',
      status: 403,
      requestId: 'req-forbidden',
      retryable: false,
    });
  });

  it('解析 timeout 终止事件并要求 retryable 布尔值', async () => {
    vi.stubGlobal(
      'fetch',
      vi
        .fn()
        .mockResolvedValue(
          streamResponse([
            'event: answer.started\ndata: {"request_id":"req-t","message_id":"msg-t"}\n\n' +
              'event: answer.error\ndata: {"request_id":"req-t","message_id":"msg-t","error_code":"timeout","message":"回答超时","retryable":true}\n\n',
          ])
        )
    );
    const events: AnswerStreamEvent[] = [];

    await streamAnswer(request, { onEvent: (event) => events.push(event) });

    expect(events[1]).toMatchObject({
      type: 'answer.error',
      error_code: 'timeout',
      retryable: true,
    });
  });

  it.each([
    {
      name: '坏 JSON 帧',
      body: 'event: answer.started\ndata: {bad json}\n\n',
    },
    {
      name: 'EOF 缺少终止事件',
      body: 'event: answer.started\ndata: {"request_id":"req-1","message_id":"msg-1"}\n\n',
    },
    {
      name: '终止后继续发送事件',
      body:
        'event: answer.started\ndata: {"request_id":"req-1","message_id":"msg-1"}\n\n' +
        'event: answer.completed\ndata: {"request_id":"req-1","message_id":"msg-1","answer_status":"insufficient_evidence"}\n\n' +
        'event: answer.delta\ndata: {"request_id":"req-1","message_id":"msg-1","text":"非法"}\n\n',
    },
    {
      name: '首个事件不是 started',
      body: 'event: answer.delta\ndata: {"request_id":"req-1","message_id":"msg-1","text":"非法"}\n\n',
    },
    {
      name: '全流标识漂移',
      body:
        'event: answer.started\ndata: {"request_id":"req-1","message_id":"msg-1"}\n\n' +
        'event: answer.error\ndata: {"request_id":"req-2","message_id":"msg-1","error_code":"timeout","message":"超时","retryable":true}\n\n',
    },
    {
      name: 'grounded 缺少 citations',
      body:
        'event: answer.started\ndata: {"request_id":"req-1","message_id":"msg-1"}\n\n' +
        'event: answer.completed\ndata: {"request_id":"req-1","message_id":"msg-1","answer_status":"grounded"}\n\n',
    },
    {
      name: 'insufficient 夹带 delta',
      body:
        'event: answer.started\ndata: {"request_id":"req-1","message_id":"msg-1"}\n\n' +
        'event: answer.delta\ndata: {"request_id":"req-1","message_id":"msg-1","text":"非法"}\n\n' +
        'event: answer.completed\ndata: {"request_id":"req-1","message_id":"msg-1","answer_status":"insufficient_evidence"}\n\n',
    },
    {
      name: 'answer.error 缺少 retryable',
      body:
        'event: answer.started\ndata: {"request_id":"req-1","message_id":"msg-1"}\n\n' +
        'event: answer.error\ndata: {"request_id":"req-1","message_id":"msg-1","error_code":"timeout","message":"超时"}\n\n',
    },
  ])('$name 映射为 invalid_response', async ({ body }) => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(streamResponse([body])));

    await expect(streamAnswer(request, { onEvent: () => undefined })).rejects.toMatchObject({
      code: 'invalid_response',
    });
  });
});
