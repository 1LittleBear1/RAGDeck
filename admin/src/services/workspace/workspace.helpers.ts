import type {
  ActionableError,
  ActionableErrorCategory,
  DocumentLifecycleInput,
  DocumentLifecycleStatus,
  KnowledgeBaseAvailability,
  KnowledgeBaseAvailabilityInput,
  WorkspaceNextAction,
  WorkspaceProgressFacts,
} from '@/types/workspace';

const ACTIVE_JOB_STATUSES = new Set(['pending', 'processing', 'retrying']);
const FAILED_JOB_STATUSES = new Set(['failed', 'dead']);

interface ErrorDetails {
  status?: number;
  code?: string;
  message?: string;
  requestId?: string;
  hasResponse: boolean;
}

interface ErrorPresentation {
  category: ActionableErrorCategory;
  title: string;
  message: string;
  actionLabel?: string;
  retryable: boolean;
}

function normalizeStatus(status: string | undefined): string {
  return status?.trim().toLowerCase() ?? '';
}

function isObject(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null;
}

function readString(source: Record<string, unknown>, key: string): string | undefined {
  const value = source[key];
  return typeof value === 'string' && value.trim() ? value : undefined;
}

function readNumber(source: Record<string, unknown>, key: string): number | undefined {
  const value = source[key];
  return typeof value === 'number' && Number.isFinite(value) ? value : undefined;
}

function extractErrorDetails(error: unknown): ErrorDetails {
  if (!isObject(error)) {
    return {
      message: typeof error === 'string' ? error : undefined,
      hasResponse: false,
    };
  }

  const response = isObject(error.response) ? error.response : undefined;
  const responseData = response && isObject(response.data) ? response.data : undefined;
  const status = response ? readNumber(response, 'status') : readNumber(error, 'status');
  const code =
    readString(error, 'code') ?? (responseData ? readString(responseData, 'code') : undefined);
  const message =
    (responseData && (readString(responseData, 'message') ?? readString(responseData, 'error'))) ??
    readString(error, 'message');
  const requestId =
    (responseData &&
      (readString(responseData, 'request_id') ?? readString(responseData, 'requestId'))) ??
    readString(error, 'request_id') ??
    readString(error, 'requestId');

  return {
    status,
    code,
    message,
    requestId,
    hasResponse: Boolean(response),
  };
}

function isTimeout(details: ErrorDetails): boolean {
  const code = details.code?.toUpperCase();
  const message = details.message?.toLowerCase() ?? '';
  return (
    code === 'ECONNABORTED' ||
    code === 'ETIMEDOUT' ||
    message.includes('timeout') ||
    message.includes('timed out') ||
    message.includes('超时')
  );
}

function isNetworkError(details: ErrorDetails): boolean {
  const code = details.code?.toUpperCase();
  const message = details.message?.toLowerCase() ?? '';
  return (
    !details.hasResponse &&
    (code === 'ERR_NETWORK' ||
      code === 'ECONNREFUSED' ||
      message.includes('network error') ||
      message.includes('failed to fetch') ||
      message.includes('网络错误'))
  );
}

function getHttpErrorPresentation(status: number, details: ErrorDetails): ErrorPresentation {
  const message = details.message?.toLowerCase() ?? '';

  if (status === 400 || status === 422) {
    return {
      category: 'invalid_request',
      title: '请求内容有误',
      message: details.message ?? '请检查输入内容后重新提交。',
      actionLabel: '检查输入',
      retryable: false,
    };
  }
  if (status === 401) {
    return {
      category: 'unauthorized',
      title: '登录状态已失效',
      message: details.message ?? '请重新登录后继续操作。',
      actionLabel: '重新登录',
      retryable: false,
    };
  }
  if (status === 403) {
    return {
      category: 'forbidden',
      title: '没有操作权限',
      message: details.message ?? '当前账号无权访问此内容，请联系管理员。',
      actionLabel: '联系管理员',
      retryable: false,
    };
  }
  if (status === 404) {
    return {
      category: 'not_found',
      title: '访问的内容不存在',
      message: details.message ?? '内容可能已被删除或移动。',
      actionLabel: '返回列表',
      retryable: false,
    };
  }
  if (status === 409) {
    return {
      category: 'conflict',
      title: '数据状态已发生变化',
      message: details.message ?? '请刷新最新状态后再试。',
      actionLabel: '刷新后重试',
      retryable: true,
    };
  }
  if (status === 429) {
    const quotaExceeded = message.includes('quota') || message.includes('配额');
    return {
      category: quotaExceeded ? 'quota_exceeded' : 'rate_limited',
      title: quotaExceeded ? '使用配额已耗尽' : '请求过于频繁',
      message: details.message ?? (quotaExceeded ? '请等待配额重置或联系管理员。' : '请稍后再试。'),
      actionLabel: quotaExceeded ? '查看配额' : '稍后重试',
      retryable: !quotaExceeded,
    };
  }
  if (status >= 500) {
    return {
      category: 'server_error',
      title: '服务暂时不可用',
      message: details.message ?? '服务出现异常，请稍后重试。',
      actionLabel: '重新加载',
      retryable: true,
    };
  }

  return {
    category: 'unknown',
    title: '请求失败',
    message: details.message ?? '发生未知错误，请稍后重试。',
    actionLabel: '重新加载',
    retryable: true,
  };
}

export function mapKnowledgeBaseAvailability({
  serverAvailability,
  documents,
  jobStatuses,
}: KnowledgeBaseAvailabilityInput): KnowledgeBaseAvailability {
  if (serverAvailability) {
    return serverAvailability;
  }

  const normalizedJobs = jobStatuses.map(normalizeStatus);
  const hasFailedFact =
    normalizedJobs.some((status) => FAILED_JOB_STATUSES.has(status) || status === 'canceled') ||
    documents.some(({ status }) => normalizeStatus(status) === 'failed');
  if (hasFailedFact) {
    return 'needs_attention';
  }

  const hasProcessingFact =
    normalizedJobs.some((status) => ACTIVE_JOB_STATUSES.has(status)) ||
    documents.some(({ status }) => {
      const normalized = normalizeStatus(status);
      return normalized === 'pending' || normalized === 'processing';
    });
  if (hasProcessingFact) {
    return 'processing';
  }

  if (
    documents.some(
      ({ status, chunkCount }) => normalizeStatus(status) === 'completed' && chunkCount > 0
    )
  ) {
    return 'ready';
  }

  return documents.length === 0 ? 'empty' : 'needs_attention';
}

export function mapDocumentLifecycleStatus({
  documentStatus,
  chunkCount,
  jobStatus,
}: DocumentLifecycleInput): DocumentLifecycleStatus {
  const normalizedJob = normalizeStatus(jobStatus);
  if (FAILED_JOB_STATUSES.has(normalizedJob)) {
    return 'failed';
  }
  if (normalizedJob === 'canceled') {
    return 'canceled';
  }
  if (normalizedJob === 'processing' || normalizedJob === 'retrying') {
    return 'processing';
  }
  if (normalizedJob === 'pending') {
    return 'pending';
  }

  const normalizedDocument = normalizeStatus(documentStatus);
  if (normalizedDocument === 'failed') {
    return 'failed';
  }
  if (normalizedDocument === 'processing') {
    return 'processing';
  }
  if (normalizedDocument === 'completed') {
    return chunkCount > 0 ? 'ready' : 'failed';
  }
  return 'pending';
}

export function classifyActionableError(error: unknown): ActionableError {
  const details = extractErrorDetails(error);
  let presentation: ErrorPresentation;

  if (isTimeout(details)) {
    presentation = {
      category: 'timeout',
      title: '请求超时',
      message: details.message ?? '服务响应时间过长，请稍后重试。',
      actionLabel: '重新加载',
      retryable: true,
    };
  } else if (isNetworkError(details)) {
    presentation = {
      category: 'network',
      title: '网络连接异常',
      message: details.message ?? '请检查网络连接后重试。',
      actionLabel: '重新加载',
      retryable: true,
    };
  } else {
    presentation = getHttpErrorPresentation(details.status ?? 0, details);
  }

  return {
    ...presentation,
    ...(details.status !== undefined ? { status: details.status } : {}),
    ...(details.requestId ? { requestId: details.requestId } : {}),
  };
}

export function calculateNextWorkspaceAction({
  knowledgeBaseCount,
  documentCount,
  failedJobCount,
  activeJobCount,
  readyDocumentCount,
  chatAvailable,
  hasCompletedQuestion,
  hasAgentKey,
}: WorkspaceProgressFacts): WorkspaceNextAction {
  if (knowledgeBaseCount <= 0) {
    return 'create_knowledge_base';
  }
  if (documentCount <= 0) {
    return 'upload_document';
  }
  if (failedJobCount > 0) {
    return 'resolve_failed_job';
  }
  if (activeJobCount > 0) {
    return 'view_processing';
  }
  if (readyDocumentCount > 0 && !hasCompletedQuestion) {
    return 'start_question';
  }
  if (chatAvailable && !hasAgentKey) {
    return 'connect_agent';
  }
  return 'continue_knowledge_base';
}
