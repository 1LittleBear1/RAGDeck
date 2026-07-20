/**
 * 知识库（KB）相关前端 API 契约类型定义。
 *
 * 本文件是前端与后端 `admin/kb` 接口对接的唯一类型来源，覆盖：
 * - 知识库 / 文档 / 入库任务
 * - 检索日志（含 70+ 字段的 KBRetrieveLog，是检索链路可观测性的核心）
 * - 监控指标（MetricsOverview 系列）
 * - 评测（Eval 系列：数据集、用例、运行、报告、门禁）
 * - 检索调试 trace（RetrievalDebug 系列）
 * - 策略治理（Strategy 系列：特性开关、版本、灰度）
 * - 实验（Experiment 系列：A/B、影子流量）
 * - 索引生命周期（Index 系列：注册、健康、操作日志）
 * - 审计 / 治理告警 / 成本 / 周报
 *
 * 类型层零依赖，仅定义纯数据结构，不引入任何运行时逻辑。
 */

/** 知识库基础信息。对应后端 kb 主表的核心字段。 */
export interface KnowledgeBase {
  /** 知识库主键 ID */
  id: number;
  /** 知识库名称 */
  name: string;
  /** 知识库描述 */
  description?: string;
  /** Milvus 向量集合名（存储索引的实际 collection） */
  vector_collection?: string;
  /** 知识库状态 */
  status: string;
  /** 创建时间（ISO 字符串） */
  created_at: string;
  /** 更新时间（ISO 字符串） */
  updated_at: string;
}

/** 知识库文档元数据。一个文档对应一个上传文件，入库后会被切分为多个 chunk。 */
export interface KBDocument {
  /** 文档主键 ID */
  id: number;
  /** 所属知识库 ID */
  kb_id: number;
  /** 文件名 */
  file_name: string;
  /** 文件类型（如 pdf、md、docx） */
  file_type: string;
  /** 文件大小（字节） */
  file_size: number;
  /** 文件内容哈希，用于去重判断 */
  file_hash: string;
  /** 对象存储路径 */
  storage_path: string;
  /** 入库状态：pending=待处理 / processing=处理中 / completed=完成 / failed=失败 */
  status: 'pending' | 'processing' | 'completed' | 'failed';
  /** 切分后的 chunk 数量 */
  chunk_count: number;
  /** 失败时的错误信息 */
  error_msg?: string;
  /** 软删除标记（0=未删除，1=已删除） */
  deleted: number;
  /** 最近一次入库任务 ID */
  last_ingest_job_id?: number;
  /** 最近一次入库耗时（毫秒） */
  ingest_duration_ms?: number;
  /** 创建时间 */
  created_at: string;
  /** 更新时间 */
  updated_at: string;
}

/** 入库任务。一次文档解析+向量化+写入 Milvus 的异步作业。 */
export interface KBIngestJob {
  /** 任务主键 ID */
  id: number;
  /** 所属知识库 ID */
  kb_id: number;
  /** 关联文档 ID */
  document_id: number;
  /** 触发用户 ID */
  user_id: number;
  /** 任务状态：pending/processing/completed/failed/retrying（重试中）/dead（死信）/canceled */
  status: 'pending' | 'processing' | 'completed' | 'failed' | 'retrying' | 'dead' | 'canceled';
  /** 已重试次数 */
  retry_count: number;
  /** 错误信息 */
  error_msg?: string;
  /** 最近一次错误码 */
  last_error_code?: string;
  /** 最近一次错误详情 */
  last_error_detail?: string;
  /** 操作类型（如 retry/cancel） */
  operation?: string;
  /** 操作原因 */
  operation_reason?: string;
  /** 操作发生时间 */
  operated_at?: string;
  /** 任务开始执行时间 */
  started_at?: string;
  /** 任务结束时间 */
  finished_at?: string;
  /** 创建时间 */
  created_at: string;
  /** 更新时间 */
  updated_at: string;
}

/** 检索结果状态。用于区分一次检索的终态归因。 */
export type RetrieveResultStatus = 'success' | 'no_result' | 'filtered_out' | 'error' | 'timeout';

/** 单条检索结果项。包含内容、分数、引用来源与路由信息。 */
export interface RetrieveItem {
  /** 文本片段内容 */
  content: string;
  /** 相关性分数（已归一化或重排后的最终分数） */
  score: number;
  /** 引用来源信息，用于生成可追溯的引用 */
  citation: {
    /** 所属知识库 ID */
    kb_id: number;
    /** 所属文档 ID */
    document_id: number;
    /** chunk 唯一标识 */
    chunk_id: string;
    /** 文件名 */
    file_name: string;
    /** chunk 在文档中的序号 */
    chunk_index: number;
  };
  /** 命中来源元信息 */
  source: {
    /** 命中的检索路由（如 dense/sparse/hybrid） */
    route: string;
    /** 命中的 Milvus collection */
    collection: string;
    /** 检索器版本 */
    retriever_version: string;
  };
}

/** 检索接口响应。 */
export interface RetrieveResponse {
  /** 请求唯一 ID，用于链路追踪 */
  request_id: string;
  /** 检索结果列表 */
  items: RetrieveItem[];
}

/**
 * 检索日志（KBRetrieveLog）。
 *
 * 检索链路可观测性的核心数据结构，单条记录对应一次检索请求的全量埋点，
 * 覆盖：查询改写、路由命中、父子补全、TopK 决策、证据门禁、引用校验、
 * 语义/嵌入缓存、多阶段耗时、成本归因等 70+ 字段。
 * 是检索日志页、调试 trace、策略影响分析的数据来源。
 */
export interface KBRetrieveLog {
  /** 日志主键 ID */
  id: number;
  /** 请求唯一 ID（与 trace 串联） */
  request_id: string;
  /** 所属实验 ID（非实验流量为空） */
  experiment_id?: string;
  /** 实验分组：baseline=基线 / candidate=候选 / shadow=影子流量 */
  experiment_group?: 'baseline' | 'candidate' | 'shadow';
  /** 发起用户 ID */
  user_id: number;
  /** 命中的知识库 ID 列表（逗号分隔字符串） */
  kb_ids: string;
  /** 原始查询 */
  query: string;
  /** 查询类型（如 factoid/semantic/keyword） */
  query_type?: string;
  /** 改写后的最终查询（用于实际检索） */
  final_query?: string;
  /** Milvus 过滤表达式 */
  expr?: string;
  /** 请求指定的 top_k */
  top_k: number;
  /** 候选阶段召回的 top_k（重排前） */
  candidate_topk: number;
  /** 最终返回的 top_k（重排+截断后） */
  final_topk: number;
  /** token 预算（上下文长度限制） */
  token_budget: number;
  /** 截断原因（如 token_budget_exceeded） */
  truncate_reason?: string;
  /** 查询改写内容（若启用） */
  rewrite?: string;
  /** 改写策略（如 synonym_expand/query_decompose） */
  rewrite_strategy?: string;
  /** 改写是否实际生效 */
  rewrite_applied: boolean;
  /** 命中的检索策略版本 */
  strategy?: string;
  /** 灰度发布阶段（如 canary/rolling） */
  release_stage?: string;
  /** 灰度路由原因 */
  release_reason?: string;
  /** 命中的路由（逗号分隔，如 dense,sparse） */
  routes?: string;
  /** 命中的 Milvus collection */
  collection?: string;
  /** 检索器版本 */
  retriever_version?: string;
  /** 空结果归因（如 no_match/filter_excluded） */
  empty_reason?: string;
  /** 是否启用父子补全（parent-child） */
  parent_child_enabled?: boolean;
  /** 父子补全策略（如 expand_to_parent） */
  parent_fill_strategy?: string;
  /** 父子补全命中的父文档数量 */
  parent_fill_count?: number;
  /** 父子补全回退次数（子命中不足时补充父上下文的次数） */
  parent_fill_fallback?: number;
  /** 父子补全消耗的 token 数 */
  parent_fill_tokens?: number;
  /** TopK 决策原因（动态 topk 的判定依据） */
  topk_decision_reason?: string;
  /** 证据门禁结果（如 passed/refused），决定是否拒绝回答 */
  evidence_gate_result?: string;
  /** 拒答原因（证据门禁未通过时的拒答归因） */
  refusal_reason?: string;
  /** 引用是否被校验为可支撑 */
  citation_supported?: boolean;
  /** 引用支撑度分数（0~1） */
  citation_support_score?: number;
  /** 改写增益分桶（如 positive/negative/neutral，用于评估改写收益） */
  rewrite_gain_bucket?: string;
  /** 不可支撑的声明数量（引用校验失败项） */
  unsupported_claim_count?: number;
  /** 引用校验逻辑版本 */
  citation_check_version?: string;
  /** 引用校验耗时（毫秒） */
  citation_check_latency_ms?: number;
  /** 证据门禁内部错误 */
  evidence_gate_error?: string;
  /** 引用校验内部错误 */
  citation_check_error?: string;
  /** 是否启用语义缓存 */
  semantic_cache_enabled?: boolean;
  /** 是否命中语义缓存 */
  semantic_cache_hit?: boolean;
  /** 语义缓存查询耗时（毫秒） */
  semantic_cache_lookup_ms?: number;
  /** 语义缓存相似度分数 */
  semantic_cache_similarity?: number;
  /** 命中的语义缓存条目 ID */
  semantic_cache_entry_id?: string;
  /** 语义缓存未命中原因 */
  semantic_cache_reason?: string;
  /** 是否启用嵌入缓存（embedding cache） */
  embedding_cache_enabled?: boolean;
  /** 是否命中嵌入缓存 */
  embedding_cache_hit?: boolean;
  /** 嵌入缓存查询耗时（毫秒） */
  embedding_cache_lookup_ms?: number;
  /** 嵌入缓存未命中原因 */
  embedding_cache_reason?: string;
  /** 最终返回的结果数量 */
  final_count: number;
  /** 被截断掉的结果数量 */
  truncated_count: number;
  /** 稠密检索命中数 */
  dense_hits: number;
  /** 稀疏检索命中数 */
  sparse_hits: number;
  /** 稠密检索贡献度（0~1，融合结果中 dense 占比） */
  dense_contribution: number;
  /** 稀疏检索贡献度（0~1，融合结果中 sparse 占比） */
  sparse_contribution: number;
  /** 检索结果终态状态 */
  result_status: RetrieveResultStatus;
  /** 错误码（失败时） */
  error_code?: string;
  /** 错误信息 */
  error_msg?: string;
  /** 向量化（embedding）阶段耗时（毫秒） */
  embedding_ms: number;
  /** 检索阶段耗时（毫秒） */
  search_ms: number;
  /** 后处理阶段耗时（毫秒，含去重、过滤、截断） */
  postprocess_ms: number;
  /** 重排阶段耗时（毫秒） */
  rerank_ms: number;
  /** 重排模型名 */
  rerank_model?: string;
  /** 整体请求耗时（毫秒） */
  duration_ms: number;
  /** 超时阈值（毫秒） */
  timeout_ms: number;
  /** 租户 ID */
  tenant_id?: number;
  /** 应用 ID */
  app_id?: string;
  /** 调用使用的 API Key ID */
  api_key_id?: number;
  /** 鉴权方式（如 api_key/session） */
  auth_type?: string;
  /** 来源 API 标识 */
  source_api?: string;
  /** 权限校验结果 */
  permission_result?: string;
  /** 是否为旧版日志（兼容历史数据） */
  is_legacy?: boolean;
  /** 日志创建时间 */
  created_at: string;
}

/** 入库任务操作日志。记录任务的状态变更操作（如重试、取消）。 */
export interface KBJobOperationLog {
  /** 日志主键 ID */
  id: number;
  /** 关联任务 ID */
  job_id: number;
  /** 操作人 ID */
  operator_id: number;
  /** 操作类型 */
  operation: string;
  /** 操作原因 */
  operation_reason?: string;
  /** 变更前状态 */
  from_status: string;
  /** 变更后状态 */
  to_status: string;
  /** 操作时间 */
  created_at: string;
}

/** 入库任务详情。任务本体 + 关联的操作日志列表。 */
export interface IngestLogDetail {
  /** 任务本体 */
  job: KBIngestJob;
  /** 操作日志列表 */
  operation_logs: KBJobOperationLog[];
}

/** 监控指标时间窗：1 小时 / 24 小时 / 7 天。 */
export type MetricsRange = '1h' | '24h' | '7d';

/** 分桶比率指标（如成功率、空结果率）。 */
export interface MetricsOverviewBucketRate {
  /** 时间桶标识（ISO 时间字符串） */
  bucket: string;
  /** 比率值（0~1） */
  rate: number;
  /** 总数 */
  total: number;
  /** 成功数 */
  success?: number;
  /** 空结果数 */
  empty?: number;
}

/** 分桶计数指标（如请求量）。 */
export interface MetricsOverviewBucketCount {
  /** 时间桶标识 */
  bucket: string;
  /** 计数值 */
  count: number;
}

/** 分桶 P95 耗时指标。 */
export interface MetricsOverviewBucketP95 {
  /** 时间桶标识 */
  bucket: string;
  /** 95 分位耗时（毫秒） */
  p95_ms: number;
}

/** 错误类型 TopN 统计项。 */
export interface MetricsOverviewErrorType {
  /** 错误码 */
  error_code: string;
  /** 出现次数 */
  count: number;
}

/** 成本分桶明细。 */
export interface MetricsOverviewCostBreakdown {
  /** 时间桶标识 */
  bucket: string;
  /** 总估算成本 */
  total_cost: number;
  /** 每千次查询成本 */
  cost_per_1k_queries: number;
  /** 嵌入成本 */
  embedding_cost: number;
  /** 检索成本 */
  retrieval_cost: number;
  /** 重排成本 */
  rerank_cost: number;
  /** LLM 成本 */
  llm_cost: number;
  /** 向量存储成本 */
  vector_storage_cost: number;
  /** 平均上下文 token 数 */
  avg_context_tokens: number;
}

/** 监控指标总览。聚合指定时间窗内的入库/检索/成本/错误指标。 */
export interface MetricsOverview {
  /** 时间窗 */
  range: MetricsRange;
  /** 入库成功率（分桶） */
  ingest_success_rate: MetricsOverviewBucketRate[];
  /** 检索请求量（分桶） */
  retrieve_request_count: MetricsOverviewBucketCount[];
  /** 检索 P95 耗时（分桶） */
  retrieve_p95_ms: MetricsOverviewBucketP95[];
  /** 检索空结果率（分桶） */
  retrieve_empty_rate: MetricsOverviewBucketRate[];
  /** 错误类型 TopN */
  error_type_topn: MetricsOverviewErrorType[];
  /** 成本明细（分桶，可选） */
  cost_overview?: MetricsOverviewCostBreakdown[];
}

/** 通用列表响应封装。 */
export interface ListResponse<T> {
  /** 数据项列表 */
  items: T[];
  /** 总记录数 */
  total: number;
  /** 当前页码 */
  page: number;
  /** 每页大小 */
  page_size: number;
}

/** 评测数据集状态：draft=草稿 / ready=就绪 / invalid=无效 / archived=归档 */
export type EvalDatasetStatus = 'draft' | 'ready' | 'invalid' | 'archived';

/** 评测运行状态：pending/running/succeeded/failed/canceled */
export type EvalRunStatus = 'pending' | 'running' | 'succeeded' | 'failed' | 'canceled';

/** 评测失败原因分类。 */
export type EvalFailureReason =
  | 'recall_miss'
  | 'citation_miss'
  | 'mrr_drop'
  | 'ndcg_drop'
  | 'latency_regression'
  | 'gate_failed'
  | 'trace_missing';

/** 引用目标。标注某条用例期望命中的文档/chunk。 */
export interface CitationTarget {
  /** 期望命中的文档 ID */
  document_id?: number;
  /** 期望命中的 chunk ID */
  chunk_id?: string;
  /** 文件名 */
  file_name?: string;
}

/** 评测数据集。一组用于回归评测的用例集合。 */
export interface EvalDataset {
  /** 数据集主键 ID */
  id: number;
  /** 数据集名称 */
  name: string;
  /** 数据集描述 */
  description?: string;
  /** 关联知识库 ID */
  kb_id?: number;
  /** 用例数量 */
  case_count: number;
  /** 数据集状态 */
  status: EvalDatasetStatus;
  /** 创建人 ID */
  created_by?: number;
  /** 创建时间 */
  created_at: string;
  /** 更新时间 */
  updated_at: string;
}

/** 评测用例。单条 query + 期望命中的 relevant_ids + 引用目标。 */
export interface EvalCase {
  /** 用例主键 ID */
  id: number;
  /** 所属数据集 ID */
  dataset_id: number;
  /** 用例业务键（唯一标识） */
  case_key: string;
  /** 查询文本 */
  query: string;
  /** 评测使用的 top_k */
  top_k: number;
  /** 期望命中的 chunk/document ID 列表（用于 recall 计算） */
  relevant_ids: string[];
  /** 引用目标列表（用于引用准确率计算） */
  citation_targets: CitationTarget[];
  /** 查询类型 */
  query_type?: string;
  /** 标签 */
  tags?: string[];
  /** 限定知识库 ID 列表 */
  kb_ids?: number[];
  /** 限定 collection */
  collection?: string;
  /** 备注 */
  notes?: string;
  /** 校验状态：valid=有效 / invalid=无效 / unchecked=未校验 */
  validation_status: 'valid' | 'invalid' | 'unchecked';
  /** 校验错误信息列表 */
  validation_errors?: string[];
  /** 创建时间 */
  created_at?: string;
  /** 更新时间 */
  updated_at?: string;
}

/** 评测策略画像。描述一种检索策略配置（基线或候选）。 */
export interface EvalStrategyProfile {
  /** 策略名称 */
  name: string;
  /** 展示标签 */
  label?: string;
  /** 是否为基线 */
  baseline?: boolean;
  /** 是否为候选 */
  candidate?: boolean;
  /** 检索模式（如 hybrid/dense/sparse） */
  mode: string;
  /** 是否启用查询改写 */
  enable_query_rewrite?: boolean;
  /** 是否启用动态 topk */
  enable_dynamic_topk?: boolean;
  /** 是否启用高级重排 */
  enable_advanced_rerank?: boolean;
  /** 候选阶段 top_k */
  candidate_top_k?: number;
  /** 稠密权重 */
  dense_weight?: number;
  /** 稀疏权重 */
  sparse_weight?: number;
  /** 动态 topk 下限 */
  min_top_k?: number;
  /** 动态 topk 上限 */
  max_top_k?: number;
  /** token 预算 */
  token_budget?: number;
  /** 改写最大扩展数 */
  rewrite_max_expansions?: number;
  /** 重排超时（毫秒） */
  rerank_timeout_ms?: number;
  /** 重排模型 */
  rerank_model?: string;
}

/** 评测聚合指标（整个数据集维度）。 */
export interface EvalAggregateMetrics {
  /** Recall@K */
  recall_at_k: number;
  /** MRR（平均倒数排名） */
  mrr: number;
  /** NDCG（归一化折损累积增益） */
  ndcg: number;
  /** 引用准确率 */
  citation_accuracy: number;
  /** P50 耗时（毫秒） */
  p50_latency_ms: number;
  /** P95 耗时（毫秒） */
  p95_latency_ms: number;
  /** 平均耗时（毫秒） */
  avg_latency_ms: number;
}

/** 单条 query 的评测指标。 */
export interface EvalQueryMetrics {
  /** 查询 ID */
  query_id: string;
  /** 查询文本 */
  query: string;
  /** 查询类型 */
  query_type?: string;
  /** 标签 */
  tags?: string[];
  /** 使用的 top_k */
  top_k: number;
  /** 耗时（毫秒） */
  latency: number;
  /** Recall@K */
  recall_at_k: number;
  /** MRR */
  mrr: number;
  /** NDCG */
  ndcg: number;
  /** 引用准确率 */
  citation_accuracy: number;
  /** 实际命中的结果 ID 列表 */
  result_ids: string[];
  /** 期望命中的 ID 列表 */
  relevant_ids: string[];
  /** 引用目标 */
  citation_targets?: CitationTarget[];
}

/** 单个策略的评测结果（策略画像 + 聚合指标 + 逐 query 指标）。 */
export interface EvalStrategyResult {
  /** 策略画像 */
  strategy: EvalStrategyProfile;
  /** 聚合指标 */
  metrics: EvalAggregateMetrics;
  /** 逐 query 指标 */
  queries: EvalQueryMetrics[];
}

/** 策略对比增量（候选相对基线的指标差值）。 */
export interface EvalStrategyDelta {
  /** 策略名 */
  strategy: string;
  /** 对比的基线策略名 */
  compared_to: string;
  /** Recall 增量 */
  recall_delta: number;
  /** MRR 增量 */
  mrr_delta: number;
  /** NDCG 增量 */
  ndcg_delta: number;
  /** 引用准确率增量 */
  citation_accuracy_delta: number;
  /** P95 耗时增量（毫秒） */
  p95_latency_delta_ms: number;
}

/** 评测对比摘要。基线 vs 候选的核心指标差值。 */
export interface EvalComparisonSummary {
  /** 基线策略名 */
  baseline: string;
  /** 候选策略名 */
  candidate: string;
  /** Recall 增量 */
  recall_delta: number;
  /** MRR 增量 */
  mrr_delta: number;
  /** NDCG 增量 */
  ndcg_delta: number;
  /** 引用准确率增量 */
  citation_accuracy_delta: number;
  /** P95 耗时增量（毫秒） */
  p95_latency_delta_ms: number;
  /** P95 耗时增量比率 */
  p95_latency_delta_ratio: number;
}

/** 评测门禁阈值。候选策略需满足才能通过门禁。 */
export interface EvalGateThresholds {
  /** Recall 增量下限 */
  min_recall_delta?: number;
  /** MRR 增量下限 */
  min_mrr_delta?: number;
  /** NDCG 增量下限 */
  min_ndcg_delta?: number;
  /** 引用准确率增量下限 */
  min_citation_accuracy_delta?: number;
  /** P95 耗时退化上限（毫秒） */
  max_p95_latency_regression_ms?: number;
  /** P95 耗时退化上限比率 */
  max_p95_latency_regression_ratio?: number;
}

/** 单条门禁检查项。 */
export interface EvalGateCheck {
  /** 检查项名称 */
  name: string;
  /** 实际值 */
  actual: number;
  /** 期望值（阈值） */
  expected: number;
  /** 是否通过 */
  passed: boolean;
  /** 说明信息 */
  message: string;
}

/** 评测门禁结果。 */
export interface EvalGateResult {
  /** 整体是否通过 */
  passed: boolean;
  /** 门禁阈值配置 */
  thresholds: EvalGateThresholds;
  /** 逐项检查结果 */
  checks: EvalGateCheck[];
}

/** 评测报告。一次评测运行的完整结论。 */
export interface EvalReport {
  /** 数据集大小 */
  dataset_size: number;
  /** 报告生成时间 */
  generated_at: string;
  /** 各策略结果 */
  results: EvalStrategyResult[];
  /** 策略对比增量 */
  contribution: EvalStrategyDelta[];
  /** 对比摘要 */
  comparison: EvalComparisonSummary;
  /** 门禁结果 */
  gate: EvalGateResult;
  /** 基线策略名 */
  baseline: string;
  /** 候选策略名 */
  candidate: string;
}

/** 评测运行记录。 */
export interface EvalRun {
  /** 运行主键 ID */
  id: number;
  /** 运行唯一 ID（业务键） */
  run_id: string;
  /** 数据集 ID */
  dataset_id: number;
  /** 基线策略画像名 */
  baseline_profile: string;
  /** 候选策略画像名 */
  candidate_profile: string;
  /** 策略画像列表（可选） */
  profiles?: EvalStrategyProfile[];
  /** 门禁阈值 */
  gate_thresholds: EvalGateThresholds;
  /** 运行状态 */
  status: EvalRunStatus;
  /** 进度（0~100） */
  progress: number;
  /** 用例总数 */
  case_total: number;
  /** 已完成用例数 */
  case_finished: number;
  /** 报告存储路径 */
  report_path?: string;
  /** 错误信息 */
  error_msg?: string;
  /** 开始时间 */
  started_at?: string;
  /** 结束时间 */
  finished_at?: string;
  /** 创建时间 */
  created_at: string;
  /** 更新时间 */
  updated_at?: string;
}

/** 失败用例的指标快照（基线或候选）。 */
export interface EvalFailureMetrics {
  /** Recall@K */
  recall_at_k: number;
  /** MRR */
  mrr: number;
  /** NDCG */
  ndcg: number;
  /** 引用准确率 */
  citation_accuracy: number;
  /** 耗时（毫秒） */
  latency_ms: number;
}

/** 失败用例的指标增量。 */
export interface EvalFailureDelta {
  /** Recall 增量 */
  recall_delta: number;
  /** MRR 增量 */
  mrr_delta: number;
  /** NDCG 增量 */
  ndcg_delta: number;
  /** 引用准确率增量 */
  citation_accuracy_delta: number;
  /** 耗时增量（毫秒） */
  latency_delta_ms: number;
}

/** 评测失败用例。用于定位候选策略相对基线退化的具体 query。 */
export interface EvalFailureCase {
  /** 用例 ID */
  case_id: string;
  /** 查询文本 */
  query: string;
  /** 查询类型 */
  query_type?: string;
  /** 标签 */
  tags?: string[];
  /** 失败原因分类 */
  failure_reason: EvalFailureReason;
  /** 基线指标 */
  baseline_metrics: EvalFailureMetrics;
  /** 候选指标 */
  candidate_metrics: EvalFailureMetrics;
  /** 指标增量 */
  delta: EvalFailureDelta;
  /** 基线请求 ID（串联 trace） */
  baseline_request_id?: string;
  /** 候选请求 ID（串联 trace） */
  candidate_request_id?: string;
}

/** 数据集单条校验问题。 */
export interface EvalDatasetValidationIssue {
  /** 用例 ID */
  case_id: number;
  /** 用例业务键 */
  case_key: string;
  /** 错误信息列表 */
  errors: string[];
}

/** 数据集校验结果。 */
export interface EvalDatasetValidationResult {
  /** 数据集 ID */
  dataset_id: number;
  /** 数据集状态 */
  status: EvalDatasetStatus;
  /** 用例总数 */
  case_count: number;
  /** 有效用例数 */
  valid_count: number;
  /** 无效用例数 */
  invalid_count: number;
  /** 未校验用例数 */
  unchecked_count: number;
  /** 逐条问题 */
  issues: EvalDatasetValidationIssue[];
}

/** 用例导入单条错误。 */
export interface EvalCaseImportError {
  /** 出错行索引 */
  index: number;
  /** 用例业务键 */
  case_key?: string;
  /** 错误信息 */
  message: string;
}

/** 用例批量导入结果。 */
export interface EvalCaseImportResult {
  /** 成功导入数 */
  imported: number;
  /** 失败数 */
  failed: number;
  /** 错误明细 */
  errors: EvalCaseImportError[];
}

/** 检索调试：单条文档命中信息。 */
export interface RetrievalDebugDocument {
  /** 文档 ID */
  document_id?: number;
  /** chunk ID */
  chunk_id?: string;
  /** 父文档 ID（父子补全时） */
  parent_id?: string;
  /** 文件名 */
  file_name?: string;
  /** 命中路由 */
  route?: string;
  /** 原始分数 */
  score?: number;
  /** 重排后分数 */
  rerank_score?: number;
  /** 文本内容 */
  content?: string;
  /** 所属 collection */
  collection?: string;
  /** 章节标题 */
  section_title?: string;
  /** 层级路径 */
  hierarchy_path?: string;
  /** 是否应用了父子补全 */
  parent_fill_applied?: boolean;
  /** 父子补全策略 */
  parent_fill_strategy?: string;
  /** 父子补全原因 */
  parent_fill_reason?: string;
  /** 附加元数据 */
  metadata?: Record<string, unknown>;
}

/** 检索调试：单路由命中信息。 */
export interface RetrievalRouteHit {
  /** 路由名 */
  route: string;
  /** 路由使用的查询 */
  query?: string;
  /** 命中文档列表 */
  hits?: RetrievalDebugDocument[];
  /** 贡献度 */
  contribution?: number;
  /** 路由耗时（毫秒） */
  latency_ms?: number;
  /** 路由错误 */
  error?: string;
}

/** 检索调试：融合阶段结果（融合前后）。 */
export interface RetrievalFusionResult {
  /** 融合前 */
  before?: RetrievalDebugDocument[];
  /** 融合后 */
  after?: RetrievalDebugDocument[];
}

/** 检索调试：去重阶段结果。 */
export interface RetrievalDedupeResult {
  /** 去重前数量 */
  before_count?: number;
  /** 去重后数量 */
  after_count?: number;
  /** 被去重移除的文档 */
  removed?: RetrievalDebugDocument[];
}

/** 检索调试：重排阶段结果。 */
export interface RetrievalRerankResult {
  /** 重排前 */
  before?: RetrievalDebugDocument[];
  /** 重排后 */
  after?: RetrievalDebugDocument[];
  /** 重排模型 */
  rerank_model?: string;
  /** 重排版本 */
  rerank_version?: string;
  /** 是否降级（fallback） */
  fallback?: boolean;
  /** 降级原因 */
  reason?: string;
}

/** 检索调试：过滤阶段结果。 */
export interface RetrievalFilterResult {
  /** 过滤前数量 */
  before_count?: number;
  /** 过滤后数量 */
  after_count?: number;
  /** 被过滤移除的文档 */
  removed?: RetrievalDebugDocument[];
  /** 截断原因 */
  truncate_reason?: string;
}

/** 检索调试：父子补全信息。 */
export interface ParentChildDebugInfo {
  /** 是否启用父子补全 */
  parent_child_enabled?: boolean;
  /** 补全策略 */
  parent_fill_strategy?: string;
  /** 补全命中父文档数 */
  parent_fill_count?: number;
  /** 补全消耗 token 数 */
  parent_fill_tokens?: number;
  /** 子文档命中列表 */
  child_hits?: RetrievalDebugDocument[];
  /** 父上下文列表 */
  parent_contexts?: RetrievalDebugDocument[];
  /** 父子补全能力是否可用 */
  parent_child_available?: boolean;
  /** 回退原因 */
  fallback_reason?: string;
}

/** 检索调试：动态 TopK 决策信息。 */
export interface TopKDecisionDebugInfo {
  /** TopK 策略版本 */
  topk_policy_version?: string;
  /** 候选 topk */
  candidate_topk?: number;
  /** 最终 topk */
  final_topk?: number;
  /** 分数分布描述 */
  score_distribution?: string;
  /** 重排分数间隔 */
  rerank_gap?: number;
  /** 证据密度 */
  evidence_density?: number;
  /** token 预算 */
  token_budget?: number;
  /** 剩余 token 预算 */
  token_budget_remaining?: number;
  /** TopK 决策原因 */
  topk_decision_reason?: string;
}

/** 检索调试：证据门禁信息。决定是否拒绝回答。 */
export interface EvidenceGateDebugInfo {
  /** 门禁结果 */
  evidence_gate_result?: string;
  /** 拒答原因 */
  refusal_reason?: string;
  /** 门禁阈值 */
  thresholds?: {
    /** 最小重排分数 */
    min_rerank_score?: number;
    /** 最小证据密度 */
    min_density?: number;
    /** 最小引用覆盖率 */
    min_citation_coverage?: number;
  };
  /** 门禁内部错误 */
  evidence_gate_error?: string;
  /** 拒答模板版本 */
  refusal_template_version?: string;
}

/** 检索调试：引用校验信息。 */
export interface CitationCheckDebugInfo {
  /** 引用是否可支撑 */
  citation_supported?: boolean;
  /** 引用支撑度分数 */
  citation_support_score?: number;
  /** 不可支撑的声明列表 */
  unsupported_claims?: string[];
  /** 引用校验版本 */
  citation_check_version?: string;
  /** 引用校验耗时（毫秒） */
  citation_check_latency_ms?: number;
}

/** 检索调试：降级信息。 */
export interface RetrievalDebugDegradation {
  /** 是否降级 */
  enabled?: boolean;
  /** 降级原因 */
  reason?: string;
  /** 降级策略 */
  fallback_strategy?: string;
  /** 错误码 */
  error_code?: string;
}

/**
 * 检索调试 trace。
 *
 * 一次检索请求的完整链路快照，串联各阶段（改写、路由、融合、去重、重排、
 * 过滤、父子补全、TopK 决策、证据门禁、引用校验）的输入输出与耗时，
 * 是检索调试页的核心数据结构。
 */
export interface RetrievalDebugTrace {
  /** 请求 ID */
  request_id?: string;
  /** 是否有调试数据 */
  debug_available?: boolean;
  /** 命中知识库 ID 列表 */
  kb_ids?: number[];
  /** 原始查询 */
  original_query?: string;
  /** 改写后查询 */
  rewritten_query?: string;
  /** 改写策略 */
  rewrite_strategy?: string;
  /** 改写增益分桶 */
  rewrite_gain_bucket?: string;
  /** 命中词项列表 */
  term_hits?: string[];
  /** 各路由的最终查询 */
  route_final_queries?: Record<string, string>;
  /** 各路由命中信息 */
  route_hits?: RetrievalRouteHit[];
  /** 融合结果 */
  fusion_results?: RetrievalFusionResult;
  /** 去重结果 */
  dedupe_results?: RetrievalDedupeResult;
  /** 重排结果 */
  rerank_results?: RetrievalRerankResult;
  /** 过滤结果 */
  filter_results?: RetrievalFilterResult;
  /** 父子补全信息 */
  parent_child?: ParentChildDebugInfo;
  /** TopK 决策信息 */
  topk_decision?: TopKDecisionDebugInfo;
  /** 证据门禁信息 */
  evidence_gate?: EvidenceGateDebugInfo;
  /** 引用校验信息 */
  citation_check?: CitationCheckDebugInfo;
  /** 最终返回结果 */
  final_results?: RetrieveItem[];
  /** 各阶段耗时（毫秒） */
  stage_durations?: Record<string, number>;
  /** 降级信息 */
  degradation?: RetrievalDebugDegradation;
  /** 契约缺口（与预期字段不一致的提示） */
  contract_gaps?: string[];
  /** trace 创建时间 */
  created_at?: string;
}

/**
 * 策略特性开关状态。
 * enabled=全量启用 / disabled=关闭 / shadow=影子模式 /
 * canary=金丝雀 / rolling_back=回滚中 / error=异常
 */
export type StrategyFlagStatus =
  | 'enabled'
  | 'disabled'
  | 'shadow'
  | 'canary'
  | 'rolling_back'
  | 'error';

/** 策略特性开关。 */
export interface StrategyFlag {
  /** 开关键名（如 RAG_ENABLE_XXX） */
  flag_key: string;
  /** 展示标签 */
  label?: string;
  /** 开关状态 */
  status?: StrategyFlagStatus;
  /** 是否启用 */
  enabled?: boolean;
  /** 灰度百分比（0~100） */
  rollout_percentage?: number;
  /** 策略版本 */
  strategy_version?: string;
  /** 风险等级 */
  risk_level?: string;
  /** 更新时间 */
  updated_at?: string;
}

/** 策略版本记录。 */
export interface StrategyVersion {
  /** 版本 ID */
  version_id: string;
  /** 所属开关键名 */
  flag_key: string;
  /** 展示标签 */
  label?: string;
  /** 创建时间 */
  created_at?: string;
  /** 创建人 ID */
  created_by?: number;
  /** 门禁状态 */
  gate_status?: string;
  /** 基线报告 ID */
  baseline_report_id?: string;
  /** 候选报告 ID */
  candidate_report_id?: string;
  /** 附加元数据 */
  metadata?: Record<string, unknown>;
}

/** 策略线上影响指标。 */
export interface StrategyImpact {
  /** 开关键名 */
  flag_key?: string;
  /** 策略版本 */
  version?: string;
  /** 时间窗 */
  range: MetricsRange;
  /** 统计起始时间 */
  from?: string;
  /** 统计结束时间 */
  to?: string;
  /** 总样本量 */
  sample_size?: number;
  /** 基线样本量 */
  baseline_sample_size?: number;
  /** 候选样本量 */
  candidate_sample_size?: number;
  /** 样本量是否过小（统计不可信） */
  sample_size_too_small?: boolean;
  /** 父子补全收益 */
  parent_fill_gain?: number;
  /** 改写收益 */
  rewrite_gain?: number;
  /** 各路由贡献度 */
  route_contribution?: Record<string, number>;
  /** 证据拒答率 */
  evidence_refusal_rate?: number;
  /** 拒答误报率 */
  refusal_false_positive_rate?: number;
  /** 引用支撑度分数 */
  citation_support_score?: number;
  /** 引用精度增量 */
  citation_precision_delta?: number;
  /** P95 耗时增量（毫秒） */
  p95_latency_delta_ms?: number;
  /** 平均上下文 token 增量 */
  avg_context_tokens_delta?: number;
  /** 空结果率增量 */
  empty_rate_delta?: number;
  /** 错误率增量 */
  error_rate_delta?: number;
  /** 契约缺口 */
  contract_gaps?: string[];
}

/** 策略门禁摘要。 */
export interface StrategyGateSummary {
  /** 开关键名 */
  flag_key?: string;
  /** 策略版本 */
  version?: string;
  /** 门禁状态 */
  gate_status?: string;
  /** 是否通过 */
  passed?: boolean;
  /** 失败规则列表 */
  failed_rules?: string[];
  /** 基线报告 ID */
  baseline_report_id?: string;
  /** 候选报告 ID */
  candidate_report_id?: string;
  /** 最近评测运行 ID */
  last_eval_run_id?: string;
  /** 契约缺口 */
  contract_gaps?: string[];
}

/** 策略操作日志。 */
export interface StrategyOperationLog {
  /** 日志 ID */
  id: string;
  /** 操作人 ID */
  operator_id?: number;
  /** 操作类型 */
  operation?: string;
  /** 开关键名 */
  flag_key?: string;
  /** 变更前状态 */
  from_status?: StrategyFlagStatus;
  /** 变更后状态 */
  to_status?: StrategyFlagStatus;
  /** 变更前灰度百分比 */
  from_rollout_percentage?: number;
  /** 变更后灰度百分比 */
  to_rollout_percentage?: number;
  /** 操作原因 */
  reason?: string;
  /** 操作时间 */
  created_at?: string;
}

/** 策略回滚请求。 */
export interface StrategyRollbackRequest {
  /** 目标版本 */
  target_version?: string;
  /** 待回滚的开关键名列表 */
  flag_keys?: string[];
  /** 回滚原因 */
  reason: string;
}

/** 策略回滚结果。 */
export interface StrategyRollbackResult {
  /** 回滚 ID */
  rollback_id?: string;
  /** 回滚状态 */
  status?: string;
  /** 变更的开关列表 */
  changed_flags?: StrategyFlag[];
  /** 目标版本 */
  target_version?: string;
  /** 开始时间 */
  started_at?: string;
  /** 结束时间 */
  finished_at?: string;
  /** 错误信息 */
  error_msg?: string;
}

/** 实验策略类型：rewrite=改写实验 / candidate_topk=候选 topk 实验 */
export type ExperimentStrategyType = 'rewrite' | 'candidate_topk';
/** 实验状态：draft/running/paused/stopped/finished */
export type ExperimentStatus = 'draft' | 'running' | 'paused' | 'stopped' | 'finished';
/** 实验环境：all=全部 / internal=内部 / external=外部 */
export type ExperimentEnvironment = 'all' | 'internal' | 'external';
/** 实验分组 */
export type ExperimentGroup = 'baseline' | 'candidate' | 'shadow';

/** 实验配置。 */
export interface ExperimentConfig {
  /** 实验 ID */
  experiment_id: string;
  /** 实验名称 */
  experiment_name: string;
  /** 策略类型 */
  strategy_type: ExperimentStrategyType;
  /** 基线版本 */
  baseline_version: string;
  /** 候选版本 */
  candidate_version: string;
  /** 流量比例（0~100） */
  traffic_ratio: number;
  /** 目标知识库 ID 列表 */
  target_kb_ids?: number[];
  /** 目标查询类型列表 */
  target_query_types?: string[];
  /** 目标环境 */
  target_environment?: ExperimentEnvironment;
  /** 是否影子模式（不影响线上结果） */
  shadow_mode: boolean;
  /** 开始时间 */
  start_time?: string;
  /** 结束时间 */
  end_time?: string;
  /** 负责人 */
  owner?: string;
  /** 实验状态 */
  status?: ExperimentStatus;
  /** 创建时间 */
  created_at?: string;
  /** 更新时间 */
  updated_at?: string;
}

/** 实验摘要。 */
export interface ExperimentSummary {
  /** 实验 ID */
  experiment_id: string;
  /** 实验名称 */
  experiment_name: string;
  /** 策略类型 */
  strategy_type: ExperimentStrategyType;
  /** 实验状态 */
  status?: ExperimentStatus;
  /** 是否影子模式 */
  shadow_mode: boolean;
  /** 流量比例 */
  traffic_ratio: number;
  /** 基线版本 */
  baseline_version: string;
  /** 候选版本 */
  candidate_version: string;
  /** 开始时间 */
  start_time?: string;
  /** 结束时间 */
  end_time?: string;
  /** 负责人 */
  owner?: string;
  /** 基线样本量 */
  baseline_sample_size?: number;
  /** 候选样本量 */
  candidate_sample_size?: number;
  /** 影子流量样本量 */
  shadow_sample_size?: number;
  /** 平均耗时增量（毫秒） */
  avg_duration_delta_ms?: number;
  /** 平均上下文 token 增量 */
  avg_context_tokens_delta?: number;
  /** 错误率增量 */
  error_rate_delta?: number;
  /** 更新时间 */
  updated_at?: string;
}

/**
 * 索引集合角色。
 * active=当前生效 / candidate=候选 / standby=备用 /
 * rollback=回滚目标 / deprecated=已废弃
 */
export type CollectionRole = 'active' | 'candidate' | 'standby' | 'rollback' | 'deprecated';
/** 索引构建状态：pending/building/ready/failed/switched/rolled_back */
export type IndexBuildStatus =
  | 'pending'
  | 'building'
  | 'ready'
  | 'failed'
  | 'switched'
  | 'rolled_back';

/** 索引注册记录。描述一个 Milvus collection 的元信息与角色。 */
export interface IndexRegistryRecord {
  /** 记录主键 ID */
  id: number;
  /** 索引版本号 */
  index_version: string;
  /** collection 名称 */
  collection_name: string;
  /** collection 角色 */
  collection_role: CollectionRole;
  /** 嵌入模型名 */
  embedding_model?: string;
  /** 嵌入维度 */
  embedding_dimension?: number;
  /** 度量类型（如 L2/IP/COSINE） */
  metric_type?: string;
  /** 索引类型（如 HNSW/IVF_FLAT） */
  index_type?: string;
  /** 索引参数（JSON 字符串） */
  index_params?: string;
  /** 构建状态 */
  build_status?: IndexBuildStatus;
  /** 构建开始时间 */
  build_started_at?: string;
  /** 构建完成时间 */
  build_finished_at?: string;
  /** 创建人 ID */
  created_by?: number;
  /** 创建时间 */
  created_at?: string;
  /** 更新时间 */
  updated_at?: string;
}

/** 索引操作日志。 */
export interface IndexOperationLog {
  /** 日志主键 ID */
  id: number;
  /** 索引版本号 */
  index_version: string;
  /** collection 名称 */
  collection_name: string;
  /** 操作类型 */
  operation: string;
  /** 变更前角色 */
  from_role?: string;
  /** 变更后角色 */
  to_role?: string;
  /** 操作人 ID */
  operator_id?: number;
  /** 操作原因 */
  operation_reason?: string;
  /** 健康状态 */
  health_status?: string;
  /** 回滚目标版本 */
  rollback_target?: string;
  /** 操作时间 */
  created_at?: string;
}

/** 索引健康报告。 */
export interface IndexHealthReport {
  /** 索引版本号 */
  index_version: string;
  /** collection 名称 */
  collection_name: string;
  /** collection 角色 */
  collection_role: string;
  /** collection 是否存在 */
  collection_exists: boolean;
  /** 维度是否匹配 */
  dimension_match: boolean;
  /** 度量类型是否匹配 */
  metric_type_match: boolean;
  /** 是否已正常加载到内存 */
  load_healthy: boolean;
  /** 查询冒烟测试是否通过 */
  query_smoke_healthy: boolean;
  /** 检查时间 */
  checked_at?: string;
  /** 说明信息 */
  message?: string;
}

/** 审计事件。记录平台上的关键操作。 */
export interface AuditEvent {
  /** 事件主键 ID */
  id: number;
  /** 审计 trace ID */
  audit_trace_id: string;
  /** 关联请求 ID */
  request_id?: string;
  /** 操作人 ID */
  operator_id?: number;
  /** 目标用户 ID */
  user_id?: number;
  /** 知识库 ID */
  kb_id?: number;
  /** 文档 ID */
  document_id?: number;
  /** 操作动作 */
  action: string;
  /** 资源类型 */
  resource_type: string;
  /** 资源 ID */
  resource_id?: string;
  /** 变更前快照（JSON 字符串） */
  before?: string;
  /** 变更后快照（JSON 字符串） */
  after?: string;
  /** 操作结果 */
  result?: string;
  /** 操作原因 */
  reason?: string;
  /** 事件时间 */
  created_at?: string;
}

/** 治理告警分类：quality=质量 / stability=稳定性 / cost=成本 / capacity=容量 / audit=审计 */
export type GovernanceAlertCategory = 'quality' | 'stability' | 'cost' | 'capacity' | 'audit';

/**
 * 治理特性开关键名集合。
 * 用于控制治理中心各模块的启停。
 */
export type GovernanceFeatureFlag =
  | 'RAG_ENABLE_COST_GOVERNANCE'
  | 'RAG_ENABLE_AUDIT_CENTER'
  | 'RAG_ENABLE_VECTOR_OPS'
  | 'RAG_ENABLE_GOVERNANCE_ALERTS'
  | 'RAG_ENABLE_WEEKLY_REPORT';

/** 契约缺口感知 mixin。带此字段的类型可携带与预期契约不一致的提示。 */
export interface ContractGapAware {
  /** 契约缺口提示列表 */
  contract_gaps?: string[];
}

/** 成本汇总。 */
export interface CostSummary extends ContractGapAware {
  /** 时间窗 */
  range: string;
  /** 总估算成本 */
  total_estimated_cost?: number;
  /** 总 token 数 */
  total_tokens?: number;
  /** 每千次查询 token 数 */
  tokens_per_1k_queries?: number;
  /** 平均每查询 token 数 */
  avg_tokens_per_query?: number;
  /** 货币单位 */
  currency?: string;
  /** 每千次查询成本 */
  cost_per_1k_queries?: number;
  /** 嵌入成本 */
  embedding_cost?: number;
  /** LLM 成本 */
  llm_cost?: number;
  /** 重排成本 */
  rerank_cost?: number;
  /** 向量存储成本 */
  vector_storage_cost?: number;
  /** 索引重建成本 */
  index_rebuild_cost?: number;
  /** 平均上下文 token 数 */
  avg_context_tokens?: number;
  /** 平均候选数量 */
  avg_candidate_count?: number;
  /** 高成本查询数 */
  high_cost_query_count?: number;
}

/** 成本时序数据点。 */
export interface CostTimeseriesPoint extends ContractGapAware {
  /** 时间桶标识 */
  bucket: string;
  /** 总估算成本 */
  total_estimated_cost?: number;
  /** 总 token 数 */
  total_tokens?: number;
  /** 每千次查询 token 数 */
  tokens_per_1k_queries?: number;
  /** 平均每查询 token 数 */
  avg_tokens_per_query?: number;
  /** 每千次查询成本 */
  cost_per_1k_queries?: number;
  /** 嵌入成本 */
  embedding_cost?: number;
  /** LLM 成本 */
  llm_cost?: number;
  /** 重排成本 */
  rerank_cost?: number;
  /** 向量存储成本 */
  vector_storage_cost?: number;
  /** 索引重建成本 */
  index_rebuild_cost?: number;
  /** 平均上下文 token 数 */
  avg_context_tokens?: number;
  /** 平均候选数量 */
  avg_candidate_count?: number;
}

/** 成本维度拆分项。 */
export interface CostDimensionBreakdown extends ContractGapAware {
  /** 维度键 */
  key: string;
  /** 展示标签 */
  label?: string;
  /** 总估算成本 */
  total_estimated_cost?: number;
  /** 每千次查询成本 */
  cost_per_1k_queries?: number;
  /** 请求次数 */
  request_count?: number;
  /** 占比 */
  share?: number;
}

/** 高成本查询明细。 */
export interface HighCostQuery extends ContractGapAware {
  /** 请求 ID */
  request_id: string;
  /** 知识库 ID */
  kb_id?: number;
  /** 查询类型 */
  query_type?: string;
  /** 策略版本 */
  strategy_version?: string;
  /** 实验 ID */
  experiment_id?: string;
  /** 模型名 */
  model_name?: string;
  /** 估算成本 */
  estimated_cost?: number;
  /** 货币单位 */
  currency?: string;
  /** 上下文 token 数 */
  context_tokens?: number;
  /** 候选数量 */
  candidate_count?: number;
  /** 最终结果数量 */
  final_count?: number;
  /** 创建时间 */
  created_at?: string;
}

/** 审计事件详情（含操作者上下文）。 */
export interface AuditEventDetail extends AuditEvent, ContractGapAware {
  /** 操作者名称 */
  actor_name?: string;
  /** 操作 IP */
  ip?: string;
  /** User-Agent */
  user_agent?: string;
  /** 已脱敏的敏感字段列表 */
  sensitive_fields_masked?: string[];
  /** trace ID */
  trace_id?: string;
}

/** 治理告警。 */
export interface GovernanceAlert extends ContractGapAware {
  /** 告警 ID */
  id: string;
  /** 告警标题 */
  title: string;
  /** 告警分类 */
  category: GovernanceAlertCategory;
  /** 严重程度：low/medium/high/critical */
  severity: 'low' | 'medium' | 'high' | 'critical';
  /** 状态：open=待处理 / acknowledged=已确认 / resolved=已解决 */
  status: 'open' | 'acknowledged' | 'resolved';
  /** 关联知识库 ID */
  kb_id?: number;
  /** 目标类型 */
  target_type?: string;
  /** 目标 ID */
  target_id?: string;
  /** 告警摘要 */
  summary?: string;
  /** 指标键名 */
  metric_key?: string;
  /** 指标值 */
  metric_value?: number;
  /** 阈值 */
  threshold?: number;
  /** 关联请求 ID */
  request_id?: string;
  /** 关联 trace ID */
  trace_id?: string;
  /** 创建时间 */
  created_at?: string;
  /** 确认时间 */
  acknowledged_at?: string;
  /** 解决时间 */
  resolved_at?: string;
}

/** 治理门禁汇总。综合成本/审计/索引/实验/发布各维度的门禁结论。 */
export interface GovernanceGateSummary extends ContractGapAware {
  /** 报告生成时间 */
  generated_at?: string;
  /** 整体是否通过 */
  passed: boolean;
  /** 成本门禁是否通过 */
  cost_guard_passed?: boolean;
  /** 审计门禁是否通过 */
  audit_guard_passed?: boolean;
  /** 索引门禁是否通过 */
  index_guard_passed?: boolean;
  /** 实验门禁是否通过 */
  experiment_guard_passed?: boolean;
  /** 发布门禁是否通过 */
  release_guard_passed?: boolean;
  /** 集合健康分 */
  collection_health_score?: number;
  /** 审计覆盖率 */
  audit_coverage_rate?: number;
  /** 回滚成功率 */
  rollback_success_rate?: number;
  /** 策略回归率 */
  strategy_regression_rate?: number;
  /** 每千次查询成本 */
  cost_per_1k_queries?: number;
  /** 风险列表 */
  risks?: string[];
}

/** 周报。聚合一周内的质量、发布、实验、索引、审计、风险与下一步动作。 */
export interface WeeklyReport {
  /** 生成时间 */
  generated_at?: string;
  /** 统计窗口起始时间 */
  window_start?: string;
  /** 统计窗口结束时间 */
  window_end?: string;
  /** 质量汇总 */
  quality_summary?: MetricsOverview;
  /** 发布汇总 */
  release_summary?: Record<string, unknown>;
  /** 实验汇总 */
  experiment_summary?: ExperimentSummary[];
  /** 索引注册记录 */
  index_registry?: IndexRegistryRecord[];
  /** 索引操作日志 */
  index_operations?: IndexOperationLog[];
  /** 审计事件 */
  audit_events?: AuditEvent[];
  /** 风险列表 */
  risks?: string[];
  /** 下一步动作建议 */
  next_actions?: string[];
  /** 契约缺口 */
  contract_gaps?: string[];
}
