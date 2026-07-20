import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  clearStoredSession,
  getAccessToken,
  getRefreshToken,
  getStoredSession,
  resetSessionCache,
  setStoredSession,
} from '@/services/auth/session';
import type { SessionResponse } from '@/types/auth';

// 与 session.ts 内部的存储键保持一致，用于断言落到 sessionStorage
const SESSION_STORAGE_KEY = 'admin.auth.session';

const validSession: SessionResponse = {
  access_token: 'access-token',
  refresh_token: 'refresh-token',
  expires_in: 3600,
  user_id: 1,
  role: 'owner',
  tenant_id: 2,
};

describe('session 存储迁移（sessionStorage）', () => {
  beforeEach(() => {
    window.sessionStorage.clear();
    window.localStorage.clear();
    resetSessionCache();
  });

  afterEach(() => {
    // 还原所有 stub（SSR 测试会 stub 掉 window）
    vi.unstubAllGlobals();
    window.sessionStorage.clear();
    window.localStorage.clear();
    resetSessionCache();
  });

  it('access_token / refresh_token 写入 sessionStorage，不写入 localStorage', () => {
    setStoredSession(validSession);

    // sessionStorage 中应能取到完整会话
    const raw = window.sessionStorage.getItem(SESSION_STORAGE_KEY);
    expect(raw).not.toBeNull();
    const parsed = JSON.parse(raw as string);
    expect(parsed.access_token).toBe('access-token');
    expect(parsed.refresh_token).toBe('refresh-token');

    // localStorage 不应残留 token（迁移后不再使用 localStorage）
    expect(window.localStorage.getItem(SESSION_STORAGE_KEY)).toBeNull();

    // 读取接口应返回 sessionStorage 中的 token
    expect(getAccessToken()).toBe('access-token');
    expect(getRefreshToken()).toBe('refresh-token');
  });

  it('clearStoredSession 后 sessionStorage 与内存缓存均无残留', () => {
    setStoredSession(validSession);
    expect(window.sessionStorage.getItem(SESSION_STORAGE_KEY)).not.toBeNull();
    expect(getStoredSession()).not.toBeNull();

    clearStoredSession();

    // sessionStorage 中已清除
    expect(window.sessionStorage.getItem(SESSION_STORAGE_KEY)).toBeNull();
    // 内存缓存已清空
    expect(getStoredSession()).toBeNull();
    expect(getAccessToken()).toBeNull();
    expect(getRefreshToken()).toBeNull();
  });

  it('SSR（typeof window === undefined）下不崩溃且不触碰 sessionStorage', () => {
    // 模拟服务端渲染：window 不存在
    vi.stubGlobal('window', undefined);

    // 以下调用在 SSR 环境下应安全返回，不得抛异常
    expect(() => setStoredSession(validSession)).not.toThrow();
    expect(() => clearStoredSession()).not.toThrow();
    expect(() => getStoredSession()).not.toThrow();
    expect(() => getAccessToken()).not.toThrow();
    expect(() => getRefreshToken()).not.toThrow();
  });

  it('损坏的存储数据被读取时自动清理，无残留', () => {
    // 写入一段非法 JSON 模拟存储损坏
    window.sessionStorage.setItem(SESSION_STORAGE_KEY, 'not-a-json');
    resetSessionCache();

    // 读取时应返回 null 而非抛异常
    expect(getStoredSession()).toBeNull();
    // 损坏数据应被自动清除，不留残留
    expect(window.sessionStorage.getItem(SESSION_STORAGE_KEY)).toBeNull();
  });

  it('结构不完整的会话数据被读取时自动清理', () => {
    // 缺少 refresh_token，结构不合法
    window.sessionStorage.setItem(
      SESSION_STORAGE_KEY,
      JSON.stringify({ access_token: 'x', expires_at: Date.now() + 10000 })
    );
    resetSessionCache();

    expect(getStoredSession()).toBeNull();
    expect(window.sessionStorage.getItem(SESSION_STORAGE_KEY)).toBeNull();
  });
});
