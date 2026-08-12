/**
 * 认证相关前端 API 契约类型定义。
 *
 * 覆盖：用户角色、注册/登录/会话、用户信息、改密、认证状态。
 * 类型层零依赖，仅定义纯数据结构。
 */

/** 用户角色：owner=租户所有者 / admin=管理员 / member=成员 / viewer=只读 */
export type UserRole = 'owner' | 'admin' | 'member' | 'viewer';

/** 注册请求载荷。 */
export interface RegisterPayload {
  /** 邮箱（作为登录账号） */
  email: string;
  /** 密码 */
  password: string;
  /** 用户名 */
  name: string;
  /** 租户名（注册时同步创建租户） */
  tenant_name: string;
}

/** 注册响应。 */
export interface RegisterResponse {
  /** 新用户 ID */
  user_id: number;
  /** 邮箱 */
  email: string;
  /** 新租户 ID */
  tenant_id: number;
}

/** 登录请求载荷。 */
export interface LoginPayload {
  /** 邮箱 */
  email: string;
  /** 密码 */
  password: string;
}

/** 会话响应（登录/刷新接口返回）。 */
export interface SessionResponse {
  /** 访问令牌（access token） */
  access_token: string;
  /** 刷新令牌（refresh token） */
  refresh_token: string;
  /** 过期时间（秒） */
  expires_in: number;
  /** 用户 ID */
  user_id: number;
  /** 用户角色 */
  role: UserRole;
  /** 租户 ID */
  tenant_id: number;
}

/** 认证会话。在 SessionResponse 基础上补充本地计算的过期时间戳。 */
export interface AuthSession extends SessionResponse {
  /** 会话过期时间戳（毫秒，本地基于 expires_in 计算） */
  expires_at: number;
}

/** 当前登录用户信息。 */
export interface AuthUser {
  /** 用户 ID */
  user_id: number;
  /** 邮箱 */
  email: string;
  /** 用户名 */
  name: string;
  /** 用户角色 */
  role: UserRole;
  /** 租户 ID */
  tenant_id: number;
  /** 租户名 */
  tenant_name: string;
  /** 创建时间 */
  created_at?: string;
}

/** 修改密码请求载荷。 */
export interface ChangePasswordPayload {
  /** 旧密码 */
  old_password: string;
  /** 新密码 */
  new_password: string;
}

/** 认证状态：loading=初始加载中 / authenticated=已认证 / anonymous=未登录 */
export type AuthStatus = 'loading' | 'authenticated' | 'anonymous';
