import { NextResponse } from 'next/server';
import { proxyAgentDiagnosis } from '@/services/agent-diagnostics/server';
import type { RunAgentDiagnosisPayload } from '@/types/agent-diagnostics';

export const dynamic = 'force-dynamic';

export async function POST(request: Request) {
  let payload: RunAgentDiagnosisPayload;
  try {
    payload = (await request.json()) as RunAgentDiagnosisPayload;
  } catch {
    return NextResponse.json(
      { error: 'INVALID_REQUEST', message: '请求体不是合法 JSON' },
      { status: 400 }
    );
  }

  const result = await proxyAgentDiagnosis(request.headers.get('authorization'), payload, {
    signal: request.signal,
  });
  return NextResponse.json(result.body, { status: result.status });
}
