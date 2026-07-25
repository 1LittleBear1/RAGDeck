const rawAPIBaseURL = process.env.NEXT_PUBLIC_API_BASE_URL?.trim();

function normalizeAPIBaseURL(baseURL?: string) {
  if (!baseURL) {
    return '/api';
  }

  if (/^https?:\/\//i.test(baseURL)) {
    return '/api';
  }

  const normalized = baseURL.startsWith('/') ? baseURL : `/${baseURL}`;
  return normalized.replace(/\/$/, '') || '/api';
}

export const API_BASE_URL = normalizeAPIBaseURL(rawAPIBaseURL);

export const AUTH_API = {
  REGISTER: '/v1/auth/register',
  LOGIN: '/v1/auth/login',
  REFRESH: '/v1/auth/refresh',
  ME: '/v1/auth/me',
  PASSWORD: '/v1/auth/password',
};

export const API_KEY_API = {
  LIST: '/v1/api-keys',
  CREATE: '/v1/api-keys',
  UPDATE: (id: number | string) => `/v1/api-keys/${id}`,
  DELETE: (id: number | string) => `/v1/api-keys/${id}`,
  ROTATE: (id: number | string) => `/v1/api-keys/${id}/rotate`,
};

export const TENANT_API = {
  DETAIL: '/v1/tenant',
  USAGE: '/v1/tenant/usage',
};

export const KB_ADMIN_API = {
  DASHBOARD_STATS: `${API_BASE_URL}/admin/kb/dashboard/stats`,
  METRICS_OVERVIEW: `${API_BASE_URL}/admin/kb/metrics/overview`,

  CREATE_BASE: `${API_BASE_URL}/admin/kb/bases`,
  LIST_BASES: `${API_BASE_URL}/admin/kb/bases`,
  DELETE_BASE: (id: number | string) => `${API_BASE_URL}/admin/kb/bases/${id}`,

  UPLOAD_DOCUMENT: `${API_BASE_URL}/admin/kb/documents/upload`,
  LIST_DOCUMENTS: `${API_BASE_URL}/admin/kb/documents`,
  DELETE_DOCUMENT: (id: number | string) => `${API_BASE_URL}/admin/kb/documents/${id}`,

  GET_JOB: (id: number | string) => `${API_BASE_URL}/admin/kb/jobs/${id}`,
  LIST_JOBS: `${API_BASE_URL}/admin/kb/jobs`,
  LIST_JOBS_BY_KB: (kbId: number | string) => `${API_BASE_URL}/admin/kb/jobs?kb_id=${kbId}`,
  RETRY_JOB: (id: number | string) => `${API_BASE_URL}/admin/kb/jobs/${id}/retry`,
  CANCEL_JOB: (id: number | string) => `${API_BASE_URL}/admin/kb/jobs/${id}/cancel`,

  RETRIEVE: `${API_BASE_URL}/admin/kb/retrieve`,
  LIST_RETRIEVE_AUDIT_LOGS: `${API_BASE_URL}/admin/kb/retrieve/audit`,
  GET_RETRIEVE_AUDIT_LOG: (requestId: string) =>
    `${API_BASE_URL}/admin/kb/retrieve/audit/${requestId}`,
  GET_RETRIEVE_DEBUG_TRACE: (requestId: string) =>
    `${API_BASE_URL}/admin/kb/retrieve/audit/${requestId}/debug`,

  LIST_INGEST_LOGS: `${API_BASE_URL}/admin/kb/logs/ingest`,
  GET_INGEST_LOG_DETAIL: (jobId: number | string) =>
    `${API_BASE_URL}/admin/kb/logs/ingest/${jobId}`,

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

  LIST_EVAL_RUNS: `${API_BASE_URL}/admin/kb/eval/runs`,
  CREATE_EVAL_RUN: `${API_BASE_URL}/admin/kb/eval/runs`,
  GET_EVAL_RUN: (runId: string) => `${API_BASE_URL}/admin/kb/eval/runs/${runId}`,
  GET_EVAL_REPORT: (runId: string) => `${API_BASE_URL}/admin/kb/eval/runs/${runId}/report`,
  LIST_EVAL_FAILURE_CASES: (runId: string) =>
    `${API_BASE_URL}/admin/kb/eval/runs/${runId}/cases`,
  EXPORT_EVAL_REPORT: (runId: string, format: 'json' | 'markdown') =>
    `${API_BASE_URL}/admin/kb/eval/runs/${runId}/report/export?format=${format}`,
  LIST_QUALITY_FEEDBACK: `${API_BASE_URL}/admin/kb/quality/feedback`,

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

  LIST_EXPERIMENTS: `${API_BASE_URL}/admin/kb/experiments`,
  SAVE_EXPERIMENT: `${API_BASE_URL}/admin/kb/experiments`,
  ROLLBACK_EXPERIMENT: (experimentId: string) =>
    `${API_BASE_URL}/admin/kb/experiments/${experimentId}/rollback`,
  GET_EXPERIMENT_SUMMARY: `${API_BASE_URL}/admin/kb/experiments/summary`,

  LIST_INDEX_REGISTRY: `${API_BASE_URL}/admin/kb/index-lifecycle/registry`,
  REGISTER_INDEX_FROM_CONFIG: `${API_BASE_URL}/admin/kb/index-lifecycle/register`,
  BUILD_CANDIDATE_INDEX: `${API_BASE_URL}/admin/kb/index-lifecycle/build`,
  GET_INDEX_HEALTH: (indexVersion: string) =>
    `${API_BASE_URL}/admin/kb/index-lifecycle/health/${indexVersion}`,
  SWITCH_ACTIVE_INDEX: (indexVersion: string) =>
    `${API_BASE_URL}/admin/kb/index-lifecycle/switch/${indexVersion}`,
  ROLLBACK_ACTIVE_INDEX: `${API_BASE_URL}/admin/kb/index-lifecycle/rollback`,
  LIST_INDEX_OPERATIONS: `${API_BASE_URL}/admin/kb/index-lifecycle/operations`,
  LIST_AUDIT_EVENTS: `${API_BASE_URL}/admin/kb/audit/events`,
  GET_WEEKLY_REPORT: `${API_BASE_URL}/admin/kb/weekly-report`,

  COST_SUMMARY: `${API_BASE_URL}/admin/kb/cost/summary`,
  COST_TIMESERIES: `${API_BASE_URL}/admin/kb/cost/timeseries`,
  COST_BY_KB: `${API_BASE_URL}/admin/kb/cost/by-kb`,
  COST_BY_STRATEGY: `${API_BASE_URL}/admin/kb/cost/by-strategy`,
  COST_BY_MODEL: `${API_BASE_URL}/admin/kb/cost/by-model`,
  HIGH_COST_QUERIES: `${API_BASE_URL}/admin/kb/cost/high-cost-queries`,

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

  LIST_ALERTS: `${API_BASE_URL}/admin/kb/alerts`,
  ACK_ALERT: (alertId: string | number) => `${API_BASE_URL}/admin/kb/alerts/${alertId}/ack`,
  RESOLVE_ALERT: (alertId: string | number) =>
    `${API_BASE_URL}/admin/kb/alerts/${alertId}/resolve`,

  LIST_WEEKLY_REPORTS: `${API_BASE_URL}/admin/kb/reports/weekly`,
  GET_WEEKLY_REPORT_DETAIL: (reportId: string | number) =>
    `${API_BASE_URL}/admin/kb/reports/weekly/${reportId}`,
  EXPORT_WEEKLY_REPORT: (reportId: string | number) =>
    `${API_BASE_URL}/admin/kb/reports/weekly/${reportId}/export`,

  LIST_GOVERNANCE_GATES: `${API_BASE_URL}/admin/kb/governance/gates`,
  CHECK_GOVERNANCE_GATES: `${API_BASE_URL}/admin/kb/governance/gates/check`,

  SEMANTIC_CACHE_GATE: `${API_BASE_URL}/admin/kb/semantic-cache/gate`,
  SEMANTIC_CACHE_ACCEPTANCE: `${API_BASE_URL}/admin/kb/semantic-cache/acceptance`,
  SEMANTIC_CACHE_REPORT: `${API_BASE_URL}/admin/kb/semantic-cache/report`,
  EMBEDDING_CACHE_GATE: `${API_BASE_URL}/admin/kb/embedding-cache/gate`,
  EMBEDDING_CACHE_ACCEPTANCE: `${API_BASE_URL}/admin/kb/embedding-cache/acceptance`,
  EMBEDDING_CACHE_REPORT: `${API_BASE_URL}/admin/kb/embedding-cache/report`,
};
