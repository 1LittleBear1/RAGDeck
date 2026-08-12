import type { KnowledgeBase } from '@/types/kb';
import type { KnowledgeBaseAvailability } from '@/types/workspace';

export type KnowledgeBaseAvailabilityFilter = 'all' | KnowledgeBaseAvailability;

export interface WorkspaceKnowledgeBaseItem {
  knowledgeBase: KnowledgeBase;
  availability: KnowledgeBaseAvailability;
  documentCount?: number;
  activeJobCount: number;
  failedJobCount: number;
}

export interface KnowledgeBaseAvailabilityPresentation {
  label: string;
  color: 'default' | 'processing' | 'success' | 'error';
  description: string;
  actionLabel: string;
  actionHref: string;
}

const availabilityOrder: readonly KnowledgeBaseAvailability[] = [
  'empty',
  'processing',
  'ready',
  'needs_attention',
];

export const knowledgeBaseAvailabilityOptions: ReadonlyArray<{
  value: KnowledgeBaseAvailabilityFilter;
  label: string;
}> = [
  { value: 'all', label: '全部状态' },
  { value: 'empty', label: '待上传资料' },
  { value: 'processing', label: '处理中' },
  { value: 'ready', label: '可用' },
  { value: 'needs_attention', label: '需要处理' },
];

/**
 * availability 是服务层基于真实文档与任务事实得到的冻结状态，
 * UI 只负责将其映射为一致的文案和行动，不在这里二次推断。
 */
export function getKnowledgeBaseAvailabilityPresentation(
  item: WorkspaceKnowledgeBaseItem,
  chatAvailable: boolean
): KnowledgeBaseAvailabilityPresentation {
  const { id } = item.knowledgeBase;

  switch (item.availability) {
    case 'empty':
      return {
        label: '待上传资料',
        color: 'default',
        description: '还没有可用资料，请先上传文档。',
        actionLabel: '上传资料',
        actionHref: `/knowledge-bases/${id}`,
      };
    case 'processing':
      return {
        label: '处理中',
        color: 'processing',
        description: '资料正在处理中，可查看任务的真实状态。',
        actionLabel: '查看进度',
        actionHref: `/knowledge-bases/${id}?section=tasks`,
      };
    case 'ready':
      return chatAvailable
        ? {
            label: '可用',
            color: 'success',
            description: '知识库已有可用资料，可以开始提问。',
            actionLabel: '去提问',
            actionHref: `/chat?kb_id=${id}`,
          }
        : {
            label: '可用',
            color: 'success',
            description: '知识问答尚未开放，可先查看真实检索证据。',
            actionLabel: '查看证据',
            actionHref: `/retrieval-lab?kb_id=${id}`,
          };
    case 'needs_attention':
      return {
        label: '需要处理',
        color: 'error',
        description: '存在失败任务，请先查看原因并处理。',
        actionLabel: '处理失败',
        actionHref: `/knowledge-bases/${id}?section=tasks`,
      };
  }
}

function updatedAtTimestamp(item: WorkspaceKnowledgeBaseItem): number {
  const timestamp = Date.parse(item.knowledgeBase.updated_at);
  return Number.isFinite(timestamp) ? timestamp : 0;
}

/** 名称搜索会统一去除首尾空白并忽略大小写，结果按更新时间从近到远排列。 */
export function filterAndSortKnowledgeBases(
  items: readonly WorkspaceKnowledgeBaseItem[],
  search: string,
  availability: KnowledgeBaseAvailabilityFilter
): WorkspaceKnowledgeBaseItem[] {
  const normalizedSearch = search.trim().toLocaleLowerCase('zh-CN');

  return items
    .filter((item) => {
      const matchesName = item.knowledgeBase.name
        .toLocaleLowerCase('zh-CN')
        .includes(normalizedSearch);
      const matchesAvailability = availability === 'all' || item.availability === availability;
      return matchesName && matchesAvailability;
    })
    .sort((left, right) => updatedAtTimestamp(right) - updatedAtTimestamp(left));
}

export function isKnowledgeBaseAvailability(
  value: string
): value is KnowledgeBaseAvailabilityFilter {
  return value === 'all' || availabilityOrder.some((availability) => availability === value);
}

export function formatKnowledgeBaseUpdatedAt(updatedAt: string): string {
  const timestamp = Date.parse(updatedAt);
  if (!Number.isFinite(timestamp)) {
    return updatedAt;
  }

  return new Intl.DateTimeFormat('zh-CN', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
  }).format(new Date(timestamp));
}
