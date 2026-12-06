'use client';

import { createContext, useContext, useEffect, useMemo, useState } from 'react';
import { message } from 'antd';
import apiClient from '@/services/api/client';
import { AUTH_API } from '@/config/api';
import type {
  AuthSession,
  AuthStatus,
  AuthUser,
  ChangePasswordPayload,
  LoginPayload,
  RegisterPayload,
  RegisterResponse,
  SessionResponse,
} from '@/types/auth';
import { getErrorMessage } from '@/services/api/errors';
import {
  clearStoredSession,
  getStoredSession,
  setStoredSession,
  subscribeToSession,
} from './session';

/**
 * 认证上下文值。由 AuthProvider 提供，供受保护页面与组件通过 useAuth 消费。
 *
 * - status：当前认证状态（loading=初始加载中 / authenticated=已认证 / anonymous=未登录）
 * - session / user：当前会话与用户信息，未登录时为 null
 * - login / register / logout / changePassword：认证相关操作
 * - loadMe：拉取当前用户信息（/v1/auth/me）
 */
type AuthContextValue = {
  status: AuthStatus;
  session: AuthSession | null;
  user: AuthUser | null;
  login: (payload: LoginPayload) => Promise<AuthUser>;
  register: (payload: RegisterPayload) => Promise<RegisterResponse>;
  loadMe: () => Promise<AuthUser>;
  logout: (options?: { redirectTo?: string; silent?: boolean }) => void;
  changePassword: (payload: ChangePasswordPayload) => Promise<void>;
};

const AuthContext = createContext<AuthContextValue | null>(null);

/**
 * 认证上下文 Provider。
 *
 * 职责：
 * - 挂载时从 sessionStorage 恢复会话，并调用 /me 拉取用户信息
 * - 订阅 session 模块的会话变更（如 401 自动登出），同步上下文状态
 * - 暴露 login / register / logout / changePassword 等认证操作
 *
 * 使用：在根 layout 包裹 <AuthProvider>，子树通过 useAuth 获取认证上下文。
 */
export function AuthProvider({ children }: { children: React.ReactNode }) {
  const [status, setStatus] = useState<AuthStatus>('loading');
  const [session, setSession] = useState<AuthSession | null>(null);
  const [user, setUser] = useState<AuthUser | null>(null);

  /**
   * 登出当前用户。
   *
   * - 清除本地会话与上下文状态，置为 anonymous
   * - 非 silent 模式下硬跳转到登录页（可选 redirectTo 自定义目标）
   * - silent 模式仅清理状态不跳转，用于 /me 失败等静默登出场景
   */
  const logout = (options?: { redirectTo?: string; silent?: boolean }) => {
    clearStoredSession();
    setSession(null);
    setUser(null);
    setStatus('anonymous');

    if (!options?.silent && typeof window !== 'undefined') {
      window.location.assign(options?.redirectTo ?? '/login');
    }
  };

  /** 拉取当前用户信息（/v1/auth/me），成功后置为 authenticated。 */
  const loadMe = async (): Promise<AuthUser> => {
    const profile = (await apiClient.get(AUTH_API.ME)) as AuthUser;
    setUser(profile);
    setStatus('authenticated');
    return profile;
  };

  /**
   * 登录：POST /v1/auth/login -> 写入会话 -> 拉取用户信息。
   * 登录成功后返回完整用户信息（含角色、租户）。
   */
  const login = async (payload: LoginPayload): Promise<AuthUser> => {
    const nextSession = (await apiClient.post(AUTH_API.LOGIN, payload)) as SessionResponse;
    const normalized = setStoredSession(nextSession);
    setSession(normalized);
    return loadMe();
  };

  /** 注册：POST /v1/auth/register，返回新用户与租户 ID。注册后需用户另行登录。 */
  const register = async (payload: RegisterPayload): Promise<RegisterResponse> => {
    return (await apiClient.post(AUTH_API.REGISTER, payload)) as RegisterResponse;
  };

  /** 修改密码：PUT /v1/auth/password。成功后不强制登出，由用户决定是否重新登录。 */
  const changePassword = async (payload: ChangePasswordPayload): Promise<void> => {
    await apiClient.put(AUTH_API.PASSWORD, payload);
  };

  useEffect(() => {
    // 订阅 session 模块的会话变更（如 401 自动刷新失败触发 clearStoredSession）
    const unsubscribe = subscribeToSession((nextSession) => {
      setSession(nextSession);
      if (!nextSession) {
        setUser(null);
        setStatus('anonymous');
      }
    });

    // 挂载时尝试从 sessionStorage 恢复会话
    const initialSession = getStoredSession();
    setSession(initialSession);

    // 无会话直接置为 anonymous；有会话则拉取 /me 校验有效性
    if (!initialSession) {
      setStatus('anonymous');
      return unsubscribe;
    }

    // /me 失败（token 失效等）时静默登出，避免循环跳转
    void loadMe().catch((error) => {
      message.warning(getErrorMessage(error, '登录状态已失效，请重新登录'));
      logout({ silent: true });
    });

    return unsubscribe;
  }, []);

  const value = useMemo<AuthContextValue>(
    () => ({
      status,
      session,
      user,
      login,
      register,
      loadMe,
      logout,
      changePassword,
    }),
    [status, session, user]
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

/**
 * 获取认证上下文。必须在 AuthProvider 子树内调用，否则抛错。
 * 返回的 context value 随会话状态变化自动更新。
 */
export function useAuth(): AuthContextValue {
  const context = useContext(AuthContext);
  if (!context) {
    throw new Error('useAuth must be used within AuthProvider');
  }
  return context;
}

/** 可选认证上下文读取：在预览页或独立单元测试未包裹 AuthProvider 时安全返回 null。 */
export function useOptionalAuth(): AuthContextValue | null {
  return useContext(AuthContext);
}
