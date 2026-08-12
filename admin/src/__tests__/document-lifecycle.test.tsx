import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';

import { DocumentLifecycle } from '@/components/workspace/document-lifecycle';
import type { KBDocument, KBIngestJob } from '@/types/kb';

const baseDocument = {
  id: 11,
  kb_id: 1,
  file_name: 'RAGDeck 使用指南.pdf',
  file_type: 'application/pdf',
  file_size: 1024,
  file_hash: 'document-hash',
  storage_path: '/private/document.pdf',
  status: 'pending',
  chunk_count: 0,
  deleted: 0,
  created_at: '2026-07-16T10:00:00Z',
  updated_at: '2026-07-16T10:01:00Z',
} satisfies KBDocument;

const baseJob = {
  id: 21,
  kb_id: 1,
  document_id: 11,
  user_id: 1,
  status: 'pending',
  retry_count: 0,
  created_at: '2026-07-16T10:00:30Z',
  updated_at: '2026-07-16T10:01:30Z',
} satisfies KBIngestJob;

describe('DocumentLifecycle', () => {
  it.each([
    ['pending', '等待处理'],
    ['processing', '正在处理'],
    ['retrying', '正在处理'],
    ['completed', '可以提问'],
    ['failed', '处理失败'],
    ['dead', '处理失败'],
    ['canceled', '已取消'],
  ] satisfies Array<[KBIngestJob['status'], string]>)(
    '映射任务状态 %s 为唯一用户状态',
    (jobStatus, label) => {
      render(
        <DocumentLifecycle
          document={{
            ...baseDocument,
            status: jobStatus === 'completed' ? 'completed' : 'pending',
            chunk_count: jobStatus === 'completed' ? 2 : 0,
          }}
          job={{ ...baseJob, status: jobStatus }}
        />
      );

      expect(screen.getByLabelText(`查看状态：${label}`)).toBeInTheDocument();
    }
  );

  it.each([
    ['pending', 0, '等待处理'],
    ['processing', 0, '正在处理'],
    ['completed', 3, '可以提问'],
    ['completed', 0, '处理失败'],
    ['failed', 0, '处理失败'],
  ] satisfies Array<[KBDocument['status'], number, string]>)(
    '在没有任务时映射文档状态 %s',
    (documentStatus, chunkCount, label) => {
      render(
        <DocumentLifecycle
          document={{ ...baseDocument, status: documentStatus, chunk_count: chunkCount }}
        />
      );

      expect(screen.getByLabelText(`查看状态：${label}`)).toBeInTheDocument();
    }
  );

  it('缺少 stage 和 progress 时不推测处理阶段或百分比', async () => {
    const user = userEvent.setup();
    render(
      <DocumentLifecycle
        document={{ ...baseDocument, status: 'processing' }}
        job={{ ...baseJob, status: 'processing', operation: 'ingest' }}
      />
    );

    await user.click(screen.getByRole('button', { name: '查看状态' }));

    expect(await screen.findByText('文档处理状态')).toBeInTheDocument();
    expect(screen.getAllByText('processing').length).toBeGreaterThanOrEqual(1);
    expect(screen.queryByText(/%|解析|切分|Embedding|向量化中/)).not.toBeInTheDocument();
  });

  it('展示可读失败分类和真实时间，但不泄露内部详情、堆栈或存储路径', async () => {
    const user = userEvent.setup();
    render(
      <DocumentLifecycle
        document={{ ...baseDocument, status: 'failed', error_msg: 'parse document failed' }}
        job={{
          ...baseJob,
          status: 'failed',
          last_error_code: 'DOCUMENT_PARSE_FAILED',
          error_msg: 'parse document failed',
          last_error_detail: 'Error: secret-token at /srv/internal/parser.go:88',
          started_at: '2026-07-16T10:02:00Z',
          finished_at: '2026-07-16T10:03:00Z',
        }}
      />
    );

    await user.click(screen.getByRole('button', { name: '查看状态' }));

    expect(await screen.findByText('文件解析失败')).toBeInTheDocument();
    expect(screen.getByText('DOCUMENT_PARSE_FAILED')).toBeInTheDocument();
    expect(screen.getByText('开始时间')).toBeInTheDocument();
    expect(screen.getByText('完成时间')).toBeInTheDocument();
    expect(
      screen.queryByText(/secret-token|parser\.go|\/private\/document\.pdf/)
    ).not.toBeInTheDocument();
  });

  it('无法识别失败事实时使用安全 fallback', async () => {
    const user = userEvent.setup();
    render(
      <DocumentLifecycle
        document={{ ...baseDocument, status: 'failed', error_msg: 'opaque backend failure' }}
        job={{ ...baseJob, status: 'dead', error_msg: 'opaque backend failure' }}
      />
    );

    await user.click(screen.getByRole('button', { name: '查看状态' }));

    expect(await screen.findByText('暂未获得明确失败原因')).toBeInTheDocument();
    expect(screen.queryByText('opaque backend failure')).not.toBeInTheDocument();
  });

  it('只通过 props 回传删除、重试、取消和业务动作', async () => {
    const user = userEvent.setup();
    const onDeleteDocument = vi.fn();
    const onRetryJob = vi.fn();
    const onCancelJob = vi.fn();
    const onAction = vi.fn();
    const { rerender } = render(
      <DocumentLifecycle document={baseDocument} job={baseJob} onCancelJob={onCancelJob} />
    );

    await user.click(screen.getByRole('button', { name: '取消任务' }));
    expect(onCancelJob).toHaveBeenCalledWith(
      expect.objectContaining({ id: 21 }),
      expect.objectContaining({ id: 11, status: 'pending' })
    );

    rerender(
      <DocumentLifecycle
        document={{ ...baseDocument, status: 'failed' }}
        job={{ ...baseJob, status: 'failed' }}
        onAction={onAction}
        onRetryJob={onRetryJob}
      />
    );

    await user.click(screen.getByRole('button', { name: '重试' }));
    await user.click(screen.getByRole('button', { name: '重新上传' }));
    expect(onRetryJob).toHaveBeenCalledWith(
      expect.objectContaining({ id: 21 }),
      expect.objectContaining({ id: 11 })
    );
    expect(onAction).toHaveBeenCalledWith(
      'reupload',
      expect.objectContaining({ id: 11 }),
      expect.objectContaining({ id: 21 })
    );

    rerender(
      <DocumentLifecycle
        document={{ ...baseDocument, status: 'completed', chunk_count: 2 }}
        job={{ ...baseJob, status: 'completed' }}
        onAction={onAction}
        onDeleteDocument={onDeleteDocument}
      />
    );

    await user.click(screen.getByRole('button', { name: '去提问' }));
    await user.click(screen.getByRole('button', { name: '删除文档' }));

    expect(onAction).toHaveBeenCalledWith(
      'ask_question',
      expect.objectContaining({ id: 11 }),
      expect.objectContaining({ id: 21 })
    );
    expect(onDeleteDocument).toHaveBeenCalledWith(expect.objectContaining({ id: 11 }));
  });
});
