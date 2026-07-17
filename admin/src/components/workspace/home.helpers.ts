import type { WorkspaceNextAction, WorkspaceProgressFacts } from '@/types/workspace';

export interface WorkspaceActionPresentation {
  title: string;
  description: string;
  label: string;
  href: string;
}

export interface WorkspaceActionContext {
  chatAvailable: boolean;
  knowledgeBaseId?: number;
}

export type OnboardingStepStatus = 'wait' | 'process' | 'finish';

export interface OnboardingStepView {
  key: 'knowledge-base' | 'document' | 'question' | 'agent';
  title: string;
  description: string;
  status: OnboardingStepStatus;
}

function knowledgeBaseHref(knowledgeBaseId?: number): string {
  return knowledgeBaseId === undefined ? '/knowledge-bases' : `/knowledge-bases/${knowledgeBaseId}`;
}

/**
 * 将领域层的下一步行动映射为真实可访问的产品文案和路径。
 * Chat 契约未就绪时只提供证据预览，不把检索结果描述成自然语言回答。
 */
export function mapWorkspaceNextAction(
  action: WorkspaceNextAction,
  { chatAvailable, knowledgeBaseId }: WorkspaceActionContext
): WorkspaceActionPresentation {
  const kbHref = knowledgeBaseHref(knowledgeBaseId);

  switch (action) {
    case 'create_knowledge_base':
      return {
        title: '创建第一个知识库',
        description: '先建立一个知识库，再上传可检索的业务资料。',
        label: '创建知识库',
        href: '/knowledge-bases',
      };
    case 'upload_document':
      return {
        title: '上传第一份资料',
        description: '把真实资料加入知识库，系统会显示后续处理状态。',
        label: '上传资料',
        href: kbHref,
      };
    case 'resolve_failed_job':
      return {
        title: '处理失败的入库任务',
        description: '先查看失败原因并决定重试或调整资料，再继续使用知识库。',
        label: '处理失败任务',
        href: kbHref,
      };
    case 'view_processing':
      return {
        title: '资料正在处理中',
        description: '查看任务的真实状态；完成前不会展示推算进度。',
        label: '查看处理状态',
        href: kbHref,
      };
    case 'start_question':
      return chatAvailable
        ? {
            title: '用知识库开始提问',
            description: '基于已经可用的资料发起一次知识问答。',
            label: '开始提问',
            href: '/chat',
          }
        : {
            title: '预览知识库证据',
            description: '知识问答尚未启用，先查看真实检索结果与证据。',
            label: '打开证据预览',
            href: '/retrieval-lab',
          };
    case 'connect_agent':
      return {
        title: '把知识库接入 Agent',
        description: '进入接入向导，按已开放的方式配置知识库访问。',
        label: '接入 Agent',
        href: '/integrations',
      };
    case 'continue_knowledge_base':
      return {
        title: '继续维护知识库',
        description: '查看最近使用的知识库，继续补充或维护资料。',
        label: '进入知识库',
        href: kbHref,
      };
  }
}

export function buildOnboardingSteps(
  progress: WorkspaceProgressFacts,
  chatAvailable: boolean
): OnboardingStepView[] {
  const hasKnowledgeBase = progress.knowledgeBaseCount > 0;
  const hasDocument = progress.documentCount > 0;
  const hasQuestionResult = progress.hasCompletedQuestion;

  return [
    {
      key: 'knowledge-base',
      title: '创建知识库',
      description: '确定资料边界',
      status: hasKnowledgeBase ? 'finish' : 'process',
    },
    {
      key: 'document',
      title: '上传资料',
      description: '等待资料可用',
      status: hasDocument ? 'finish' : hasKnowledgeBase ? 'process' : 'wait',
    },
    {
      key: 'question',
      title: chatAvailable ? '知识问答' : '证据预览',
      description: chatAvailable ? '验证回答与引用' : '验证真实检索证据',
      status: hasQuestionResult ? 'finish' : hasDocument ? 'process' : 'wait',
    },
    {
      key: 'agent',
      title: '接入 Agent',
      description: '配置应用调用',
      status: progress.hasAgentKey ? 'finish' : hasQuestionResult ? 'process' : 'wait',
    },
  ];
}

export function formatHomeUpdatedAt(updatedAt: string): string {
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
