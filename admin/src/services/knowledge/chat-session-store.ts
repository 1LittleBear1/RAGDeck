import { create } from 'zustand';
import apiClient from '@/services/api/client';
import type { ChatMessage, ChatSession, Citation, StrategyProfile } from '@/types/chat';

export const CHAT_SESSIONS_STORAGE_KEY = 'ragdeck.chatSessions.v1';
const MAX_LOCAL_SESSIONS = 40;

/** 后端会话接口契约路径（后端补齐后自动平滑切换为云端同步）。 */
export const CHAT_SESSIONS_ENDPOINT = '/v1/chat/sessions';

function createSessionId(): string {
  return `session-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`;
}

/** 根据第一条用户提问生成简洁会话标题。 */
export function deriveSessionTitle(messages: readonly ChatMessage[], fallback = '新对话'): string {
  const firstUser = messages.find((item) => item.role === 'user' && item.content.trim().length > 0);
  if (!firstUser) {
    return fallback;
  }
  const normalized = firstUser.content.trim().replace(/\s+/g, ' ');
  return normalized.length > 22 ? `${normalized.slice(0, 22)}…` : normalized;
}

function readStoredSessions(): ChatSession[] {
  if (typeof window === 'undefined') {
    return [];
  }
  try {
    const raw = window.localStorage.getItem(CHAT_SESSIONS_STORAGE_KEY);
    if (!raw) {
      return [];
    }
    const parsed = JSON.parse(raw);
    if (!Array.isArray(parsed)) {
      return [];
    }
    return parsed
      .filter((item): item is ChatSession => Boolean(item && typeof item.id === 'string'))
      .slice(0, MAX_LOCAL_SESSIONS);
  } catch {
    return [];
  }
}

function persistSessions(sessions: ChatSession[]): void {
  if (typeof window === 'undefined') {
    return;
  }
  try {
    window.localStorage.setItem(
      CHAT_SESSIONS_STORAGE_KEY,
      JSON.stringify(sessions.slice(0, MAX_LOCAL_SESSIONS))
    );
  } catch {
    // localStorage 满或被禁用时保留内存状态。
  }
}

/** 预留云端会话列表拉取接口；后端未实现时返回 null。 */
export async function fetchRemoteChatSessions(): Promise<ChatSession[] | null> {
  try {
    const data = (await apiClient.get(CHAT_SESSIONS_ENDPOINT)) as { items?: ChatSession[] };
    return Array.isArray(data?.items) ? data.items : null;
  } catch {
    return null;
  }
}

/** 预留云端会话删除接口；后端未实现时静默降级。 */
export async function deleteRemoteChatSession(sessionId: string): Promise<boolean> {
  try {
    await apiClient.delete(`${CHAT_SESSIONS_ENDPOINT}/${encodeURIComponent(sessionId)}`);
    return true;
  } catch {
    return false;
  }
}

export interface ChatSessionStoreState {
  sessions: ChatSession[];
  activeSessionId: string | null;
  hydrated: boolean;
  hydrate: () => void;
  createSession: (kbIds: number[], strategyProfile?: StrategyProfile) => ChatSession;
  selectSession: (sessionId: string) => ChatSession | null;
  renameSession: (sessionId: string, title: string) => void;
  deleteSession: (sessionId: string) => void;
  syncActiveSession: (payload: {
    kbIds: number[];
    strategyProfile: StrategyProfile;
    messages: ChatMessage[];
    citations: Citation[];
  }) => void;
}

export const useChatSessionStore = create<ChatSessionStoreState>((set, get) => ({
  sessions: [],
  activeSessionId: null,
  hydrated: false,

  hydrate: () => {
    const stored = readStoredSessions();
    set({
      sessions: stored,
      activeSessionId: stored[0]?.id ?? null,
      hydrated: true,
    });
  },

  createSession: (kbIds, strategyProfile = 'standard') => {
    const now = Date.now();
    const nextSession: ChatSession = {
      id: createSessionId(),
      title: '新对话',
      kbIds: [...kbIds],
      strategyProfile,
      messages: [],
      citations: [],
      createdAt: now,
      updatedAt: now,
    };

    set((state) => {
      const nextSessions = [nextSession, ...state.sessions].slice(0, MAX_LOCAL_SESSIONS);
      persistSessions(nextSessions);
      return {
        sessions: nextSessions,
        activeSessionId: nextSession.id,
      };
    });

    return nextSession;
  },

  selectSession: (sessionId) => {
    const target = get().sessions.find((item) => item.id === sessionId) ?? null;
    if (target) {
      set({ activeSessionId: target.id });
    }
    return target;
  },

  renameSession: (sessionId, title) => {
    const cleaned = title.trim();
    if (!cleaned) {
      return;
    }
    set((state) => {
      const nextSessions = state.sessions.map((item) =>
        item.id === sessionId ? { ...item, title: cleaned, updatedAt: Date.now() } : item
      );
      persistSessions(nextSessions);
      return { sessions: nextSessions };
    });
  },

  deleteSession: (sessionId) => {
    set((state) => {
      const nextSessions = state.sessions.filter((item) => item.id !== sessionId);
      persistSessions(nextSessions);
      const nextActiveId =
        state.activeSessionId === sessionId ? (nextSessions[0]?.id ?? null) : state.activeSessionId;
      return {
        sessions: nextSessions,
        activeSessionId: nextActiveId,
      };
    });
  },

  syncActiveSession: ({ kbIds, strategyProfile, messages, citations }) => {
    if (messages.length === 0) {
      return;
    }

    const now = Date.now();
    set((state) => {
      const existingIndex = state.activeSessionId
        ? state.sessions.findIndex((item) => item.id === state.activeSessionId)
        : -1;

      if (existingIndex >= 0) {
        const current = state.sessions[existingIndex];
        const nextTitle =
          current.title === '新对话' ? deriveSessionTitle(messages, current.title) : current.title;
        const updated: ChatSession = {
          ...current,
          title: nextTitle,
          kbIds: [...kbIds],
          strategyProfile,
          messages,
          citations,
          updatedAt: now,
        };
        const nextSessions = [
          updated,
          ...state.sessions.filter((item) => item.id !== current.id),
        ].slice(0, MAX_LOCAL_SESSIONS);
        persistSessions(nextSessions);
        return { sessions: nextSessions, activeSessionId: updated.id };
      }

      const created: ChatSession = {
        id: createSessionId(),
        title: deriveSessionTitle(messages),
        kbIds: [...kbIds],
        strategyProfile,
        messages,
        citations,
        createdAt: now,
        updatedAt: now,
      };
      const nextSessions = [created, ...state.sessions].slice(0, MAX_LOCAL_SESSIONS);
      persistSessions(nextSessions);
      return { sessions: nextSessions, activeSessionId: created.id };
    });
  },
}));
