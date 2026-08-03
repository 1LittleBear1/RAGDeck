/**
 * 角色权限判定工具（前端 UX 层）。
 *
 * 职责：基于用户角色（owner/admin/member/viewer）判定能否执行特定操作，
 * 用于前端 UI 的按钮禁用、菜单隐藏等交互引导。
 *
 * 安全说明：本文件仅作前端交互优化，真正的权限校验必须在后端 API 独立完成，
 * 前端判定结果不可信任。后端 403 时前端应正确兜底展示无权限态。
 *
 * 角色层级（由高到低）：
 * - owner：租户所有者，全部权限
 * - admin：管理员，除租户设置外全部权限
 * - member：成员，可创建/上传/管理 API Key，不可删除知识库、不可查看租户设置
 * - viewer：只读，无任何写权限
 */

import type { UserRole } from '@/types/auth';

/** 是否可创建知识库：owner / admin / member 可创建，viewer 不可。 */
export function canCreateKB(role?: UserRole): boolean {
  return role === 'owner' || role === 'admin' || role === 'member';
}

/** 是否可上传文档：owner / admin / member 可上传，viewer 不可。 */
export function canUploadDocument(role?: UserRole): boolean {
  return role === 'owner' || role === 'admin' || role === 'member';
}

/** 是否可删除知识库：仅 owner / admin 可删除（高风险操作，member 不可）。 */
export function canDeleteKB(role?: UserRole): boolean {
  return role === 'owner' || role === 'admin';
}

/** 是否可管理 API Key（创建/轮转/删除）：owner / admin / member 可管理，viewer 不可。 */
export function canManageAPIKey(role?: UserRole): boolean {
  return role === 'owner' || role === 'admin' || role === 'member';
}

/** 是否可查看租户设置：仅 owner 可查看（租户级配置敏感，admin 也不可见）。 */
export function canViewTenantSettings(role?: UserRole): boolean {
  return role === 'owner';
}

/** 是否可查看用量统计：owner / admin / member 可查看，viewer 不可。 */
export function canViewUsage(role?: UserRole): boolean {
  return role === 'owner' || role === 'admin' || role === 'member';
}
