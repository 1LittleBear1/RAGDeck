/**
 * 租户相关前端 API 契约类型定义。
 *
 * 覆盖：租户摘要、租户详情、用量与配额。
 * 类型层零依赖，仅定义纯数据结构。
 */

/** 租户摘要。 */
export interface TenantSummary {
  /** 租户 ID */
  tenant_id: number;
  /** 租户名称 */
  name: string;
  /** 租户短标识（URL 友好的别名） */
  slug?: string;
  /** 套餐计划 */
  plan?: string;
  /** 租户状态 */
  status?: string;
}

/** 租户详情。在摘要基础上补充配额上限与时间。 */
export interface TenantDetail extends TenantSummary {
  /** 创建时间 */
  created_at?: string;
  /** 更新时间 */
  updated_at?: string;
  /** 知识库数量上限 */
  max_kb_count: number;
  /** 文档数量上限 */
  max_doc_count: number;
  /** 存储上限（MB） */
  max_storage_mb: number;
  /** 每日 API 调用上限 */
  max_api_calls_per_day: number;
}

/** 租户用量配额上限。 */
export interface TenantUsageLimits {
  /** 知识库数量上限 */
  max_kb_count: number;
  /** 文档数量上限 */
  max_doc_count: number;
  /** 存储上限（MB） */
  max_storage_mb: number;
  /** 每日 API 调用上限 */
  max_api_calls_per_day: number;
}

/** 租户用量。当前用量 + 配额上限。 */
export interface TenantUsage {
  /** 今日 API 调用数 */
  api_calls_today: number;
  /** 本月 API 调用数 */
  api_calls_this_month?: number;
  /** 知识库数量 */
  kb_count: number;
  /** 文档数量 */
  doc_count: number;
  /** 已用存储（MB） */
  storage_mb: number;
  /** 配额上限 */
  limits: TenantUsageLimits;
}
