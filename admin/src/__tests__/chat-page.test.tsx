import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import {
  ChatPage,
  hasKnowledgeBaseSelectionChanged,
  type ChatPageAnswerStream,
} from '@/components/knowledge/chat-page';
import { useChatSessionStore } from '@/services/knowledge/chat-session-store';
import type { KnowledgeBase } from '@/types/kb';
import apiClient from '@/services/api/client';
import { setStoredSession, clearStoredSession } from '@/services/auth/session';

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
    steps: [],
    error: null,
    send: vi.fn(),
    stop: vi.fn(),
    retry: vi.fn(),
    reset: vi.fn(),
    hydrateConversation: vi.fn(),
    ...overrides,
  };
}

describe('ChatPage', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    window.localStorage.clear();
    useChatSessionStore.setState({ sessions: [], activeSessionId: null, hydrated: true });
  });

  it('移除旧版顶部蓝色警告框，展示快捷引导问题，并以 trim 后问题和资料库发送', async () => {
    const user = userEvent.setup();
    const answerStream = createAnswerStream();
    render(<ChatPage answerStream={answerStream} />);

    expect(screen.queryByText('历史仅保留在当前页面会话')).not.toBeInTheDocument();
    expect(
      screen.getByText('选好资料库，直接问任何问题，回答都会标出原文出处')
    ).toBeInTheDocument();
    expect(screen.getByLabelText('对话历史与资料库')).toBeInTheDocument();

    await user.type(screen.getByLabelText('问题'), '  GMP 是什么？  ');
    await user.click(screen.getByRole('button', { name: /发送$/ }));

    expect(answerStream.send).toHaveBeenCalledWith({
      query: 'GMP 是什么？',
      kb_ids: [1],
    });
  });

  it('登录用户首次发送前创建云端会话并传入其 ID', async () => {
    setStoredSession({
      tenant_id: 8,
      user_id: 9,
      role: 'admin',
      access_token: 'test',
      refresh_token: 'test',
      expires_in: 3600,
    });
    vi.spyOn(apiClient, 'get').mockResolvedValue({ items: [] });
    const post = vi
      .spyOn(apiClient, 'post')
      .mockResolvedValue({
        id: 'server-id',
        title: '新对话',
        strategyProfile: 'standard',
        kbIds: [1],
        createdAt: 1,
        updatedAt: 1,
      });
    try {
      const user = userEvent.setup();
      const stream = createAnswerStream();
      render(<ChatPage answerStream={stream} />);
      await user.type(screen.getByLabelText('问题'), '测试');
      await user.click(screen.getByRole('button', { name: /发送$/ }));
      expect(post).toHaveBeenCalledWith('/v1/chat/sessions', {
        kb_ids: [1],
        strategy_profile: 'standard',
      });
      expect(stream.send).toHaveBeenCalledWith({
        conversation_id: 'server-id',
        kb_ids: [1],
        query: '测试',
      });
    } finally {
      clearStoredSession();
      vi.restoreAllMocks();
    }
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

  it('grounded 回答展示可折叠过程条、可点击引用和编码后的检索深链', async () => {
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

    expect(screen.getByText(/已查阅 1 份文档 · 1 处依据/)).toBeInTheDocument();
    const traceLink = screen.getByRole('link', { name: '查看检索过程' });
    expect(traceLink).toHaveAttribute('href', '/retrieval-lab/debug?request_id=req%2Fa%20b');

    await user.click(screen.getByRole('button', { name: '查看引用 1' }));
    expect(await screen.findByText('引用 [1]')).toBeInTheDocument();
    expect(screen.getByText('证据片段')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /读上一段/ })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /读下一段/ })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /查看文档目录/ })).toBeInTheDocument();
  });

  it('证据不足、系统失败和 grounded 回答使用不同展示', () => {
    const retry = vi.fn();
    const { rerender } = render(
      <ChatPage answerStream={createAnswerStream({ state: 'insufficient_evidence', retry })} />
    );

    expect(screen.getByText('在选中的资料里没找到可靠依据')).toBeInTheDocument();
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
    expect(screen.queryByText('在选中的资料里没找到可靠依据')).not.toBeInTheDocument();
  });

  it('新建对话清空展示层输入、调用状态机 reset 并写入本地会话栏', async () => {
    const user = userEvent.setup();
    const answerStream = createAnswerStream();
    render(<ChatPage answerStream={answerStream} />);

    await user.type(screen.getByLabelText('问题'), '临时问题');
    await user.click(screen.getAllByRole('button', { name: /新建对话$/ })[0]);

    expect(answerStream.reset).toHaveBeenCalledTimes(1);
    expect(screen.getByLabelText('问题')).toHaveValue('');
    expect(useChatSessionStore.getState().sessions).toHaveLength(1);
  });
});
