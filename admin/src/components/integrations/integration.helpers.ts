import type { IntegrationAPIKeyRecord, IntegrationConnectionStatus } from '@/types/integration';

export type IntegrationMethod = 'mcp' | 'http' | 'go' | 'python';

export const integrationMethodOptions: Array<{
  value: IntegrationMethod;
  label: string;
  description: string;
}> = [
  { value: 'mcp', label: 'MCP', description: '通过 Streamable HTTP /mcp 接入 Agent' },
  { value: 'http', label: 'HTTP', description: '使用 cURL 或任意 HTTP 客户端调用' },
  { value: 'go', label: 'Go', description: '生成标准库 net/http 接入代码' },
  { value: 'python', label: 'Python', description: '生成 requests 接入代码' },
];

export const connectionStatusMeta: Record<
  IntegrationConnectionStatus,
  { title: string; description: string; color: string }
> = {
  success: {
    title: '连接成功',
    description: '认证、知识库权限和真实检索均已通过。',
    color: 'green',
  },
  invalid: { title: 'API Key 无效', description: '请检查 Key，或重新创建后再测试。', color: 'red' },
  revoked: {
    title: 'API Key 已吊销',
    description: '该 Key 已失效，请创建或轮换 Key。',
    color: 'red',
  },
  expired: {
    title: 'API Key 已过期',
    description: '请创建新 Key 或轮换当前 Key。',
    color: 'orange',
  },
  forbidden: {
    title: '知识库越权',
    description: 'Key 未绑定所选知识库或缺少 retrieve 权限。',
    color: 'red',
  },
  quota: { title: '配额或频率受限', description: '请等待配额恢复后重试。', color: 'orange' },
  timeout: {
    title: '连接超时',
    description: '服务端或客户端在规定时间内未完成请求。',
    color: 'orange',
  },
  service_error: {
    title: '服务暂不可用',
    description: 'RAG 服务返回异常，请稍后重试。',
    color: 'red',
  },
};

export function normalizeKnowledgeBaseIDs(ids: number[]): number[] {
  return Array.from(new Set(ids.filter((id) => Number.isInteger(id) && id > 0))).slice(0, 10);
}

export function hasExactKnowledgeBaseScope(
  record: IntegrationAPIKeyRecord,
  kbIds: number[]
): boolean {
  const expected = [...normalizeKnowledgeBaseIDs(kbIds)].sort((left, right) => left - right);
  const actual = [...normalizeKnowledgeBaseIDs(record.kb_ids)].sort((left, right) => left - right);
  return (
    record.status === 'active' &&
    record.permissions.includes('retrieve') &&
    actual.length === expected.length &&
    actual.every((id, index) => id === expected[index])
  );
}

export function filterReusableIntegrationKeys(
  records: IntegrationAPIKeyRecord[],
  kbIds: number[]
): IntegrationAPIKeyRecord[] {
  return records.filter((record) => hasExactKnowledgeBaseScope(record, kbIds));
}

export function isExplicitHTTPURL(value: string): boolean {
  try {
    const url = new URL(value.trim());
    return (url.protocol === 'http:' || url.protocol === 'https:') && Boolean(url.host);
  } catch {
    return false;
  }
}
