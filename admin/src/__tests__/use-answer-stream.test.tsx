import { act, renderHook, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { AnswerStreamError, streamAnswer } from '@/services/knowledge/answer-stream';
import { useAnswerStream } from '@/services/knowledge/use-answer-stream';
import type { AnswerRequest, AnswerStreamEvent, Citation } from '@/types/chat';

vi.mock('@/services/knowledge/answer-stream', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/services/knowledge/answer-stream')>();
  return {
    ...actual,
    streamAnswer: vi.fn(),
  };
});

const request: AnswerRequest = {
  conversation_id: 'conversation-1',
  query: ' Go 的 GMP 是什么？ ',
  kb_ids: [1],
};

const citation: Citation = {
  kb_id: 1,
  document_id: 2,
  chunk_id: 'chunk-3',
  chunk_index: 0,
  file_name: 'golang.md',
  content: 'GMP 是 Go 调度器的核心模型。',
};

const started: AnswerStreamEvent = {
  type: 'answer.started',
  request_id: 'request-1',
  message_id: 'message-1',
  conversation_id: 'conversation-1',
};

const delta = (text: string): AnswerStreamEvent => ({
  type: 'answer.delta',
  request_id: 'request-1',
  message_id: 'message-1',
  text,
});

const citations: AnswerStreamEvent = {
  type: 'answer.citations',
  request_id: 'request-1',
  message_id: 'message-1',
  citations: [citation],
};

function completed(answerStatus: 'grounded' | 'insufficient_evidence'): AnswerStreamEvent {
  return {
    type: 'answer.completed',
    request_id: 'request-1',
    message_id: 'message-1',
    answer_status: answerStatus,
  };
}

const mockedStreamAnswer = vi.mocked(streamAnswer);

describe('useAnswerStream', () => {
  beforeEach(() => {
    mockedStreamAnswer.mockReset();
  });

  it('按 submitting、streaming、grounded 顺序完成回答并保存引用', async () => {
    let releaseRequest: (() => void) | undefined;
    mockedStreamAnswer.mockImplementation(async (_input, options) => {
      await new Promise<void>((resolve) => {
        releaseRequest = resolve;
      });
      options.onEvent(started);
      options.onEvent(delta('GMP '));
      options.onEvent(delta('调度模型'));
      options.onEvent(citations);
      options.onEvent(completed('grounded'));
    });

    const { result } = renderHook(() => useAnswerStream());
    let sendPromise: Promise<boolean> | undefined;
    act(() => {
      sendPromise = result.current.send(request);
    });

    expect(result.current.state).toBe('submitting');
    expect(result.current.messages).toHaveLength(1);
    expect(result.current.messages[0]?.content).toBe('Go 的 GMP 是什么？');

    await act(async () => {
      releaseRequest?.();
      await sendPromise;
    });

    expect(result.current.state).toBe('grounded');
    expect(result.current.currentRequestID).toBe('request-1');
    expect(result.current.citations).toEqual([citation]);
    expect(result.current.messages).toHaveLength(2);
    expect(result.current.messages[1]).toMatchObject({
      id: 'message-1',
      role: 'assistant',
      content: 'GMP 调度模型',
      status: 'grounded',
      citations: [citation],
    });
  });

  it('证据不足时清除未完成助手正文并保留服务端证据', async () => {
    mockedStreamAnswer.mockImplementation(async (_input, options) => {
      options.onEvent(started);
      options.onEvent(delta('不应保留的半截回答'));
      options.onEvent(citations);
      options.onEvent(completed('insufficient_evidence'));
    });

    const { result } = renderHook(() => useAnswerStream());
    await act(async () => {
      await result.current.send(request);
    });

    expect(result.current.state).toBe('insufficient_evidence');
    expect(result.current.messages).toHaveLength(1);
    expect(result.current.messages[0]?.role).toBe('user');
    expect(result.current.citations).toEqual([citation]);
    expect(result.current.error).toBeNull();
  });

  it('answer.error 不进入助手消息，并清除半截正文和引用', async () => {
    mockedStreamAnswer.mockImplementation(async (_input, options) => {
      options.onEvent(started);
      options.onEvent(delta('半截回答'));
      options.onEvent(citations);
      options.onEvent({
        type: 'answer.error',
        request_id: 'request-1',
        message_id: 'message-1',
        error_code: 'generation_failed',
        message: '模型暂不可用',
        retryable: true,
      });
    });

    const { result } = renderHook(() => useAnswerStream());
    let succeeded = true;
    await act(async () => {
      succeeded = await result.current.send(request);
    });

    expect(succeeded).toBe(false);
    expect(result.current.state).toBe('failed');
    expect(result.current.messages.map((message) => message.role)).toEqual(['user']);
    expect(result.current.citations).toEqual([]);
    expect(result.current.error).toMatchObject({
      code: 'generation_failed',
      message: '模型暂不可用',
      retryable: true,
    });
  });

  it('传输异常和缺少 completed 事件都进入 failed 并清理助手消息', async () => {
    mockedStreamAnswer
      .mockImplementationOnce(async (_input, options) => {
        options.onEvent(started);
        options.onEvent(delta('半截回答'));
        throw new AnswerStreamError('请求超时', 'timeout', undefined, true);
      })
      .mockImplementationOnce(async (_input, options) => {
        options.onEvent(started);
        options.onEvent(delta('仍然是半截回答'));
      });

    const { result } = renderHook(() => useAnswerStream());
    await act(async () => {
      await result.current.send(request);
    });
    expect(result.current.state).toBe('failed');
    expect(result.current.error?.code).toBe('timeout');
    expect(result.current.messages).toHaveLength(1);

    await act(async () => {
      await result.current.retry();
    });
    expect(result.current.state).toBe('failed');
    expect(result.current.error?.code).toBe('invalid_response');
    expect(result.current.messages).toHaveLength(1);
  });

  it('进行中拒绝重复发送，stop 会 abort 并进入 stopped', async () => {
    let capturedSignal: AbortSignal | undefined;
    mockedStreamAnswer.mockImplementation(
      (_input, options) =>
        new Promise<void>((_resolve, reject) => {
          capturedSignal = options.signal;
          options.onEvent(started);
          options.onEvent(delta('可见片段'));
          options.signal?.addEventListener('abort', () => {
            reject(new DOMException('请求已中止', 'AbortError'));
          });
        })
    );

    const { result } = renderHook(() => useAnswerStream());
    let firstSend: Promise<boolean> | undefined;
    act(() => {
      firstSend = result.current.send(request);
    });
    await waitFor(() => expect(result.current.state).toBe('streaming'));

    let duplicateAccepted = true;
    await act(async () => {
      duplicateAccepted = await result.current.send({ ...request, query: '重复问题' });
    });
    expect(duplicateAccepted).toBe(false);
    expect(mockedStreamAnswer).toHaveBeenCalledTimes(1);

    act(() => {
      result.current.stop();
    });
    await act(async () => {
      await firstSend;
    });

    expect(capturedSignal?.aborted).toBe(true);
    expect(result.current.state).toBe('stopped');
    expect(result.current.messages[1]).toMatchObject({
      role: 'assistant',
      content: '可见片段',
      status: 'stopped',
    });
    expect(result.current.error).toBeNull();
  });

  it('retry 使用同一问题且不重复追加用户消息', async () => {
    mockedStreamAnswer
      .mockRejectedValueOnce(new AnswerStreamError('网络中断', 'network_error', undefined, true))
      .mockImplementationOnce(async (_input, options) => {
        options.onEvent(started);
        options.onEvent(delta('重试成功'));
        options.onEvent(completed('grounded'));
      });

    const { result } = renderHook(() => useAnswerStream());
    await act(async () => {
      await result.current.send(request);
    });
    expect(result.current.state).toBe('failed');

    await act(async () => {
      await result.current.retry();
    });

    expect(result.current.state).toBe('grounded');
    expect(mockedStreamAnswer).toHaveBeenNthCalledWith(
      2,
      { ...request, query: 'Go 的 GMP 是什么？' },
      expect.objectContaining({ signal: expect.any(AbortSignal) })
    );
    expect(result.current.messages.filter((message) => message.role === 'user')).toHaveLength(1);
    expect(result.current.messages[1]?.content).toBe('重试成功');
  });

  it('reset 清空会话状态，组件卸载时中止请求', async () => {
    const signals: AbortSignal[] = [];
    mockedStreamAnswer.mockImplementation(
      (_input, options) =>
        new Promise<void>((_resolve, reject) => {
          if (options.signal) signals.push(options.signal);
          options.signal?.addEventListener('abort', () => {
            reject(new DOMException('请求已中止', 'AbortError'));
          });
        })
    );

    const first = renderHook(() => useAnswerStream());
    act(() => {
      void first.result.current.send(request);
    });
    expect(first.result.current.state).toBe('submitting');
    act(() => {
      first.result.current.reset();
    });
    expect(signals[0]?.aborted).toBe(true);
    expect(first.result.current).toMatchObject({
      state: 'idle',
      messages: [],
      currentRequestID: null,
      citations: [],
      error: null,
    });

    const second = renderHook(() => useAnswerStream());
    act(() => {
      void second.result.current.send(request);
    });
    second.unmount();
    expect(signals[1]?.aborted).toBe(true);
  });
});
