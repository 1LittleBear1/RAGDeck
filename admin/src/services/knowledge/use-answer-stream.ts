'use client';

import { useCallback, useEffect, useRef, useState } from 'react';

import type {
  AnswerRequest,
  AnswerStep,
  AnswerStreamEvent,
  ChatMessage,
  ChatStatus,
  Citation,
} from '@/types/chat';

import { AnswerStreamError, streamAnswer } from './answer-stream';

export interface UseAnswerStreamResult {
  state: ChatStatus;
  messages: ChatMessage[];
  currentRequestID: string | null;
  citations: Citation[];
  steps?: AnswerStep[];
  error: AnswerStreamError | null;
  send: (request: AnswerRequest) => Promise<boolean>;
  stop: () => void;
  retry: () => Promise<boolean>;
  reset: () => void;
  hydrateConversation?: (messages: ChatMessage[], citations: Citation[]) => void;
}

interface ActiveRequest {
  controller: AbortController;
  operationID: number;
}

interface RunOptions {
  appendUserMessage: boolean;
  clearIncompleteAssistant: boolean;
}

const createUserMessageID = (() => {
  let sequence = 0;

  return () => {
    sequence += 1;
    return `user-${Date.now()}-${sequence}`;
  };
})();

function toAnswerStreamError(cause: unknown): AnswerStreamError {
  if (cause instanceof AnswerStreamError) {
    return cause;
  }

  const message = cause instanceof Error ? cause.message : '回答生成失败，请稍后重试';
  return new AnswerStreamError(message, 'generation_failed', undefined, true);
}

function removeIncompleteAssistant(messages: ChatMessage[], messageID?: string): ChatMessage[] {
  // 失败、证据不足或重试时移除不具备终态可信度的助手正文。
  return messages.filter((message) => {
    if (message.role !== 'assistant') {
      return true;
    }
    if (messageID) {
      return message.id !== messageID;
    }
    return message.status !== 'streaming' && message.status !== 'stopped';
  });
}

function upsertStep(steps: AnswerStep[], nextStep: AnswerStep): AnswerStep[] {
  const index = steps.findIndex((item) => item.id === nextStep.id);
  if (index < 0) {
    return [...steps, nextStep];
  }
  return steps.map((item, idx) => (idx === index ? { ...item, ...nextStep } : item));
}

/**
 * 知识问答流式状态机 Hook，支持 SSE 增量文本、检索步骤、引用溯源与本地会话切换恢复。
 */
export function useAnswerStream(): UseAnswerStreamResult {
  const [state, setState] = useState<ChatStatus>('idle');
  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [currentRequestID, setCurrentRequestID] = useState<string | null>(null);
  const [citations, setCitations] = useState<Citation[]>([]);
  const [steps, setSteps] = useState<AnswerStep[]>([]);
  const [error, setError] = useState<AnswerStreamError | null>(null);

  const activeRequestRef = useRef<ActiveRequest | null>(null);
  const lastRequestRef = useRef<AnswerRequest | null>(null);
  const assistantMessageIDRef = useRef<string | null>(null);
  const operationSequenceRef = useRef(0);
  const mountedRef = useRef(true);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
      activeRequestRef.current?.controller.abort();
      activeRequestRef.current = null;
    };
  }, []);

  const run = useCallback(async (request: AnswerRequest, options: RunOptions): Promise<boolean> => {
    if (activeRequestRef.current) {
      return false;
    }

    const normalizedRequest: AnswerRequest = {
      ...request,
      query: request.query.trim(),
      kb_ids: [...request.kb_ids],
    };
    if (!normalizedRequest.query || normalizedRequest.kb_ids.length === 0) {
      return false;
    }

    operationSequenceRef.current += 1;
    const operationID = operationSequenceRef.current;
    const controller = new AbortController();
    activeRequestRef.current = { controller, operationID };
    lastRequestRef.current = normalizedRequest;
    assistantMessageIDRef.current = null;

    setState('submitting');
    setCurrentRequestID(null);
    setCitations([]);
    setSteps([]);
    setError(null);
    setMessages((current) => {
      const next = options.clearIncompleteAssistant ? removeIncompleteAssistant(current) : current;
      if (!options.appendUserMessage) {
        return next;
      }
      return [
        ...next,
        {
          id: createUserMessageID(),
          role: 'user',
          content: normalizedRequest.query,
          status: 'grounded',
          createdAt: Date.now(),
          strategyProfile: normalizedRequest.strategy_profile,
        },
      ];
    });

    // 终态事件之后忽略迟到事件，避免错误覆盖已经冻结的回答状态。
    let terminalEventReceived = false;
    let completedSuccessfully = false;

    const isCurrentOperation = () =>
      mountedRef.current && activeRequestRef.current?.operationID === operationID;

    const handleEvent = (event: AnswerStreamEvent) => {
      if (!isCurrentOperation() || terminalEventReceived) {
        return;
      }

      switch (event.type) {
        case 'answer.started': {
          assistantMessageIDRef.current = event.message_id;
          setCurrentRequestID(event.request_id);
          setState('streaming');
          setMessages((current) => [
            ...current,
            {
              id: event.message_id,
              role: 'assistant',
              content: '',
              status: 'streaming',
              createdAt: Date.now(),
              requestId: event.request_id,
              conversationId: event.conversation_id,
              steps: [],
              strategyProfile: normalizedRequest.strategy_profile,
            },
          ]);
          break;
        }

        case 'answer.step': {
          const nextStep: AnswerStep = {
            id: event.step_id ?? `${event.tool_name ?? event.title}`,
            title: event.title,
            detail: event.detail,
            status: event.status ?? 'running',
            durationMs: event.duration_ms,
            toolName: event.tool_name,
          };
          setSteps((current) => upsertStep(current, nextStep));
          setMessages((current) =>
            current.map((message) =>
              message.id === event.message_id && message.role === 'assistant'
                ? { ...message, steps: upsertStep(message.steps ?? [], nextStep) }
                : message
            )
          );
          break;
        }

        case 'answer.delta': {
          setMessages((current) =>
            current.map((message) =>
              message.id === event.message_id && message.role === 'assistant'
                ? { ...message, content: message.content + event.text }
                : message
            )
          );
          break;
        }

        case 'answer.citations': {
          setCitations(event.citations);
          setMessages((current) =>
            current.map((message) =>
              message.id === event.message_id && message.role === 'assistant'
                ? { ...message, citations: event.citations }
                : message
            )
          );
          break;
        }

        case 'answer.completed': {
          terminalEventReceived = true;
          completedSuccessfully = true;
          setCurrentRequestID(event.request_id);
          if (event.answer_status === 'grounded') {
            setState('grounded');
            setSteps((current) =>
              current.map((step) =>
                step.status === 'running' ? { ...step, status: 'completed' } : step
              )
            );
            setMessages((current) =>
              current.map((message) =>
                message.id === event.message_id && message.role === 'assistant'
                  ? {
                      ...message,
                      status: 'grounded',
                      steps: message.steps?.map((step) =>
                        step.status === 'running' ? { ...step, status: 'completed' } : step
                      ),
                    }
                  : message
              )
            );
          } else {
            setState('insufficient_evidence');
            setMessages((current) => removeIncompleteAssistant(current, event.message_id));
          }
          break;
        }

        case 'answer.error': {
          terminalEventReceived = true;
          const streamError = new AnswerStreamError(
            event.message,
            event.error_code,
            undefined,
            event.retryable,
            event.request_id
          );
          setCurrentRequestID(event.request_id);
          setCitations([]);
          setError(streamError);
          setState('failed');
          setMessages((current) => removeIncompleteAssistant(current, event.message_id));
          break;
        }
      }
    };

    try {
      await streamAnswer(normalizedRequest, {
        signal: controller.signal,
        onEvent: handleEvent,
      });
      if (isCurrentOperation() && !terminalEventReceived) {
        const streamError = new AnswerStreamError('回答流在完成事件前意外结束', 'invalid_response');
        setCitations([]);
        setError(streamError);
        setState('failed');
        setMessages((current) =>
          removeIncompleteAssistant(current, assistantMessageIDRef.current ?? undefined)
        );
        return false;
      }
      return completedSuccessfully;
    } catch (cause) {
      if (!isCurrentOperation() || controller.signal.aborted || terminalEventReceived) {
        return false;
      }

      const streamError = toAnswerStreamError(cause);
      setCitations([]);
      setError(streamError);
      setState('failed');
      setMessages((current) =>
        removeIncompleteAssistant(current, assistantMessageIDRef.current ?? undefined)
      );
      return false;
    } finally {
      if (activeRequestRef.current?.operationID === operationID) {
        activeRequestRef.current = null;
      }
    }
  }, []);

  const send = useCallback(
    (request: AnswerRequest) =>
      run(request, { appendUserMessage: true, clearIncompleteAssistant: false }),
    [run]
  );

  const stop = useCallback(() => {
    const activeRequest = activeRequestRef.current;
    if (!activeRequest) {
      return;
    }

    activeRequestRef.current = null;
    activeRequest.controller.abort();
    if (!mountedRef.current) {
      return;
    }

    setState('stopped');
    setError(null);
    setMessages((current) =>
      current.map((message) =>
        message.role === 'assistant' && message.status === 'streaming'
          ? { ...message, status: 'stopped' }
          : message
      )
    );
  }, []);

  const retry = useCallback(async (): Promise<boolean> => {
    if (!lastRequestRef.current || activeRequestRef.current) {
      return false;
    }
    return run(lastRequestRef.current, {
      appendUserMessage: false,
      clearIncompleteAssistant: true,
    });
  }, [run]);

  const reset = useCallback(() => {
    operationSequenceRef.current += 1;
    activeRequestRef.current?.controller.abort();
    activeRequestRef.current = null;
    lastRequestRef.current = null;
    assistantMessageIDRef.current = null;
    setState('idle');
    setMessages([]);
    setCurrentRequestID(null);
    setCitations([]);
    setSteps([]);
    setError(null);
  }, []);

  const hydrateConversation = useCallback(
    (nextMessages: ChatMessage[], nextCitations: Citation[]) => {
      operationSequenceRef.current += 1;
      activeRequestRef.current?.controller.abort();
      activeRequestRef.current = null;
      assistantMessageIDRef.current = null;
      setError(null);
      setSteps([]);
      setMessages(nextMessages);
      setCitations(nextCitations);
      const lastAssistant = [...nextMessages].reverse().find((msg) => msg.role === 'assistant');
      setCurrentRequestID(lastAssistant?.requestId ?? null);
      lastRequestRef.current = null;
      const status = lastAssistant?.status;
      setState(status === 'failed' || status === 'insufficient_evidence' || status === 'stopped'
        ? status : nextMessages.length > 0 ? 'grounded' : 'idle');
    },
    []
  );

  return {
    state,
    messages,
    currentRequestID,
    citations,
    steps,
    error,
    send,
    stop,
    retry,
    reset,
    hydrateConversation,
  };
}
