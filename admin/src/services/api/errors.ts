/**
 * API 错误模型与规范化工具。
 *
 * 职责：
 * - 定义统一的 APIError 类型与错误码枚举（APIErrorCode）
 * - 将 axios 原始错误、网络错误、后端业务错误体统一规范化为 APIError
 * - 提供常见错误判定（401/配额）与面向用户的错误消息格式化
 *
 * 设计说明：
 * - 业务层只依赖 normalizeAPIError 与判定函数，不直接处理 axios error 结构
 * - inferCode 根据状态码 + 消息文本推断业务错误码，兼容后端多种错误体格式
 */

/** API 业务错误码枚举。用于区分鉴权、配额、资源冲突等业务错误类型。 */
export type APIErrorCode =
  | 'unauthorized'
  | 'invalid_token'
  | 'forbidden'
  | 'tenant_suspended'
  | 'not_found'
  | 'email_exists'
  | 'weak_password'
  | 'quota_exceeded'
  | 'rate_limited'
  | 'unknown';

/** 配额错误详情。当错误码为 quota_exceeded / rate_limited 时携带配额上下文。 */
export type QuotaErrorDetails = {
  /** 配额类型（如 api_calls / storage） */
  quota_type?: string;
  /** 当前用量 */
  current?: number;
  /** 配额上限 */
  limit?: number;
  /** 配额重置时间（ISO 字符串） */
  reset_at?: string;
};

/**
 * 统一 API 错误类型。
 *
 * 包装原始错误信息，附带 HTTP 状态码、业务错误码、配额详情与原始响应，
 * 供上层（拦截器、组件、TanStack Query 错误处理）统一消费。
 */
export class APIError extends Error {
  /** HTTP 状态码（网络错误时为 0） */
  status: number;
  /** 业务错误码 */
  code: APIErrorCode;
  /** 配额详情（仅配额类错误） */
  details?: QuotaErrorDetails;
  /** 原始响应（axios error.response，便于上层读取响应体） */
  response?: unknown;

  constructor({
    message,
    status,
    code,
    details,
    response,
  }: {
    message: string;
    status: number;
    code: APIErrorCode;
    details?: QuotaErrorDetails;
    response?: unknown;
  }) {
    super(message);
    this.name = 'APIError';
    this.status = status;
    this.code = code;
    this.details = details;
    this.response = response;
  }
}

/**
 * 从未知错误对象中提取 HTTP 状态码与响应体。
 *
 * 兼容 axios error（含 response.status / response.data）与其他 Error。
 * 无响应体时返回 status: 0（用于网络错误、超时等无 HTTP 响应的场景）。
 */
function extractPayload(error: unknown): { status: number; body?: any } {
  if (
    error &&
    typeof error === 'object' &&
    'response' in error &&
    error.response &&
    typeof error.response === 'object'
  ) {
    const response = error.response as { status?: number; data?: unknown };
    return {
      status: response.status ?? 0,
      body: response.data,
    };
  }

  return { status: 0 };
}

/**
 * 根据状态码与消息文本推断业务错误码。
 *
 * 推断规则（按优先级）：
 * - 401：消息含 expired/invalid token → invalid_token，否则 unauthorized
 * - 403：消息含 tenant + disabled/suspended → tenant_suspended，否则 forbidden
 * - 404 → not_found
 * - 409 → email_exists（邮箱已注册）
 * - 422 或 400+password → weak_password
 * - 429：消息含 quota → quota_exceeded，否则 rate_limited
 * - 其他 → unknown
 */
function inferCode(status: number, message: string, body?: any): APIErrorCode {
  const serverCode =
    typeof body?.code === 'string'
      ? body.code.toLowerCase()
      : typeof body?.error === 'string'
        ? body.error.toLowerCase()
        : '';
  const text = `${serverCode} ${message}`.toLowerCase();

  if (status === 401) {
    if (text.includes('expired') || text.includes('invalid token')) {
      return 'invalid_token';
    }
    return 'unauthorized';
  }
  if (status === 403) {
    if (text.includes('tenant') && (text.includes('disabled') || text.includes('suspended'))) {
      return 'tenant_suspended';
    }
    return 'forbidden';
  }
  if (status === 404) {
    return 'not_found';
  }
  if (status === 409) {
    return 'email_exists';
  }
  if (status === 422 || (status === 400 && text.includes('password'))) {
    return 'weak_password';
  }
  if (status === 429) {
    if (text.includes('quota')) {
      return 'quota_exceeded';
    }
    return 'rate_limited';
  }

  return 'unknown';
}

/**
 * 将任意错误规范化为 APIError。
 *
 * - 已是 APIError：原样返回（避免重复包装丢失原始信息）
 * - 其他错误：提取状态码与响应体，推断业务码与配额详情，构造新 APIError
 * - 消息优先级：响应体 message > 响应体 error > 原始 error.message > 默认兜底
 */
export function normalizeAPIError(error: unknown): APIError {
  if (error instanceof APIError) {
    return error;
  }

  const { status, body } = extractPayload(error);
  const message =
    (typeof body?.message === 'string' && body.message) ||
    (typeof body?.error === 'string' && body.error) ||
    (error && typeof error === 'object' && 'message' in error && typeof error.message === 'string'
      ? error.message
      : '请求失败，请稍后重试');
  const code = inferCode(status, message, body);
  const details = body?.data && typeof body.data === 'object' ? (body.data as QuotaErrorDetails) : undefined;

  return new APIError({
    message,
    status,
    code,
    details,
    response:
      error && typeof error === 'object' && 'response' in error ? (error as { response: unknown }).response : undefined,
  });
}

/** 判断错误是否为 401 未授权（用于触发 token 刷新或登出）。 */
export function isUnauthorizedError(error: unknown): boolean {
  const normalized = normalizeAPIError(error);
  return normalized.status === 401;
}

/** 判断错误是否为配额类（配额耗尽或限流），用于展示配额详情。 */
export function isQuotaError(error: unknown): boolean {
  const normalized = normalizeAPIError(error);
  return normalized.code === 'quota_exceeded' || normalized.code === 'rate_limited';
}

/**
 * 提取面向用户的错误消息。
 *
 * 优先返回规范化后的 message，为空时回退到 fallback（默认"请求失败，请稍后重试"）。
 */
export function getErrorMessage(error: unknown, fallback = '请求失败，请稍后重试'): string {
  const normalized = normalizeAPIError(error);
  return normalized.message || fallback;
}

/**
 * 格式化配额错误为可读字符串。
 *
 * 无配额详情时返回原始消息；有详情时拼接配额类型、当前/上限、重置时间，
 * 用于在 UI 上展示完整的配额耗尽提示。
 */
export function formatQuotaError(error: unknown): string {
  const normalized = normalizeAPIError(error);
  if (!normalized.details) {
    return normalized.message;
  }

  const parts = [normalized.message];
  if (normalized.details.quota_type) {
    parts.push(`配额类型：${normalized.details.quota_type}`);
  }
  if (
    typeof normalized.details.current === 'number' &&
    typeof normalized.details.limit === 'number'
  ) {
    parts.push(`当前 ${normalized.details.current} / 上限 ${normalized.details.limit}`);
  }
  if (normalized.details.reset_at) {
    parts.push(`重置时间：${normalized.details.reset_at}`);
  }
  return parts.join('，');
}
