/**
 * 全局 API 客户端（基于 axios）。
 *
 * 职责：
 * - 统一注入 Authorization 头（Bearer access_token）
 * - 统一解包后端响应体（{ code, message, data } 结构），见 {@link unwrapPayload}
 * - 401 自动刷新 token 并重试原请求（单例去重，见 {@link refreshSession}）
 * - 刷新失败 / 非鉴权接口 401 时清理会话并跳转登录
 *
 * 导出两个 axios 实例：
 * - {@link refreshClient}：专用于刷新 token 的裸实例（不经过拦截器，避免循环刷新）
 * - {@link apiClient}（默认导出）：业务请求统一使用的实例
 */
import axios, {
  AxiosHeaders,
  AxiosInstance,
  AxiosResponse,
  InternalAxiosRequestConfig,
} from 'axios';
import { AUTH_API, API_BASE_URL } from '@/config/api';
import {
  clearStoredSession,
  getAccessToken,
  getRefreshToken,
  setStoredSession,
} from '@/services/auth/session';
import type { AuthSession, SessionResponse } from '@/types/auth';
import { APIError, normalizeAPIError } from './errors';

/** 可重试的请求配置：在原生配置上扩展 _retry 标记，防止刷新后无限重试。 */
type RetriableConfig = InternalAxiosRequestConfig & {
  /** 是否已重试过一次（true 则不再触发刷新重试） */
  _retry?: boolean;
};

/** 401 未授权回调（由外部注入，如全局 Provider 主动登出），为 null 时走默认跳转登录逻辑。 */
type UnauthorizedHandler = (() => void) | null;

/**
 * 刷新 token 专用 axios 实例。
 *
 * 独立于 {@link apiClient}，不挂载业务拦截器，
 * 避免刷新请求本身触发 401 重试导致死循环。
 */
export const refreshClient: AxiosInstance = axios.create({
  baseURL: API_BASE_URL,
  timeout: 30000,
  headers: {
    'Content-Type': 'application/json',
  },
});

/** 业务请求统一使用的 axios 实例（挂载请求/响应拦截器）。 */
const apiClient: AxiosInstance = axios.create({
  baseURL: API_BASE_URL,
  timeout: 30000,
  headers: {
    'Content-Type': 'application/json',
  },
});

/**
 * 刷新 token 的单例 Promise。
 *
 * 用于并发去重：当多个请求同时遇到 401 时，只发起一次刷新，
 * 所有等待方共享同一个 refreshPromise，刷新完成后统一恢复。
 * finally 中置空，供下次过期时再次刷新。
 */
let refreshPromise: Promise<AuthSession | null> | null = null;

/** 外部注入的 401 处理回调。 */
let unauthorizedHandler: UnauthorizedHandler = null;

/**
 * 解包后端响应体。
 *
 * 后端统一响应结构为 `{ code, message, data }`：
 * - code === 200：返回 data 字段（业务数据）
 * - 其他 code：抛出 APIError
 *
 * 特例（双层 data.data 解包）：
 * 部分接口（如 /me）的后端实现会把数据再包一层，返回 `{ code:200, data:{ data: <实际数据> } }`。
 * 当 data 仅含唯一键 data 时，再下钻一层取内层 data，兼容这种历史包裹格式。
 *
 * 若响应体不符合 { code } 结构（如文件下载等裸响应），原样返回 payload。
 */
function unwrapPayload(response: AxiosResponse) {
  const payload = response?.data;
  if (payload && typeof payload === 'object' && 'code' in payload) {
    if (payload.code === 200) {
      let data = payload.data;
      // 双层解包特例：data 仅含唯一 data 键时下钻一层，兼容 { data: { data: x } } 包裹
      if (data && typeof data === 'object' && 'data' in data && Object.keys(data).length === 1) {
        data = (data as { data: unknown }).data;
      }
      return data;
    }
    throw new APIError({
      message: payload.message || '请求失败',
      status: response.status,
      code: 'unknown',
      response,
    });
  }

  return payload;
}

/**
 * 规范化请求 URL，避免 baseURL 与请求 url 同时带 /api 导致路径重复。
 *
 * 当 baseURL 以 /api 结尾、且请求 url 以 /api/ 开头时，
 * 去掉请求 url 开头的 /api 前缀，最终拼出 .../api/xxx 而非 .../api/api/xxx。
 */
function normalizeRequestUrl(config: InternalAxiosRequestConfig) {
  const baseURL = config.baseURL || '';
  const requestUrl = config.url || '';
  if (baseURL.endsWith('/api') && requestUrl.startsWith('/api/')) {
    config.url = requestUrl.replace(/^\/api/, '');
  }
}

/** 确保 config.headers 是 AxiosHeaders 实例（便于安全调用 has/set）。 */
function ensureHeaders(config: InternalAxiosRequestConfig): AxiosHeaders {
  const headers = config.headers instanceof AxiosHeaders ? config.headers : new AxiosHeaders(config.headers);
  config.headers = headers;
  return headers;
}

/** 判断 url 是否为鉴权接口（登录/注册/刷新）。鉴权接口的 401 不触发刷新重试。 */
function isAuthEndpoint(url?: string): boolean {
  if (!url) {
    return false;
  }

  return [AUTH_API.LOGIN, AUTH_API.REGISTER, AUTH_API.REFRESH].some((path) => url.includes(path));
}

/** 跳转登录页。携带 next 参数以便登录后回跳原页面。 */
function redirectToLogin() {
  if (unauthorizedHandler) {
    unauthorizedHandler();
    return;
  }

  // SSR 环境下无 window，直接返回避免报错
  if (typeof window === 'undefined') {
    return;
  }

  const path = `${window.location.pathname}${window.location.search}`;
  // 仅对有效业务路径拼接 next，避免登录/注册页互相回跳
  const next = path && path !== '/' && path !== '/login' && path !== '/register' ? `?next=${encodeURIComponent(path)}` : '';
  window.location.assign(`/login${next}`);
}

/** 会话失效统一处理：清除本地会话并跳转登录。 */
function handleUnauthorizedFailure() {
  clearStoredSession();
  redirectToLogin();
}

/**
 * 判断当前错误是否应该触发刷新重试。
 *
 * 满足以下全部条件才刷新：
 * 1. 状态码为 401
 * 2. 未重试过（_retry 不为 true）
 * 3. 非鉴权接口（登录/注册/刷新自身的 401 不刷新）
 * 4. 本地存在 refresh_token
 */
function isPublicShare(url?: string) {
  return /(?:^|\/)public\/shares\//.test(url ?? '');
}

function shouldRefresh(error: unknown, config?: RetriableConfig): boolean {
  const normalized = normalizeAPIError(error);
  if (normalized.status !== 401) {
    return false;
  }
  if (!config || config._retry || isAuthEndpoint(config.url) || isPublicShare(config.url)) {
    return false;
  }
  return Boolean(getRefreshToken());
}

/**
 * 刷新会话（单例去重）。
 *
 * 利用模块级 {@link refreshPromise} 实现：并发场景下首个 401 请求发起刷新，
 * 后续 401 请求复用同一个 Promise，避免并发多次刷新导致 refresh_token 失效。
 * finally 中清空 refreshPromise，供下次过期再次刷新。
 *
 * 刷新成功：写入新会话并返回；失败：抛出规范化错误。
 */
async function refreshSession(): Promise<AuthSession | null> {
  // 已有刷新在进行中，直接复用，实现并发去重
  if (refreshPromise) {
    return refreshPromise;
  }

  const refreshToken = getRefreshToken();
  if (!refreshToken) {
    return null;
  }

  refreshPromise = refreshClient
    .post(AUTH_API.REFRESH, {
      refresh_token: refreshToken,
    })
    .then((response) => {
      const session = unwrapPayload(response) as SessionResponse;
      return setStoredSession(session);
    })
    .catch((error) => {
      throw normalizeAPIError(error);
    })
    .finally(() => {
      // 刷新结束（无论成败）清空单例，允许下次过期再刷新
      refreshPromise = null;
    });

  return refreshPromise;
}

/**
 * 注入外部 401 处理回调。
 *
 * 由全局 AuthProvider 调用，在会话失效时执行自定义登出逻辑
 * （如清空上下文状态），而非走默认的硬跳转登录。
 */
export function setUnauthorizedHandler(handler: UnauthorizedHandler) {
  unauthorizedHandler = handler;
}

// 请求拦截器：规范 URL、处理 FormData 头、注入 Authorization
apiClient.interceptors.request.use(
  (config: InternalAxiosRequestConfig) => {
    normalizeRequestUrl(config);
    const headers = ensureHeaders(config);

    // FormData 上传时移除默认 Content-Type，交由浏览器自动设置 boundary
    if (typeof FormData !== 'undefined' && config.data instanceof FormData) {
      headers.delete('Content-Type');
      headers.delete('content-type');
    }

    // 注入 access_token，若调用方已显式设置 Authorization 则不覆盖
    const accessToken = getAccessToken();
    if (accessToken && !headers.has('Authorization') && !isPublicShare(config.url)) {
      headers.set('Authorization', `Bearer ${accessToken}`);
    }

    return config;
  },
  (error) => Promise.reject(normalizeAPIError(error))
);

// 响应拦截器：成功时解包响应体；失败时按需刷新重试或清理会话
apiClient.interceptors.response.use(
  (response: AxiosResponse) => unwrapPayload(response),
  async (error) => {
    const config = error?.config as RetriableConfig | undefined;

    // 命中刷新条件：刷新 token 后用新 token 重放原请求（仅重试一次）
    if (shouldRefresh(error, config)) {
      try {
        const requestConfig = config as RetriableConfig;
        // 标记已重试，防止刷新后仍 401 时再次进入刷新分支造成死循环
        requestConfig._retry = true;
        const session = await refreshSession();
        if (!session) {
          // 无 refresh_token 或刷新失败，清理会话并跳转登录
          handleUnauthorizedFailure();
          throw normalizeAPIError(error);
        }

        // 用新 access_token 覆盖原请求头并重放
        const headers = ensureHeaders(requestConfig);
        headers.set('Authorization', `Bearer ${session.access_token}`);
        return apiClient(requestConfig);
      } catch (refreshError) {
        // 刷新失败：清理会话并跳转登录
        handleUnauthorizedFailure();
        return Promise.reject(normalizeAPIError(refreshError));
      }
    }

    const normalized = normalizeAPIError(error);
    // 非鉴权接口的 401（不满足刷新条件，如刷新接口自身 401）：清理会话并跳转登录
    if (normalized.status === 401 && !isAuthEndpoint(config?.url) && !isPublicShare(config?.url)) {
      handleUnauthorizedFailure();
    }

    return Promise.reject(normalized);
  }
);

export default apiClient;
