import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';

import { KnowledgeBaseDetailWorkspacePage } from '@/components/workspace/knowledge-base-detail-workspace-page';
import type { KBDocument, KBIngestJob, KnowledgeBase } from '@/types/kb';

const knowledgeBase: KnowledgeBase = {
  id: 7,
  name: '客服知识库',
  description: '用于回答售后政策问题',
  status: 'active',
  created_at: '2026-07-15T08:00:00Z',
  updated_at: '2026-07-16T08:00:00Z',
};

const document: KBDocument = {
  id: 21,
  kb_id: 7,
  file_name: '退款政策.pdf',
  file_type: 'pdf',
  file_size: 4096,
  file_hash: 'hash',
  storage_path: '/documents/refund.pdf',
  status: 'failed',
  chunk_count: 0,
  deleted: 0,
  last_ingest_job_id: 31,
  created_at: '2026-07-15T08:00:00Z',
  updated_at: '2026-07-16T08:00:00Z',
};

const job: KBIngestJob = {
  id: 31,
  kb_id: 7,
  document_id: 21,
  user_id: 9,
  status: 'failed',
  retry_count: 1,
  error_msg: '文件内容无法解析',
  created_at: '2026-07-15T08:00:00Z',
  updated_at: '2026-07-16T08:00:00Z',
};

describe('KnowledgeBaseDetailWorkspacePage', () => {
  it('加载中只展示统一页面加载状态', () => {
    render(
      <KnowledgeBaseDetailWorkspacePage
        documents={[]}
        jobs={[]}
        knowledgeBase={knowledgeBase}
        status="loading"
      />
    );

    expect(screen.getByRole('status', { name: '正在加载知识库详情' })).toBeInTheDocument();
    expect(screen.queryByText('还没有资料')).not.toBeInTheDocument();
  });

  it('空知识库提供上传入口并保留返回与证据预览', () => {
    const onUpload = vi.fn();

    render(
      <KnowledgeBaseDetailWorkspacePage
        documents={[]}
        jobs={[]}
        knowledgeBase={knowledgeBase}
        onUpload={onUpload}
        status="initial"
      />
    );

    expect(screen.getByRole('link', { name: /返回列表/ })).toHaveAttribute(
      'href',
      '/knowledge-bases'
    );
    expect(screen.getByRole('link', { name: /去证据预览/ })).toHaveAttribute(
      'href',
      '/retrieval-lab?kb_id=7'
    );
    expect(screen.getByText('还没有资料')).toBeInTheDocument();

    fireEvent.click(screen.getAllByRole('button', { name: /上传资料/ })[0]);
    expect(onUpload).toHaveBeenCalledOnce();
  });

  it('展示真实资料状态和任务事实，不推测阶段或百分比', () => {
    render(
      <KnowledgeBaseDetailWorkspacePage
        documents={[document]}
        jobs={[job]}
        knowledgeBase={knowledgeBase}
        status="initial"
      />
    );

    expect(screen.getByText('退款政策.pdf')).toBeInTheDocument();
    expect(screen.getByText('处理失败')).toBeInTheDocument();
    expect(screen.queryByText(/%/)).not.toBeInTheDocument();
    expect(screen.queryByText(/解析中|向量化中|写入中/)).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole('tab', { name: '入库任务（1）' }));
    expect(screen.getByText('任务 #31')).toBeInTheDocument();
    expect(screen.getByText('failed')).toBeInTheDocument();
    expect(screen.getByText('1')).toBeInTheDocument();
  });

  it('将资料与任务动作交给容器处理', () => {
    const onOpenLifecycle = vi.fn();
    const onDeleteDocument = vi.fn();
    const onRetryJob = vi.fn();
    const onCancelJob = vi.fn();

    render(
      <KnowledgeBaseDetailWorkspacePage
        documents={[document]}
        jobs={[job]}
        knowledgeBase={knowledgeBase}
        onCancelJob={onCancelJob}
        onDeleteDocument={onDeleteDocument}
        onOpenLifecycle={onOpenLifecycle}
        onRetryJob={onRetryJob}
        status="initial"
      />
    );

    fireEvent.click(screen.getByRole('button', { name: '查看状态' }));
    expect(onOpenLifecycle).toHaveBeenCalledWith(document, job);

    fireEvent.click(screen.getAllByRole('button', { name: '删除文档' })[0]);
    expect(onDeleteDocument).toHaveBeenCalledWith(document);

    fireEvent.click(screen.getAllByRole('button', { name: '重试' })[0]);
    expect(onRetryJob).toHaveBeenCalledWith(job, document);

    fireEvent.click(screen.getByRole('tab', { name: '入库任务（1）' }));
    fireEvent.click(screen.getAllByRole('button', { name: '重试' })[0]);
    expect(onRetryJob).toHaveBeenCalledTimes(2);
    expect(onCancelJob).not.toHaveBeenCalled();
  });

  it('错误状态触发重试动作', () => {
    const onRetry = vi.fn();

    render(
      <KnowledgeBaseDetailWorkspacePage
        documents={[]}
        error={{
          category: 'network',
          title: '资料加载失败',
          message: '请检查网络后重试。',
          actionLabel: '重新加载',
          retryable: true,
        }}
        jobs={[]}
        knowledgeBase={knowledgeBase}
        onRetry={onRetry}
        status="error"
      />
    );

    fireEvent.click(screen.getByRole('button', { name: '重新加载' }));
    expect(onRetry).toHaveBeenCalledOnce();
  });

  it('文档缺少最后任务编号时仍按 document_id 关联真实任务', () => {
    const onOpenLifecycle = vi.fn();
    const documentWithoutLastJob = { ...document, last_ingest_job_id: undefined };

    render(
      <KnowledgeBaseDetailWorkspacePage
        documents={[documentWithoutLastJob]}
        jobs={[job]}
        knowledgeBase={knowledgeBase}
        onOpenLifecycle={onOpenLifecycle}
        status="initial"
      />
    );

    fireEvent.click(screen.getByRole('button', { name: '查看状态' }));
    expect(onOpenLifecycle).toHaveBeenCalledWith(documentWithoutLastJob, job);
  });
});
