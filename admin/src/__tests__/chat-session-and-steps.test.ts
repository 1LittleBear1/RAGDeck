import { beforeEach, describe, expect, it, vi } from 'vitest';
import { streamAnswer } from '@/services/knowledge/answer-stream';
import apiClient from '@/services/api/client';
import { setStoredSession, clearStoredSession } from '@/services/auth/session';
import {
  CHAT_SESSIONS_STORAGE_KEY,
  deriveSessionTitle,
  useChatSessionStore,
} from '@/services/knowledge/chat-session-store';
import type { AnswerStreamEvent } from '@/types/chat';

function sseResponse(frames: string[]): Response {
  const encoder = new TextEncoder();
  const stream = new ReadableStream<Uint8Array>({
    start(controller) {
      for (const frame of frames) {
        controller.enqueue(encoder.encode(frame));
      }
      controller.close();
    },
  });
  return new Response(stream, {
    status: 200,
    headers: { 'Content-Type': 'text/event-stream' },
  });
}

describe('本地多会话持久化与步骤事件 SSE 解析', () => {
  beforeEach(() => {
    window.localStorage.clear();
    useChatSessionStore.setState({ sessions: [], activeSessionId: null, hydrated: false });
  });

  it('支持创建、同步、重命名、删除会话并在重新加载后恢复', () => {
    const store = useChatSessionStore.getState();
    const created = store.createSession([1], 'deep');
    expect(created.title).toBe('新对话');

    store.syncActiveSession({
      kbIds: [1],
      strategyProfile: 'deep',
      messages: [
        { id: 'u1', role: 'user', content: '对比 2025 和 2026 版退货条件有哪些区别？' },
        { id: 'a1', role: 'assistant', content: '主要区别在于期限 [1]', status: 'grounded' },
      ],
      citations: [],
    });

    const synced = useChatSessionStore.getState().sessions[0];
    expect(synced.title).toBe('对比 2025 和 2026 版退货条件有哪…');
    expect(window.localStorage.getItem(CHAT_SESSIONS_STORAGE_KEY)).toContain('主要区别在于期限');

    useChatSessionStore.getState().renameSession(synced.id, '售后条款对比');
    expect(useChatSessionStore.getState().sessions[0].title).toBe('售后条款对比');

    // 模拟刷新页面后重新 hydrate
    useChatSessionStore.setState({ sessions: [], activeSessionId: null, hydrated: false });
    useChatSessionStore.getState().hydrate();
    expect(useChatSessionStore.getState().sessions).toHaveLength(1);
    expect(useChatSessionStore.getState().sessions[0].title).toBe('售后条款对比');

    useChatSessionStore.getState().deleteSession(synced.id);
    expect(useChatSessionStore.getState().sessions).toHaveLength(0);
  });

  it('云端列表与详情按需加载，切换、重命名及删除均与服务端同步', async () => {
    setStoredSession({
      tenant_id: 3,
      user_id: 4,
      role: 'admin',
      access_token: 'test',
      refresh_token: 'test',
      expires_in: 3600,
    });
    const row = {
      id: 'a',
      title: '会话',
      kbIds: [1],
      strategyProfile: 'deep_study',
      createdAt: 1,
      updatedAt: 2,
    };
    const ref = {
      kb_id: 1,
      document_id: 3,
      chunk_id: 'c',
      file_name: '手册',
      content: '历史原文',
      chunk_index: 1,
    };
    const get = vi
      .spyOn(apiClient, 'get')
      .mockResolvedValueOnce({ items: [row, { ...row, id: 'b' }] })
      .mockResolvedValueOnce({
        ...row,
        id: 'b',
        messages: [{ id: 'm', role: 'assistant', content: '答', citations: [ref] }],
      });
    const patch = vi.spyOn(apiClient, 'patch').mockResolvedValue({});
    const del = vi.spyOn(apiClient, 'delete').mockResolvedValue({});
    try {
      const store = useChatSessionStore.getState();
      await store.hydrate();
      expect(useChatSessionStore.getState().source).toBe('remote');
      expect(get).toHaveBeenCalledTimes(1);
      store.selectSession('b');
      const detail = await store.loadDetail('b');
      expect(detail?.messages[0].citations).toEqual([ref]);
      expect(detail?.strategyProfile).toBe('deep');
      expect(await store.renameSession('b', '新标题')).toBe(true);
      expect(patch).toHaveBeenCalledWith('/v1/chat/sessions/b', { title: '新标题' });
      expect(await store.deleteSession('b')).toBe(true);
      expect(del).toHaveBeenCalledWith('/v1/chat/sessions/b');
      expect(useChatSessionStore.getState().activeSessionId).toBe('a');
    } finally {
      clearStoredSession();
      vi.restoreAllMocks();
    }
  });
  it('离线重命名与删除在刷新后重试，到云端恢复时保留用户修改', async () => {
    setStoredSession({
      tenant_id: 1,
      user_id: 5,
      role: 'member',
      access_token: 'test',
      refresh_token: 'test',
      expires_in: 3600,
    });
    const row = {
      id: 'a',
      title: '原名',
      kbIds: [7],
      strategyProfile: 'standard',
      createdAt: 1,
      updatedAt: 1,
    };
    vi.spyOn(apiClient, 'get').mockResolvedValue({ items: [row, { ...row, id: 'b' }] });
    const patch = vi
      .spyOn(apiClient, 'patch')
      .mockRejectedValueOnce(new Error('离线'))
      .mockResolvedValue({});
    const del = vi
      .spyOn(apiClient, 'delete')
      .mockRejectedValueOnce(new Error('离线'))
      .mockResolvedValue({});
    try {
      const store = useChatSessionStore.getState();
      await store.hydrate();
      await store.renameSession('a', '新名');
      await store.deleteSession('b');
      expect(useChatSessionStore.getState().sessions.map((s) => s.title)).toEqual(['新名']);
      await store.hydrate();
      expect(patch).toHaveBeenCalledTimes(2);
      expect(del).toHaveBeenCalledTimes(2);
      expect(useChatSessionStore.getState().sessions.map((s) => s.title)).toEqual(['新名']);
    } finally {
      clearStoredSession();
      vi.restoreAllMocks();
    }
  });
  it('正确推导会话标题', () => {
    expect(deriveSessionTitle([])).toBe('新对话');
    expect(deriveSessionTitle([{ id: '1', role: 'user', content: '  排查错误码 502  ' }])).toBe(
      '排查错误码 502'
    );
  });

  it('SSE 解析器兼容 answer.step / tool_start / tool_result 事件并携带 strategy_profile', async () => {
    const fetchSpy = vi
      .spyOn(globalThis, 'fetch')
      .mockResolvedValueOnce(
        sseResponse([
          'event: answer.started\ndata: {"request_id":"req-1","message_id":"msg-1"}\n\n',
          'event: tool_start\ndata: {"request_id":"req-1","message_id":"msg-1","step_id":"s1","tool_name":"retrieve_knowledge"}\n\n',
          'event: tool_result\ndata: {"request_id":"req-1","message_id":"msg-1","step_id":"s1","tool_name":"retrieve_knowledge","duration_ms":42}\n\n',
          'event: answer.delta\ndata: {"request_id":"req-1","message_id":"msg-1","text":"答案正文 [1]"}\n\n',
          'event: answer.citations\ndata: {"request_id":"req-1","message_id":"msg-1","citations":[{"kb_id":1,"document_id":2,"chunk_id":"c1","chunk_index":0,"file_name":"guide.md","content":"原文"}]}\n\n',
          'event: answer.completed\ndata: {"request_id":"req-1","message_id":"msg-1","answer_status":"grounded"}\n\n',
        ])
      );

    const events: AnswerStreamEvent[] = [];
    await streamAnswer(
      { query: '测试问题', kb_ids: [1], strategy_profile: 'deep' },
      { onEvent: (event) => events.push(event) }
    );

    expect(fetchSpy).toHaveBeenCalledWith(
      expect.stringContaining('/admin/kb/answers/stream'),
      expect.objectContaining({
        body: JSON.stringify({ query: '测试问题', kb_ids: [1], strategy_profile: 'deep' }),
      })
    );
    expect(events.filter((e) => e.type === 'answer.step')).toHaveLength(2);
    fetchSpy.mockRestore();
  });
});
