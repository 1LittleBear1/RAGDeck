import { beforeEach, describe, expect, it, vi } from 'vitest';
import { streamAnswer } from '@/services/knowledge/answer-stream';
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
