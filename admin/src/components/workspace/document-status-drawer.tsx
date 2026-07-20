'use client';

import { DeleteOutlined, ReloadOutlined, StopOutlined } from '@ant-design/icons';
import { Alert, Button, Descriptions, Drawer, Space, Tag, Typography } from 'antd';

import type { KBDocument, KBIngestJob } from '@/types/kb';

import {
  formatDocumentLifecycleTime,
  getDocumentFailurePresentation,
  getDocumentLifecyclePresentation,
  getDocumentLifecycleStatus,
  getDocumentPrimaryAction,
  type DocumentLifecycleAction,
} from './document-lifecycle.helpers';

const { Paragraph, Text } = Typography;

export interface DocumentStatusDrawerProps {
  open: boolean;
  document: KBDocument;
  job?: KBIngestJob;
  onClose: () => void;
  onDeleteDocument?: (document: KBDocument) => void;
  onRetryJob?: (job: KBIngestJob, document: KBDocument) => void;
  onCancelJob?: (job: KBIngestJob, document: KBDocument) => void;
  onAction?: (action: DocumentLifecycleAction, document: KBDocument, job?: KBIngestJob) => void;
}

export function DocumentStatusDrawer({
  open,
  document,
  job,
  onClose,
  onDeleteDocument,
  onRetryJob,
  onCancelJob,
  onAction,
}: DocumentStatusDrawerProps) {
  const status = getDocumentLifecycleStatus(document, job);
  const presentation = getDocumentLifecyclePresentation(document, job);
  const failure = status === 'failed' ? getDocumentFailurePresentation(document, job) : undefined;
  const primaryAction = getDocumentPrimaryAction(status);
  const canCancel = job?.status === 'pending';
  const canRetry = Boolean(
    job && (job.status === 'failed' || job.status === 'dead' || job.status === 'canceled')
  );
  const canDelete = status === 'ready' || status === 'failed' || status === 'canceled';

  return (
    <Drawer
      destroyOnHidden
      open={open}
      onClose={onClose}
      title="文档处理状态"
      width={520}
      footer={
        <Space wrap>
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
      }
    >
      <Space className="w-full" direction="vertical" size={20}>
        <div>
          <Text type="secondary">当前用户状态</Text>
          <div className="mt-2">
            <Tag color={presentation.color}>{presentation.label}</Tag>
          </div>
          <Paragraph className="mb-0 mt-2">{presentation.description}</Paragraph>
        </div>

        <Descriptions bordered column={1} size="small" title="后端事实">
          <Descriptions.Item label="文档状态">{document.status}</Descriptions.Item>
          <Descriptions.Item label="任务状态">{job?.status ?? '暂未返回'}</Descriptions.Item>
          <Descriptions.Item label="文档创建时间">
            {formatDocumentLifecycleTime(document.created_at)}
          </Descriptions.Item>
          <Descriptions.Item label="文档更新时间">
            {formatDocumentLifecycleTime(document.updated_at)}
          </Descriptions.Item>
          {job ? (
            <>
              <Descriptions.Item label="任务创建时间">
                {formatDocumentLifecycleTime(job.created_at)}
              </Descriptions.Item>
              <Descriptions.Item label="开始时间">
                {formatDocumentLifecycleTime(job.started_at)}
              </Descriptions.Item>
              <Descriptions.Item label="完成时间">
                {formatDocumentLifecycleTime(job.finished_at)}
              </Descriptions.Item>
              <Descriptions.Item label="任务更新时间">
                {formatDocumentLifecycleTime(job.updated_at)}
              </Descriptions.Item>
            </>
          ) : null}
        </Descriptions>

        {failure ? (
          <Alert
            showIcon
            type="error"
            message={failure.category}
            description={
              <Space direction="vertical" size={4}>
                <Text>{failure.description}</Text>
                {failure.errorCode ? (
                  <Text>
                    错误标识：<Text code>{failure.errorCode}</Text>
                  </Text>
                ) : null}
              </Space>
            }
          />
        ) : null}

        <Alert
          showIcon
          type={status === 'failed' ? 'warning' : 'info'}
          message="建议动作"
          description={failure?.suggestedAction ?? presentation.suggestedAction}
        />

        <Text type="secondary">
          为保护系统与数据安全，页面默认不展示堆栈、存储路径和内部诊断详情。
        </Text>
      </Space>
    </Drawer>
  );
}
