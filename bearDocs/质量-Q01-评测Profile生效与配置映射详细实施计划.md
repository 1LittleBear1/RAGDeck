# Q01 详细实施计划（评测 Profile 生效与配置映射修复）

## 1. 文档定位

本文档是 `bearDocs/质量-01-RAGDeck质量评测与反馈闭环总体实施路线图.md` 中 Phase 0 的第一个执行包，目标是消除 `StrategyProfile`“报告记录值”与“真实执行值”不一致的风险。

当前管理台评测由 `internal/contexts/evaluation/infrastructure/searcher_adapter.go` 构建 Searcher，命令行评测由 `cmd/retrieval-eval/main.go` 独立构建 Searcher。两条路径的字段映射、重排器初始化和指标采集能力存在差异。本计划将两条路径收敛到同一执行入口，并通过行为测试证明 MinMax/RRF 等策略真实生效。

本计划只解决 Q01，不提前实现 Q02 指标口径、Q03 Run/Trace 唯一关联或 Q04 前后端报告契约重构。

---

## 2. 范围边界

## 2.1 本计划必须完成

1. 建立完整 `StrategyProfile` 支持矩阵。
2. 建立统一 Profile 校验和有效配置解析能力。
3. 统一管理台/API 与 CLI 的 Searcher 构建路径。
4. 补齐 Fusion、RRF、权重、Rewrite、TopK、Rerank、Parent-Child、Evidence Gate、Citation Check 映射。
5. 对未知 `mode`、未知 `fusion_strategy`、非法参数组合和执行期不支持字段显式拒绝。
6. 保持切分、Embedding 等数据构建字段作为数据版本描述字段，不伪装成查询期配置。
7. 通过配置级测试和 Fusion 行为测试证明 Baseline/Candidate 执行差异。
8. 保持现有 API、数据表和前端路由兼容。

## 2.2 本计划明确不做

1. 不修改 `migrations/` 或数据库表结构。
2. 不新增第三方依赖。
3. 不重构评测报告指标命名与展示层级。
4. 不在本计划中解决 `run_id/profile/case_id/request_id` 唯一关联。
5. 不开发反馈问题池、样本标注表单或质量工作台。
6. 不新增检索策略，只修复现有策略的评测执行可信度。

---

## 3. 当前基线与问题

1. `StrategyProfile` 已声明查询期策略、数据构建策略和报告元数据三类字段。
2. 管理台/API 路径未映射 `FusionStrategy/RRF*`、Parent-Child、Evidence Gate、Citation Check 和高级 Rewrite 参数。
3. CLI 路径映射较完整，但与管理台/API 重复实现，后续仍会继续漂移。
4. 当前 Runner 测试主要证明 Fusion 名称进入 Report，不能证明真实 Fusion 算法发生变化。
5. 未知 Fusion 名称会在底层执行时返回错误，但缺少统一的 Profile 级提前校验。
6. 切分与 Embedding 字段描述的是数据构建版本，不应直接映射成查询期配置。

---

## 4. StrategyProfile 支持矩阵

状态口径：

1. `已生效-执行`：映射到查询期 `HybridRetrieverConfig/RetrieveOptions` 或执行组件。
2. `已生效-元数据`：用于 Profile 选择、报告或描述已构建数据版本，不改变本次查询执行器。
3. `显式不支持`：当前查询期评测不能安全执行，配置后必须返回可读错误。

### 4.1 Profile 身份与报告字段

| 字段 | 状态 | 生效位置 |
| --- | --- | --- |
| `name` | 已生效-元数据 | Profile 唯一名称、Runner 选择、报告 |
| `label` | 已生效-元数据 | Profile 展示名称 |
| `family` | 已生效-元数据 | 策略族分组 |
| `notes` | 已生效-元数据 | 说明与报告 |
| `baseline` | 已生效-元数据 | Baseline 自动选择 |
| `candidate` | 已生效-元数据 | Candidate 自动选择 |

### 4.2 数据构建版本字段

| 字段 | 状态 | 生效位置 |
| --- | --- | --- |
| `split_strategy` | 已生效-元数据 | 描述预构建 Collection/数据集的切分策略 |
| `split_version` | 已生效-元数据 | 描述切分版本 |
| `embedding_build_strategy` | 已生效-元数据 | 描述 Embedding 构建策略 |
| `context_version` | 已生效-元数据 | 描述上下文版本 |
| `contextual_embedding_enabled` | 已生效-元数据 | 描述预构建数据能力 |
| `contextual_embedding_strategy` | 已生效-元数据 | 描述预构建数据能力 |
| `semantic_secondary_split_enabled` | 已生效-元数据 | 描述预构建数据能力 |
| `semantic_breakpoint_method` | 已生效-元数据 | 描述预构建数据能力 |
| `agentic_chunking_enabled` | 已生效-元数据 | 描述预构建/Shadow 数据能力 |
| `agentic_chunking_mode` | 已生效-元数据 | 描述 Agentic Chunking 模式 |

这些字段必须在支持矩阵中明确标记“不会在查询时重新切分或重建 Embedding”。如果需要对比不同构建策略，评测数据集或 Case 必须指向相应的预构建 Collection。

### 4.3 检索、Fusion 与权重字段

| 字段 | 状态 | 生效位置 |
| --- | --- | --- |
| `mode` | 已生效-执行 | `dense` 或 `hybrid` Searcher 选择 |
| `fusion_strategy` | 已生效-执行 | `HybridRetrieverConfig.FusionStrategy` |
| `rrf_k` | 已生效-执行 | `HybridRetrieverConfig.RRFK` |
| `rrf_dense_weight` | 已生效-执行 | `HybridRetrieverConfig.RRFDenseWeight` |
| `rrf_sparse_weight` | 已生效-执行 | `HybridRetrieverConfig.RRFSparseWeight` |
| `candidate_top_k` | 已生效-执行 | `HybridRetrieverConfig/RetrieveOptions.CandidateTopK` |
| `dense_weight` | 已生效-执行 | `HybridRetrieverConfig.DenseWeight` |
| `sparse_weight` | 已生效-执行 | `HybridRetrieverConfig.SparseWeight` |

### 4.4 Rewrite、TopK 与 Rerank 字段

| 字段 | 状态 | 生效位置 |
| --- | --- | --- |
| `enable_query_rewrite` | 已生效-执行 | `QueryRewriter` 是否创建 |
| `rewrite_max_expansions` | 已生效-执行 | `QueryRewriterConfig.MaxExpansions` |
| `enable_domain_terms` | 已生效-执行 | `QueryRewriterConfig.EnableDomainTerms` |
| `enable_route_specific_rewrite` | 已生效-执行 | `QueryRewriterConfig.EnableRouteSpecificRewrite` |
| `enable_model_assisted_rewrite` | 已生效-执行 | `QueryRewriterConfig.EnableModelAssistedRewrite` |
| `domain_term_timeout_ms` | 已生效-执行 | `QueryRewriterConfig.DomainTermTimeout` |
| `model_rewrite_timeout_ms` | 已生效-执行 | `QueryRewriterConfig.ModelRewriteTimeout` |
| `model_rewrite_shadow_ratio` | 已生效-执行 | `QueryRewriterConfig.ModelRewriteShadowRatio` |
| `enable_dynamic_topk` | 已生效-执行 | `DynamicTopKConfig.Enabled` |
| `min_top_k` | 已生效-执行 | `DynamicTopKConfig.MinTopK` |
| `max_top_k` | 已生效-执行 | `DynamicTopKConfig.MaxTopK` |
| `token_budget` | 已生效-执行 | `DynamicTopKConfig.TokenBudget` |
| `min_answer_chunks` | 已生效-执行 | `DynamicTopKConfig.MinAnswerChunks` |
| `enable_strategic_topk` | 已生效-执行 | `DynamicTopKConfig.StrategicEnabled` |
| `strategic_topk_min_k` | 已生效-执行 | `DynamicTopKConfig.StrategicMinTopK` |
| `strategic_topk_max_k` | 已生效-执行 | `DynamicTopKConfig.StrategicMaxTopK` |
| `strategic_topk_budget_ratio` | 已生效-执行 | `DynamicTopKConfig.StrategicBudgetRatio` |
| `enable_advanced_rerank` | 已生效-执行 | Cross-Encoder/Jaccard 选择与降级 |
| `rerank_timeout_ms` | 已生效-执行 | Cross-Encoder 超时 |
| `rerank_model` | 已生效-执行 | Cross-Encoder 模型名 |

### 4.5 Parent-Child、Evidence 与 Citation 字段

| 字段 | 状态 | 生效位置 |
| --- | --- | --- |
| `enable_parent_child_retrieval` | 已生效-执行 | `ParentChildConfig.Enabled` |
| `parent_child_fill_strategy` | 已生效-执行 | `ParentChildConfig.FillStrategy` |
| `parent_child_window_size` | 已生效-执行 | `ParentChildConfig.WindowSize` |
| `parent_child_max_tokens` | 已生效-执行 | `ParentChildConfig.MaxTokens` |
| `enable_evidence_refusal` | 已生效-执行 | `EvidenceGateConfig.Enabled` |
| `evidence_min_rerank_score` | 已生效-执行 | `EvidenceGateConfig.MinRerankScore` |
| `evidence_min_density` | 已生效-执行 | `EvidenceGateConfig.MinEvidenceDensity` |
| `evidence_min_citation_coverage` | 已生效-执行 | `EvidenceGateConfig.MinCitationCoverage` |
| `enable_citation_consistency` | 已生效-执行 | `CitationConsistencyConfig.Enabled` |
| `citation_check_threshold` | 已生效-执行 | `CitationConsistencyConfig.Threshold` |
| `citation_check_version` | 已生效-执行 | `CitationConsistencyConfig.Version` |

### 4.6 显式不支持与非法组合

第一版不新增 StrategyProfile 字段；以下输入状态必须显式拒绝：

1. `mode` 不是 `dense` 或 `hybrid`。
2. `dense` 模式配置任意 Hybrid 专属执行字段。
3. `fusion_strategy` 不是 `minmax_v1` 或 `rrf_v1`。
4. `rrf_k/rrf_*_weight` 配置在非 RRF Fusion 下。
5. 高级 Rewrite 子能力开启但 `enable_query_rewrite=false`。
6. Strategic TopK 开启但 `enable_dynamic_topk=false`。
7. Parent-Child/Evidence/Citation 参数存在，但对应能力开关关闭。
8. TopK 上下界、权重、预算、比例或超时参数越界。

---

## 5. 目标与验收 Gate

1. 管理台/API 与 CLI 使用同一个 Profile 解析器和 Searcher 构建入口。
2. `phase2_rrf_candidate` 的有效配置为 `rrf_v1`，且 Fusion 行为测试证明不是 MinMax。
3. 所有 Profile 字段在支持矩阵中有且只有一个状态。
4. 非法或不支持配置在启动评测前返回包含 Profile 名称和字段名的错误。
5. 数据构建字段不会被误解释为“本次评测动态重建索引”。
6. 现有 Default Profiles、Phase 2 非 RRF Profiles 和 Chunking Profiles 均可通过兼容性校验。
7. `go test ./internal/contexts/evaluation/... ./internal/milvus/retrieval/...` 通过。
8. 不新增 migration、不新增依赖、不改变现有前端路由。

---

## 6. 实现路线总览（L0 -> L6）

1. `L0`：冻结支持矩阵与非法组合。
2. `L1`：实现纯配置 Profile 校验和有效配置解析。
3. `L2`：补齐统一 Hybrid 配置、Rewrite、Rerank 与高级策略构建。
4. `L3`：导出统一 Searcher 工厂，替换 CLI 重复实现。
5. `L4`：在管理台/API 创建运行前执行 Profile 校验。
6. `L5`：补齐配置级、兼容性和 MinMax/RRF 行为测试。
7. `L6`：执行自动化与真实环境验收，记录结果与已知限制。

推荐顺序：`L0 -> L1 -> L2 -> L3 + L4 -> L5 -> L6`

---

## 7. 详细路线拆解

## 7.1 L0 支持矩阵与非法组合

### 目标

冻结本轮字段语义，避免实现过程中临时扩大范围。

### 任务

1. 以本文第 4 节作为字段唯一状态清单。
2. 复核 Default、非 RRF 和 Chunking 三组现有 Profile。
3. 固定 `dense/hybrid`、`minmax_v1/rrf_v1` 允许值。

### 验收

1. 所有字段均已归类。
2. 现有 Profile 的兼容方式明确。

## 7.2 L1 Profile 校验与有效配置解析

### 目标

在连接 Milvus 或初始化模型前完成确定性配置校验。

### 任务

1. 新增无外部 I/O 的 Profile 解析函数。
2. 使用全局配置补齐未显式填写的默认值。
3. 对枚举、范围和依赖关系进行校验。
4. 错误信息包含 Profile 名称和具体字段。

### 验收

1. 解析函数可直接进行单元测试。
2. 非法配置不会进入检索执行阶段。

## 7.3 L2 统一执行配置构建

### 目标

确保 Profile 每个执行字段都进入真实检索组件。

### 任务

1. 从有效配置创建 `HybridRetrieverConfig`。
2. 对齐 Fusion、RRF、TopK、Parent-Child、Evidence、Citation 配置。
3. 对齐 Controlled Rewrite 的全部已声明参数。
4. 统一 Advanced Rerank 初始化和 Jaccard fallback。
5. 使用 `SearchWithMetrics/RetrieveWithOptionsAndMetrics` 采集完整结果。

### 验收

1. 有效配置与 `HybridRetrieverConfig` 字段逐项相等。
2. 管理台评测可获得与 CLI 相同的检索指标。

## 7.4 L3 统一 Searcher 工厂

### 目标

消除 CLI 和管理台/API 的重复实现。

### 任务

1. 从 evaluation infrastructure 导出统一 Searcher 构建入口。
2. CLI 只保留参数解析、文件加载、Runner 调用和报告保存。
3. 删除 CLI 内重复 Searcher、配置回退和元数据读取函数。

### 验收

1. 仓库只有一份评测 Retrieval Searcher 构建逻辑。
2. CLI 与管理台/API 编译并通过测试。

## 7.5 L4 创建运行前校验

### 目标

让管理台用户在创建错误 Profile 时收到明确反馈，而不是等待异步任务失败。

### 任务

1. 在 `EvalRunService.CreateAndExecuteRun` 保存运行前校验全部 Profiles。
2. 保持 application 层不依赖 HTTP；校验通过 domain 端口注入。
3. CLI 在连接执行器前使用同一校验规则。

### 验收

1. 非法 Profile 不创建运行记录。
2. 前端现有错误提示能够直接展示后端错误信息。

## 7.6 L5 测试与行为证明

### 目标

证明“执行行为不同”，不只证明 Report 字段不同。

### 任务

1. Profile 默认值、范围、依赖关系和错误信息测试。
2. Default/非 RRF/Chunking Profile 兼容性测试。
3. MinMax/RRF 有效配置差异测试。
4. 使用固定 Dense/Sparse 候选执行 Fusion 行为测试，验证排序或元数据差异。
5. EvalRunService 创建前校验测试。

### 验收

1. 新增测试均可离线运行，不依赖 MySQL、Redis 或 Milvus。
2. RRF 输出带 `fusion_strategy=rrf_v1`，并符合 RRF 排序规则。

## 7.7 L6 验收收口

### 目标

输出可复核的自动化结果、真实运行命令和遗留限制。

### 任务

1. 运行 evaluation 与 retrieval 相关 Go 测试。
2. 在环境可用时运行 MinMax/RRF 离线评测命令。
3. 更新总体路线图 Q01 状态和本计划验收记录。

### 验收

1. 自动化测试全部通过。
2. 真实运行无法执行时，必须记录缺失的外部服务或样板数据，不用假报告代替。

---

## 8. 回滚方式

1. 本计划不改数据库，回滚不涉及数据恢复。
2. 代码回滚只需恢复 CLI 独立构建逻辑和原 infrastructure adapter。
3. 如果统一解析器阻断了历史 Profile，先依据支持矩阵修复 Profile；不得通过恢复静默忽略绕过校验。
4. 检索策略仍可通过现有配置回到 `minmax_v1` 和稳定 Baseline。

---

## 9. 验收命令与前端路径

自动化验收：

```powershell
cd D:\Bear\RAGDeck\backend
go test ./internal/contexts/evaluation/... ./internal/milvus/retrieval/... -count=1
```

真实离线评测：

```powershell
cd D:\Bear\RAGDeck\backend
go run ./cmd/retrieval-eval -config ./config.yaml -dataset ./scripts/evaluation/dataset.json -gates ./scripts/evaluation/retrieval_gate_thresholds.example.json -baseline phase2_minmax_baseline -candidate phase2_rrf_candidate -output ./docs/baseline/quality-q01/profile-mapping-acceptance
```

前端人工验收：

1. 打开 `/evaluation/runs`。
2. 创建 MinMax Baseline 与 RRF Candidate 运行。
3. 合法配置能够完成并进入报告页。
4. 非法字段组合会在创建时显示具体 Profile/字段错误。

---

## 10. 阶段验收记录

1. 完成的 L0-L6：`L0-L5` 已完成；`L6` 自动化验收完成，真实数据评测待补环境变量后复跑。
2. 新增或更新测试：
   - `domain/profile_validation_test.go`：内置 Profile、非法依赖、重复名称。
   - `infrastructure/profile_mapping_test.go`：MinMax/RRF 映射、高级能力映射、现有 Profile 文件兼容、真实 Fusion 元数据差异。
   - `application/eval_run_service_test.go`：非法 Profile 创建运行前拒绝。
3. MinMax/RRF 行为证据：固定 Dense/Sparse 候选下，MinMax 输出 `fusion_strategy=minmax_v1` 且无 `rrf_score`；RRF 输出 `fusion_strategy=rrf_v1` 和 `rrf_score`。
4. 自动化测试结果：
   - `go test ./internal/contexts/evaluation/... ./internal/milvus/retrieval/... ./api/handler/kb ./cmd/retrieval-eval -count=1`：通过。
   - `go vet ./internal/contexts/evaluation/... ./cmd/retrieval-eval`：通过。
   - `git diff --check`：通过。
5. 真实评测结果：已确认本机 Compose Milvus `localhost:19531` 可连接；随后因本地未注入 `EMBEDDING_PROVIDER/EMBEDDING_API_KEY` 停止，未生成真实评测报告。
6. 未完成项与风险：待具备可用 Embedding 配置和目标 Collection 数据后，复跑第 9 节命令并补充质量指标快照。
7. 是否通过 Q01 Gate：代码与自动化 Gate 通过；真实数据 Gate 待补，不将单元测试结果伪装成真实质量收益。
8. 是否允许启动 Q02：允许编写 Q02 计划；在真实评测报告补齐前，不允许基于本次变更宣称 RRF 质量收益。

---

## 11. 维护规则与下一步交接

1. 新增 `StrategyProfile` 字段时必须同步更新支持矩阵和映射测试。
2. 不允许在 CLI 或 Handler 中新增第二套 Profile 映射。
3. Q01 通过后，将支持矩阵、统一执行器和稳定 Baseline 交给 Q02-Q04。
4. Q02 负责指标语义，不在 Q01 中顺手修改指标名称。
