/**
 * API Key 相关前端 API 契约类型定义。
 *
 * 覆盖：API Key 记录、创建/轮转响应。
 * 类型层零依赖，仅定义纯数据结构。
 */

/** API Key 记录。 */
export interface APIKeyRecord {
  /** 主键 ID */
  id: number;
  /** Key 名称（便于识别用途） */
  name: string;
  /** 关联应用 ID */
  app_id: string;
  /** Key 前缀（仅展示前几位，用于列表识别） */
  key_prefix: string;
  /** 权限列表 */
  permissions: string[];
  /** 状态（如 active/revoked） */
  status: string;
  /** 最近使用时间 */
  last_used_at: string;
  /** 过期时间 */
  expires_at: string;
  /** 创建时间 */
  created_at: string;
}

/** 创建 API Key 请求载荷。 */
export interface CreateAPIKeyPayload {
  /** Key 名称 */
  name: string;
  /** 关联应用 ID */
  app_id: string;
  /** 权限列表 */
  permissions: string[];
  /** 有效期（秒，可选） */
  expires_in?: number;
}

/** 创建 API Key 响应。在记录基础上额外返回完整 key（仅此一次可见）。 */
export interface CreateAPIKeyResponse extends APIKeyRecord {
  /** 完整的 API Key（仅创建时返回一次，后续不可再获取） */
  key: string;
}

/** 轮转 API Key 响应。返回新的完整 key。 */
export interface RotateAPIKeyResponse {
  /** 主键 ID */
  id: number;
  /** 新的完整 API Key（仅轮转时返回一次） */
  key: string;
  /** 新的 Key 前缀 */
  key_prefix: string;
  /** 创建时间 */
  created_at: string;
}
