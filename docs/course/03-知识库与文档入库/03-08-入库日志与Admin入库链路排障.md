# 03-08 入库日志与 Admin 入库链路排障

这一节讲如何把入库链路变成可运营、可排障的后台能力。前面七节讲的是“系统如何做”，这一节讲的是“系统出问题时人如何看懂”。

入库日志不是普通 log 文件，而是围绕 `KBIngestJob`、`KBJobOperationLog`、Admin 页面筛选条件和暂停/恢复开关组成的一条排障链路。它让运营、研发、QA、SRE 能在同一个任务 ID 上对齐事实。

## 1. 学完这一节你应该能看懂什么

| 能力 | 对应项目文件 |
|---|---|
| 看懂 Admin 入库日志页面的筛选、列表和详情抽屉 | `admin/src/components/admin/ingest-logs-page.tsx` |
| 看懂入库日志路由页面如何挂到 Admin | `admin/src/app/(admin)/trace-logs/ingest/page.tsx` |
| 看懂后端如何按租户、用户、状态、错误码筛选入库日志 | `backend/api/handler/kb/handler.go` 中的 `ListIngestLogs` |
| 看懂入库详情如何把任务和操作日志一起返回 | `backend/api/handler/kb/handler.go` 中的 `GetIngestLogDetail` |
| 看懂暂停、恢复、状态统计接口 | `backend/api/handler/kb/handler.go` 中的 `PauseIngest`、`ResumeIngest`、`GetIngestStatus` |
| 能用后台排查一次文档不可检索问题 | `docs/admin页面功能详解/04-链路日志使用说明.md` |

## 2. 先用业务场景讲清楚它为什么存在

运营反馈：“我昨天上传的文档现在还不能检索。”

如果系统只有后台进程日志，研发需要先猜：文件有没有上传成功、队列有没有消费、解析有没有失败、向量有没有写进 Milvus。企业级后台应该让不同角色看到不同层次的信息：

| 角色 | 关心的问题 | 入库日志提供什么 |
|---|---|---|
| 运营 | 这份文档成功了吗，失败原因能不能看懂 | `status`、`last_error_code`、可读错误提示 |
| 研发 | 失败在哪个阶段，是解析、向量化还是 Milvus | `last_error_detail`、任务详情、操作日志 |
| QA | 失败重试、取消、筛选是否符合预期 | `retry_count`、`next_retry_at`、状态变化 |
| SRE | 是否大量任务卡在 pending/retrying | `GetIngestStatus` 里的积压统计 |
| 管理员 | 是否需要暂停入库、恢复入库、人工重试 | `PauseIngest`、`ResumeIngest`、操作审计 |

所以入库日志页面的价值不是“把数据库表展示出来”，而是把文档入库链路中最容易断的地方变成可筛选、可解释、可审计的运营视图。

## 3. 先补齐必须懂的基础概念

### 3.1 入库日志

这里的入库日志主要来自 `KBIngestJob` 表。它记录每次入库任务的状态、错误码、错误详情、重试次数、开始结束时间和人工操作。

一个任务 ID 就是一条排障主线：从上传时创建 `pending` 任务，到 Consumer 抢占为 `processing`，再到 `completed`、`retrying`、`dead` 或 `canceled`。

### 3.2 操作日志

操作日志记录人工干预，比如重试、取消、状态流转。它对应 `KBJobOperationLog`，详情页会一起展示。

如果没有操作日志，任务状态突然从 `failed` 变成 `retrying` 时，运营只能看到结果，看不到是谁、因为什么、在什么时候做了动作。

### 3.3 错误码

错误码是排障分类。Consumer 内部会把错误归为：

| 错误类型 | 常见含义 | 第一检查位置 |
|---|---|---|
| `invalid_payload` | 消息字段缺失或格式错误 | 队列 payload、上传接口 |
| `parse_error` | 文件读取、解析、清洗、切块失败 | parser-provider、normalized sidecar、chunking |
| `embedding_error` | 向量化失败 | embedding provider、模型配置、维度 |
| `milvus_write_error` | 写 Milvus 或 Indexer 失败 | Collection、维度、Milvus 连接 |
| `unknown_error` | 未明确分类的异常 | `last_error_detail` 和 Consumer 日志 |

前端筛选用的是 `error_code`，后端把它映射到 `last_error_code` 查询条件。这里的边界要分清：`error_code` 是 API 参数名，`last_error_code` 是数据库字段名。

### 3.4 暂停和恢复

暂停入库不是取消任务，也不是删除队列消息，而是让 Consumer 在收到消息时停止继续处理。它适合解析服务异常、Milvus 故障、成本异常时临时止血。

恢复入库后，仍要关注 `pending`、`retrying` 的积压是否重新流转。只看到 `paused=false` 不代表所有历史任务都已经恢复成功。

## 4. 本项目真实功能链路总览

### 4.0 DDD 重构后的排障地图

重构后排障不能只盯 Handler 或 Consumer。一次上传跨越 KB 命令边界、队列生命周期、Document 应用服务和底层解析/Milvus；不过当前 HTTP 上传入口仍是 `handler.UploadDocument`，不要误写成已经完全走 `DocumentCommandService.Upload`。

| 症状阶段 | 首查代码 |
|---|---|
| HTTP 未受理、校验或落盘失败 | `backend/api/handler/kb/handler.go` 的 `UploadDocument` |
| doc/job 创建或发布失败 | `handler.go`、`backend/internal/ragqueue/queue.go`；同时对照 `contexts/kb/application/document_command_service.go` 的目标补偿契约 |
| 消息未消费、重复消费、重试异常 | `backend/internal/ragqueue/consumer.go`、`redis_stream.go` |
| 解析、切块、写 Milvus 失败 | `backend/internal/contexts/document/application/ingest_service.go` 与 `infrastructure/*_adapter.go` |
| 实际解析或索引底座错误 | `backend/internal/documentparser/*`、`backend/internal/milvus/*` |
| 管理端任务状态 | `backend/internal/contexts/kb/application/job_service.go` 与现有 `model` DAO |

```mermaid
flowchart LR
  A[UploadDocument 日志] --> B[doc/job 与 publish]
  B --> C[ragqueue claim/retry 日志]
  C --> D[IngestDocumentService 错误类型]
  D --> E[documentparser 或 Milvus 根因]
  E --> F[Consumer 更新最终状态与指标]
```

推荐给 AI 的排障提示词：先沿 `job_id/document_id/kb_id` 搜索日志，再核对 `HandleKnowledgeIngest` 是否调用 `ingestKnowledgeDocumentViaService`，按 `parse_error`、`embedding_error`、`milvus_write_error` 分流到 Document 适配器和真实基础设施；同时检查 Consumer 的 claim、重试和终态保护，不要把应用层 `Ingest` 当作任务状态机。

### 4.1 Admin 入库日志架构图

```mermaid
flowchart TD
  A[Admin 路由 trace-logs/ingest] --> B[IngestLogsPage]
  B --> C[筛选表单]
  C --> D[LIST_INGEST_LOGS]
  D --> E[ListIngestLogs]
  E --> F[applyActorIsolationScope]
  F --> G[kb_ingest_job]
  B --> H[点击任务行]
  H --> I[GET_INGEST_LOG_DETAIL]
  I --> J[GetIngestLogDetail]
  J --> K[KBJobOperationLog]
```

这条链路的入口是 Admin 页面。输入是筛选条件，输出是任务列表或任务详情；下游依赖是运营排障动作和暂停/恢复决策。最重要的契约是：日志也必须做租户和用户隔离，不能因为是“后台日志”就绕过权限。

### 4.2 文档不可检索排障流程图

```mermaid
flowchart TD
  A[发现文档不可检索] --> B[按知识库和时间筛选入库日志]
  B --> C{任务状态}
  C -->|pending| D[检查队列和 Consumer 是否消费]
  C -->|processing| E[检查是否长时间卡住]
  C -->|failed| F[查看 last_error_code/detail]
  C -->|retrying| G[查看 next_retry_at 和 retry_count]
  C -->|dead| H[修复根因后人工重试]
  C -->|completed| I[转查 Collection 和检索链路]
  F --> J{错误分类}
  J -->|parse_error| K[查解析/清洗/切块]
  J -->|embedding_error| L[查向量化服务]
  J -->|milvus_write_error| M[查 Collection/维度/Milvus]
```

这条链路从“用户说查不到”开始，不从代码开始。输入是业务现象，输出是一个明确阶段：队列未消费、解析失败、向量化失败、写入失败，或者入库成功但检索配置不一致。

### 4.3 暂停/恢复与积压统计图

```mermaid
flowchart TD
  A[管理员点击暂停] --> B[PauseIngest]
  B --> C[ragqueue.PauseKnowledgeIngest]
  C --> D[Consumer 收到消息后跳过处理]
  D --> E[pending/retrying 可能继续积压]
  F[管理员点击恢复] --> G[ResumeIngest]
  G --> H[ragqueue.ResumeKnowledgeIngest]
  H --> I[Consumer 继续处理新消息]
  I --> J[GetIngestStatus 查看积压变化]
```

暂停/恢复链路的输入是管理员操作，输出是队列消费开关状态。下游依赖 `GetIngestStatus` 判断是否恢复健康；如果误把暂停实现成删除任务，会直接破坏后续重试和审计。

## 5. 本项目核心代码精读

### 5.1 前端筛选条件

文件：`admin/src/components/admin/ingest-logs-page.tsx`

页面维护的筛选字段是：

```tsx
// 这段位于 Admin 排障入口，负责把人的筛选动作变成后端查询参数。
// 下游 `ListIngestLogs` 依赖这些字段映射到数据库条件；字段名改错会让页面看似筛选了，实际查不到目标任务。
type IngestLogFilters = {
  // kb_id 是业务范围过滤，避免运营在全量任务里猜文档属于哪个知识库。
  kb_id?: number;
  // status 是排障第一分叉；pending/processing/failed/retrying/dead 对应不同处理路径。
  status?: KBIngestJob['status'];
  // error_code 是 API 层参数，下游会映射到数据库的 last_error_code。
  // 如果把它和 last_error_detail 混用，错误阶段筛选会失效。
  error_code?: string;
  // 时间范围用于缩小排障窗口；如果缺少它，大租户环境下列表会被历史任务淹没。
  start_time?: string;
  end_time?: string;
};
```

这说明后台排障至少支持四个维度：知识库、状态、错误类型、时间范围。它不是普通列表页，而是排障入口。

### 5.2 列表查询

文件：`backend/api/handler/kb/handler.go`

```go
// 这段位于 Admin 入库日志读取链路，先把查询限定在当前 actor 可见范围内。
// 下游返回的是排障证据；如果这里漏掉租户/用户隔离，日志会泄露其他知识库的文件名、错误详情和处理状态。
query := applyActorIsolationScope(
	repository.GetDB().Model(&model.KBIngestJob{}),
	tenantID,
	userID,
	"tenant_id",
	"user_id",
)

// kbID 是业务范围过滤，运营通常先按知识库缩小到一个问题现场。
// 如果只靠文档名排查，同名文件或多租户场景很容易定位错任务。
if kbID != nil {
	query = query.Where("kb_id = ?", *kbID)
}

// status 是排障分支入口；pending 查队列，failed 查错误码，completed 转查检索链路。
// 如果状态枚举不受控，页面会出现无法解释的任务状态。
if status != nil {
	query = query.Where("status = ?", *status)
}

// errorCode 来自前端筛选参数，数据库字段是 last_error_code。
// 下游排障依赖这个分类快速定位解析、向量化或 Milvus 阶段；改成模糊匹配会让错误统计不稳定。
if errorCode != nil && strings.TrimSpace(*errorCode) != "" {
	query = query.Where("last_error_code = ?", strings.TrimSpace(*errorCode))
}
```

这段代码同时做了两件事：一是按筛选条件查日志，二是按租户和用户做隔离。日志本身也不能越权查看。

### 5.3 详情查询

文件：`backend/api/handler/kb/handler.go`

```go
// 详情查询是排障链路的证据汇总点，必须先确认当前 actor 能看这个 job。
// 如果绕过 mustJobExistForActor，知道 job_id 的用户就可能读取别人的入库失败细节。
job, err := mustJobExistForActor(c, jobID)

// 操作日志解释“状态为什么变了”，例如人工取消、重试、恢复。
// 下游复盘和审计依赖它；如果只返回 job，研发看不到人为干预的上下文。
operationLogs, err := model.KBJobOperationLogDao.ListByJobID(jobID)

// 响应把任务事实和人工操作放在一起，前端详情抽屉才能从现象走到原因。
// 如果字段结构随意改，Admin 页面和排障文档都会失去稳定映射。
response.Success(ctx, c, ingestLogDetailResponse{
	Job:           job,
	OperationLogs: operationLogs,
})
```

详情页不是只返回任务本身，还返回操作日志。这样能解释“为什么这个任务被取消了”“是谁触发了重试”。

### 5.4 暂停和恢复

文件：`backend/api/handler/kb/handler.go`

```go
func PauseIngest(ctx context.Context, c *app.RequestContext) {
	// 暂停位于队列消费控制链路，不修改已有 KBIngestJob。
	// 下游 Consumer 读取这个开关后跳过处理；如果这里误删任务，会破坏重试和审计。
	ragqueue.PauseKnowledgeIngest()
	response.Success(ctx, c, map[string]interface{}{"paused": true})
}

func ResumeIngest(ctx context.Context, c *app.RequestContext) {
	// 恢复只打开消费开关，不保证积压任务立刻全部完成。
	// 下游仍要通过 GetIngestStatus 观察 pending/retrying 是否下降。
	ragqueue.ResumeKnowledgeIngest()
	response.Success(ctx, c, map[string]interface{}{"paused": false})
}
```

暂停不是删除任务，而是让 Consumer 收到消息时跳过处理。它适合在解析服务异常、Milvus 故障、成本异常时临时止血。

### 5.5 状态统计

文件：`backend/api/handler/kb/handler.go`

```go
// 状态统计是 SRE 和管理员判断“入库是否恢复健康”的入口。
// 它读取队列开关和任务分布；如果只返回 paused，无法知道积压是否还在扩大。
paused := ragqueue.IsKnowledgeIngestPaused()

// activeJobs 关注 pending/processing/retrying，代表系统还要继续处理的任务。
// 下游告警可以用它判断 Consumer 是否卡住。
activeJobs, err := countIngestJobsByActor(c, []model.KBIngestJobStatus{
	model.KBIngestJobStatusPending,
	model.KBIngestJobStatusProcessing,
	model.KBIngestJobStatusRetrying,
})

// failedJobs 关注 failed/dead，代表需要研发或人工介入的失败任务。
// 如果把 failed 和 active 混在一起，运营会分不清“会自动恢复”和“需要处理”。
failedJobs, err := countIngestJobsByActor(c, []model.KBIngestJobStatus{
	model.KBIngestJobStatusFailed,
	model.KBIngestJobStatusDead,
})
```

健康状态不是一个布尔值。`paused=false` 只表示开关打开，`activeJobs` 和 `failedJobs` 才能帮助判断系统是否真的恢复。

## 6. 专业字段和设计细节拆解

| 字段 | 人话解释 | 谁写入 | 谁读取 | 改错后果 |
|---|---|---|---|---|
| `id` | 入库任务 ID，排障主线索 | 上传接口创建任务 | Admin 详情、操作日志、重试接口 | 找不到任务详情，人工操作无法审计 |
| `kb_id` | 所属知识库 | 上传接口 | 日志筛选、权限判断、统计 | 跨知识库排障混淆 |
| `document_id` | 对应文档 | 上传接口 | 文档列表、详情回跳、状态同步 | 用户看到文档状态和任务状态对不上 |
| `status` | 当前处理阶段 | Consumer、人工操作接口 | Admin 列表、状态统计、重试逻辑 | 任务可能重复消费或永远不重试 |
| `retry_count` | 已重试次数 | 失败处理逻辑 | Admin 页面、死信判断 | 无法判断是否接近 `dead` |
| `last_error_code` | 最近错误分类 | Consumer 失败分类 | Admin 错误码筛选、统计 | 无法快速定位解析/向量/Milvus 阶段 |
| `last_error_detail` | 具体错误详情 | Consumer 失败处理 | 研发排障、详情抽屉 | 只剩“失败”，无法修复根因 |
| `next_retry_at` | 下一次自动重试时间 | 失败重试逻辑 | retry scanner、Admin 页面 | `retrying` 任务可能不会再被发布 |
| `operation` | 人工操作类型 | 重试/取消/恢复接口 | 详情页、审计复盘 | 看不到人为干预记录 |
| `operation_reason` | 操作原因 | Admin 操作表单 | 详情页、复盘报告 | 无法解释为什么取消或重试 |

最容易误解的是 `failed` 和 `retrying`：`failed` 表示这次处理失败，可能等待人工或逻辑决定；`retrying` 表示系统已经安排下一次重试，`next_retry_at` 是它能不能自动恢复的关键。

## 7. 当时 AI 为什么可能会这样设计

1. 日志查询复用 `KBIngestJob`，避免另建一套和真实任务状态脱节的日志。
2. 支持按状态和错误码筛选，让运营和研发先按阶段定位，而不是翻原始日志。
3. 详情页展示操作日志，把自动处理和人工处理串起来，方便复盘。
4. 日志也做租户/用户隔离，防止泄露其他知识库的文件状态和错误详情。
5. 暂停/恢复能力放在 Admin，方便故障时快速止血，但不破坏任务记录。
6. 用状态统计区分“开关是否暂停”和“任务是否积压”，让 SRE 能判断恢复效果。

## 8. 如何让 AI 在本项目里复现或扩展这个功能

阅读 Prompt：

```text
请阅读本项目 Admin 入库日志与排障实现，不要改代码。重点看
`admin/src/components/admin/ingest-logs-page.tsx`、
`backend/api/handler/kb/handler.go` 中的 `ListIngestLogs`、
`GetIngestLogDetail`、`PauseIngest`、`ResumeIngest`、`GetIngestStatus`，
以及 `backend/internal/model/kb_ingest_job.go`。

请输出：前端筛选条件、后端查询条件、权限隔离方式、详情页返回结构、
状态和错误码含义、运营排障步骤、研发排障步骤、不能破坏的字段契约。
```

设计 Prompt：

```text
请设计一个入库失败的用户可见提示方案。
要求区分 `parse_error`、`embedding_error`、`milvus_write_error`、`dead`、`canceled`，
给出前端展示文案、是否允许用户重试、是否建议联系管理员、
以及不能泄露内部路径、Collection 名、原始堆栈的安全规则。
```

实现 Prompt：

```text
请为 Admin 入库日志新增“只看需要人工介入”的筛选项。
实现前先列出会影响的前端类型、查询参数、后端 handler、状态枚举和测试。
实现时不要改变现有 `status` 和 `error_code` 的语义，
并说明 `failed`、`dead`、`retrying` 哪些应该被纳入这个筛选。
```

Review Prompt：

```text
请审查这次入库日志改动是否破坏权限隔离、错误码筛选、详情页操作日志、
暂停/恢复语义和状态统计。请特别检查是否把内部路径、Collection 名或堆栈返回给普通用户。
```

测试 Prompt：

```text
请为入库日志页面和后端接口补测试清单。
至少覆盖：按知识库筛选、按状态筛选、按错误码筛选、越权不可见、
详情返回操作日志、暂停/恢复不删除任务、GetIngestStatus 能区分 active 和 failed。
```

## 9. 如何检查 AI 写得对不对

| 检查项 | 为什么重要 |
|---|---|
| 日志列表是否调用 `applyActorIsolationScope` | 日志也可能泄露业务信息 |
| `error_code` 参数是否筛选 `last_error_code` | 保证前后端字段边界清晰 |
| 是否保留状态枚举校验 | 防止未知状态污染排障流程 |
| 时间范围是否校验并参与查询 | 防止大租户列表被历史任务淹没 |
| 详情页是否先校验 `mustJobExistForActor` | 防止通过 job_id 越权读取详情 |
| 详情页是否返回 `KBJobOperationLog` | 审计人工操作 |
| 暂停/恢复是否只控制消费开关 | 防止误删任务或重置状态 |
| `GetIngestStatus` 是否区分 active 和 failed | 判断系统是否真的恢复 |
| 用户可见错误是否脱敏 | 避免暴露内部路径、Collection 名或服务信息 |
| 是否有前端筛选和后端 handler 测试 | 防止页面字段和 API 参数漂移 |

## 10. 常见问题和排障方法

| 现象 | 可能原因 | 查看位置 | 健康信号 | 修复成功的样子 |
|---|---|---|---|---|
| 日志列表为空 | 选错知识库、权限不足、时间范围过窄 | 筛选条件、当前租户、`ListIngestLogs` | 能看到目标 `job_id` | 列表出现目标任务 |
| 大量 `pending` | Consumer 未运行或队列异常 | Consumer 日志、Redis Stream、`GetIngestStatus` | `pending` 数量持续下降 | 状态开始流转到 `processing/completed` |
| 大量 `processing` 长时间不变 | 解析、embedding 或 Milvus 调用卡住 | Consumer 日志、任务 `updated_at` | 单任务处理时长在预期内 | 卡住任务转为成功或失败分类 |
| 大量 `parse_error` | 解析服务异常或文件格式问题 | `last_error_detail`、parser-provider | 新任务解析成功率恢复 | 新任务不再解析失败 |
| 大量 `embedding_error` | embedding provider 异常或模型配置错误 | provider 日志、模型配置、维度 | embedding 请求成功 | 新任务能继续写入 Milvus |
| 大量 `milvus_write_error` | Milvus、Collection 或维度异常 | Collection、维度、Milvus 日志 | 写入延迟和错误率恢复 | `completed` 数量增长 |
| `retrying` 一直不恢复 | 临时故障未恢复或补偿扫描异常 | `next_retry_at`、retry scanner | 到期任务被重新发布 | 任务转为 `processing` |
| 用户看不懂失败原因 | 错误详情太技术化 | 前端错误映射 | 普通用户看到可行动提示 | 不泄露内部路径且能指导下一步 |

## 11. 本节总结和练习

三个要点：

1. 入库日志是 `KBIngestJob` 的运营化视图，不只是后台打印。
2. 排障要先看状态，再看错误码，再看详情和操作日志。
3. 暂停/恢复是消费开关，不能破坏任务、重试和审计链路。

练习：

1. 阅读 `ListIngestLogs`，说明它如何按知识库、状态、错误码和权限范围过滤。
2. 阅读 `ingest-logs-page.tsx`，画出点击一行日志到打开详情抽屉的流程。
3. 阅读 `GetIngestStatus`，解释为什么要同时看 `paused`、active 任务数和 failed 任务数。
4. 让 AI 生成“入库失败用户提示文案”，然后检查是否泄露内部路径、Collection 名或原始异常堆栈。
