import { API_BASE_URL, AUTH_API } from '@/config/api';
import {
  clearStoredSession,
  getAccessToken,
  getRefreshToken,
  setStoredSession,
} from '@/services/auth/session';
import type { SessionResponse } from '@/types/auth';
import type {
  AnswerErrorData,
  AnswerRequest,
  AnswerStreamEvent,
  ChatErrorCode,
  Citation,
} from '@/types/chat';
import { AnswerStreamError } from '@/types/chat';

const ANSWER_STREAM_ENDPOINT = `${API_BASE_URL}/admin/kb/answers/stream`;

export interface StreamAnswerOptions {
  signal?: AbortSignal;
  onEvent: (event: AnswerStreamEvent) => void;
}

export { AnswerStreamError } from '@/types/chat';

/** 读取真实服务端 SSE，不执行任何浏览器侧模型调用。 */
export async function streamAnswer(
  request: AnswerRequest,
  { signal, onEvent }: StreamAnswerOptions
): Promise<void> {
  let response = await requestAnswerStream(request, getAccessToken(), signal);
  if (response.status === 401) {
    const accessToken = await refreshAccessToken(signal);
    if (!accessToken) {
      clearStoredSession();
      throw httpError('unauthorized', '登录状态已失效，请重新登录。', 401, false);
    }
    response = await requestAnswerStream(request, accessToken, signal);
  }

  if (!response.ok) {
    const error = await readHTTPError(response);
    if (response.status === 401) clearStoredSession();
    throw error;
  }
  if (!response.body) {
    throw protocolError('服务端未返回可读取的回答流。');
  }
  const contentType = response.headers.get('Content-Type') ?? '';
  if (!contentType.toLowerCase().includes('text/event-stream')) {
    throw protocolError('服务端返回的不是 SSE 回答流。');
  }

  await consumeSSE(response.body, signal, onEvent);
}

async function requestAnswerStream(
  request: AnswerRequest,
  accessToken: string | null,
  signal?: AbortSignal
): Promise<Response> {
  try {
    return await fetch(ANSWER_STREAM_ENDPOINT, {
      method: 'POST',
      headers: {
        Accept: 'text/event-stream',
        'Content-Type': 'application/json',
        ...(accessToken ? { Authorization: `Bearer ${accessToken}` } : {}),
      },
      body: JSON.stringify(request),
      signal,
    });
  } catch (error) {
    if (isAbortError(error) || signal?.aborted) throw error;
    throw httpError('network_error', '无法连接知识问答服务，请检查网络后重试。', undefined, true);
  }
}

async function refreshAccessToken(signal?: AbortSignal): Promise<string | null> {
  const refreshToken = getRefreshToken();
  if (!refreshToken) return null;

  let response: Response;
  try {
    response = await fetch(`${API_BASE_URL}${AUTH_API.REFRESH}`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ refresh_token: refreshToken }),
      signal,
    });
  } catch (error) {
    if (isAbortError(error) || signal?.aborted) throw error;
    clearStoredSession();
    return null;
  }
  if (!response.ok) {
    clearStoredSession();
    return null;
  }

  const payload: unknown = await response.json().catch(() => null);
  const sessionPayload = unwrapSuccessData(payload);
  if (!isSessionResponse(sessionPayload)) {
    clearStoredSession();
    return null;
  }
  return setStoredSession(sessionPayload).access_token;
}

async function consumeSSE(
  stream: ReadableStream<Uint8Array>,
  signal: AbortSignal | undefined,
  onEvent: (event: AnswerStreamEvent) => void
): Promise<void> {
  const reader = stream.getReader();
  const decoder = new TextDecoder();
  const state = createProtocolState();
  let buffer = '';
  const abortHandler = () => {
    void reader.cancel(signal?.reason).catch(() => undefined);
  };
  signal?.addEventListener('abort', abortHandler, { once: true });
  try {
    while (true) {
      if (signal?.aborted) throw signal.reason ?? new DOMException('请求已中止', 'AbortError');
      const result = await reader.read();
      buffer += decoder.decode(result.value, { stream: !result.done });
      buffer = buffer.replace(/\r\n/g, '\n').replace(/\r/g, '\n');
      let boundary = buffer.indexOf('\n\n');
      while (boundary >= 0) {
        const frame = buffer.slice(0, boundary);
        buffer = buffer.slice(boundary + 2);
        if (frame.trim()) emitValidatedEvent(parseFrame(frame), state, onEvent);
        boundary = buffer.indexOf('\n\n');
      }
      if (result.done) break;
    }
    if (buffer.trim()) emitValidatedEvent(parseFrame(buffer), state, onEvent);
    if (!state.terminal) throw protocolError('SSE 回答流未发送终止事件。');
  } finally {
    signal?.removeEventListener('abort', abortHandler);
    if (signal?.aborted) {
      await reader.cancel(signal.reason).catch(() => undefined);
    }
    reader.releaseLock();
  }
}

interface ProtocolState {
  started: boolean;
  terminal: boolean;
  requestId?: string;
  messageId?: string;
  citationsReceived: boolean;
  hasDelta: boolean;
}

function createProtocolState(): ProtocolState {
  return { started: false, terminal: false, citationsReceived: false, hasDelta: false };
}

function emitValidatedEvent(
  event: AnswerStreamEvent | null,
  state: ProtocolState,
  onEvent: (event: AnswerStreamEvent) => void
): void {
  if (!event) return;
  if (state.terminal) throw protocolError('SSE 终止事件后仍收到业务事件。');
  if (!state.started) {
    if (event.type !== 'answer.started') throw protocolError('answer.started 必须是首个业务事件。');
    state.started = true;
    state.requestId = event.request_id;
    state.messageId = event.message_id;
    onEvent(event);
    return;
  }
  if (event.type === 'answer.started') throw protocolError('answer.started 只能出现一次。');
  if (event.request_id !== state.requestId || event.message_id !== state.messageId) {
    throw protocolError('SSE 全流的 request_id 与 message_id 必须一致。');
  }

  if (event.type === 'answer.delta') state.hasDelta = true;
  if (event.type === 'answer.citations') {
    if (state.citationsReceived) throw protocolError('answer.citations 只能出现一次。');
    state.citationsReceived = true;
  }
  if (event.type === 'answer.completed') {
    if (event.answer_status === 'grounded' && !state.citationsReceived) {
      throw protocolError('grounded 完成前必须收到 answer.citations。');
    }
    if (
      event.answer_status === 'insufficient_evidence' &&
      (state.hasDelta || state.citationsReceived)
    ) {
      throw protocolError('insufficient_evidence 不得包含正文或引用。');
    }
    state.terminal = true;
  }
  if (event.type === 'answer.error') state.terminal = true;
  onEvent(event);
}

function parseFrame(frame: string): AnswerStreamEvent | null {
  let eventName = '';
  const dataLines: string[] = [];
  const lines = frame.split('\n');
  if (lines.every((line) => !line || line.startsWith(':'))) return null;
  for (const line of lines) {
    if (!line || line.startsWith(':')) continue;
    const separator = line.indexOf(':');
    const field = separator < 0 ? line : line.slice(0, separator);
    let value = separator < 0 ? '' : line.slice(separator + 1);
    if (value.startsWith(' ')) value = value.slice(1);
    if (field === 'event') eventName = value;
    if (field === 'data') dataLines.push(value);
  }
  if (!eventName || dataLines.length === 0) throw protocolError('SSE 事件缺少 event 或 data。');

  let data: unknown;
  try {
    data = JSON.parse(dataLines.join('\n'));
  } catch {
    throw protocolError('SSE data 不是合法 JSON。');
  }
  const event = parseEvent(eventName, data);
  if (isRecord(data) && isPositiveInteger(data.seq)) event.seq = data.seq as number;
  return event;
}

function parseStepStatus(value: unknown): 'running' | 'completed' | 'failed' {
  if (value === 'completed' || value === 'failed') {
    return value;
  }
  return 'running';
}

function parseEvent(eventName: string, data: unknown): AnswerStreamEvent {
  if (!isRecord(data) || !hasIdentity(data)) throw protocolError('SSE 事件缺少有效标识。');
  switch (eventName) {
    case 'answer.started':
      if (data.conversation_id !== undefined && typeof data.conversation_id !== 'string') break;
      return {
        type: eventName,
        request_id: data.request_id,
        message_id: data.message_id,
        ...(typeof data.conversation_id === 'string'
          ? { conversation_id: data.conversation_id }
          : {}),
      };
    case 'meta':
      if (typeof data.strategy_profile !== 'string' || typeof data.retrieval_mode !== 'string')
        break;
      return {
        type: 'meta',
        request_id: data.request_id,
        message_id: data.message_id,
        strategy_profile: data.strategy_profile,
        retrieval_mode: data.retrieval_mode,
      };
    case 'answer.step':
    case 'step':
    case 'tool_start':
    case 'tool_result': {
      const title =
        typeof data.title === 'string' && data.title.trim()
          ? data.title.trim()
          : typeof data.tool_name === 'string' && data.tool_name.trim()
            ? eventName === 'tool_result'
              ? `已完成工具：${data.tool_name.trim()}`
              : `正在调用：${data.tool_name.trim()}`
            : typeof data.summary === 'string'
              ? data.summary.trim()
              : '';
      if (!title) break;
      const defaultStatus =
        eventName === 'tool_result' || (eventName === 'step' && data.phase)
          ? 'completed'
          : 'running';
      return {
        type: 'answer.step',
        request_id: data.request_id,
        message_id: data.message_id,
        step_id: typeof data.step_id === 'string' ? data.step_id : undefined,
        title,
        detail: typeof data.detail === 'string' ? data.detail : undefined,
        status: data.status !== undefined ? parseStepStatus(data.status) : defaultStatus,
        duration_ms:
          typeof data.duration_ms === 'number'
            ? data.duration_ms
            : typeof data.latency_ms === 'number'
              ? data.latency_ms
              : undefined,
        tool_name:
          typeof data.tool_name === 'string'
            ? data.tool_name
            : eventName.startsWith('tool_') && typeof data.action === 'string'
              ? data.action
              : undefined,
      };
    }
    case 'answer.delta':
      if (typeof data.text === 'string' && data.text.length > 0)
        return {
          type: eventName,
          request_id: data.request_id,
          message_id: data.message_id,
          text: data.text,
        };
      break;
    case 'answer.citations':
      if (Array.isArray(data.citations) && data.citations.every(isCitation))
        return {
          type: eventName,
          request_id: data.request_id,
          message_id: data.message_id,
          citations: data.citations,
        };
      break;
    case 'answer.completed':
      if (data.answer_status === 'grounded' || data.answer_status === 'insufficient_evidence')
        return {
          type: eventName,
          request_id: data.request_id,
          message_id: data.message_id,
          answer_status: data.answer_status,
          finish_reason: typeof data.finish_reason === 'string' ? data.finish_reason : undefined,
          stop_reason: typeof data.stop_reason === 'string' ? data.stop_reason : undefined,
          retrieval_ms: typeof data.retrieval_ms === 'number' ? data.retrieval_ms : undefined,
          generation_ms: typeof data.generation_ms === 'number' ? data.generation_ms : undefined,
          total_ms: typeof data.total_ms === 'number' ? data.total_ms : undefined,
          static_prefix_est_tokens:
            typeof data.static_prefix_est_tokens === 'number'
              ? data.static_prefix_est_tokens
              : undefined,
          usage: parseUsage(data.usage),
        };
      break;
    case 'answer.error':
      if (
        isServerErrorCode(data.error_code) &&
        typeof data.message === 'string' &&
        typeof data.retryable === 'boolean'
      ) {
        const errorData: AnswerErrorData = {
          request_id: data.request_id,
          message_id: data.message_id,
          error_code: data.error_code,
          message: data.message,
          retryable: data.retryable,
        };
        return { type: eventName, ...errorData };
      }
      break;
  }
  throw protocolError(`SSE 事件 ${eventName} 不符合冻结契约。`);
}

function parseUsage(value: unknown) {
  if (!isRecord(value)) return undefined;
  const { prompt_tokens, completion_tokens, total_tokens, cached_tokens } = value;
  if (
    typeof prompt_tokens === 'number' &&
    typeof completion_tokens === 'number' &&
    typeof total_tokens === 'number' &&
    typeof cached_tokens === 'number'
  ) {
    return { prompt_tokens, completion_tokens, total_tokens, cached_tokens };
  }
}

function isCitation(value: unknown): value is Citation {
  if (!isRecord(value)) return false;
  return (
    isPositiveInteger(value.kb_id) &&
    isPositiveInteger(value.document_id) &&
    isNonEmptyString(value.chunk_id) &&
    Number.isInteger(value.chunk_index) &&
    Number(value.chunk_index) >= 0 &&
    isNonEmptyString(value.file_name) &&
    typeof value.content === 'string' &&
    optionalPositiveInteger(value.page_number) &&
    optionalString(value.section_title) &&
    optionalString(value.source_url)
  );
}

async function readHTTPError(response: Response): Promise<AnswerStreamError> {
  const payload: unknown = await response.json().catch(() => null);
  let code = statusErrorCode(response.status);
  let message = response.statusText || '知识问答请求失败。';
  let requestId: string | undefined;
  if (isRecord(payload)) {
    if (typeof payload.message === 'string' && payload.message) message = payload.message;
    if (isRecord(payload.data)) {
      if (isServerErrorCode(payload.data.error_code)) code = payload.data.error_code;
      if (typeof payload.data.request_id === 'string') requestId = payload.data.request_id;
    }
  }
  return httpError(code, message, response.status, isRetryable(code), requestId);
}

function unwrapSuccessData(payload: unknown): unknown {
  if (!isRecord(payload) || payload.code !== 200 || !('data' in payload)) return null;
  if (isRecord(payload.data) && Object.keys(payload.data).length === 1 && 'data' in payload.data)
    return payload.data.data;
  return payload.data;
}

function isSessionResponse(value: unknown): value is SessionResponse {
  return (
    isRecord(value) &&
    isNonEmptyString(value.access_token) &&
    isNonEmptyString(value.refresh_token) &&
    typeof value.expires_in === 'number' &&
    value.expires_in > 0 &&
    isPositiveInteger(value.user_id) &&
    (value.role === 'owner' ||
      value.role === 'admin' ||
      value.role === 'member' ||
      value.role === 'viewer') &&
    isPositiveInteger(value.tenant_id)
  );
}

function hasIdentity(
  value: Record<string, unknown>
): value is Record<string, unknown> & { request_id: string; message_id: string } {
  return isNonEmptyString(value.request_id) && isNonEmptyString(value.message_id);
}

const serverErrorCodes = [
  'invalid_request',
  'unauthorized',
  'forbidden',
  'knowledge_base_not_found',
  'quota_exceeded',
  'rate_limited',
  'timeout',
  'generation_failed',
  'retrieval_failed',
  'service_unavailable',
] as const;
type ServerErrorCode = (typeof serverErrorCodes)[number];
function isServerErrorCode(value: unknown): value is ServerErrorCode {
  return typeof value === 'string' && (serverErrorCodes as readonly string[]).includes(value);
}
function statusErrorCode(status: number): ChatErrorCode {
  if (status === 401) return 'unauthorized';
  if (status === 403) return 'forbidden';
  if (status === 404) return 'knowledge_base_not_found';
  if (status === 429) return 'rate_limited';
  if (status === 504) return 'timeout';
  if (status === 503) return 'service_unavailable';
  return status >= 500 ? 'service_unavailable' : 'invalid_request';
}
function isRetryable(code: ChatErrorCode): boolean {
  return (
    code === 'rate_limited' ||
    code === 'timeout' ||
    code === 'retrieval_failed' ||
    code === 'service_unavailable' ||
    code === 'network_error'
  );
}
function protocolError(message: string): AnswerStreamError {
  return httpError('invalid_response', message, undefined, false);
}
function httpError(
  code: ChatErrorCode,
  message: string,
  status?: number,
  retryable = false,
  requestId?: string
): AnswerStreamError {
  return new AnswerStreamError(message, code, status, retryable, requestId);
}
function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}
function isNonEmptyString(value: unknown): value is string {
  return typeof value === 'string' && value.length > 0;
}
function isPositiveInteger(value: unknown): value is number {
  return typeof value === 'number' && Number.isInteger(value) && value > 0;
}
function optionalPositiveInteger(value: unknown): boolean {
  return value === undefined || isPositiveInteger(value);
}
function optionalString(value: unknown): boolean {
  return value === undefined || typeof value === 'string';
}
function isAbortError(error: unknown): boolean {
  return error instanceof DOMException
    ? error.name === 'AbortError'
    : isRecord(error) && error.name === 'AbortError';
}
