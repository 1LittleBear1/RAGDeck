'use client';

import {
  ArrowLeftOutlined,
  ExperimentOutlined,
  FileAddOutlined,
  ReloadOutlined,
} from '@ant-design/icons';
import { Button, Card, Descriptions, Empty, List, Space, Tabs, Tag, Typography } from 'antd';

import { PageState } from '@/components/ui/page-state';
import type { KBDocument, KBIngestJob, KnowledgeBase } from '@/types/kb';
import type { ActionableError, PageStatus } from '@/types/workspace';

import { DocumentLifecycle } from './document-lifecycle';

const { Paragraph, Text, Title } = Typography;

export interface KnowledgeBaseDetailWorkspacePageProps {
  knowledgeBase: KnowledgeBase;
  documents: readonly KBDocument[];
  jobs: readonly KBIngestJob[];
  status: PageStatus;
  error?: ActionableError;
  onRetry?: () => void;
  onUpload?: () => void;
  onDeleteDocument?: (document: KBDocument) => void;
  onRetryJob?: (job: KBIngestJob, document: KBDocument) => void;
  onCancelJob?: (job: KBIngestJob, document: KBDocument) => void;
  onOpenLifecycle?: (document: KBDocument, job?: KBIngestJob) => void;
}

function findDocumentJob(document: KBDocument, jobs: readonly KBIngestJob[]) {
  if (document.last_ingest_job_id !== undefined) {
    const lastJob = jobs.find((job) => job.id === document.last_ingest_job_id);
    if (lastJob) {
      return lastJob;
    }
  }

  return [...jobs]
    .filter((job) => job.document_id === document.id)
    .sort((left, right) => Date.parse(right.updated_at) - Date.parse(left.updated_at))[0];
}

function formatTime(value?: string) {
  if (!value) {
    return '未提供';
  }

  const timestamp = Date.parse(value);
  return Number.isNaN(timestamp)
    ? value
    : new Date(timestamp).toLocaleString('zh-CN', { hour12: false });
}

function getJobStatusLabel(status: KBIngestJob['status']) {
  const labels: Record<KBIngestJob['status'], string> = {
    pending: '等待处理',
    processing: '正在处理',
    completed: '处理完成',
    failed: '处理失败',
    retrying: '正在重试',
    dead: '处理失败',
    canceled: '已取消',
  };

  return labels[status];
}

function getJobStatusColor(status: KBIngestJob['status']) {
  if (status === 'completed') return 'success';
  if (status === 'processing' || status === 'retrying') return 'processing';
  if (status === 'failed' || status === 'dead') return 'error';
  return 'default';
}

export function KnowledgeBaseDetailWorkspacePage({
  knowledgeBase,
  documents,
  jobs,
  status,
  error,
  onRetry,
  onUpload,
  onDeleteDocument,
  onRetryJob,
  onCancelJob,
  onOpenLifecycle,
}: KnowledgeBaseDetailWorkspacePageProps) {
  const documentById = new Map(documents.map((document) => [document.id, document]));

  const documentsContent =
    documents.length === 0 ? (
      <Empty
        description={
          <Space direction="vertical" size={8}>
            <Text strong>还没有资料</Text>
            <Text type="secondary">上传第一份资料后，可在这里查看真实处理状态。</Text>
            <Button icon={<FileAddOutlined />} onClick={onUpload} type="primary">
              上传资料
            </Button>
          </Space>
        }
        image={Empty.PRESENTED_IMAGE_SIMPLE}
      />
    ) : (
      <List
        dataSource={[...documents]}
        renderItem={(document) => {
          const job = findDocumentJob(document, jobs);
          return (
            <List.Item className="block px-0">
              <DocumentLifecycle
                document={document}
                job={job}
                onCancelJob={onCancelJob}
                onDeleteDocument={onDeleteDocument}
                onOpen={onOpenLifecycle}
                onRetryJob={onRetryJob}
              />
            </List.Item>
          );
        }}
      />
    );

  const jobsContent =
    jobs.length === 0 ? (
      <Empty
        description={
          documents.length === 0 ? '还没有入库任务，请先上传资料。' : '当前没有可展示的入库任务。'
        }
        image={Empty.PRESENTED_IMAGE_SIMPLE}
      />
    ) : (
      <List
        dataSource={[...jobs]}
        renderItem={(job) => {
          const document = documentById.get(job.document_id);
          const canRetry =
            document !== undefined && (job.status === 'failed' || job.status === 'dead');
          const canCancel =
            document !== undefined &&
            (job.status === 'pending' || job.status === 'processing' || job.status === 'retrying');

          return (
            <List.Item
              actions={[
                <Button
                  disabled={!canRetry}
                  key="retry"
                  onClick={() => {
                    if (document && canRetry) onRetryJob?.(job, document);
                  }}
                  type="link"
                >
                  重试
                </Button>,
                <Button
                  danger
                  disabled={!canCancel}
                  key="cancel"
                  onClick={() => {
                    if (document && canCancel) onCancelJob?.(job, document);
                  }}
                  type="link"
                >
                  取消
                </Button>,
              ]}
            >
              <List.Item.Meta
                description={
                  <Descriptions className="mt-3" column={{ xs: 1, sm: 2, lg: 3 }} size="small">
                    <Descriptions.Item label="原始状态">{job.status}</Descriptions.Item>
                    <Descriptions.Item label="创建时间">
                      {formatTime(job.created_at)}
                    </Descriptions.Item>
                    <Descriptions.Item label="开始时间">
                      {formatTime(job.started_at)}
                    </Descriptions.Item>
                    <Descriptions.Item label="结束时间">
                      {formatTime(job.finished_at)}
                    </Descriptions.Item>
                    <Descriptions.Item label="重试次数">{job.retry_count}</Descriptions.Item>
                  </Descriptions>
                }
                title={
                  <Space size={[8, 8]} wrap>
                    <Text strong>{document?.file_name ?? `资料 #${job.document_id}`}</Text>
                    <Tag color={getJobStatusColor(job.status)}>{getJobStatusLabel(job.status)}</Tag>
                    <Text type="secondary">任务 #{job.id}</Text>
                  </Space>
                }
              />
            </List.Item>
          );
        }}
      />
    );

  return (
    <main className="mx-auto w-full max-w-7xl space-y-6">
      <header className="space-y-4">
        <Button href="/knowledge-bases" icon={<ArrowLeftOutlined />} type="link">
          返回列表
        </Button>
        <div className="flex flex-wrap items-start justify-between gap-4">
          <div className="min-w-0">
            <Title className="mb-1 break-words" level={2}>
              {knowledgeBase.name}
            </Title>
            <Paragraph className="mb-0 text-slate-500">
              {knowledgeBase.description || '查看资料何时可用，并处理失败或等待中的入库任务。'}
            </Paragraph>
          </div>
          <Space size={[8, 8]} wrap>
            <Button href={`/retrieval-lab?kb_id=${knowledgeBase.id}`} icon={<ExperimentOutlined />}>
              去证据预览
            </Button>
            <Button icon={<FileAddOutlined />} onClick={onUpload} type="primary">
              上传资料
            </Button>
          </Space>
        </div>
      </header>

      <PageState
        error={error}
        loadingRows={7}
        onErrorAction={onRetry}
        status={status === 'empty' ? 'initial' : status}
        title={status === 'loading' ? '正在加载知识库详情' : undefined}
      >
        <Card>
          <Tabs
            items={[
              {
                key: 'documents',
                label: `资料（${documents.length}）`,
                children: documentsContent,
              },
              {
                key: 'jobs',
                label: `入库任务（${jobs.length}）`,
                children: jobsContent,
              },
            ]}
          />
          {status === 'partial' && onRetry ? (
            <Button icon={<ReloadOutlined />} onClick={onRetry}>
              重新加载
            </Button>
          ) : null}
        </Card>
      </PageState>
    </main>
  );
}
