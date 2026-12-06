'use client';

import { Steps, Typography } from 'antd';

import type { WorkspaceProgressFacts } from '@/types/workspace';

import { buildOnboardingSteps } from './home.helpers';

const { Title, Text } = Typography;

export interface OnboardingStepsProps {
  progress: WorkspaceProgressFacts;
  chatAvailable: boolean;
}

export function OnboardingSteps({ progress, chatAvailable }: OnboardingStepsProps) {
  const steps = buildOnboardingSteps(progress, chatAvailable);

  return (
    <section
      aria-labelledby="onboarding-title"
      className="workspace-glass workspace-glass--strong rounded-2xl p-5"
    >
      <div className="mb-5">
        <Title className="mb-1" id="onboarding-title" level={4}>
          从资料到应用
        </Title>
        <Text type="secondary">四步快速上手，把文档变成可溯源的 AI 知识库。</Text>
      </div>
      <Steps
        direction="vertical"
        items={steps.map(({ key, title, description, status }) => ({
          key,
          title,
          description,
          status,
        }))}
        responsive
        size="small"
      />
    </section>
  );
}
