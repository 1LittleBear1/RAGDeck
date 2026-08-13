import { fireEvent, render, screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';

import { HomePage, type HomePageProps } from '@/components/workspace/home-page';
import { mapWorkspaceNextAction } from '@/components/workspace/home.helpers';

const baseProgress: HomePageProps['progress'] = {
  knowledgeBaseCount: 1,
  documentCount: 1,
  failedJobCount: 0,
  activeJobCount: 0,
  readyDocumentCount: 1,
  chatAvailable: false,
  hasCompletedQuestion: false,
  hasAgentKey: false,
};

const knowledgeBases: HomePageProps['knowledgeBases'] = [
  {
    id: 7,
    name: '客服知识库',
    description: '客服产品与售后资料',
    updated_at: '2026-07-16T09:30:00+08:00',
  },
];

function renderHome(overrides: Partial<HomePageProps> = {}) {
  const props: HomePageProps = {
    status: 'initial',
    progress: baseProgress,
    nextAction: 'start_question',
    chatAvailable: false,
    knowledgeBases,
    tasks: [],
    ...overrides,
  };

  return render(<HomePage {...props} />);
}

describe('HomePage', () => {
  it('为桌面端保留人物安全区并使用分级玻璃卡片', () => {
    const { container } = renderHome();

    expect(container.querySelector('main')).toHaveClass('workspace-home-layout', 'max-w-[1440px]');
    expect(screen.getByRole('heading', { name: '开始' }).closest('header')).toHaveClass(
      'workspace-home-heading',
      'w-full'
    );
    expect(screen.getByText('从资料到应用').closest('div.workspace-home-left-column')).toBeInTheDocument();
    expect(screen.getByText('从资料到应用').closest('div.workspace-home-grid')).toHaveClass(
      '2xl:grid-cols-[360px_minmax(400px,1fr)_minmax(400px,0.95fr)]'
    );
    expect(screen.getByTestId('workspace-home-subject-safe')).toBeInTheDocument();
    expect(screen.getByText('从资料到应用').closest('section')).toHaveClass(
      'workspace-glass--strong'
    );
    expect(screen.getByText('建议下一步').closest('.ant-card')).toHaveClass(
      'workspace-glass--accent'
    );
    expect(screen.getByText('最近更新的知识库').closest('.ant-card')).toHaveClass(
      'workspace-glass--standard'
    );
  });

  it('无知识库时引导创建知识库，不展示全零指标', () => {
    renderHome({
      status: 'empty',
      progress: {
        ...baseProgress,
        knowledgeBaseCount: 0,
        documentCount: 0,
        readyDocumentCount: 0,
      },
      nextAction: 'create_knowledge_base',
      knowledgeBases: [],
    });

    expect(screen.getByRole('link', { name: '主要行动：创建知识库' })).toHaveAttribute(
      'href',
      '/knowledge-bases'
    );
    expect(screen.getByText('还没有知识库')).toBeInTheDocument();
    expect(screen.queryByText(/0%|0 个|最近问答/)).not.toBeInTheDocument();
  });

  it('空知识库时引导上传资料并进入真实知识库详情', () => {
    renderHome({
      progress: { ...baseProgress, documentCount: 0, readyDocumentCount: 0 },
      nextAction: 'upload_document',
    });

    expect(screen.getByRole('link', { name: '主要行动：上传资料' })).toHaveAttribute(
      'href',
      '/knowledge-bases/7'
    );
  });

  it('失败任务优先展示处理行动和任务深链', () => {
    renderHome({
      progress: { ...baseProgress, failedJobCount: 1 },
      nextAction: 'resolve_failed_job',
      tasks: [
        {
          id: 31,
          kb_id: 7,
          status: 'dead',
          updated_at: '2026-07-16T09:35:00+08:00',
        },
      ],
    });

    expect(screen.getByRole('link', { name: '主要行动：处理失败任务' })).toBeInTheDocument();
    expect(screen.getByText('处理失败')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: '查看任务' })).toHaveAttribute(
      'href',
      '/knowledge-bases/7?section=tasks'
    );
  });

  it('进行中任务展示真实状态但不伪造百分比', () => {
    renderHome({
      progress: { ...baseProgress, activeJobCount: 1 },
      nextAction: 'view_processing',
      tasks: [
        {
          id: 32,
          kb_id: 7,
          status: 'processing',
          updated_at: '2026-07-16T09:40:00+08:00',
        },
      ],
    });

    expect(screen.getByText('处理中')).toBeInTheDocument();
    expect(screen.queryByText(/\d+%/)).not.toBeInTheDocument();
  });

  it('可用文档在 Chat 未就绪时降级为证据预览', () => {
    expect(
      mapWorkspaceNextAction('start_question', {
        chatAvailable: true,
        knowledgeBaseId: 7,
      })
    ).toMatchObject({ label: '开始提问', href: '/chat' });

    const presentation = mapWorkspaceNextAction('start_question', {
      chatAvailable: false,
      knowledgeBaseId: 7,
    });

    expect(presentation).toMatchObject({ label: '打开证据预览', href: '/retrieval-lab' });
    renderHome();
    expect(screen.getByRole('link', { name: '主要行动：打开证据预览' })).toHaveAttribute(
      'href',
      '/retrieval-lab'
    );
    expect(screen.getByText('知识问答尚未启用，先查看真实检索结果与证据。')).toBeInTheDocument();
  });

  it('多状态同时存在时只渲染一个主要 CTA', () => {
    renderHome({
      progress: { ...baseProgress, failedJobCount: 1, activeJobCount: 1 },
      nextAction: 'resolve_failed_job',
      tasks: [
        {
          id: 33,
          kb_id: 7,
          status: 'failed',
          updated_at: '2026-07-16T09:45:00+08:00',
        },
        {
          id: 34,
          kb_id: 7,
          status: 'processing',
          updated_at: '2026-07-16T09:46:00+08:00',
        },
      ],
    });

    expect(screen.getAllByRole('link', { name: /主要行动：/ })).toHaveLength(1);
  });

  it('接口部分失败时保留已加载区域并允许重试', () => {
    const onRetry = vi.fn();
    renderHome({
      status: 'partial',
      error: {
        category: 'network',
        title: '部分内容暂时不可用',
        message: '待处理任务加载失败，已保留知识库内容。',
        actionLabel: '重新加载',
        retryable: true,
      },
      onRetry,
    });

    expect(screen.getByRole('alert')).toHaveTextContent('待处理任务加载失败');
    expect(screen.getByText('客服知识库')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: '重新加载' }));
    expect(onRetry).toHaveBeenCalledOnce();
  });

  it('loading 状态使用 PageState，且最近知识库只展示允许字段', () => {
    const { rerender } = renderHome({ status: 'loading' });
    expect(screen.getByRole('status', { name: '正在加载开始页' })).toBeInTheDocument();

    rerender(
      <HomePage
        chatAvailable={false}
        knowledgeBases={knowledgeBases}
        nextAction="start_question"
        progress={baseProgress}
        status="initial"
        tasks={[]}
      />
    );
    const recentSection = screen.getByText('最近更新的知识库').closest('.ant-card');
    expect(recentSection).not.toBeNull();
    expect(within(recentSection as HTMLElement).getByText('客服知识库')).toBeInTheDocument();
    expect(
      within(recentSection as HTMLElement).queryByText(/状态|文档数量|百分比/)
    ).not.toBeInTheDocument();
  });
});
