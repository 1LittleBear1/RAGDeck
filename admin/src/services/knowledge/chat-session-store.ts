import { create } from 'zustand';
import apiClient from '@/services/api/client';
import { getStoredSession } from '@/services/auth/session';
import { normalizeAPIError } from '@/services/api/errors';
import type { ChatMessage, ChatSession, Citation, StrategyProfile } from '@/types/chat';

export const CHAT_SESSIONS_STORAGE_KEY = 'ragdeck.chatSessions.v1';
const MAX_LOCAL_SESSIONS = 40;

/** 当前登录用户的云端会话接口。 */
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

function storageKey() {
  const user = getStoredSession();
  return user
    ? `${CHAT_SESSIONS_STORAGE_KEY}.${user.tenant_id}.${user.user_id}`
    : CHAT_SESSIONS_STORAGE_KEY;
}

function readStoredSessions(): ChatSession[] {
  if (typeof window === 'undefined') {
    return [];
  }
  try {
    const raw = window.localStorage.getItem(storageKey());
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
      storageKey(),
      JSON.stringify(sessions.slice(0, MAX_LOCAL_SESSIONS))
    );
  } catch {
    // localStorage 满或被禁用时保留内存状态。
  }
}

type RemoteMessage = Omit<ChatMessage, 'createdAt' | 'strategyProfile'> & {
  createdAt?: number | string;
  strategyProfile?: string;
};
type RemoteSession = Omit<
  ChatSession,
  'messages' | 'createdAt' | 'updatedAt' | 'strategyProfile'
> & {
  messages?: RemoteMessage[];
  createdAt: number | string;
  updatedAt: number | string;
  strategyProfile: string;
};

function profile(value?: string): StrategyProfile {
  if (value === 'deep_study' || value === 'deep') return 'deep';
  if (value === 'strict_policy' || value === 'strict') return 'strict';
  return 'standard';
}
function fromRemote(raw: RemoteSession): ChatSession {
  const messages = (raw.messages ?? []).map((m) => ({
    ...m,
    createdAt: m.createdAt ? new Date(m.createdAt).getTime() : undefined,
    strategyProfile: profile(m.strategyProfile),
    citations: m.citations ?? [],
    steps: m.steps ?? [],
  }));
  return {
    ...raw,
    messages,
    kbIds: raw.kbIds ?? [],
    strategyProfile: profile(raw.strategyProfile),
    citations: messages[messages.length - 1]?.citations ?? [],
    source: 'remote',
    createdAt: new Date(raw.createdAt).getTime(),
    updatedAt: new Date(raw.updatedAt).getTime(),
  };
}
const sessionPath = (id: string) => `${CHAT_SESSIONS_ENDPOINT}/${encodeURIComponent(id)}`;

export async function fetchRemoteChatSessions(): Promise<ChatSession[] | null> {
  try {
    const data = await apiClient.get<unknown, { items: RemoteSession[] }>(CHAT_SESSIONS_ENDPOINT);
    return Array.isArray(data?.items) ? data.items.map(fromRemote) : null;
  } catch {
    return null;
  }
}
export async function fetchRemoteChatSessionDetail(id: string): Promise<ChatSession | null> {
  try {
    return fromRemote(await apiClient.get<unknown, RemoteSession>(sessionPath(id)));
  } catch (error) {
    if ([403, 404].includes(normalizeAPIError(error).status)) throw error;
    return null;
  }
}
export async function createRemoteChatSession(
  kbIds: number[],
  strategyProfile: StrategyProfile
): Promise<ChatSession | null> {
  try {
    return fromRemote(
      await apiClient.post<unknown, RemoteSession>(CHAT_SESSIONS_ENDPOINT, {
        kb_ids: kbIds,
        strategy_profile: strategyProfile,
      })
    );
  } catch {
    return null;
  }
}
export async function renameRemoteChatSession(id: string, title: string): Promise<boolean> {
  try {
    await apiClient.patch(sessionPath(id), { title });
    return true;
  } catch (error) {
    if (normalizeAPIError(error).status >= 400 && normalizeAPIError(error).status < 500)
      throw error;
    return false;
  }
}
export async function deleteRemoteChatSession(id: string): Promise<boolean> {
  try {
    await apiClient.delete(sessionPath(id));
    return true;
  } catch (error) {
    const status = normalizeAPIError(error).status;
    if (status === 404) return true;
    if (status >= 400 && status < 500) throw error;
    return false;
  }
}
// 每个账户、每个会话独立保存尚未同步的修改，刷新后重试。
type PendingChange = { id: string; title: string | null };
const changePrefix = (scope: string) => scope + '.pending.';
function pendingChanges(scope: string): PendingChange[] {
  try {
    return Object.keys(window.localStorage)
      .filter((key) => key.startsWith(changePrefix(scope)))
      .map((key) => ({
        id: key.slice(changePrefix(scope).length),
        title: JSON.parse(window.localStorage.getItem(key) ?? 'null') as string | null,
      }));
  } catch {
    return [];
  }
}
const writes = new Map<string, Promise<boolean>>();
function applyChange(scope: string, change: PendingChange): Promise<boolean> {
  const key = changePrefix(scope) + change.id;
  const task = (writes.get(key) ?? Promise.resolve(true)).then(async () => {
    if (scope !== storageKey()) return false;
    const value = JSON.stringify(change.title);
    try {
      const ok =
        change.title === null
          ? await deleteRemoteChatSession(change.id)
          : await renameRemoteChatSession(change.id, change.title);
      if (scope !== storageKey()) return false;
      if (ok) {
        try {
          window.localStorage.removeItem(key);
        } catch {
          /* 云端已保存。 */
        }
      } else window.localStorage.setItem(key, value);
      return true;
    } catch {
      // 无权限、无效参数等永久错误交给界面反馈。
      return false;
    }
  });
  writes.set(key, task);
  void task.finally(() => {
    if (writes.get(key) === task) writes.delete(key);
  });
  return task;
}
const pendingCreates = new Map<string, Promise<ChatSession | null>>();
let listVersion = 0;

export interface ChatSessionStoreState {
  sessions: ChatSession[];
  activeSessionId: string | null;
  hydrated: boolean;
  source: 'remote' | 'local';
  hydrate: () => Promise<void>;
  ensureRemote: (session: ChatSession) => Promise<ChatSession | null>;
  loadDetail: (id: string) => Promise<ChatSession | null>;
  createSession: (kbIds: number[], strategyProfile?: StrategyProfile) => ChatSession;
  selectSession: (sessionId: string) => ChatSession | null;
  renameSession: (sessionId: string, title: string) => Promise<boolean>;
  deleteSession: (sessionId: string) => Promise<boolean>;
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

  source: 'local',
  hydrate: async () => {
    const version = ++listVersion;
    const key = storageKey();
    const stored = readStoredSessions();
    set({
      sessions: stored,
      activeSessionId: stored[0]?.id ?? null,
      hydrated: true,
      source: 'local',
    });
    if (!getStoredSession()) return;
    const remote = await fetchRemoteChatSessions();
    if (!remote || key !== storageKey() || version !== listVersion) return;
    const changes = pendingChanges(key);
    for (const change of changes) {
      if (key !== storageKey() || version !== listVersion) return;
      if (await applyChange(key, change)) {
        const index = remote.findIndex((row) => row.id === change.id);
        if (index >= 0) {
          if (change.title === null) remote.splice(index, 1);
          else remote[index] = { ...remote[index], title: change.title };
        }
      } else if (key === storageKey()) {
        try {
          window.localStorage.removeItem(changePrefix(key) + change.id);
        } catch {
          /* 缓存不可写时使用云端结果。 */
        }
      }
    }
    if (key !== storageKey() || version !== listVersion) return;
    const sessions = remote
      .map((row) => {
        const cached = stored.find((s) => s.id === row.id);
        return { ...row, messages: cached?.messages ?? [], citations: cached?.citations ?? [] };
      })
      .concat(stored.filter((s) => s.source !== 'remote'));
    const active = get().activeSessionId;
    persistSessions(sessions);
    set({
      sessions,
      source: 'remote',
      activeSessionId: sessions.find((s) => s.id === active)?.id ?? sessions[0]?.id ?? null,
    });
  },
  ensureRemote: async (session) => {
    ++listVersion;
    if (session.source === 'remote') return session;
    if (!getStoredSession()) return null;
    const existing = pendingCreates.get(session.id);
    if (existing) return existing;
    const scope = storageKey();
    const pending = createRemoteChatSession(session.kbIds, session.strategyProfile)
      .then((remote) => {
        if (!remote || scope !== storageKey()) return null;
        if (!get().sessions.some((s) => s.id === session.id)) {
          void applyChange(scope, { id: remote.id, title: null });
          return null;
        }
        // 旧版和离线历史保留在本地，服务端从本次提问开始记录。
        const sessions = session.messages.length
          ? [remote, ...get().sessions]
          : get().sessions.map((s) => (s.id === session.id ? remote : s));
        persistSessions(sessions);
        set({
          sessions,
          source: 'remote',
          activeSessionId: get().activeSessionId === session.id ? remote.id : get().activeSessionId,
        });
        return remote;
      })
      .finally(() => pendingCreates.delete(session.id));
    pendingCreates.set(session.id, pending);
    return pending;
  },
  loadDetail: async (id) => {
    const cached = get().sessions.find((s) => s.id === id);
    if (!cached || cached.source !== 'remote') return cached ?? null;
    const scope = storageKey();
    try {
      const row = await fetchRemoteChatSessionDetail(id);
      if (scope !== storageKey() || get().activeSessionId !== id) return null;
      if (!row) return cached;
      const pending = pendingChanges(scope).find((change) => change.id === id);
      if (pending?.title) row.title = pending.title;
      const sessions = get().sessions.map((s) => (s.id === id ? row : s));
      persistSessions(sessions);
      set({ sessions });
      return row;
    } catch {
      if (scope === storageKey()) {
        const sessions = get().sessions.filter((s) => s.id !== id);
        persistSessions(sessions);
        set({
          sessions,
          activeSessionId: get().activeSessionId === id ? null : get().activeSessionId,
        });
      }
      return null;
    }
  },

  createSession: (kbIds, strategyProfile = 'standard') => {
    ++listVersion;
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

  renameSession: async (sessionId, title) => {
    ++listVersion;
    const cleaned = title.trim();
    if (!cleaned) return false;
    const creating = pendingCreates.get(sessionId);
    if (creating) sessionId = (await creating)?.id ?? sessionId;
    const key = storageKey();
    if (
      get().sessions.find((s) => s.id === sessionId)?.source === 'remote' &&
      !(await applyChange(key, { id: sessionId, title: cleaned }))
    )
      return false;
    if (storageKey() !== key) return false;
    set((state) => {
      const nextSessions = state.sessions.map((item) =>
        item.id === sessionId ? { ...item, title: cleaned, updatedAt: Date.now() } : item
      );
      persistSessions(nextSessions);
      return { sessions: nextSessions };
    });
    return true;
  },

  deleteSession: async (sessionId) => {
    ++listVersion;
    const key = storageKey();
    if (
      get().sessions.find((s) => s.id === sessionId)?.source === 'remote' &&
      !(await applyChange(key, { id: sessionId, title: null }))
    )
      return false;
    if (storageKey() !== key) return false;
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
    return true;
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
