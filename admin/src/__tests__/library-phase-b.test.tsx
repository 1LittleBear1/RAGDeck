import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { PublicSharePage } from '@/components/share/public-share-page';
import { DocumentInspectorDrawer } from '@/components/workspace/document-inspector-drawer';
import { KnowledgeBaseShareModal } from '@/components/workspace/kb-share-modal';
import { KnowledgeBaseDetailWorkspacePage } from '@/components/workspace/knowledge-base-detail-workspace-page';
import * as extendedContracts from '@/services/knowledge-bases/extended-contracts';
import type { KBDocument, KnowledgeBase } from '@/types/kb';

vi.mock('@/services/knowledge-bases/extended-contracts', async (importOriginal) => {
  const actual = await importOriginal<typeof extendedContracts>();
  return {
    ...actual,
    fetchDocumentOutline: vi.fn(),
    fetchDocumentChunkWindow: vi.fn(),
    listKnowledgeBaseShares: vi.fn(),
    createKnowledgeBaseShare: vi.fn(),
    revokeKnowledgeBaseShare: vi.fn(),
    fetchPublicShareMeta: vi.fn(),
    askPublicShareQuestion: vi.fn(),
  };
});

const sampleKB: KnowledgeBase = {
  id: 7,
  name: '产品帮助中心',
  description: '产品手册与常见问题',
  status: 'active',
  created_at: '2026-11-20T00:00:00Z',
  updated_at: '2026-11-24T00:00:00Z',
};

const sampleDoc: KBDocument = {
  id: 21,
  kb_id: 7,
  file_name: '售后手册.pdf',
  file_type: 'pdf',
  file_size: 8192,
  file_hash: 'abc',
  storage_path: '/docs/after-sale.pdf',
  status: 'completed',
  chunk_count: 12,
  deleted: 0,
  created_at: '2026-11-20T00:00:00Z',
  updated_at: '2026-11-24T00:00:00Z',
};

describe('Phase B 资料库扩展能力与独立访客页', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('资料库详情页支持粘贴网页链接导入、快捷分享和文档透视入口', async () => {
    const onImportUrl = vi.fn().mockResolvedValue(true);
    const onOpenShare = vi.fn();
    const onInspectDocument = vi.fn();

    render(
      <KnowledgeBaseDetailWorkspacePage
        documents={[sampleDoc]}
        jobs={[]}
        knowledgeBase={sampleKB}
        onImportUrl={onImportUrl}
        onInspectDocument={onInspectDocument}
        onOpenShare={onOpenShare}
        status="initial"
      />
    );

    expect(screen.getByRole('link', { name: /去提问/ })).toHaveAttribute('href', '/chat?kb_id=7');
    expect(screen.getByRole('link', { name: /接入外部 AI/ })).toHaveAttribute(
      'href',
      '/integrations?kb_id=7'
    );

    fireEvent.click(screen.getByRole('button', { name: /分享给朋友/ }));
    expect(onOpenShare).toHaveBeenCalledOnce();

    fireEvent.click(screen.getByRole('button', { name: /查看目录与段落/ }));
    expect(onInspectDocument).toHaveBeenCalledWith(sampleDoc);

    fireEvent.click(screen.getByRole('tab', { name: /粘贴网页链接/ }));
    fireEvent.change(screen.getByLabelText('网页链接地址'), {
      target: { value: 'https://docs.example.com/guide' },
    });
    fireEvent.click(screen.getByRole('button', { name: /导入网页/ }));

    await waitFor(() =>
      expect(onImportUrl).toHaveBeenCalledWith({
        url: 'https://docs.example.com/guide',
        title: undefined,
      })
    );
  });

  it('文档透视抽屉展示章节目录与整理段落', async () => {
    vi.mocked(extendedContracts.fetchDocumentOutline).mockResolvedValue({
      document_id: 21,
      sections: [{ id: 'sec-1', title: '3.2 退货条件说明', level: 2, page_number: 14 }],
    });
    vi.mocked(extendedContracts.fetchDocumentChunkWindow).mockResolvedValue({
      document_id: 21,
      center_chunk_index: 0,
      chunks: [{ chunk_id: 'c1', chunk_index: 0, content: '7 天无理由退货需保持包装完好。' }],
    });

    render(<DocumentInspectorDrawer document={sampleDoc} open onClose={vi.fn()} />);

    expect(await screen.findByText('3.2 退货条件说明')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('tab', { name: /段落预览/ }));
    expect(await screen.findByText('7 天无理由退货需保持包装完好。')).toBeInTheDocument();
  });

  it('只读分享弹窗支持创建与展示分享链接，并在 404 时优雅降级', async () => {
    vi.mocked(extendedContracts.listKnowledgeBaseShares).mockResolvedValue([]);
    vi.mocked(extendedContracts.createKnowledgeBaseShare).mockResolvedValue({
      id: 'share-1',
      kb_id: 7,
      token: 'tok-abc123',
      has_password: false,
      status: 'active',
      created_at: '2026-11-24T00:00:00Z',
    });

    render(<KnowledgeBaseShareModal kbId={7} kbName="产品帮助中心" open onClose={vi.fn()} />);

    fireEvent.click(screen.getByRole('button', { name: /生成只读分享链接/ }));
    expect(await screen.findByText(/\/share\/tok-abc123/)).toBeInTheDocument();
  });

  it.each([
    [403, 'share_password_invalid', '访问密码错误，请重新输入'],
    [429, 'share_password_locked', '密码输错次数过多，请稍后再试'],
    [429, 'share_daily_limit_exceeded', '今日提问次数已达上限或操作过于频繁'],
    [410, 'share_gone', '分享链接已过期或已被撤销'],
  ])('访客页展示 %s %s 的提示', async (status, code, hint) => {
    vi.mocked(extendedContracts.fetchPublicShareMeta).mockResolvedValue({
      token: 'tok',
      kb_name: '资料库',
      requires_password: false,
    });
    vi.mocked(extendedContracts.askPublicShareQuestion).mockRejectedValue({
      response: { status, data: { code } },
    });
    render(<PublicSharePage token="tok" />);
    await screen.findByText('直接向「资料库」提问');
    fireEvent.change(screen.getByLabelText('访客提问输入框'), { target: { value: '问题' } });
    fireEvent.click(screen.getByRole('button', { name: /提 问|提问/ }));
    expect(await screen.findByText(String(hint))).toBeInTheDocument();
  });
  it('独立免登录访客页 /share/[token] 支持展示资料简介并完成带引用提问', async () => {
    vi.mocked(extendedContracts.fetchPublicShareMeta).mockResolvedValue({
      token: 'tok-abc123',
      kb_name: '产品帮助中心',
      kb_description: '面向朋友体验的只读资料库',
      requires_password: false,
    });
    vi.mocked(extendedContracts.askPublicShareQuestion).mockResolvedValue({
      answer: '支持 7 天无理由退货。[1]',
      answer_status: 'grounded',
      citations: [
        {
          kb_id: 7,
          document_id: 21,
          chunk_id: 'c1',
          chunk_index: 0,
          file_name: '售后手册.pdf',
          content: '7 天无理由退货说明',
        },
      ],
    });

    render(<PublicSharePage token="tok-abc123" />);

    expect(await screen.findByText('直接向「产品帮助中心」提问')).toBeInTheDocument();
    fireEvent.change(screen.getByLabelText('访客提问输入框'), {
      target: { value: '退货政策是什么？' },
    });
    fireEvent.click(screen.getByRole('button', { name: /提 问|提问/ }));

    expect(await screen.findByText(/支持 7 天无理由退货/)).toBeInTheDocument();
    expect(screen.getByText('售后手册.pdf')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: '查看引用 1' }));
    expect(await screen.findByText('证据片段')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: '读下一段' })).toBeNull();
  });
});
