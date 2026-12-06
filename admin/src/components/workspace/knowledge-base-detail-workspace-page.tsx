'use client';

import { useState, type DragEvent } from 'react';
import {
  ApiOutlined,
  ArrowLeftOutlined,
  BookOutlined,
  CloudUploadOutlined,
  ExperimentOutlined,
  FileAddOutlined,
  GlobalOutlined,
  MessageOutlined,
  ReloadOutlined,
  ShareAltOutlined,
} from '@ant-design/icons';
import {
  Button,
  Card,
  Descriptions,
  Empty,
  Form,
  Input,
  List,
  Space,
  Tabs,
  Tag,
  Typography,
} from 'antd';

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
  importingUrl?: boolean;
  quickUploading?: boolean;
  onRetry?: () => void;
  onUpload?: () => void;
  onQuickUploadFile?: (file: File) => void;
  onImportUrl?: (payload: { url: string; title?: string }) => Promise<boolean> | void;
  onOpenShare?: () => void;
  onInspectDocument?: (document: KBDocument) => void;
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
    processing: '正在整理',
    completed: '已就绪',
    failed: '处理失败',
    retrying: '重试中',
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

/**
 * 资料库详情工作台：
 * - 顶部集成柔和拖拽上传区 + 粘贴网页链接导入 Tab
 * - 右上角提供「去提问」「分享给朋友」「接入外部 AI」「去证据预览」快捷入口
 * - 文档列表支持一键透视章节目录与整理后的段落预览
 */
export function KnowledgeBaseDetailWorkspacePage({
  knowledgeBase,
  documents,
  jobs,
  status,
  error,
  importingUrl = false,
  quickUploading = false,
  onRetry,
  onUpload,
  onQuickUploadFile,
  onImportUrl,
  onOpenShare,
  onInspectDocument,
  onDeleteDocument,
  onRetryJob,
  onCancelJob,
  onOpenLifecycle,
}: KnowledgeBaseDetailWorkspacePageProps) {
  const [urlForm] = Form.useForm<{ url: string; title?: string }>();
  const [draggingFile, setDraggingFile] = useState(false);

  const documentById = new Map(documents.map((document) => [document.id, document]));

  const handleQuickFileList = (files: FileList | null) => {
    const file = files?.[0];
    if (!file) {
      return;
    }
    if (onQuickUploadFile) {
      onQuickUploadFile(file);
    } else {
      onUpload?.();
    }
  };

  const handleDrop = (event: DragEvent<HTMLDivElement>) => {
    event.preventDefault();
    setDraggingFile(false);
    handleQuickFileList(event.dataTransfer.files);
  };

  const handleSubmitUrl = async (values: { url: string; title?: string }) => {
    if (!onImportUrl) {
      return;
    }
    const ok = await onImportUrl(values);
    if (ok) {
      urlForm.resetFields();
    }
  };

  const documentsContent =
    documents.length === 0 ? (
      <Empty
        description={
          <Space direction="vertical" size={8}>
            <Text strong>还没有资料</Text>
            <Text type="secondary">拖入第一份文档或粘贴网页链接，整理完成后就能直接提问。</Text>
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
              <div className="space-y-2">
                <DocumentLifecycle
                  document={document}
                  job={job}
                  onCancelJob={onCancelJob}
                  onDeleteDocument={onDeleteDocument}
                  onOpen={onOpenLifecycle}
                  onRetryJob={onRetryJob}
                />
                {onInspectDocument ? (
                  <div className="flex justify-end">
                    <Button
                      icon={<BookOutlined />}
                      size="small"
                      type="link"
                      onClick={() => onInspectDocument(document)}
                    >
                      查看目录与段落
                    </Button>
                  </div>
                ) : null}
              </div>
            </List.Item>
          );
        }}
      />
    );

  const jobsContent =
    jobs.length === 0 ? (
      <Empty
        description={
          documents.length === 0 ? '还没有处理记录，请先上传资料。' : '当前没有可展示的处理任务。'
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
    <main className="mx-auto w-full max-w-7xl space-y-5">
      <header className="workspace-glass workspace-glass--light space-y-3 rounded-2xl px-5 py-4">
        <Button href="/knowledge-bases" icon={<ArrowLeftOutlined />} className="px-0" type="link">
          返回列表
        </Button>
        <div className="flex flex-wrap items-start justify-between gap-4">
          <div className="min-w-0">
            <Title className="!mb-1 break-words" level={3}>
              {knowledgeBase.name}
            </Title>
            <Paragraph type="secondary" className="!mb-0 text-sm">
              {knowledgeBase.description || '上传文档或粘贴网页链接，整理完成后即可随时问答。'}
            </Paragraph>
          </div>
          <Space size={[8, 8]} wrap>
            <Button
              href={`/chat?kb_id=${knowledgeBase.id}`}
              icon={<MessageOutlined />}
              type="primary"
            >
              去提问
            </Button>
            {onOpenShare ? (
              <Button icon={<ShareAltOutlined />} onClick={onOpenShare}>
                分享给朋友
              </Button>
            ) : null}
            <Button href={`/integrations?kb_id=${knowledgeBase.id}`} icon={<ApiOutlined />}>
              接入外部 AI
            </Button>
            <Button href={`/retrieval-lab?kb_id=${knowledgeBase.id}`} icon={<ExperimentOutlined />}>
              去证据预览
            </Button>
            <Button icon={<FileAddOutlined />} onClick={onUpload}>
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
        <Space direction="vertical" size={16} className="w-full">
          {/* 顶部大号柔和入库区：支持拖拽文件 + 粘贴网页链接 */}
          <Card className="workspace-glass workspace-glass--standard rounded-2xl">
            <Tabs
              items={[
                {
                  key: 'upload-file',
                  label: (
                    <Space size={6}>
                      <CloudUploadOutlined />
                      <span>上传文档</span>
                    </Space>
                  ),
                  children: (
                    <div
                      role="button"
                      tabIndex={0}
                      className={`flex flex-col items-center justify-center rounded-xl border-2 border-dashed px-6 py-7 text-center transition-colors ${
                        draggingFile
                          ? 'border-blue-500 bg-blue-500/10'
                          : 'border-slate-300/70 hover:border-blue-400'
                      }`}
                      onClick={() => onUpload?.()}
                      onDragLeave={() => setDraggingFile(false)}
                      onDragOver={(event) => {
                        event.preventDefault();
                        setDraggingFile(true);
                      }}
                      onDrop={handleDrop}
                      onKeyDown={(event) => {
                        if (event.key === 'Enter' || event.key === ' ') {
                          event.preventDefault();
                          onUpload?.();
                        }
                      }}
                    >
                      <CloudUploadOutlined className="mb-2 text-3xl text-blue-500" aria-hidden />
                      <div className="text-sm font-medium">
                        {quickUploading ? '正在提交上传…' : '把文件拖到这里，或点击选择文件'}
                      </div>
                      <Text type="secondary" className="mt-1 text-xs">
                        支持 PDF、Word、Markdown、TXT，整理完成后即可在对话中直接引用
                      </Text>
                    </div>
                  ),
                },
                {
                  key: 'import-url',
                  label: (
                    <Space size={6}>
                      <GlobalOutlined />
                      <span>粘贴网页链接</span>
                    </Space>
                  ),
                  children: (
                    <Form<{ url: string; title?: string }>
                      form={urlForm}
                      layout="vertical"
                      onFinish={(values) => void handleSubmitUrl(values)}
                    >
                      <div className="grid grid-cols-1 gap-3 md:grid-cols-[minmax(0,2fr)_minmax(0,1fr)_auto] md:items-end">
                        <Form.Item
                          className="mb-0"
                          label="网页地址"
                          name="url"
                          rules={[
                            { required: true, message: '请粘贴有效的网页链接' },
                            { type: 'url', message: '请输入以 http:// 或 https:// 开头的链接' },
                          ]}
                        >
                          <Input
                            aria-label="网页链接地址"
                            placeholder="https://example.com/docs/guide"
                          />
                        </Form.Item>
                        <Form.Item className="mb-0" label="自定义标题（可选）" name="title">
                          <Input aria-label="网页自定义标题" placeholder="留空则自动读取网页标题" />
                        </Form.Item>
                        <Button
                          htmlType="submit"
                          icon={<GlobalOutlined />}
                          loading={importingUrl}
                          type="primary"
                        >
                          导入网页
                        </Button>
                      </div>
                    </Form>
                  ),
                },
              ]}
            />
          </Card>

          <Card className="workspace-glass workspace-glass--standard rounded-2xl">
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
        </Space>
      </PageState>
    </main>
  );
}
