import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import {
  ChatPage,
  hasKnowledgeBaseSelectionChanged,
  type ChatPageAnswerStream,
} from '@/components/knowledge/chat-page';
import type { KnowledgeBase } from '@/types/kb';

vi.mock('@/services/knowledge/use-answer-stream', () => ({
  useAnswerStream: () => createAnswerStream(),
}));

const setSelectedBaseId = vi.fn();

const bases = [
  {
    id: 1,
    name: 'Go 知识库',
    status: 'active',
    created_at: '2026-07-16T10:00:00Z',
    updated_at: '2026-07-16T10:00:00Z',
  },
] satisfies KnowledgeBase[];

vi.mock('@/components/admin/knowledge-base-provider', () => ({
  useKnowledgeBaseContext: () => ({
    bases,
    selectedBase: bases[0],
    isLoading: false,
    error: null,
    isPermissionDenied: false,
    refreshBases: vi.fn(),
    createBase: vi.fn(),
    deleteBase: vi.fn(),
    setSelectedBaseId,
  }),
}));

function createAnswerStream(overrides: Partial<ChatPageAnswerStream> = {}): ChatPageAnswerStream {
  return {
    state: 'idle',
    messages: [],
    currentRequestID: null,
    citations: [],
    error: null,
    send: vi.fn(),
    stop: vi.fn(),
    retry: vi.fn(),
    reset: vi.fn(),
    ...overrides,
  };
}

describe('ChatPage', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('展示当前页面会话提示，并以 trim 后问题和知识库发送', async () => {
    const user = userEvent.setup();
    const answerStream = createAnswerStream();
    render(<ChatPage answerStream={answerStream} />);

    expect(screen.getByText('历史仅保留在当前页面会话')).toBeInTheDocument();
    expect(screen.getByText(/切换知识库会自动开启新对话/)).toBeInTheDocument();

    await user.type(screen.getByLabelText('问题'), '  GMP 是什么？  ');
    await user.click(screen.getByRole('button', { name: /发送$/ }));

    expect(answerStream.send).toHaveBeenCalledWith({
      query: 'GMP 是什么？',
      kb_ids: [1],
    });
  });

  it('识别知识库范围变化，顺序变化不误判', () => {
    expect(hasKnowledgeBaseSelectionChanged([1, 2], [2, 1])).toBe(false);
    expect(hasKnowledgeBaseSelectionChanged([1, 2], [1, 3])).toBe(true);
    expect(hasKnowledgeBaseSelectionChanged([1], [1, 2])).toBe(true);
  });

  it('streaming 时提供停止操作并阻止继续输入', async () => {
    const user = userEvent.setup();
    const answerStream = createAnswerStream({ state: 'streaming' });
    render(<ChatPage answerStream={answerStream} />);

    expect(screen.getByLabelText('问题')).toBeDisabled();
    await user.click(screen.getByRole('button', { name: /停止生成$/ }));
    expect(answerStream.stop).toHaveBeenCalledTimes(1);
  });

  it('grounded 回答展示可点击引用和编码后的检索深链', async () => {
    const user = userEvent.setup();
    const answerStream = createAnswerStream({
      state: 'grounded',
      messages: [
        { id: 'user-1', role: 'user', content: 'GMP 是什么？' },
        {
          id: 'assistant-1',
          role: 'assistant',
          content: 'GMP 是 Go 的调度模型。[1]',
          status: 'grounded',
          createdAt: 2,
          requestId: 'req/a b',
        },
      ],
      citations: [
        {
          kb_id: 1,
          document_id: 11,
          chunk_id: 'chunk-a',
          chunk_index: 2,
          file_name: 'Go 调度器.md',
          content: 'G、M、P 分别表示……',
        },
      ],
    });
    render(<ChatPage answerStream={answerStream} />);

    const traceLink = screen.getByRole('link', { name: '查看检索过程' });
    expect(traceLink).toHaveAttribute('href', '/retrieval-lab/debug?request_id=req%2Fa%20b');

    await user.click(screen.getByRole('button', { name: '查看引用 1' }));
    expect(await screen.findByText('引用 [1]')).toBeInTheDocument();
    expect(screen.getByText('证据片段')).toBeInTheDocument();
  });

  it('证据不足、系统失败和 grounded 回答使用不同展示', () => {
    const retry = vi.fn();
    const { rerender } = render(
      <ChatPage answerStream={createAnswerStream({ state: 'insufficient_evidence', retry })} />
    );

    expect(screen.getByText('当前知识库证据不足')).toBeInTheDocument();
    expect(screen.queryByText('本次回答失败')).not.toBeInTheDocument();

    rerender(
      <ChatPage
        answerStream={createAnswerStream({
          state: 'failed',
          error: Object.assign(new Error('生成服务暂时不可用'), {
            code: 'generation_failed' as const,
            status: 0,
            retryable: true,
          }),
          retry,
        })}
      />
    );

    expect(screen.getByText('本次回答失败')).toBeInTheDocument();
    expect(screen.getByText('生成服务暂时不可用')).toBeInTheDocument();
    expect(screen.queryByText('当前知识库证据不足')).not.toBeInTheDocument();
  });

  it('新建对话清空展示层输入并调用状态机 reset', async () => {
    const user = userEvent.setup();
    const answerStream = createAnswerStream();
    render(<ChatPage answerStream={answerStream} />);

    await user.type(screen.getByLabelText('问题'), '临时问题');
    await user.click(screen.getByRole('button', { name: /新建对话$/ }));

    expect(answerStream.reset).toHaveBeenCalledTimes(1);
    expect(screen.getByLabelText('问题')).toHaveValue('');
  });
});
