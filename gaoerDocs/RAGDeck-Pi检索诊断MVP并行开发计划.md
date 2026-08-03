# RAGDeck × Pi 检索诊断 MVP 并行开发计划

> 生成时间：2026-07-27  
> 最近核对：2026-07-31  
> 生成者：AI（gen-plan skill）  
> 状态：待管理员评审

## 一、需求概述

Pi Agent 已完成第一阶段接入：能够调用 RAGDeck 的 `POST /v1/retrieve`，并取得检索切片。下一阶段要在不让 Agent 自动修改生产配置、不伪造离线指标的前提下，让 RAGDeck 输出可信的单次检索诊断，让 Pi Agent 输出“答案、引用、可靠性、问题依据和优化实验建议”。

本计划只交付“只读诊断 MVP”，不包含用户反馈写入、反馈转 Eval Case、自动调参、数据库迁移和自动发布。双方先冻结 `retrieval-diagnosis-v1` 契约，再使用相同 Mock fixture 并行开发，最后连接真实服务验收。

### 当前基线事实

- RAGDeck 当前基线为 `e83b533`，已经保存 `request_id`、租户、API Key、KB 范围和完整 Debug Trace。
- RAGDeck 已有 Recall@K、MRR、nDCG、Citation、延迟、空结果率等离线指标；无 Ground Truth 的单次请求不得声称计算了这些指标。
- RAGDeck 当前 Debug View 只检查登录用户，不能直接作为外部 Agent 接口。
- Pi 当前基线为 `24bace27`，未提交的 `packages/coding-agent/examples/extensions/ragdeck.ts` 已能调用 `/v1/retrieve`，但 `items` 仍是 `unknown[]`，还没有诊断读取、运行状态和引用校验。
- Pi 工作区另有 `maxSteps` 相关未提交修改，本计划不得覆盖、重写或顺带提交这些用户改动。

### 本阶段用户可见结果

用户完成一次提问后，Pi 必须返回：

1. 最终回答；
2. 仅来自本次检索切片的引用；
3. `reliable / warning / unreliable / insufficient_evidence` 可靠性等级；
4. RAGDeck 确定性诊断问题码和证据；
5. Agent 生成的通俗解释；
6. 只能进入后续评测、不能自动执行的优化实验建议；
7. RAGDeck `request_id`。

## 二、分层落点

### RAGDeck 涉及文件

- `backend/internal/contexts/retrieval/domain/diagnosis.go`：新增诊断领域类型、五种稳定问题码、优先级和纯规则诊断逻辑。
- `backend/internal/contexts/retrieval/domain/diagnosis_test.go`：使用表格测试验证诊断规则、置信度和优先级。
- `backend/internal/contexts/retrieval/domain/ports.go`：新增按租户、API Key、`request_id` 读取 Trace 的端口，以及诊断读取审计端口。
- `backend/internal/contexts/retrieval/application/diagnosis_service.go`：校验请求归属和 KB Scope，加载 Trace，调用领域诊断器并生成 compact 结果。
- `backend/internal/contexts/retrieval/application/diagnosis_service_test.go`：测试跨租户、跨 API Key、越权 KB、遗留请求和 Trace 缺失。
- `backend/internal/contexts/retrieval/infrastructure/retrieve_trace_repository.go`：通过 GORM/model 实现带作用域的 Trace 查询，禁止先无作用域读取再在内存中过滤。
- `backend/internal/contexts/retrieval/infrastructure/diagnosis_audit_adapter.go`：复用现有审计表记录诊断读取事件，不增加新表。
- `backend/internal/contexts/retrieval/interfaces/diagnosis_dto.go`：定义 HTTP 无关的请求、响应 DTO 和转换逻辑。
- `backend/api/handler/rag/diagnosis.go`：解析 Bearer API Key、`request_id` 和 `detail`，调用 Application，使用统一响应封装。
- `backend/api/handler/rag/diagnosis_test.go`：验证 HTTP 契约、认证、权限和错误码。
- `backend/api/ragrouter/register.go`：注册 `GET /v1/retrieve/:request_id/diagnosis`。
- `backend/internal/service/api_key_scope_service.go`：将外部权限白名单从仅 `retrieve` 扩展为 `retrieve` 和 `diagnosis:read`；创建 Key 时仍必须包含 `retrieve`。
- `backend/internal/service/api_key_scope_service_test.go`：验证权限去重、非法权限拒绝和兼容旧 `retrieve` Key。
- `backend/internal/auth/apikey_test.go`：验证 `diagnosis:read` 的编码、过滤和判断。
- `backend/api/handler/rag/testdata/retrieve_diagnosis_compact.json`：保存 `retrieval-diagnosis-v1` 契约 fixture，作为 RAGDeck 契约测试输入。

### Pi 涉及文件

- `packages/coding-agent/examples/extensions/ragdeck.ts`：保留为兼容入口，转发到目录化实现；不得继续在单文件堆叠所有逻辑。
- `packages/coding-agent/examples/extensions/ragdeck/index.ts`：注册 `retrieve_knowledge` 和 `submit_rag_diagnosis` 两个工具。
- `packages/coding-agent/examples/extensions/ragdeck/types.ts`：定义检索、诊断、运行状态和最终报告的严格 TypeScript 类型，禁止 `any` 和 `unknown[]` 逃逸到模型。
- `packages/coding-agent/examples/extensions/ragdeck/schemas.ts`：对 `/v1/retrieve` 和 diagnosis 响应执行运行时校验。
- `packages/coding-agent/examples/extensions/ragdeck/client.ts`：封装请求、超时、取消和 401/403/404/429/5xx 错误映射，不输出 API Key。
- `packages/coding-agent/examples/extensions/ragdeck/run-state.ts`：按 Agent Session/Turn 保存原始问题、检索查询、`request_id`、切片、诊断和最终引用，禁止使用跨会话全局可变状态。
- `packages/coding-agent/examples/extensions/ragdeck/report.ts`：校验引用、合并 RAGDeck findings 与 Agent 语义判断并计算最终可靠性。
- `.pi/extensions/ragdeck.ts`：继续只做入口转发，不存放业务逻辑。
- `packages/coding-agent/test/ragdeck-extension.test.ts`：使用 Mock HTTP 和 faux provider 覆盖工具调用、引用校验、状态隔离和结构化报告。
- `packages/coding-agent/test/fixtures/ragdeck-diagnosis-compact.json`：保存与 RAGDeck 完全一致的 `retrieval-diagnosis-v1` fixture。

### 允许依赖

- RAGDeck Domain：仅 Go 标准库和自身领域类型，用于纯规则判断。
- RAGDeck Application：`internal/contexts/retrieval/domain`、`internal/errors` 和标准库，用于业务编排。
- RAGDeck Infrastructure：`internal/model`、GORM 和现有审计适配能力，用于带作用域查询与审计持久化。
- RAGDeck Handler：`api/response`、`internal/contexts/retrieval/application`、认证中间件/服务和 Hertz 请求类型，用于 HTTP 适配。
- Pi：现有 `@earendil-works/pi-ai`、`@earendil-works/pi-coding-agent`、Node 标准 API 和仓库现有测试工具；本阶段不引入新 npm 依赖。

### 禁止依赖（引用 `.claude/rules/` 与 Pi `AGENTS.md`）

- RAGDeck Domain 禁止依赖 `internal/model`、GORM、Hertz、Application 和 API：引用 `.claude/rules/domain.md` 的“Domain 零基础设施依赖”规则。
- RAGDeck Application 禁止依赖 `api/handler`、`api/response` 和 Hertz：引用 `.claude/rules/service.md` 的“Service 不感知 HTTP”规则。
- RAGDeck Handler 禁止依赖 `internal/model`、`internal/repository` 和 `internal/milvus`：引用 `.claude/rules/handler.md`；不得延续现有 Debug View 直接查 DAO 的技术债。
- RAGDeck Infrastructure 禁止承载诊断阈值和问题优先级，核心判断必须放 Domain。
- Pi 禁止使用 `any`、动态 import、内联 import 和不可擦除 TypeScript 语法：引用 Pi `AGENTS.md`。
- Pi 测试禁止调用真实模型、真实 RAGDeck 或付费 Token；使用 Mock HTTP 和 faux provider。
- 两边都禁止记录、回显或提交 API Key、`.env` 和完整敏感 Trace。

## 三、接口契约

### 3.1 前置契约冻结

双方开始编码前必须把下面 JSON 保存成各自 fixture，字段、枚举和 `diagnostic_version` 不允许由任一侧单独修改。确需变更时，先更新本文档和两份 fixture，再继续开发。

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "request_id": "req_diag_contract_001",
    "trace_version": "trace-v2",
    "diagnostic_version": "retrieval-diagnosis-v1",
    "status": "warning",
    "confidence": 0.8,
    "findings": [
      {
        "code": "TOPK_TRUNCATION_RISK",
        "stage": "topk",
        "severity": "warning",
        "summary": "相关候选可能在 TopK 边界被截断",
        "evidence": [
          "候选数为 20，最终仅保留 5 条",
          "第 5 与第 6 名候选分差为 0.03"
        ],
        "suggestions": [
          "提高 candidate_top_k 后运行 Baseline/Candidate 评测",
          "复核 Reranker 的边界排序"
        ],
        "confidence": 0.8
      }
    ],
    "summary": {
      "original_query": "试用期员工如何审批？",
      "rewritten_query": "试用期员工审批流程",
      "candidate_top_k": 20,
      "final_top_k": 5,
      "evidence_gate_result": "pass",
      "degraded": false,
      "stage_durations_ms": {
        "rewrite": 12,
        "retrieval": 48,
        "rerank": 35
      }
    }
  }
}
```

两份 fixture 使用 UTF-8、LF、2 空格缩进并保留文件末尾换行。验收时先解析 JSON，再按字段名排序进行稳定序列化后计算 SHA-256，避免仅因操作系统换行差异误判契约不一致。

### 3.2 诊断接口

```http
GET /v1/retrieve/{request_id}/diagnosis?detail=compact
Authorization: Bearer <API_KEY>
```

### 请求参数

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `request_id` | string | 是 | `/v1/retrieve` 返回的请求 ID，去除首尾空格后长度 1-64 |
| `detail` | string | 否 | 本阶段仅允许 `compact`，缺省值为 `compact` |
| `Authorization` | string | 是 | Bearer API Key；必须同时具有 `retrieve`、`diagnosis:read` 和原请求 KB 读取范围 |

### 响应数据

| 字段 | 类型 | 说明 |
|------|------|------|
| `code` | number | 成功为 `0` |
| `message` | string | 成功为 `success` |
| `data.request_id` | string | 原检索请求 ID |
| `data.trace_version` | string | 当前固定为 `trace-v2`；遗留 Trace 缺失时仍返回服务器识别到的版本或空字符串 |
| `data.diagnostic_version` | string | 本阶段固定为 `retrieval-diagnosis-v1` |
| `data.status` | string | `healthy / warning / critical / insufficient_trace` |
| `data.confidence` | number | 0-1；由 RAGDeck 规则产生，不采用模型自报置信度 |
| `data.findings` | `RetrievalFinding[]` | 检索诊断列表；正常请求为空数组 |
| `data.summary.original_query` | string | 原始查询；compact 响应最多 500 个 Unicode 字符 |
| `data.summary.rewritten_query` | string | 改写查询；未改写为空字符串，最多 500 个 Unicode 字符 |
| `data.summary.candidate_top_k` | number | 候选数量配置 |
| `data.summary.final_top_k` | number | 最终上下文数量配置 |
| `data.summary.evidence_gate_result` | string | `pass / refused / disabled / degraded_pass / ""` |
| `data.summary.degraded` | boolean | 本次检索是否发生降级 |
| `data.summary.stage_durations_ms` | `Record<string, number>` | 阶段耗时；值必须为非负整数 |

`RetrievalFinding` 字段：

| 字段 | 类型 | 说明 |
|------|------|------|
| `code` | string | `TRACE_INCOMPLETE / PIPELINE_DEGRADED / RERANK_DEMOTION / TOPK_TRUNCATION_RISK / EVIDENCE_INSUFFICIENT` |
| `stage` | string | `trace / pipeline / rerank / topk / evidence_gate` |
| `severity` | string | `info / warning / critical` |
| `summary` | string | 中文简要结论，不包含完整候选正文 |
| `evidence` | string[] | 最多 5 条可核对事实，每条最多 300 个 Unicode 字符 |
| `suggestions` | string[] | 最多 3 条允许的实验建议，不包含自动执行命令 |
| `confidence` | number | 0-1 的规则置信度 |

### 3.3 第一版确定性规则

| 问题码 | 触发条件 | 严重级别 | 置信度 |
|------|------|------|------|
| `TRACE_INCOMPLETE` | Trace 不存在、`debug_available=false` 或 `contract_gaps` 非空 | warning | 1.00 |
| `PIPELINE_DEGRADED` | `degradation.enabled=true`、任一路由有 error，或 Reranker fallback | critical | 1.00 |
| `RERANK_DEMOTION` | 同一 `chunk_id` 在 Rerank 前排名不大于 `final_top_k`，Rerank 后排名大于 `final_top_k` 或消失 | warning | 0.85 |
| `TOPK_TRUNCATION_RISK` | 候选数大于 `final_top_k`，且边界候选分差不大于 `0.05` 或存在非空截断原因 | warning | 0.80 |
| `EVIDENCE_INSUFFICIENT` | Evidence Gate 为 `refused`，或结果为空且存在拒答原因 | critical | 1.00 |

状态优先级固定为：`critical > warning > insufficient_trace > healthy`。如果唯一 finding 是 `TRACE_INCOMPLETE`，状态为 `insufficient_trace`；只要同时存在其他 warning/critical，按更高等级输出。无 finding 且 Trace 完整时为 `healthy`，总体置信度为 `0.80`；有 finding 时总体置信度取最高严重级别 findings 中的最高置信度。

### 3.4 Pi 最终报告契约

| 字段 | 类型 | 说明 |
|------|------|------|
| `requestId` | string | 本轮 RAGDeck 请求 ID |
| `answer` | string | 基于本轮切片生成的回答 |
| `citations` | `Citation[]` | 只能引用本轮 `items` 中存在的切片 |
| `reliability` | string | `reliable / warning / unreliable / insufficient_evidence` |
| `retrievalFindings` | `RetrievalFinding[]` | 原样保留 RAGDeck 问题码与事实，不允许模型覆盖 |
| `generationFindings` | `GenerationFinding[]` | Agent 对答案完整性、忠实性的语义判断，必须明确标注为模型判断 |
| `suggestions` | string[] | 合并后的优化实验建议，最多 5 条 |
| `confidence` | number | 按固定合并规则生成，不直接采用模型自报值 |

`Citation` 字段固定为 `chunkId: string`、`documentId: number`、`fileName: string`。如果任一 `chunkId` 不在本轮检索 items 中，`submit_rag_diagnosis` 必须拒绝该报告或将可靠性降为 `unreliable`，不得静默保留非法引用。

可靠性优先级固定为：RAGDeck 证据不足 → `insufficient_evidence`；非法引用或 critical 检索异常 → `unreliable`；warning/Trace 不完整/回答不完整 → `warning`；其余为 `reliable`。Agent 不得把 RAGDeck 已输出的等级向上提升。

### 错误码

| HTTP/错误码 | 含义 | 触发条件 |
|--------|------|---------|
| `400 INVALID_REQUEST` | 请求参数错误 | `request_id` 为空/超长，或 `detail` 不是 `compact` |
| `401 INVALID_API_KEY` | API Key 无效 | 格式错误、Key 不存在 |
| `401 API_KEY_REVOKED` | API Key 已撤销 | Key 状态为 revoked |
| `401 API_KEY_EXPIRED` | API Key 已过期 | 当前时间超过过期时间 |
| `401 API_KEY_INACTIVE` | API Key 不可用 | Key inactive 或鉴权依赖不可用 |
| `403 PERMISSION_DENIED` | 无诊断权限 | 缺少 `diagnosis:read`，跨 API Key，或请求 KB 超出 Key Scope |
| `404 RETRIEVE_TRACE_NOT_FOUND` | 请求不存在 | 作用域内找不到 `request_id`；跨租户也统一返回 404，避免泄露存在性 |
| `409 TRACE_NOT_READY` | Trace 尚未可读 | 检索日志已存在但 Trace 尚未完成持久化 |
| `429 QUOTA_EXCEEDED` | 超出调用配额 | 诊断读取触发租户/API Key 配额限制 |
| `500 DIAGNOSIS_FAILED` | 诊断失败 | Trace 解码、规则执行或响应组装失败 |
| `503 SERVICE_UNAVAILABLE` | 服务不可用 | 数据访问或鉴权依赖不可用 |

## 四、测试要求

### 正常用例

- [ ] RAGDeck 对完整 Trace 返回 `healthy`、空 findings 和 `confidence=0.80`。
- [ ] RAGDeck 对 Rerank 前后排名变化返回 `RERANK_DEMOTION`，证据包含前后排名和 `chunk_id`，不包含正文。
- [ ] RAGDeck 对候选边界分差不大于 0.05 的截断返回 `TOPK_TRUNCATION_RISK`。
- [ ] RAGDeck 对 Evidence Gate 拒答返回 `EVIDENCE_INSUFFICIENT`。
- [ ] Pi 完成 `retrieve_knowledge -> diagnosis -> submit_rag_diagnosis`，最终报告包含 answer、citations、reliability、findings、suggestions 和 requestId。
- [ ] Pi 在 diagnosis 为 healthy 时生成 `reliable`，且所有引用均来自本轮 items。
- [ ] 两边 fixture 的 JSON 内容和 `diagnostic_version` 完全一致。

### 边界用例

- [ ] Trace 缺失或存在 contract gaps 时返回 `TRACE_INCOMPLETE`，唯一 finding 时状态为 `insufficient_trace`。
- [ ] diagnosis 接口失败但 retrieve 成功时，Pi 仍允许基于切片回答，但必须降级为 `warning` 并标记 Trace 不完整。
- [ ] 同时存在降级和 TopK 风险时，RAGDeck 状态为 `critical`，两个 findings 都保留。
- [ ] `candidate_top_k=final_top_k` 时不产生 TopK 截断风险。
- [ ] Rerank 数组为空时不猜测 `RERANK_DEMOTION`，只根据可用事实输出其他 finding。
- [ ] 两个并发 Agent Session/Turn 的 requestId、切片和引用不串联。
- [ ] 查询和证据摘要超过长度限制时安全截断，不破坏 UTF-8 字符。

### 异常用例

- [ ] 无 `diagnosis:read` 的旧 API Key 调用诊断接口返回 403，但继续可以调用 `/v1/retrieve`。
- [ ] 跨租户、跨 API Key 和越权 KB 访问统一不泄露 Trace 内容。
- [ ] Trace 尚未持久化完成返回 409，Pi 按有限重试策略处理；最多重试 2 次，间隔 100ms 和 300ms。
- [ ] Trace JSON 无法解码返回 500，服务端记录错误但不返回原始 Trace。
- [ ] RAGDeck 审计写入失败时必须检查并记录 error；诊断结果是否返回由实现采用“读取成功、审计失败则 500”的安全策略，不得忽略 error。
- [ ] Pi 收到不合法 items、finding 枚举、负数耗时或越界 confidence 时拒绝解析。
- [ ] Pi 模型引用不存在的 `chunk_id` 时，报告被拒绝或降为 `unreliable`。
- [ ] Pi 的 401、403、404、409、429、5xx 和超时错误均返回可理解且不含 API Key 的消息。

## 五、验收清单

- [ ] RAGDeck 在 `backend/` 执行 `go test ./internal/contexts/retrieval/... ./internal/auth/... ./internal/service/... ./api/handler/rag/... ./api/ragrouter/... -count=1` 通过。
- [ ] RAGDeck 在 `backend/` 执行 `go vet ./internal/contexts/retrieval/... ./internal/auth/... ./internal/service/... ./api/handler/rag/...` 通过。
- [ ] RAGDeck 执行 `/layer-check`，无 BLOCK；无法覆盖的新路径必须明确标为 `needs-review`。
- [ ] Pi 在 `packages/coding-agent/` 执行 `node ../../node_modules/vitest/dist/cli.js --run test/ragdeck-extension.test.ts` 通过。
- [ ] Pi 在仓库根目录执行 `npm run check`，无 error、warning 和 info。
- [ ] 两边代码均编译/类型检查通过，所有新增代码配套测试，中文项目注释使用中文。
- [ ] RAGDeck Handler 不直接访问 DB/model，Domain 零基础设施依赖，Application 不依赖 HTTP。
- [ ] Pi 没有新增 `any`、动态 import、真实模型调用和密钥日志。
- [ ] 两份 fixture 结构一致，`diagnostic_version=retrieval-diagnosis-v1`。
- [ ] 真实环境完成 5 个联合验收场景，并保存 request_id、接口响应和 Pi 最终报告；报告中不得保存 API Key。
- [ ] 未修改数据库 migration、未新增依赖、未提交 `.env`，未覆盖两个仓库原有未提交改动。

### 风险点

- RAGDeck 当前 Debug View 存在 Handler 直接读 DAO 的存量技术债，新公共接口若复制该模式会造成越权风险。
- 单请求没有 Ground Truth，`RERANK_DEMOTION` 和 `TOPK_TRUNCATION_RISK` 只能描述风险，不能宣称真实 Recall 下降。
- 两边独立修改契约可能导致字段漂移，因此 fixture 和版本号是并行开发 Gate。
- Pi 当前工作区有多项未提交修改，AI 必须只编辑本计划列出的 RAGDeck 扩展和测试文件。
- 诊断接口新增 `diagnosis:read` 后，现有只有 `retrieve` 权限的 Key 不会自动获得诊断权限，需要管理员更新或重新创建 Pi 使用的 Key。

### 回滚方式

- RAGDeck 回滚新路由、诊断 Application/Domain/Infrastructure 和 `diagnosis:read` 白名单变更；`POST /v1/retrieve` 保持原契约，不受影响。
- Pi 回滚 diagnosis 调用、运行状态和最终报告工具后，恢复为仅调用 `retrieve_knowledge`；基础检索仍可使用。
- 联调期间若 diagnosis 不可用，Pi 必须走“检索成功、诊断不足”的降级路径，不影响已有问答能力。
- 本阶段无 DB migration，不需要数据回滚。

### 涉及基础设施变更

- [ ] 涉及 DB 表结构变更（migration）
- [ ] 涉及环境变量变更（.env）
- [ ] 涉及配置项变更
- [x] 均不涉及

## 六、双方并行执行方式

### 开始并行前：只做一次契约冻结

1. 管理员评审本文档。
2. 确认接口路径、字段、问题码、可靠性优先级和错误码。
3. 把第 3 节成功响应保存到两个项目的 fixture。
4. 对 fixture 计算 SHA-256；两个项目记录的摘要必须一致。
5. 契约冻结后，分别创建两个独立 Codex 任务。一个任务工作目录为 `D:\Bear\RAGDeck`，另一个为 `D:\Bear\pi`。

### 可以同时进行的工作

| RAGDeck AI | Pi AI |
|---|---|
| 实现诊断领域规则 | 按冻结 fixture 实现严格类型和运行时校验 |
| 实现带租户/API Key/KB Scope 的 Trace 查询 | 实现 diagnosis 客户端和 409 有限重试 |
| 实现 API Key 诊断接口 | 实现每轮运行状态和引用校验 |
| 编写 Go 单元/契约/权限测试 | 编写 Mock HTTP 和 faux provider 测试 |
| 输出真实接口响应 fixture | 输出 Pi 最终报告 fixture |

### 不允许并行自行决定的事项

- 任一侧不得单独改字段名、枚举、错误码或版本号。
- Pi 不等待真实接口开发完成，先依赖 fixture；RAGDeck 不等待 Pi，先完成契约测试。
- 任一侧发现契约无法实现时停止对应部分，只报告冲突，不自行做兼容字段。
- 两边 AI 都不得 commit、push 或创建 MR，除非管理员另外明确授权。

## 七、交给两个 AI 的提示词

### 7.1 RAGDeck 侧 AI 提示词

```text
你正在 D:\Bear\RAGDeck 工作。请实现“RAGDeck × Pi 检索诊断 MVP”的 RAGDeck 侧。

开始前必须完整阅读：
1. D:\Bear\RAGDeck\AGENTS.md
2. D:\Bear\RAGDeck\.claude\rules\ 下所有与修改文件匹配的规则
3. D:\Bear\RAGDeck\gaoerDocs\RAGDeck-Pi检索诊断MVP并行开发计划.md
4. D:\Bear\RAGDeck\gaoerDocs\RAGDeck-Pi检索评测诊断Agent跨项目实施方案.md

当前事实：Pi 已经能调用 POST /v1/retrieve 并取得切片。本任务只实现只读 diagnosis MVP，不做反馈、数据库 migration、自动调参、自动发布，也不修改 Pi 项目。

严格按计划中的 retrieval-diagnosis-v1 契约实现：
- 领域层实现 5 个确定性问题码和表格测试；
- Application 负责归属、KB Scope、诊断编排和 compact 输出；
- Infrastructure 必须使用 tenant_id + api_key_id + request_id 的带作用域查询；
- Handler 只处理 HTTP，不得直接依赖 model/repository/DB；
- 新增 diagnosis:read 权限，但旧 retrieve Key 仍能继续检索；
- 记录诊断读取审计，error 不得忽略；
- 默认不返回完整候选正文、metadata、过滤表达式或 API Key；
- 不新增第三方依赖，不修改 migration/.env，不删除已有测试。

先检查工作区并保留所有既有用户改动。实现后运行计划中的 Go 测试、go vet 和 /layer-check。不要 commit 或 push。

停止条件：如果实际仓库结构与计划冲突、必须修改 migration/新增依赖、或本任务文件与既有用户改动发生无法安全合并的重叠，立即停止对应实现并报告，不得自行扩大范围。任何必跑测试未执行或失败时，不得声称任务完成。

最终回复必须给出：
1. 修改文件；
2. 契约实现情况；
3. 测试命令和结果；
4. layer-check 结果；
5. 未完成事项或真实环境阻塞；
6. 一份去除密钥和敏感正文的成功响应样例。
```

### 7.2 Pi 侧 AI 提示词

```text
你正在 D:\Bear\pi 工作。请实现“RAGDeck × Pi 检索诊断 MVP”的 Pi 侧。

开始前必须完整阅读：
1. D:\Bear\pi\AGENTS.md
2. D:\Bear\RAGDeck\gaoerDocs\RAGDeck-Pi检索诊断MVP并行开发计划.md
3. 现有 packages/coding-agent/examples/extensions/ragdeck.ts
4. 与扩展工具、Session/Turn 状态、faux provider 测试相关的现有代码和测试范例

当前事实：retrieve_knowledge 已经能调用 POST /v1/retrieve，但 items 仍是 unknown[]。RAGDeck 侧会并行实现 retrieval-diagnosis-v1；你必须只按计划中的冻结 fixture 开发，不等待真实接口，也不得自行改契约。

任务：
- 将 RAGDeck 扩展拆成 index/types/schemas/client/run-state/report；原 ragdeck.ts 保留兼容入口；
- 对 retrieve 和 diagnosis 响应执行严格运行时校验，禁止 any 和 unknown[] 进入模型；
- retrieve_knowledge 取得 request_id 后调用 diagnosis；409 最多重试 2 次，间隔 100ms、300ms；
- diagnosis 失败但 retrieve 成功时允许回答，可靠性降为 warning，并标记 TRACE_INCOMPLETE；
- 新增 submit_rag_diagnosis，校验引用必须来自本轮 items，并输出结构化最终报告；
- 每个 Session/Turn 状态隔离，不能使用跨会话全局可变状态；
- 保留取消、超时和 401/403/404/409/429/5xx 映射，任何日志不得输出 API Key；
- 使用 Mock HTTP 和 faux provider 测试，不调用真实 RAGDeck、真实模型或付费 Token；
- 不引入新依赖，不修改与本任务无关的 maxSteps 等既有用户改动。

先检查 git status，明确哪些改动不是本任务所有。修改测试文件后运行指定 Vitest，再运行 npm run check，修复全部 error/warning/info。不要运行全量 npm test，不要 commit 或 push。

停止条件：如果冻结 fixture 与 RAGDeck 真实契约冲突、需要修改本任务以外的 maxSteps 等用户改动、必须新增依赖、或 Session/Turn 生命周期无法从现有扩展 API 安全取得，立即停止对应实现并报告。任何必跑测试未执行或失败时，不得声称任务完成。

最终回复必须给出：
1. 修改文件；
2. 两个工具的数据流；
3. 测试命令和结果；
4. npm run check 结果；
5. 未完成事项或契约冲突；
6. 一份最终 RagDiagnosticReport 样例。
```

### 7.3 联合验收 AI 提示词

```text
你负责联合验收两个项目的“RAGDeck × Pi 检索诊断 MVP”，不是继续扩展功能。

项目位置：
- RAGDeck：D:\Bear\RAGDeck
- Pi：D:\Bear\pi

开始前完整阅读两个项目各自的 AGENTS.md、D:\Bear\RAGDeck\gaoerDocs\RAGDeck-Pi检索诊断MVP并行开发计划.md，以及两边 AI 的最终实现报告。先做只读审查；发现失败时明确归属 RAGDeck、Pi 或契约，不要静默增加兼容逻辑。

按顺序验收：
1. 检查两个工作区，区分本次改动与原有用户改动；
2. 对比两份 retrieval-diagnosis-v1 fixture，计算 SHA-256，内容必须一致；
3. 审查 RAGDeck 分层：Handler 不碰 DB/model，Domain 零基础设施依赖，作用域查询包含 tenant_id + api_key_id + request_id；
4. 审查 Pi：无 any/unknown[] 逃逸，无跨 Session/Turn 全局状态，引用只能来自本轮 items；
5. 运行计划第 5 节列出的 RAGDeck Go test、go vet、layer-check、Pi 指定 Vitest 和 npm run check；
6. 使用 Pi schema 解析 RAGDeck 真实 diagnosis 响应；
7. 在环境可用时执行第 8.3 节七个端到端场景；环境不可用时必须标明“未验收”，不能用 Mock 结果冒充真实联调；
8. 检查日志和响应不包含 API Key、完整候选正文、metadata 或过滤表达式；
9. 不 commit、不 push、不修改 migration/.env，不修改与验收无关的代码。

最终输出一张验收表，每项标记 PASS / FAIL / NOT_RUN，并附命令或 request_id 证据。最后只允许给出三种结论：
- 通过：全部强制 Gate PASS；
- 有条件通过：自动测试 PASS，但真实环境项目为 NOT_RUN；
- 不通过：任一契约、安全、分层、引用或测试强制 Gate FAIL。

若发现问题，列出最小修复建议和负责项目，不要在验收任务中自行扩大范围实施修复。
```

## 八、联合验收方法

### 8.1 自动验收

先分别确认第 5 节所有测试通过，再进行真实联调。任何一边单元测试失败，都不能进入真实联调。

### 8.2 契约验收

1. 对两份 fixture 计算 SHA-256，必须一致。
2. 使用 Pi schema 解析 RAGDeck 真实成功响应，必须无需兼容分支。
3. 检查响应只包含 compact 字段，不包含完整候选正文、metadata、API Key 或过滤表达式。
4. 修改 `diagnostic_version` 或 finding 枚举构造错误样例，Pi 必须拒绝解析。

### 8.3 真实端到端验收场景

| 场景 | 构造方式 | 必须看到的结果 |
|---|---|---|
| 正常检索 | 选择人工确认可直接命中的问题 | Pi 返回回答和合法引用；RAGDeck healthy；最终可靠性 reliable |
| TopK 风险 | 让相关候选靠近 final_top_k 边界，或使用固定 Trace fixture | 返回 TOPK_TRUNCATION_RISK；建议是“调整后重新评测”，不自动改配置 |
| Rerank 降级 | 使用测试开关/fixture 触发 Reranker fallback | 返回 PIPELINE_DEGRADED；最终可靠性不能是 reliable |
| 证据不足 | 询问知识库中不存在的事实 | 返回 EVIDENCE_INSUFFICIENT；Agent 不编造确定答案 |
| Trace 不完整 | 使用遗留请求或 fixture 缺失字段 | 返回 TRACE_INCOMPLETE；显示 insufficient_trace/warning，不显示“未发现问题” |
| 非法引用 | 让测试模型输出不存在的 chunk_id | submit_rag_diagnosis 拒绝或降为 unreliable |
| 越权访问 | 使用其他租户/API Key/request_id | 返回 403 或作用域内 404，响应不泄露请求是否存在 |

### 8.4 人工验收记录

每个场景保存以下内容，禁止保存密钥：

- 用户问题；
- `/v1/retrieve` 的 `request_id` 和切片 ID；
- diagnosis compact 响应；
- Pi 最终结构化报告；
- 实际问题码与预期问题码；
- 是否通过；
- 失败原因和负责项目。

### 8.5 最终 Gate

只有同时满足以下条件，本阶段才算完成：

- [ ] 两个项目各自测试全部通过。
- [ ] 契约 fixture 一致，Pi 能直接解析真实 RAGDeck 响应。
- [ ] 七个联合场景全部有验收记录。
- [ ] RAGDeck 的检索事实不由模型重新计算或覆盖。
- [ ] Agent 只给优化实验建议，没有自动修改配置。
- [ ] 无跨租户、跨 API Key、越权 KB 和敏感 Trace 泄露。
- [ ] 基础 `/v1/retrieve` 兼容，diagnosis 故障时已有问答仍可降级运行。

> 请交管理员评审，通过后才执行。评审时优先确认第 3 节契约、`diagnosis:read` 权限和第 8 节验收场景；三项冻结后即可让两个 AI 分头并行开发。
