import type { RunAgentDiagnosisPayload } from '@/types/agent-diagnostics';

const DEFAULT_PI_DEMO_URL = 'http://127.0.0.1:8765';
const DEFAULT_RAGDECK_URL = 'http://localhost:8899';
const DEMO_TIMEOUT_MS = 120_000;

export interface AgentDiagnosisProxyResult {
  status: number;
  body: unknown;
}

function normalizedBaseUrl(value: string | undefined, fallback: string): string {
  return (value?.trim() || fallback).replace(/\/$/, '');
}

function safeMessage(value: unknown, fallback: string): string {
  if (
    value &&
    typeof value === 'object' &&
    'message' in value &&
    typeof value.message === 'string'
  ) {
    return value.message;
  }
  return fallback;
}

async function readBody(response: Response): Promise<unknown> {
  return response.json().catch(() => null) as Promise<unknown>;
}

function readInternalToken(value: unknown): string | undefined {
  if (!value || typeof value !== 'object') return undefined;
  const envelope = value as { data?: unknown; token?: unknown };
  const payload = envelope.data && typeof envelope.data === 'object' ? envelope.data : envelope;
  const token = (payload as { token?: unknown }).token;
  return typeof token === 'string' && token.trim() ? token : undefined;
}

/** 服务端代理先校验 RAGDeck 登录态，再调用仅绑定本机的 Pi 演示入口。 */
export async function proxyAgentDiagnosis(
  authorization: string | null,
  payload: RunAgentDiagnosisPayload,
  options: {
    signal?: AbortSignal;
    fetchImpl?: typeof fetch;
    piDemoUrl?: string;
    ragDeckUrl?: string;
    timeoutMs?: number;
  } = {}
): Promise<AgentDiagnosisProxyResult> {
  if (!authorization?.startsWith('Bearer ')) {
    return { status: 401, body: { error: 'UNAUTHORIZED', message: '请先登录 RAGDeck' } };
  }

  const fetchImpl = options.fetchImpl ?? fetch;
  const ragDeckUrl = normalizedBaseUrl(
    options.ragDeckUrl ?? process.env.API_PROXY_TARGET,
    DEFAULT_RAGDECK_URL
  );
  const authResponse = await fetchImpl(`${ragDeckUrl}/v1/auth/agent-token`, {
    method: 'POST',
    headers: { Authorization: authorization, 'Content-Type': 'application/json' },
    body: JSON.stringify({ kb_ids: [payload.kbId] }),
    cache: 'no-store',
    signal: options.signal,
  });
  const internalToken = readInternalToken(await readBody(authResponse));
  if (!authResponse.ok || !internalToken) {
    return { status: 401, body: { error: 'UNAUTHORIZED', message: 'RAGDeck 登录状态已失效' } };
  }

  const requestController = new AbortController();
  let timedOut = false;
  const timeout = setTimeout(() => {
    timedOut = true;
    requestController.abort();
  }, options.timeoutMs ?? DEMO_TIMEOUT_MS);
  const abortFromUpstream = () => requestController.abort();
  options.signal?.addEventListener('abort', abortFromUpstream, { once: true });
  if (options.signal?.aborted) {
    abortFromUpstream();
  }
  try {
    const piDemoUrl = normalizedBaseUrl(
      options.piDemoUrl ?? process.env.PI_RAGDECK_DEMO_URL,
      DEFAULT_PI_DEMO_URL
    );
    const response = await fetchImpl(`${piDemoUrl}/v1/demo/agent-diagnosis`, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Authorization: `Bearer ${internalToken}`,
      },
      body: JSON.stringify(payload),
      cache: 'no-store',
      signal: requestController.signal,
    });
    const body = await readBody(response);
    if (!response.ok) {
      return {
        status: response.status,
        body: {
          error: 'PI_AGENT_ERROR',
          message: safeMessage(body, 'Pi Agent 演示执行失败'),
        },
      };
    }
    return { status: 200, body };
  } catch (error: unknown) {
    if (timedOut) {
      return { status: 504, body: { error: 'TIMEOUT', message: 'Agent 诊断执行超时' } };
    }
    if (options.signal?.aborted) {
      return { status: 499, body: { error: 'CANCELLED', message: 'Agent 诊断已取消' } };
    }
    return {
      status: 503,
      body: { error: 'PI_UNAVAILABLE', message: 'Pi Agent 本地演示服务不可用' },
    };
  } finally {
    clearTimeout(timeout);
    options.signal?.removeEventListener('abort', abortFromUpstream);
  }
}
