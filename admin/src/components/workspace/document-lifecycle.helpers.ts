import { mapDocumentLifecycleStatus } from '@/services/workspace/workspace.helpers';
import type { KBDocument, KBIngestJob } from '@/types/kb';
import type { DocumentLifecycleStatus } from '@/types/workspace';

export type DocumentLifecycleAction = 'ask_question' | 'view_document' | 'reupload';

export interface DocumentLifecyclePresentation {
  label: string;
  color: string;
  description: string;
  suggestedAction: string;
}

export interface DocumentFailurePresentation {
  category: string;
  description: string;
  suggestedAction: string;
  errorCode?: string;
}

const LIFECYCLE_PRESENTATIONS: Record<DocumentLifecycleStatus, DocumentLifecyclePresentation> = {
  pending: {
    label: '等待处理',
    color: 'default',
    description: '资料已进入处理队列，完成前暂不能用于问答。',
    suggestedAction: '请稍后查看状态；如不再需要，可取消任务。',
  },
  processing: {
    label: '正在处理',
    color: 'processing',
    description: '系统正在处理资料，完成前暂不能用于问答。',
    suggestedAction: '请稍后查看状态，无需重复上传。',
  },
  ready: {
    label: '可以提问',
    color: 'success',
    description: '资料已完成入库，可以参与知识库问答。',
    suggestedAction: '可以开始提问，或查看资料内容。',
  },
  failed: {
    label: '处理失败',
    color: 'error',
    description: '资料未能完成入库，当前不会参与问答。',
    suggestedAction: '请查看失败分类，修正资料后重试或重新上传。',
  },
  canceled: {
    label: '已取消',
    color: 'default',
    description: '处理任务已取消，资料当前不能用于问答。',
    suggestedAction: '如仍需使用该资料，请重新上传或重试。',
  },
};

interface FailureRule {
  pattern: RegExp;
  category: string;
  description: string;
  suggestedAction: string;
}

const FAILURE_RULES: readonly FailureRule[] = [
  {
    pattern: /unsupported|format|mime|file[_-]?type/i,
    category: '文件格式不支持',
    description: '系统无法读取当前文件格式或文件类型。',
    suggestedAction: '请转换为支持的文件格式后重新上传。',
  },
  {
    pattern: /parse|extract|decode|corrupt|document/i,
    category: '文件解析失败',
    description: '系统未能从文件中提取可入库的文本。',
    suggestedAction: '请确认文件可以正常打开且内容完整，然后重试或重新上传。',
  },
  {
    pattern: /embed|vectori[sz]e|embedding/i,
    category: '向量化失败',
    description: '文本已进入处理流程，但未能完成向量化。',
    suggestedAction: '建议稍后重试；如持续失败，请联系管理员检查向量化服务。',
  },
  {
    pattern: /milvus|vector[_-]?(write|store)|index|storage/i,
    category: '知识写入失败',
    description: '资料未能写入知识库索引。',
    suggestedAction: '建议稍后重试；如持续失败，请联系管理员检查存储服务。',
  },
  {
    pattern: /timeout|deadline|timed[_ -]?out/i,
    category: '处理超时',
    description: '资料处理时间超过系统限制。',
    suggestedAction: '可稍后重试；文件较大时，建议拆分后重新上传。',
  },
  {
    pattern: /quota|limit|too[_ -]?large|size/i,
    category: '容量或配额受限',
    description: '文件大小、内容量或当前配额超过限制。',
    suggestedAction: '请缩小或拆分文件，并确认可用配额后重新上传。',
  },
  {
    pattern: /permission|forbidden|unauthori[sz]ed|access[_ -]?denied/i,
    category: '权限不足',
    description: '处理任务缺少所需的访问权限。',
    suggestedAction: '请联系管理员确认知识库和存储权限后重试。',
  },
];

function getFailureFact(document: KBDocument, job?: KBIngestJob): string {
  return [job?.last_error_code, job?.error_msg, document.error_msg].filter(Boolean).join(' ');
}

function getPublicErrorCode(job?: KBIngestJob): string | undefined {
  const code = job?.last_error_code?.trim();
  if (!code || code.length > 80 || !/^[A-Za-z0-9._:-]+$/.test(code)) {
    return undefined;
  }
  return code;
}

export function getDocumentLifecycleStatus(
  document: KBDocument,
  job?: KBIngestJob
): DocumentLifecycleStatus {
  return mapDocumentLifecycleStatus({
    documentStatus: document.status,
    chunkCount: document.chunk_count,
    jobStatus: job?.status,
  });
}

export function getDocumentLifecyclePresentation(
  document: KBDocument,
  job?: KBIngestJob
): DocumentLifecyclePresentation {
  return LIFECYCLE_PRESENTATIONS[getDocumentLifecycleStatus(document, job)];
}

export function getDocumentFailurePresentation(
  document: KBDocument,
  job?: KBIngestJob
): DocumentFailurePresentation {
  const failureFact = getFailureFact(document, job);
  const matchedRule = FAILURE_RULES.find(({ pattern }) => pattern.test(failureFact));

  if (matchedRule) {
    return {
      category: matchedRule.category,
      description: matchedRule.description,
      suggestedAction: matchedRule.suggestedAction,
      errorCode: getPublicErrorCode(job),
    };
  }

  return {
    category: '暂未获得明确失败原因',
    description: '后端未返回可识别的公开错误分类，资料当前不会参与问答。',
    suggestedAction: '可先重试；如仍然失败，请记录任务 ID 并联系管理员排查。',
    errorCode: getPublicErrorCode(job),
  };
}

export function formatDocumentLifecycleTime(value?: string): string {
  if (!value) {
    return '暂未返回';
  }

  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return value;
  }

  return new Intl.DateTimeFormat('zh-CN', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: false,
  }).format(date);
}

export function getDocumentPrimaryAction(
  status: DocumentLifecycleStatus
): { action: DocumentLifecycleAction; label: string } | undefined {
  if (status === 'ready') {
    return { action: 'ask_question', label: '去提问' };
  }
  if (status === 'failed' || status === 'canceled') {
    return { action: 'reupload', label: '重新上传' };
  }
  return undefined;
}
