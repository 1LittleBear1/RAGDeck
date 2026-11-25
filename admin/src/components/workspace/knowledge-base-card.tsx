'use client';

import {
  ApiOutlined,
  ArrowRightOutlined,
  ClockCircleOutlined,
  DeleteOutlined,
  FileTextOutlined,
  ShareAltOutlined,
  WarningOutlined,
} from '@ant-design/icons';
import { Button, Card, Space, Tag, Typography } from 'antd';

import {
  formatKnowledgeBaseUpdatedAt,
  getKnowledgeBaseAvailabilityPresentation,
  type WorkspaceKnowledgeBaseItem,
} from './knowledge-base.helpers';

const { Paragraph, Text, Title } = Typography;

export interface KnowledgeBaseCardProps {
  item: WorkspaceKnowledgeBaseItem;
  chatAvailable: boolean;
  deleting?: boolean;
  canDelete?: boolean;
  onPrimaryAction?: (knowledgeBaseId: number) => void;
  onOpen?: (knowledgeBaseId: number) => void;
  onShare?: (knowledgeBaseId: number) => void;
  onDelete?: (knowledgeBaseId: number) => void;
}

/** 单个资料库卡片，整合状态指示、文档数、快捷提问、分享、接入外部 AI 与删除入口。 */
export function KnowledgeBaseCard({
  item,
  chatAvailable,
  deleting = false,
  canDelete = true,
  onPrimaryAction,
  onOpen,
  onShare,
  onDelete,
}: KnowledgeBaseCardProps) {
  const { knowledgeBase, documentCount, activeJobCount, failedJobCount } = item;
  const presentation = getKnowledgeBaseAvailabilityPresentation(item, chatAvailable);

  const actions = [
    <Button
      aria-label="查看详情"
      href={`/knowledge-bases/${knowledgeBase.id}`}
      icon={<ArrowRightOutlined />}
      key="open"
      onClick={() => onOpen?.(knowledgeBase.id)}
      type="link"
    >
      查看详情
    </Button>,
    ...(onShare
      ? [
          <Button
            aria-label="分享"
            icon={<ShareAltOutlined />}
            key="share"
            onClick={() => onShare(knowledgeBase.id)}
            type="link"
          >
            分享
          </Button>,
        ]
      : []),
    <Button
      aria-label="接入 AI"
      href={`/integrations?kb_id=${knowledgeBase.id}`}
      icon={<ApiOutlined />}
      key="connect"
      type="link"
    >
      接入 AI
    </Button>,
    <Button
      aria-label="删除"
      danger
      disabled={!canDelete}
      icon={<DeleteOutlined />}
      key="delete"
      loading={deleting}
      onClick={() => onDelete?.(knowledgeBase.id)}
      title={canDelete ? undefined : '当前角色无权删除资料库'}
      type="link"
    >
      删除
    </Button>,
  ];

  return (
    <Card
      className="workspace-glass workspace-glass--standard h-full rounded-2xl"
      aria-label={`知识库：${knowledgeBase.name}`}
      actions={actions}
    >
      <div className="flex h-full flex-col gap-3.5">
        <div className="flex items-start justify-between gap-3">
          <Title className="!mb-0 min-w-0 break-words" level={4}>
            {knowledgeBase.name}
          </Title>
          <Tag className="mr-0 shrink-0" color={presentation.color}>
            {presentation.label}
          </Tag>
        </div>

        <Paragraph className="!mb-0 line-clamp-2 min-h-10 text-sm opacity-75">
          {knowledgeBase.description || '还没有填写简介，进入详情即可上传文档或粘贴网页链接。'}
        </Paragraph>

        <Space className="min-h-6" size={[6, 6]} wrap>
          {documentCount !== undefined ? (
            <Tag icon={<FileTextOutlined />}>{documentCount} 份文档</Tag>
          ) : null}
          {activeJobCount > 0 ? (
            <Tag color="processing" icon={<ClockCircleOutlined />}>
              {activeJobCount} 个任务处理中
            </Tag>
          ) : null}
          {failedJobCount > 0 ? (
            <Tag color="error" icon={<WarningOutlined />}>
              {failedJobCount} 个失败任务
            </Tag>
          ) : null}
        </Space>

        <div className="mt-auto space-y-2.5 pt-1">
          <div>
            <Text className="block text-xs opacity-75">{presentation.description}</Text>
            <Text className="block text-xs" type="secondary">
              更新时间：{formatKnowledgeBaseUpdatedAt(knowledgeBase.updated_at)}
            </Text>
          </div>
          <Button
            block
            href={presentation.actionHref}
            onClick={() => onPrimaryAction?.(knowledgeBase.id)}
            type="primary"
          >
            {presentation.actionLabel}
          </Button>
        </div>
      </div>
    </Card>
  );
}
