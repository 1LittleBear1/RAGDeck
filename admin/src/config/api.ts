/**
 * API 端点配置层。
 *
 * 职责：
 * - 规范化 API baseURL（强制同源 /api 代理，避免跨域暴露）
 * - 集中声明所有后端接口路径常量，按业务模块分组
 *
 * 配置层零业务依赖，仅导出常量与纯函数，不反向 import 组件/服务。
 */

const rawAPIBaseURL = process.env.NEXT_PUBLIC_API_BASE_URL?.trim();

/**
 * 规范化 API baseURL。
 *
 * 安全意图（对应 FE-05 / CSP 同源策略）：
 * - 当 baseURL 缺省或为绝对 http(s):// 地址时，强制返回 '/api'，
 *   走 Next.js rewrites 同源代理（见 next.config.js），避免前端直连后端
 *   暴露真实后端域名、也避免浏览器 CORS 与 CSP connect-src 跨域问题。
 * - 仅允许相对路径（以 / 开头），保留本地自定义代理路径的能力。
 * - 末尾斜杠统一去除，避免拼接时出现 //。
 *
 * 说明：绝对地址被强制改写为 /api 是有意为之的安全约束，
 * 生产环境如需直连后端，应通过 Next.js rewrites 在服务端代理，
 * 而非让浏览器跨域直连。
 */
function normalizeAPIBaseURL(baseURL?: string) {
  if (!baseURL) {
    return '/api';
  }

  // http/https 绝对地址强制走同源 /api 代理，避免跨域与后端域名暴露
  if (/^https?:\/\//i.test(baseURL)) {
    return '/api';
  }

  const normalized = baseURL.startsWith('/') ? baseURL : `/${baseURL}`;
  return normalized.replace(/\/$/, '') || '/api';
}

export const API_BASE_URL = normalizeAPIBaseURL(rawAPIBaseURL);

// === 认证相关 API ===
export const AUTH_API = {
  REGISTER: '/v1/auth/register',
  LOGIN: '/v1/auth/login',
  REFRESH: '/v1/auth/refresh',
  ME: '/v1/auth/me',
  PASSWORD: '/v1/auth/password',
};

// === API Key 相关 API ===
export const API_KEY_API = {
  LIST: '/v1/api-keys',
  CREATE: '/v1/api-keys',
  UPDATE: (id: number | string) => `/v1/api-keys/${id}`,
  DELETE: (id: number | string) => `/v1/api-keys/${id}`,
  ROTATE: (id: number | string) => `/v1/api-keys/${id}/rotate`,
};

// === 租户相关 API ===
export const TENANT_API = {
  DETAIL: '/v1/tenant',
  USAGE: '/v1/tenant/usage',
};

// === 知识库管理台 API（KB_ADMIN_API） ===
// 涵盖：仪表盘、知识库/文档/任务、检索审计与调试、入库日志、
//       评测、策略治理、实验、索引生命周期、审计、周报、
//       成本、向量库、告警、治理门禁、缓存治理
export const KB_ADMIN_API = {
  // --- 仪表盘与监控指标 ---
  DASHBOARD_STATS: `${API_BASE_URL}/admin/kb/dashboard/stats`,
  METRICS_OVERVIEW: `${API_BASE_URL}/admin/kb/metrics/overview`,

  // --- 知识库基础 CRUD ---
  CREATE_BASE: `${API_BASE_URL}/admin/kb/bases`,
  LIST_BASES: `${API_BASE_URL}/admin/kb/bases`,
  DELETE_BASE: (id: number | string) => `${API_BASE_URL}/admin/kb/bases/${id}`,

  // --- 文档管理 ---
  UPLOAD_DOCUMENT: `${API_BASE_URL}/admin/kb/documents/upload`,
  LIST_DOCUMENTS: `${API_BASE_URL}/admin/kb/documents`,
  DELETE_DOCUMENT: (id: number | string) => `${API_BASE_URL}/admin/kb/documents/${id}`,

  // --- 入库任务（job）查询与操作 ---
  GET_JOB: (id: number | string) => `${API_BASE_URL}/admin/kb/jobs/${id}`,
  LIST_JOBS: `${API_BASE_URL}/admin/kb/jobs`,
  LIST_JOBS_BY_KB: (kbId: number | string) => `${API_BASE_URL}/admin/kb/jobs?kb_id=${kbId}`,
  RETRY_JOB: (id: number | string) => `${API_BASE_URL}/admin/kb/jobs/${id}/retry`,
  CANCEL_JOB: (id: number | string) => `${API_BASE_URL}/admin/kb/jobs/${id}/cancel`,

  // --- 检索接口与检索审计 / 调试 trace ---
  RETRIEVE: `${API_BASE_URL}/admin/kb/retrieve`,
  LIST_RETRIEVE_AUDIT_LOGS: `${API_BASE_URL}/admin/kb/retrieve/audit`,
  GET_RETRIEVE_AUDIT_LOG: (requestId: string) =>
    `${API_BASE_URL}/admin/kb/retrieve/audit/${requestId}`,
  GET_RETRIEVE_DEBUG_TRACE: (requestId: string) =>
    `${API_BASE_URL}/admin/kb/retrieve/audit/${requestId}/debug`,

  // --- 入库日志 ---
  LIST_INGEST_LOGS: `${API_BASE_URL}/admin/kb/logs/ingest`,
  GET_INGEST_LOG_DETAIL: (jobId: number | string) =>
    `${API_BASE_URL}/admin/kb/logs/ingest/${jobId}`,

  // --- 评测：数据集与用例 ---
  LIST_EVAL_DATASETS: `${API_BASE_URL}/admin/kb/eval/datasets`,
  CREATE_EVAL_DATASET: `${API_BASE_URL}/admin/kb/eval/datasets`,
  LIST_EVAL_CASES: (datasetId: number | string) =>
    `${API_BASE_URL}/admin/kb/eval/datasets/${datasetId}/items`,
  CREATE_EVAL_CASE: (datasetId: number | string) =>
    `${API_BASE_URL}/admin/kb/eval/datasets/${datasetId}/items`,
  IMPORT_EVAL_CASES: (datasetId: number | string) =>
    `${API_BASE_URL}/admin/kb/eval/datasets/${datasetId}/items/import`,
  EXPORT_EVAL_CASES: (datasetId: number | string) =>
    `${API_BASE_URL}/admin/kb/eval/datasets/${datasetId}/items/export`,
  VALIDATE_EVAL_DATASET: (datasetId: number | string) =>
    `${API_BASE_URL}/admin/kb/eval/datasets/${datasetId}/validate`,

  // --- 评测：运行与报告 ---
  LIST_EVAL_RUNS: `${API_BASE_URL}/admin/kb/eval/runs`,
  CREATE_EVAL_RUN: `${API_BASE_URL}/admin/kb/eval/runs`,
  GET_EVAL_RUN: (runId: string) => `${API_BASE_URL}/admin/kb/eval/runs/${runId}`,
  GET_EVAL_REPORT: (runId: string) => `${API_BASE_URL}/admin/kb/eval/runs/${runId}/report`,
  LIST_EVAL_FAILURE_CASES: (runId: string) =>
    `${API_BASE_URL}/admin/kb/eval/runs/${runId}/cases`,
  EXPORT_EVAL_REPORT: (runId: string, format: 'json' | 'markdown') =>
    `${API_BASE_URL}/admin/kb/eval/runs/${runId}/report/export?format=${format}`,
  LIST_QUALITY_FEEDBACK: `${API_BASE_URL}/admin/kb/quality/feedback`,

  // --- 策略治理：特性开关、版本、灰度、回滚、影响、门禁、操作日志 ---
  LIST_STRATEGY_FLAGS: `${API_BASE_URL}/admin/kb/strategy/flags`,
  UPDATE_STRATEGY_FLAG: (flagKey: string) =>
    `${API_BASE_URL}/admin/kb/strategy/flags/${flagKey}`,
  LIST_STRATEGY_VERSIONS: `${API_BASE_URL}/admin/kb/strategy/versions`,
  GET_STRATEGY_VERSION: (versionId: string) =>
    `${API_BASE_URL}/admin/kb/strategy/versions/${versionId}`,
  ROLLBACK_STRATEGY: `${API_BASE_URL}/admin/kb/strategy/rollback`,
  GET_STRATEGY_IMPACT: `${API_BASE_URL}/admin/kb/strategy/impact`,
  GET_STRATEGY_GATES: `${API_BASE_URL}/admin/kb/strategy/gates`,
  LIST_STRATEGY_OPERATIONS: `${API_BASE_URL}/admin/kb/strategy/operations`,

  // --- 实验平台（A/B、影子流量） ---
  LIST_EXPERIMENTS: `${API_BASE_URL}/admin/kb/experiments`,
  SAVE_EXPERIMENT: `${API_BASE_URL}/admin/kb/experiments`,
  ROLLBACK_EXPERIMENT: (experimentId: string) =>
    `${API_BASE_URL}/admin/kb/experiments/${experimentId}/rollback`,
  GET_EXPERIMENT_SUMMARY: `${API_BASE_URL}/admin/kb/experiments/summary`,

  // --- 索引生命周期：注册、构建、健康、切换、回滚、操作日志 ---
  LIST_INDEX_REGISTRY: `${API_BASE_URL}/admin/kb/index-lifecycle/registry`,
  REGISTER_INDEX_FROM_CONFIG: `${API_BASE_URL}/admin/kb/index-lifecycle/register`,
  BUILD_CANDIDATE_INDEX: `${API_BASE_URL}/admin/kb/index-lifecycle/build`,
  GET_INDEX_HEALTH: (indexVersion: string) =>
    `${API_BASE_URL}/admin/kb/index-lifecycle/health/${indexVersion}`,
  SWITCH_ACTIVE_INDEX: (indexVersion: string) =>
    `${API_BASE_URL}/admin/kb/index-lifecycle/switch/${indexVersion}`,
  ROLLBACK_ACTIVE_INDEX: `${API_BASE_URL}/admin/kb/index-lifecycle/rollback`,
  LIST_INDEX_OPERATIONS: `${API_BASE_URL}/admin/kb/index-lifecycle/operations`,

  // --- 审计事件与周报 ---
  LIST_AUDIT_EVENTS: `${API_BASE_URL}/admin/kb/audit/events`,
  GET_WEEKLY_REPORT: `${API_BASE_URL}/admin/kb/weekly-report`,

  // --- 成本治理：汇总、时序、维度拆分、高成本查询 ---
  COST_SUMMARY: `${API_BASE_URL}/admin/kb/cost/summary`,
  COST_TIMESERIES: `${API_BASE_URL}/admin/kb/cost/timeseries`,
  COST_BY_KB: `${API_BASE_URL}/admin/kb/cost/by-kb`,
  COST_BY_STRATEGY: `${API_BASE_URL}/admin/kb/cost/by-strategy`,
  COST_BY_MODEL: `${API_BASE_URL}/admin/kb/cost/by-model`,
  HIGH_COST_QUERIES: `${API_BASE_URL}/admin/kb/cost/high-cost-queries`,

  // --- 向量库运维：集合列表、健康、重建、切换、回滚、操作日志 ---
  LIST_VECTOR_COLLECTIONS: `${API_BASE_URL}/admin/kb/vector/collections`,
  GET_VECTOR_COLLECTION_HEALTH: (name: string) =>
    `${API_BASE_URL}/admin/kb/vector/collections/${name}/health`,
  REBUILD_VECTOR_COLLECTION: (name: string) =>
    `${API_BASE_URL}/admin/kb/vector/collections/${name}/rebuild`,
  SWITCH_VECTOR_COLLECTION: (name: string) =>
    `${API_BASE_URL}/admin/kb/vector/collections/${name}/switch`,
  ROLLBACK_VECTOR_COLLECTION: (name: string) =>
    `${API_BASE_URL}/admin/kb/vector/collections/${name}/rollback`,
  LIST_VECTOR_OPERATIONS: `${API_BASE_URL}/admin/kb/vector/operations`,

  // --- 治理告警：列表、确认、解决 ---
  LIST_ALERTS: `${API_BASE_URL}/admin/kb/alerts`,
  ACK_ALERT: (alertId: string | number) => `${API_BASE_URL}/admin/kb/alerts/${alertId}/ack`,
  RESOLVE_ALERT: (alertId: string | number) =>
    `${API_BASE_URL}/admin/kb/alerts/${alertId}/resolve`,

  // --- 周报管理：列表、详情、导出 ---
  LIST_WEEKLY_REPORTS: `${API_BASE_URL}/admin/kb/reports/weekly`,
  GET_WEEKLY_REPORT_DETAIL: (reportId: string | number) =>
    `${API_BASE_URL}/admin/kb/reports/weekly/${reportId}`,
  EXPORT_WEEKLY_REPORT: (reportId: string | number) =>
    `${API_BASE_URL}/admin/kb/reports/weekly/${reportId}/export`,

  // --- 治理门禁：综合门禁汇总与主动检查 ---
  LIST_GOVERNANCE_GATES: `${API_BASE_URL}/admin/kb/governance/gates`,
  CHECK_GOVERNANCE_GATES: `${API_BASE_URL}/admin/kb/governance/gates/check`,

  // --- 缓存治理：语义缓存与嵌入缓存的门禁、验收、报告 ---
  SEMANTIC_CACHE_GATE: `${API_BASE_URL}/admin/kb/semantic-cache/gate`,
  SEMANTIC_CACHE_ACCEPTANCE: `${API_BASE_URL}/admin/kb/semantic-cache/acceptance`,
  SEMANTIC_CACHE_REPORT: `${API_BASE_URL}/admin/kb/semantic-cache/report`,
  EMBEDDING_CACHE_GATE: `${API_BASE_URL}/admin/kb/embedding-cache/gate`,
  EMBEDDING_CACHE_ACCEPTANCE: `${API_BASE_URL}/admin/kb/embedding-cache/acceptance`,
  EMBEDDING_CACHE_REPORT: `${API_BASE_URL}/admin/kb/embedding-cache/report`,
};
