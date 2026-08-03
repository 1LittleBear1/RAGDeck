'use client';

import { useMutation } from '@tanstack/react-query';
import { getAccessToken } from '@/services/auth/session';
import type { AgentDiagnosisDemoResult, RunAgentDiagnosisPayload } from '@/types/agent-diagnostics';

interface AgentDiagnosisEnvelope {
  data: AgentDiagnosisDemoResult;
}

function responseMessage(value: unknown, fallback: string): string {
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

export async function runAgentDiagnosis(
  payload: RunAgentDiagnosisPayload,
  signal?: AbortSignal
): Promise<AgentDiagnosisDemoResult> {
  const accessToken = getAccessToken();
  if (!accessToken) {
    throw new Error('登录状态已失效，请重新登录');
  }

  let response: Response;
  try {
    response = await fetch('/api/agent-diagnostics', {
      method: 'POST',
      headers: {
        Authorization: `Bearer ${accessToken}`,
        'Content-Type': 'application/json',
      },
      body: JSON.stringify(payload),
      signal,
    });
  } catch (error: unknown) {
    if (signal?.aborted) {
      throw new Error('Agent 诊断已取消');
    }
    throw new Error('Agent 演示服务不可用，请确认 Pi 本地服务已启动');
  }

  const body = (await response.json().catch(() => null)) as unknown;
  if (!response.ok) {
    if (response.status === 408 || response.status === 504) {
      throw new Error('Agent 诊断执行超时，请稍后重试');
    }
    throw new Error(responseMessage(body, 'Agent 诊断执行失败'));
  }
  if (!body || typeof body !== 'object' || !('data' in body)) {
    throw new Error('Agent 演示服务返回了无效响应');
  }
  return (body as AgentDiagnosisEnvelope).data;
}

export function useAgentDiagnosisMutation() {
  return useMutation({
    mutationFn: ({
      payload,
      signal,
    }: {
      payload: RunAgentDiagnosisPayload;
      signal?: AbortSignal;
    }) => runAgentDiagnosis(payload, signal),
  });
}
