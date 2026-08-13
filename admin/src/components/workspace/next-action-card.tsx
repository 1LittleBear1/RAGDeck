'use client';

import { ArrowRightOutlined } from '@ant-design/icons';
import { Button, Card, Typography } from 'antd';

import type { WorkspaceNextAction } from '@/types/workspace';

import { mapWorkspaceNextAction } from './home.helpers';

const { Paragraph, Text, Title } = Typography;

export interface NextActionCardProps {
  action: WorkspaceNextAction;
  chatAvailable: boolean;
  knowledgeBaseId?: number;
  href?: string;
  onClick?: () => void;
}

export function NextActionCard({
  action,
  chatAvailable,
  knowledgeBaseId,
  href,
  onClick,
}: NextActionCardProps) {
  const presentation = mapWorkspaceNextAction(action, { chatAvailable, knowledgeBaseId });
  const resolvedHref = href ?? (onClick ? undefined : presentation.href);

  return (
    <Card className="workspace-glass workspace-glass--accent border-0 shadow-sm">
      <div className="flex flex-col items-start justify-between gap-5 sm:flex-row sm:items-center">
        <div>
          <Text className="text-sm font-medium text-violet-700">建议下一步</Text>
          <Title className="mb-2 mt-1 text-slate-950" level={3}>
            {presentation.title}
          </Title>
          <Paragraph className="mb-0 max-w-2xl text-slate-700">
            {presentation.description}
          </Paragraph>
        </div>
        <Button
          aria-label={`主要行动：${presentation.label}`}
          href={resolvedHref}
          icon={<ArrowRightOutlined />}
          onClick={onClick}
          size="large"
          type="primary"
        >
          {presentation.label}
        </Button>
      </div>
    </Card>
  );
}
