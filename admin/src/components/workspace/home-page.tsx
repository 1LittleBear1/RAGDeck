'use client';

import { ClockCircleOutlined, DatabaseOutlined, WarningOutlined } from '@ant-design/icons';
import { Button, Card, List, Space, Tag, Typography } from 'antd';

import { PageState } from '@/components/ui/page-state';
import type { KBIngestJob, KnowledgeBase } from '@/types/kb';
import type {
  ActionableError,
  PageStatus,
  WorkspaceNextAction,
  WorkspaceProgressFacts,
} from '@/types/workspace';

import { formatHomeUpdatedAt } from './home.helpers';
import { NextActionCard } from './next-action-card';
import { OnboardingSteps } from './onboarding-steps';

const { Paragraph, Text, Title } = Typography;

export type HomeKnowledgeBase = Pick<KnowledgeBase, 'id' | 'name' | 'description' | 'updated_at'>;

export type HomeTask = Pick<KBIngestJob, 'id' | 'kb_id' | 'status' | 'updated_at'>;

export interface HomePageProps {
  status: PageStatus;
  progress: WorkspaceProgressFacts;
  nextAction: WorkspaceNextAction;
  chatAvailable: boolean;
  knowledgeBases: readonly HomeKnowledgeBase[];
  tasks: readonly HomeTask[];
  error?: ActionableError;
  onRetry?: () => void;
  primaryActionHref?: string;
  onPrimaryAction?: () => void;
}

const actionableTaskStatuses = new Set<HomeTask['status']>([
  'pending',
  'processing',
  'retrying',
  'failed',
  'dead',
]);

function getTaskPresentation(status: HomeTask['status']): {
  label: string;
  color: 'error' | 'processing' | 'warning';
} {
  if (status === 'failed' || status === 'dead') {
    return { label: '处理失败', color: 'error' };
  }
  if (status === 'retrying') {
    return { label: '正在重试', color: 'warning' };
  }
  return { label: status === 'pending' ? '等待处理' : '处理中', color: 'processing' };
}

export function HomePage({
  status,
  progress,
  nextAction,
  chatAvailable,
  knowledgeBases,
  tasks,
  error,
  onRetry,
  primaryActionHref,
  onPrimaryAction,
}: HomePageProps) {
  const recentKnowledgeBases = [...knowledgeBases]
    .sort((left, right) => Date.parse(right.updated_at) - Date.parse(left.updated_at))
    .slice(0, 3);
  const actionableTasks = tasks.filter(({ status: taskStatus }) =>
    actionableTaskStatuses.has(taskStatus)
  );
  const recentKnowledgeBaseId = recentKnowledgeBases[0]?.id;

  const content = (
    <div className="workspace-home-grid grid gap-6 xl:grid-cols-[minmax(0,1fr)_minmax(260px,0.72fr)_minmax(0,1fr)] 2xl:grid-cols-[360px_minmax(400px,1fr)_minmax(400px,0.95fr)]">
      <div className="workspace-home-left-column space-y-6">
        <OnboardingSteps chatAvailable={chatAvailable} progress={progress} />

        <Card className="workspace-glass workspace-glass--standard h-full" title="最近更新的知识库">
          {recentKnowledgeBases.length > 0 ? (
            <List
              dataSource={recentKnowledgeBases}
              renderItem={(knowledgeBase) => (
                <List.Item
                  actions={[
                    <Button
                      href={`/knowledge-bases/${knowledgeBase.id}`}
                      key={`open-${knowledgeBase.id}`}
                      type="link"
                    >
                      查看知识库
                    </Button>,
                  ]}
                >
                  <List.Item.Meta
                    avatar={<DatabaseOutlined className="mt-1 text-lg text-blue-600" />}
                    description={
                      <Space direction="vertical" size={2}>
                        {knowledgeBase.description ? (
                          <Text className="line-clamp-2 text-slate-600">
                            {knowledgeBase.description}
                          </Text>
                        ) : null}
                        <Text type="secondary">
                          更新时间：{formatHomeUpdatedAt(knowledgeBase.updated_at)}
                        </Text>
                      </Space>
                    }
                    title={knowledgeBase.name}
                  />
                </List.Item>
              )}
            />
          ) : (
            <PageState
              description="创建知识库后，最近更新内容会显示在这里。"
              status="empty"
              title="还没有知识库"
            />
          )}
        </Card>
      </div>

      <div
        aria-hidden="true"
        className="workspace-home-subject-safe"
        data-testid="workspace-home-subject-safe"
      />

      <div className="space-y-6">
        <NextActionCard
          action={nextAction}
          chatAvailable={chatAvailable}
          href={primaryActionHref}
          knowledgeBaseId={recentKnowledgeBaseId}
          onClick={onPrimaryAction}
        />

        <Card className="workspace-glass workspace-glass--standard h-full" title="待处理事项">
          {actionableTasks.length > 0 ? (
            <List
              dataSource={actionableTasks}
              renderItem={(task) => {
                const taskPresentation = getTaskPresentation(task.status);
                return (
                  <List.Item
                    actions={[
                      <Button
                        href={`/knowledge-bases/${task.kb_id}?section=tasks`}
                        key={`task-${task.id}`}
                        type="link"
                      >
                        查看任务
                      </Button>,
                    ]}
                  >
                    <List.Item.Meta
                      avatar={
                        taskPresentation.color === 'error' ? (
                          <WarningOutlined className="mt-1 text-lg text-red-500" />
                        ) : (
                          <ClockCircleOutlined className="mt-1 text-lg text-blue-500" />
                        )
                      }
                      description={
                        <Text type="secondary">
                          更新时间：{formatHomeUpdatedAt(task.updated_at)}
                        </Text>
                      }
                      title={
                        <Space wrap>
                          <Text>
                            知识库 #{task.kb_id} · 任务 #{task.id}
                          </Text>
                          <Tag color={taskPresentation.color}>{taskPresentation.label}</Tag>
                        </Space>
                      }
                    />
                  </List.Item>
                );
              }}
            />
          ) : (
            <PageState
              description="当前没有失败或进行中的入库任务。"
              status="empty"
              title="暂无待处理事项"
            />
          )}
        </Card>
      </div>
    </div>
  );

  return (
    <main className="workspace-home-layout mx-auto w-full max-w-[1440px] space-y-6">
      <header className="workspace-home-heading workspace-glass workspace-glass--light w-full rounded-2xl px-5 py-4">
        <Title className="mb-1" level={2}>
          开始
        </Title>
        <Paragraph className="mb-0 text-slate-500">
          从下一项真实任务开始，逐步把资料变成可检索、可接入的知识能力。
        </Paragraph>
      </header>

      <PageState
        error={error}
        loadingRows={9}
        onErrorAction={onRetry}
        status={status === 'empty' ? 'initial' : status}
        title={status === 'loading' ? '正在加载开始页' : undefined}
      >
        {content}
      </PageState>
    </main>
  );
}
