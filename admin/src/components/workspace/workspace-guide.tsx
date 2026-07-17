'use client';

import {
  ApiOutlined,
  CheckCircleOutlined,
  CloudUploadOutlined,
  CommentOutlined,
  DatabaseOutlined,
  QuestionCircleOutlined,
} from '@ant-design/icons';
import { Button, Drawer, Space, Steps, Typography } from 'antd';
import { useState } from 'react';

const { Paragraph, Text, Title } = Typography;

const guideSteps = [
  {
    title: '创建知识库',
    description: '确定资料范围，创建一个用于集中管理内容的知识库。',
    icon: <DatabaseOutlined />,
  },
  {
    title: '上传资料',
    description: '上传真实业务资料，并从知识库详情查看每份资料。',
    icon: <CloudUploadOutlined />,
  },
  {
    title: '等待资料可用',
    description: '关注“等待处理、正在处理、可以提问、处理失败”等文字状态。',
    icon: <CheckCircleOutlined />,
  },
  {
    title: '问答并核对引用',
    description: '资料可用后发起知识问答，并通过引用返回真实证据片段。',
    icon: <CommentOutlined />,
  },
  {
    title: '接入 Agent',
    description: '选择知识库授权范围，创建 API Key，复制配置并完成连接测试。',
    icon: <ApiOutlined />,
  },
] as const;

export interface WorkspaceGuideProps {
  open: boolean;
  onOpen: () => void;
  onDismiss: () => void;
  onComplete: () => void;
}

export function WorkspaceGuide({ open, onOpen, onDismiss, onComplete }: WorkspaceGuideProps) {
  const [current, setCurrent] = useState(0);
  const isLastStep = current === guideSteps.length - 1;

  const openFromStart = () => {
    setCurrent(0);
    onOpen();
  };

  return (
    <>
      <Button icon={<QuestionCircleOutlined />} onClick={openFromStart}>
        新手引导
      </Button>
      <Drawer
        destroyOnHidden
        footer={
          <div className="flex flex-wrap items-center justify-between gap-3">
            <Button onClick={onDismiss}>跳过引导</Button>
            <Space wrap>
              <Button disabled={current === 0} onClick={() => setCurrent((value) => value - 1)}>
                上一步
              </Button>
              {isLastStep ? (
                <Button type="primary" onClick={onComplete}>
                  完成引导
                </Button>
              ) : (
                <Button type="primary" onClick={() => setCurrent((value) => value + 1)}>
                  下一步
                </Button>
              )}
            </Space>
          </div>
        }
        mask={false}
        onClose={onDismiss}
        open={open}
        placement="right"
        title="RAGDeck 新手引导"
        width={480}
      >
        <Space className="w-full" direction="vertical" size={24}>
          <div>
            <Title className="mb-2" level={4}>
              从资料到可接入的知识能力
            </Title>
            <Paragraph className="mb-0 text-slate-600">
              你可以随时跳过，页面功能不会被锁定；之后仍可通过“新手引导”按钮重新打开。
            </Paragraph>
          </div>

          <Steps current={current} direction="vertical" items={[...guideSteps]} />

          <div aria-live="polite" className="rounded-lg bg-slate-50 p-4">
            <Text strong>
              当前步骤 {current + 1}/{guideSteps.length}：{guideSteps[current].title}
            </Text>
            <Paragraph className="mb-0 mt-2 text-slate-600">
              {guideSteps[current].description}
            </Paragraph>
          </div>
        </Space>
      </Drawer>
    </>
  );
}
