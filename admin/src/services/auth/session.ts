import type { AuthSession, SessionResponse } from '@/types/auth';

/**
 * 会话存储策略（短期缓解方案，对应 SEC-05 / FE-01）：
 * access_token / refresh_token 现改用 window.sessionStorage 存储，
 * 关闭浏览器标签页即自动清除，降低 XSS 窃取 token 后的持久化风险。
 *
 * 长期方案：应迁移到 httpOnly + Secure + SameSite Cookie，
 * 由后端在登录 / 刷新接口通过 Set-Cookie 下发，前端 JS 无法读取，
 * 从根本上规避 XSS 窃取 token。该方案需后端配合调整鉴权接口（归后续波次）。
 *
 * SSR 兼容：所有 Storage 访问均通过 isBrowser() 守卫，
 * typeof window === 'undefined'（服务端渲染）时不触碰 sessionStorage。
 */
const SESSION_STORAGE_KEY = 'admin.auth.session';
/**
 * Token 过期前提前刷新的缓冲时间（毫秒）。
 *
 * 用途：在 access_token 实际过期前 30 秒即视为失效，提前触发刷新，
 * 避免请求恰好命中过期瞬间导致 401 抖动（时钟漂移 / 网络延迟容忍）。
 * 30_000ms = 30 秒，是常见的 token 提前刷新经验值。
 */
const EXPIRY_SKEW_MS = 30_000;

type SessionListener = (session: AuthSession | null) => void;

let cachedSession: AuthSession | null | undefined;
const listeners = new Set<SessionListener>();

function isBrowser(): boolean {
  return typeof window !== 'undefined';
}

function notify(session: AuthSession | null): void {
  listeners.forEach((listener) => listener(session));
}

function normalizeSession(session: SessionResponse): AuthSession {
  return {
    ...session,
    expires_at: Date.now() + session.expires_in * 1000,
  };
}

function readSessionFromStorage(): AuthSession | null {
  if (!isBrowser()) {
    return null;
  }

  // 从 sessionStorage 读取会话（短期缓解方案，长期应改用 httpOnly Cookie）
  const raw = window.sessionStorage.getItem(SESSION_STORAGE_KEY);
  if (!raw) {
    return null;
  }

  try {
    const parsed = JSON.parse(raw) as AuthSession;
    if (
      !parsed ||
      typeof parsed.access_token !== 'string' ||
      typeof parsed.refresh_token !== 'string' ||
      typeof parsed.expires_at !== 'number'
    ) {
      window.sessionStorage.removeItem(SESSION_STORAGE_KEY);
      return null;
    }
    return parsed;
  } catch {
    window.sessionStorage.removeItem(SESSION_STORAGE_KEY);
    return null;
  }
}

/**
 * 读取当前会话。优先返回内存缓存，未缓存时从 sessionStorage 反序列化。
 * 反序列化失败或字段缺失时清除脏数据并返回 null。
 */
export function getStoredSession(): AuthSession | null {
  if (cachedSession !== undefined) {
    return cachedSession;
  }

  cachedSession = readSessionFromStorage();
  return cachedSession;
}

/**
 * 写入会话到内存缓存与 sessionStorage，并通知订阅者。
 *
 * 接受 SessionResponse（登录/刷新返回）或已含 expires_at 的 AuthSession，
 * 前者会通过 expires_in 计算本地过期时间戳。
 */
export function setStoredSession(session: SessionResponse | AuthSession): AuthSession {
  const normalized =
    'expires_at' in session ? (session as AuthSession) : normalizeSession(session as SessionResponse);

  cachedSession = normalized;

  if (isBrowser()) {
    // 写入 sessionStorage（短期缓解方案，长期应改用 httpOnly Cookie）
    window.sessionStorage.setItem(SESSION_STORAGE_KEY, JSON.stringify(normalized));
  }

  notify(normalized);
  return normalized;
}

/** 清除本地会话（内存缓存 + sessionStorage），并通知订阅者（触发登出态）。 */
export function clearStoredSession(): void {
  cachedSession = null;

  if (isBrowser()) {
    // 清除 sessionStorage 中的会话（短期缓解方案，长期应改用 httpOnly Cookie）
    window.sessionStorage.removeItem(SESSION_STORAGE_KEY);
  }

  notify(null);
}

/** 读取当前 access_token，无会话时返回 null。 */
export function getAccessToken(): string | null {
  return getStoredSession()?.access_token ?? null;
}

/** 读取当前 refresh_token，无会话时返回 null。 */
export function getRefreshToken(): string | null {
  return getStoredSession()?.refresh_token ?? null;
}

/**
 * 判断当前会话是否仍然有效。
 *
 * 判定条件：存在会话且未进入提前过期窗口（expires_at > now + EXPIRY_SKEW_MS），
 * 即距离真正过期还有超过 30 秒缓冲。已进入缓冲窗口的会话视为失效，应触发刷新。
 */
export function hasValidSession(): boolean {
  const session = getStoredSession();
  if (!session) {
    return false;
  }

  return session.expires_at > Date.now() + EXPIRY_SKEW_MS;
}

/**
 * 订阅会话变更。会话写入/清除时会触发 listener。
 * 返回取消订阅函数，用于在组件卸载时清理。
 */
export function subscribeToSession(listener: SessionListener): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

/**
 * 重置会话内存缓存（强制下次读取重新从 sessionStorage 反序列化）。
 * 主要用于测试场景或外部已知 sessionStorage 变化的强制刷新。
 */
export function resetSessionCache(): void {
  cachedSession = undefined;
}
