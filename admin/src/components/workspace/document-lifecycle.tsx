'use client';

import { useState } from 'react';
import { DeleteOutlined, FileTextOutlined, ReloadOutlined, StopOutlined } from '@ant-design/icons';
import { Button, Card, Space, Tag, Typography } from 'antd';

import type { KBDocument, KBIngestJob } from '@/types/kb';

import {
  formatDocumentLifecycleTime,
  getDocumentLifecyclePresentation,
  getDocumentLifecycleStatus,
  getDocumentPrimaryAction,
  type DocumentLifecycleAction,
} from './document-lifecycle.helpers';
import { DocumentStatusDrawer } from './document-status-drawer';

const { Paragraph, Text, Title } = Typography;

export interface DocumentLifecycleProps {
  document: KBDocument;
  job?: KBIngestJob;
  onOpen?: (document: KBDocument, job?: KBIngestJob) => void;
  onDeleteDocument?: (document: KBDocument) => void;
  onRetryJob?: (job: KBIngestJob, document: KBDocument) => void;
  onCancelJob?: (job: KBIngestJob, document: KBDocument) => void;
  onAction?: (action: DocumentLifecycleAction, document: KBDocument, job?: KBIngestJob) => void;
}

export function DocumentLifecycle({
  document,
  job,
  onOpen,
  onDeleteDocument,
  onRetryJob,
  onCancelJob,
  onAction,
}: DocumentLifecycleProps) {
  const [drawerOpen, setDrawerOpen] = useState(false);
  const status = getDocumentLifecycleStatus(document, job);
  const presentation = getDocumentLifecyclePresentation(document, job);
  const primaryAction = getDocumentPrimaryAction(status);
  const canCancel = job?.status === 'pending';
  const canRetry = Boolean(
    job && (job.status === 'failed' || job.status === 'dead' || job.status === 'canceled')
  );
  const canDelete = status === 'ready' || status === 'failed' || status === 'canceled';

  const openStatus = () => {
    setDrawerOpen(true);
    onOpen?.(document, job);
  };

  return (
    <>
      <Card aria-label={`文档：${document.file_name}`} className="h-full">
        <div className="flex h-full flex-col gap-4">
          <div className="flex flex-wrap items-start justify-between gap-3">
            <Space align="start">
              <FileTextOutlined className="mt-1 text-slate-500" />
              <div>
                <Title className="mb-1 break-all" level={5}>
                  {document.file_name}
                </Title>
                <Text type="secondary">
                  更新时间：{formatDocumentLifecycleTime(document.updated_at)}
                </Text>
              </div>
            </Space>
            <Button aria-label={`查看状态：${presentation.label}`} onClick={openStatus} type="text">
              <Tag className="mr-0" color={presentation.color}>
                {presentation.label}
              </Tag>
            </Button>
          </div>

          <Paragraph className="mb-0 text-slate-600">{presentation.description}</Paragraph>

          <Space className="mt-auto" wrap>
            <Button onClick={openStatus}>查看状态</Button>
            {primaryAction && onAction ? (
              <Button type="primary" onClick={() => onAction(primaryAction.action, document, job)}>
                {primaryAction.label}
              </Button>
            ) : null}
            {canRetry && job && onRetryJob ? (
              <Button
                aria-label="重试"
                icon={<ReloadOutlined />}
                onClick={() => onRetryJob(job, document)}
              >
                重试
              </Button>
            ) : null}
            {canCancel && job && onCancelJob ? (
              <Button
                aria-label="取消任务"
                danger
                icon={<StopOutlined />}
                onClick={() => onCancelJob(job, document)}
              >
                取消任务
              </Button>
            ) : null}
            {canDelete && onDeleteDocument ? (
              <Button
                aria-label="删除文档"
                danger
                icon={<DeleteOutlined />}
                onClick={() => onDeleteDocument(document)}
              >
                删除文档
              </Button>
            ) : null}
          </Space>
        </div>
      </Card>

      <DocumentStatusDrawer
        document={document}
        job={job}
        onAction={onAction}
        onCancelJob={onCancelJob}
        onClose={() => setDrawerOpen(false)}
        onDeleteDocument={onDeleteDocument}
        onRetryJob={onRetryJob}
        open={drawerOpen}
      />
    </>
  );
}

export type { DocumentLifecycleAction } from './document-lifecycle.helpers';
