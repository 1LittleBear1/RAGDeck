# RAGDeck × Pi 检索评测诊断 Agent 跨项目实施方案

> 基线日期：2026-07-25  
> RAGDeck 基线：`e83b533`（Q03-Q15 质量闭环说明）  
> Pi 基线：`24bace27`，另有未提交的 RAGDeck 扩展与 `maxSteps` 改动  
> 文档目标：说明诊断 Agent 要实现什么、Pi 负责什么、RAGDeck 必须配合什么，以及双方按什么顺序联调验收。

## 1. 结论

RAGDeck 已经不只是一个基础检索服务。当前仓库已经具备：

- 查询改写、混合召回、融合、去重、重排、过滤、父子补全、动态 TopK、证据门禁和引用检查；
- `request_id`、检索日志和阶段化 Debug Trace；
- Dataset、Case、Baseline/Candidate Eval Run、报告、Gate 和失败 Case；
- 质量反馈、问题状态、质量工作台；
- 发布申请、灰度观察、回滚、定时回归和版本化 Shadow Judge。

因此，不应在 Pi 里重新实现一套检索评测平台。合理边界是：

> **Pi 负责单次问答编排、答案生成、引用展示和面向用户的诊断交互；RAGDeck 负责检索事实、确定性链路诊断、评测数据、反馈治理和发布闭环。**

当前距离目标还有三个关键缺口：

1. RAGDeck 的完整 Debug Trace 只面向登录用户接口，外部 API Key 调用方无法安全读取自己的诊断结果。
2. 当前 Trace 页面主要识别异常、降级和契约缺失，还不能系统判断查询改写漂移、重排降级、TopK 截断风险、证据不足等检索质量问题。
3. 质量反馈已经有状态机，但“生成正式 Eval Case、绑定复测 Run、验证后关闭”尚未形成真实业务动作，目前不能把状态变化等同于完整闭环。

## 2. 当前代码事实

### 2.1 已落地

| 能力 | 当前事实 | 主要位置 |
| --- | --- | --- |
| 公共检索 API | `/v1/retrieve` 支持 API Key、JWT 和遗留 `app_id` | `backend/api/handler/rag/retrieve.go` |
| 检索结果 | 返回 `request_id`、切片、分数、引用和来源 | `backend/internal/contexts/retrieval/interfaces/dto.go` |
| 检索 Trace | 包含改写、Dense/Sparse、融合、去重、重排、过滤、父子补全、TopK、门禁、引用检查、耗时和降级 | `backend/internal/contexts/retrieval/application/debug_trace_assembler.go` |
| Trace 持久化 | 检索日志保存租户、应用、API Key、策略、阶段指标和 Debug Trace | `backend/internal/model/kb_retrieve_log.go` |
| 批量评测 | 支持 Recall@K、MRR、nDCG、引用指标和 Baseline/Candidate | `backend/internal/contexts/evaluation/` |
| 反馈数据 | 保存反馈来源、Run、Case、Trace、类别、严重级别和证据 | `backend/internal/model/kb_quality.go` |
| 问题状态机 | `open -> diagnosed -> sample_pending -> sampled -> retesting -> verified -> closed` | `backend/internal/contexts/evaluation/domain/quality.go` |
| 发布治理 | Draft、Internal、Canary、Observing、Full、Paused、Rolled Back | `backend/internal/contexts/governance/` |
| Shadow Judge | 绑定 Judge 版本与黄金集版本，失败时回退确定性指标并要求人工审核 | `backend/internal/contexts/evaluation/application/judge_service.go` |

### 2.2 部分落地

| 能力 | 已有部分 | 仍缺少的部分 |
| --- | --- | --- |
| Trace 诊断 | UI 能识别阶段错误、降级和契约缺口 | 缺少质量类诊断规则、稳定问题码和调优建议 |
| 反馈闭环 | 能创建反馈、转 Issue、执行受控状态转换、记录历史 | 没有真正创建 Eval Case、绑定 Dataset 版本和复测 Run |
| 质量工作台 | 能展示最近评测、Gate、趋势和反馈入口 | 未展示完整 Issue 处理动作及 Agent 诊断报告 |
| 外部 Agent 接入 | 公共检索 API 已经可用 | 缺少 API Key 可访问的安全诊断和反馈写入接口 |

### 2.3 Pi 当前状态

Pi 当前新增的 `retrieve_knowledge` 扩展只能调用 `/v1/retrieve`，响应类型仍为 `items: unknown[]`。它还没有：

- 严格的 RAGDeck 响应契约；
- 原始问题、Agent 查询和 RAGDeck 内部改写之间的关联；
- Debug Trace 或诊断摘要读取；
- 结构化最终诊断报告；
- 引用合法性校验；
- 将负反馈送回 RAGDeck 的能力。

Pi 中未提交的 `maxSteps` 可以作为运行上限，但不能作为诊断正确性的核心保证。

## 3. 产品目标与范围

### 3.1 第一阶段目标

用户提出一个知识问题后，Agent 返回：

1. 最终回答；
2. 引用切片；
3. 可靠性等级；
4. 疑似故障环节；
5. 可核对的判断依据；
6. 有边界的调优建议；
7. 诊断置信度；
8. RAGDeck `request_id`，用于继续下钻。

### 3.2 第一阶段不做

- 不在 Pi 中计算没有 Ground Truth 的 Recall@K、MRR 或 nDCG；
- 不让 Agent 自动修改 RAGDeck 策略、TopK、索引或模型配置；
- 不让每个警告自动进入正式回归集；
- 不让同一个回答模型的自评分数直接决定发布；
- 不复制 RAGDeck 已有的 Dataset、Eval Run、Gate、发布和回滚能力。

## 4. 双方职责边界

| 能力 | Pi Agent 负责 | RAGDeck 负责 |
| --- | --- | --- |
| 原始问题 | 捕获用户原始输入和 Agent 会话标识 | 接收必要的关联标识，不接管会话编排 |
| 检索调用 | 选择 KB、发起工具调用、处理超时和错误 | 认证、授权、配额、检索执行和 `request_id` |
| 查询改写诊断 | 展示结果，不猜测内部过程 | 提供原始查询、改写查询、策略和改写诊断 |
| 召回/重排/过滤诊断 | 消费结构化诊断结果 | 基于完整 Trace 执行确定性规则 |
| 最终回答 | 根据最终上下文生成回答 | 不负责通用 Agent 最终回答 |
| 引用 | 输出并校验引用 ID 是否来自本次检索 | 提供稳定 `chunk_id/document_id/file_name` |
| 回答级语义判断 | 判断回答是否完整、是否忠实使用上下文，并明确这是模型判断 | 后续可提供独立 Answer Judge，但第一阶段不作为强依赖 |
| Token/模型耗时 | 记录 Agent 模型、Token、成本和生成耗时 | 记录检索各阶段耗时、策略和服务端成本 |
| 反馈入口 | 提供用户确认、纠错和提交入口 | 幂等保存反馈、租户隔离、问题池和审核流程 |
| 批量评测与发布 | 展示链接或结果，不重复实现 | Dataset、Run、指标、Gate、灰度、回滚和定时回归 |

## 5. 目标链路

```mermaid
flowchart LR
    A["用户问题"] --> B["Pi 捕获原始问题"]
    B --> C["POST /v1/retrieve"]
    C --> D["RAGDeck 检索并保存 Trace"]
    D --> E["GET /v1/retrieve/{request_id}/diagnosis"]
    E --> F["Pi 生成答案并校验引用"]
    F --> G["结构化诊断报告"]
    G --> H{"用户是否反馈"}
    H -- "否" --> I["结束"]
    H -- "是" --> J["POST /v1/quality/feedback"]
    J --> K["Issue 诊断与人工审核"]
    K --> L["生成 Eval Case"]
    L --> M["复测与 Gate"]
    M --> N["验证关闭或继续修复"]
```

## 6. 需要冻结的跨项目契约

### 6.1 公共检索响应

保持现有 `/v1/retrieve` 兼容，但 Pi 至少需要以下稳定字段：

```json
{
  "request_id": "req_xxx",
  "items": [
    {
      "content": "...",
      "score": 0.82,
      "citation": {
        "kb_id": 1,
        "document_id": 10,
        "chunk_id": "chunk-12",
        "file_name": "制度.md",
        "chunk_index": 3
      },
      "source": {
        "route": "dense",
        "collection": "kb_1",
        "retriever_version": "v2"
      }
    }
  ],
  "evidence_gate_result": "passed",
  "refusal": null,
  "strategy_version": "strategy-v3"
}
```

Pi 必须进行运行时校验，不能继续使用 `unknown[]` 后直接交给模型。

### 6.2 新增 Agent 安全诊断接口

建议新增：

```text
GET /v1/retrieve/{request_id}/diagnosis?detail=compact
Authorization: Bearer <API_KEY>
```

建议响应：

```json
{
  "request_id": "req_xxx",
  "trace_version": "trace-v2",
  "diagnostic_version": "retrieval-diagnosis-v1",
  "status": "warning",
  "confidence": 0.86,
  "findings": [
    {
      "code": "TOPK_TRUNCATION_RISK",
      "stage": "topk",
      "severity": "warning",
      "summary": "高相关候选未进入最终上下文",
      "evidence": [
        "候选排名 8，final_top_k 为 5",
        "该候选的 rerank_score 高于最终结果中的最低分"
      ],
      "suggestions": [
        "提高 candidate_top_k 后重新评测",
        "保持最终上下文预算不变并复核 reranker"
      ],
      "confidence": 0.91
    }
  ],
  "summary": {
    "original_query": "...",
    "rewritten_query": "...",
    "candidate_top_k": 20,
    "final_top_k": 5,
    "evidence_gate_result": "partial",
    "degraded": false,
    "stage_durations_ms": {
      "rewrite": 12,
      "retrieval": 48,
      "rerank": 35
    }
  }
}
```

第一版建议支持这些稳定问题码：

- `TRACE_INCOMPLETE`
- `PIPELINE_DEGRADED`
- `QUERY_REWRITE_DRIFT`
- `LOW_RETRIEVAL_RELEVANCE`
- `RETRIEVAL_NOISE_HIGH`
- `RERANK_DEMOTION`
- `TOPK_TRUNCATION_RISK`
- `CONTEXT_FRAGMENTED`
- `EVIDENCE_INSUFFICIENT`
- `CITATION_EVIDENCE_WEAK`

没有 Ground Truth 时，这些结论必须使用“疑似”“风险”语义，不得伪装成真实召回率。

### 6.3 诊断接口权限

不能直接复用当前只检查 `user_id != 0` 的 Debug View。新接口必须：

1. 使用与 `/v1/retrieve` 一致的 API Key 认证；
2. 增加独立权限，例如 `diagnosis:read`；
3. 按 `tenant_id` 校验请求归属；
4. 默认要求 `api_key_id` 与原请求一致，管理员权限可以跨 Key 查看同租户数据；
5. 继续校验 KB 读取范围；
6. 默认返回 compact、安全字段，不返回完整 metadata、过滤表达式和全部候选正文；
7. 记录诊断读取审计事件。

### 6.4 Agent 反馈接口

建议新增 API Key 可用的外部反馈接口，不直接暴露管理员状态转换接口：

```text
POST /v1/quality/feedback
Authorization: Bearer <API_KEY>
Idempotency-Key: <agent_run_id>:<request_id>:<feedback_type>
```

请求示例：

```json
{
  "request_id": "req_xxx",
  "agent_run_id": "pi-session:turn-8",
  "feedback_type": "incorrect_answer",
  "severity": "high",
  "user_confirmed": true,
  "answer": "可按租户策略选择是否保存",
  "citations": ["chunk-12"],
  "diagnostic_codes": ["EVIDENCE_INSUFFICIENT"],
  "comment": "回答遗漏审批条件"
}
```

约束：

- 默认只有用户显式确认的负反馈进入问题池；
- 自动诊断信号与人工反馈必须分开标识；
- 默认不保存完整会话，只保存本次问题、必要答案片段、引用和诊断证据；
- 通过 `request_id` 在服务端反查租户、KB、策略和 Trace，不能信任客户端传入这些归属字段；
- 重复提交必须幂等。

### 6.5 Agent 最终报告契约

Pi 通过终止工具输出机器可读结果：

```ts
interface RagDiagnosticReport {
  requestId: string;
  answer: string;
  citations: Array<{
    chunkId: string;
    documentId: number;
    fileName: string;
  }>;
  reliability: "reliable" | "warning" | "unreliable" | "insufficient_evidence";
  retrievalFindings: RetrievalFinding[];
  generationFindings: GenerationFinding[];
  suggestions: string[];
  confidence: number;
}
```

其中 `retrievalFindings` 以 RAGDeck 为事实来源；`generationFindings` 必须标注为 Agent 语义判断。最终置信度不能直接照抄模型给出的数字，应综合 Trace 完整性、证据门禁、引用合法性和语义判断覆盖度计算。

## 7. Pi 项目需要完成的工作

### P1. 重构 RAGDeck 扩展

建议结构：

```text
packages/coding-agent/examples/extensions/ragdeck/
├── index.ts
├── client.ts
├── types.ts
├── schemas.ts
├── run-state.ts
├── report.ts
└── renderer.ts
```

任务：

- 为检索结果、诊断结果和反馈结果建立严格类型；
- 对所有 HTTP 响应做运行时校验；
- 保留超时、取消、401、403、429 和服务端错误处理；
- 不在日志或错误消息中输出 API Key。

### P2. 建立单次运行状态

使用扩展生命周期记录：

- 用户原始问题；
- Agent 调用检索工具时的查询；
- RAGDeck `request_id`；
- 检索结果和诊断摘要；
- 模型、提示词版本、Token、成本和生成耗时；
- 最终答案与引用。

状态按 Agent Run/Turn 隔离，不能依赖单个全局变量，以免 steering、follow-up 或并发会话串数据。

### P3. 实现两个工具

1. `retrieve_knowledge`
   - 调用检索 API；
   - 使用 `request_id` 获取 compact diagnosis；
   - 将证据与诊断一起交给模型；
   - 诊断接口失败时仍保留检索结果，但标记 `TRACE_INCOMPLETE`。

2. `submit_rag_diagnosis`
   - 接收最终回答、引用、回答级问题和建议；
   - 校验引用必须来自本次 `items`；
   - 合并 RAGDeck 检索诊断与 Agent 生成诊断；
   - 使用 `terminate: true` 完成当前 Agent Run；
   - 同时返回文本内容和结构化 `details`。

### P4. 可靠性合并规则

建议优先级：

```text
RAGDeck 拒答或证据不足
  > 引用非法或关键结论无证据
  > 检索严重异常/降级
  > 回答不完整
  > 普通调优建议
```

Agent 不能覆盖 RAGDeck 的确定性错误。例如 RAGDeck 已判定证据不足时，模型不能把结果提升为 `reliable`。

### P5. 输出与反馈交互

- TUI 显示可折叠诊断卡片；
- print/RPC/JSON 模式返回相同的结构化语义；
- 提供 `/rag-feedback` 命令或等价工具，让用户确认后提交反馈；
- 展示反馈 ID 和 RAGDeck 下钻链接；
- 第一阶段不自动提交普通 warning。

### P6. Pi 测试

使用 mock HTTP 和 faux provider，不调用真实模型或真实 RAGDeck：

- 正常检索和诊断；
- 诊断接口不可用但检索成功；
- 引用不存在；
- RAGDeck 拒答或证据不足；
- TopK 截断风险；
- 重排降级；
- 检索超时和认证错误；
- 两步完成“检索 -> 终止报告”；
- 用户确认反馈、取消反馈和幂等重试；
- steering/follow-up 不串联运行状态。

修改代码后执行相关 Vitest，并按 Pi 规则执行 `npm run check`。

## 8. RAGDeck 项目需要配合的工作

### R1. 建立服务端检索诊断器

在 Retrieval 上下文内复用现有 `DebugTraceResponse`，实现版本化的确定性诊断服务：

- 输入：租户范围内的检索日志和 Debug Trace；
- 输出：稳定问题码、阶段、严重级别、证据、建议和置信度；
- 规则必须是纯逻辑并配套表格测试；
- UI 与外部 Agent 共用同一诊断结果，避免两套规则漂移；
- 缺失 Trace 时明确降级，不根据空字段猜测正常。

### R2. 提供安全的 API Key 诊断接口

- 新增公共接口和权限；
- Handler 只负责认证、参数和响应；
- Application 负责租户范围、请求归属和诊断编排；
- Infrastructure 负责日志与 Trace 读取；
- 禁止通过当前 `GetByRequestID` 后直接返回，必须同时带租户/API Key 范围查询；
- 增加跨租户、跨 API Key、越权 KB、Trace 不存在和遗留请求测试。

### R3. 提供 Agent 反馈写入接口

- 复用现有 `QualityService`，不要在公共 Handler 直接写 DB；
- 从认证身份和 `request_id` 反查租户及来源；
- 支持幂等键；
- 区分 `user_feedback`、`agent_signal` 和 `eval_failure`；
- 默认只将人工确认反馈置为可分诊状态；
- 对问题、答案和证据内容提供长度限制及脱敏策略。

### R4. 补齐真实的“反馈转样本”动作

当前 `sample_pending -> sampled` 只是状态转换。要形成真实闭环，需要新增应用服务动作：

```text
Issue + Trace
  -> 生成 Draft Eval Case
  -> 人工补充 Ground Truth / Relevant IDs / Citation Targets
  -> 审核后进入版本化 Dataset
  -> 创建或绑定 Retest Run
  -> 根据复测结果进入 Verified 或重新 Retesting
```

需要明确保存这些关联：

- `issue_id`
- `dataset_id`
- `dataset_version`
- `case_id`
- `retest_run_id`
- `verification_result`

现有模型不能完整表达这些关系。若采用新增字段或关联表，需要先单独评审 migration、历史数据兼容和回滚方案。

### R5. 扩展质量工作台

- 展示来源为 Pi Agent 的反馈；
- 支持从 Feedback 下钻 Agent 报告、Trace、Issue、Case 和 Retest Run；
- 提供真正的诊断、转样本、发起复测和验证动作；
- 机器诊断与人工结论分栏展示；
- 不把未确认的 Agent warning 统计成人工负反馈。

### R6. RAGDeck 测试与验收

- 诊断规则单元测试；
- 公共诊断接口契约测试；
- API Key 权限、租户隔离和 KB Scope 测试；
- 反馈幂等和内容限制测试；
- Feedback -> Issue -> Case -> Retest Run -> Verified 集成测试；
- Admin 页面下钻测试；
- 真实 Milvus/Embedding 环境下完成至少一条端到端验收记录。

## 9. 推荐实施顺序

| 阶段 | Pi | RAGDeck | 完成 Gate |
| --- | --- | --- | --- |
| M0 契约冻结 | 定义 TS 类型和 mock fixture | 定义 DTO、权限和问题码 | 双方契约样例一致 |
| M1 只读诊断 MVP | 检索、读取诊断、结构化报告、TUI | 服务端诊断器、API Key 诊断接口 | 一条真实问题能返回可核对诊断 |
| M2 反馈闭环 | 用户确认反馈入口 | 外部反馈 API、幂等、问题池 | Agent 反馈可在质量工作台下钻到 Trace |
| M3 回归闭环 | 展示 Case/Run/验证结果 | 真正转样本、绑定复测、验证状态 | 一条反馈完成复测并关闭 |
| M4 持续治理 | 展示历史可靠性和反馈状态 | 定时回归、Gate、发布与回滚复用 | 修复可被回归集长期防守 |

M1 不依赖数据库 migration，可以先完成。M2 是否需要 migration 取决于反馈载荷保存方案。M3 大概率需要新的关联字段或关联表，必须先确认。

## 10. M1 验收场景

使用一个人工已知相关切片的测试问题，构造以下场景：

1. 相关切片正常进入最终上下文：报告为可靠或轻微警告。
2. 相关切片在候选第 8 位，`final_top_k=5`：报告指出 TopK 截断风险，并展示可核对排名证据。
3. 相关切片召回后被 reranker 降级：报告定位重排阶段。
4. RAGDeck 发生 reranker timeout 并回退：报告展示真实降级，不将其描述为普通质量波动。
5. 文档没有足够答案：Agent 拒绝给出完整确定性结论，并标记证据不足。
6. 模型引用不存在的 `chunk_id`：终止工具拒绝或将可靠性降为不可靠。
7. Debug Trace 不完整：仍可回答，但诊断状态必须是 `insufficient_trace`，不能显示“未发现问题”。

## 11. 关键风险与控制

### 11.1 同模型自评偏差

第一阶段生成级诊断由 Agent 完成，只能作为辅助判断。检索级事实必须来自 RAGDeck。后续如需更强可信度，可增加独立 Answer Judge，并沿用现有 Shadow、版本化、黄金集校准和人工降级原则。

### 11.2 敏感内容泄露

完整 Trace 可能包含查询、候选正文和 metadata。公共诊断接口默认只返回证据摘要和必要 ID，完整 Trace 继续留在管理员控制台。反馈默认不上传整个会话。

### 11.3 自动反馈污染评测集

Agent warning 不能自动成为 Ground Truth。只有人工审核过的反馈才能转为 Draft Case，只有经过 Dataset 生命周期审核的样本才能进入正式回归。

### 11.4 规则重复与漂移

召回、重排、过滤和 TopK 诊断规则只能在 RAGDeck 维护。Pi 只合并与展示。问题码和诊断版本必须进入响应及测试 fixture。

### 11.5 调优建议越权

Agent 可以建议调整 candidate TopK、final TopK、reranker 或切片策略，但不能自动执行。任何策略修改仍通过 RAGDeck 的 Baseline/Candidate、Gate 和发布工作流验证。

## 12. 最终完成标准

只有同时满足以下条件，才可以称为“检索评测与链路诊断 Agent 已形成闭环”：

1. 单次回答能展示来源可靠、可复核的检索诊断；
2. 引用只能指向本次实际使用的切片；
3. 无 Ground Truth 时不伪造离线评测指标；
4. 用户负反馈可安全、幂等地进入 RAGDeck；
5. 反馈能真正生成审核中的 Eval Case，而不只是改变 Issue 状态；
6. 修复后能绑定 Retest Run 并产生验证结果；
7. 验证通过后问题可关闭，失败时可以继续 Retesting；
8. 回归样本进入版本化 Dataset，并参与后续定时评测和发布 Gate；
9. 全链路保持租户、API Key 和 KB Scope 隔离；
10. Pi 和 RAGDeck 均有不依赖真实付费模型的自动化测试，并有至少一条真实环境端到端验收记录。

一句话总结：

> Pi 把一次 RAG 调用解释给用户并收集反馈；RAGDeck 提供可信检索事实，把反馈变成可复现样本，再通过评测、Gate 和发布治理防止问题复发。
