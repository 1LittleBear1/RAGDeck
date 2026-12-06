# 03-06 异步入库队列与 Consumer

这一节讲上传之后真正处理文档的后台链路：异步入库队列和 Consumer。它负责把 `pending` 的入库任务推进到 `completed`，中间会经历读取原始文件、解析归一化、切块、补索引元数据、向量化、写 Milvus，以及失败重试和死信处理。

这里不要把它理解成“多开一个线程”。本项目的关键点是：上传请求只负责创建可追踪的入库任务，后台 Consumer 才负责真正改变文档可检索状态。

## 1. 学完这一节你应该能看懂什么

| 能力 | 对应项目文件 |
|---|---|
| 看懂队列消息结构和 pause/resume 开关 | `backend/internal/ragqueue/queue.go` |
| 看懂 Redis Stream 如何发布、订阅、ACK 消息 | `backend/internal/ragqueue/redis_stream.go` |
| 看懂 Consumer 如何处理入库任务 | `backend/internal/ragqueue/consumer.go` |
| 看懂入库任务状态机、抢占和字段写入 | `backend/internal/model/kb_ingest_job.go` |
| 看懂文档状态如何跟随任务状态变化 | `backend/internal/model/kb_document.go` |
| 看懂 parser 和 Consumer 的测试边界 | `backend/internal/ragqueue/consumer_parser_test.go`、`backend/internal/ragqueue/consumer_test.go` |
| 看懂平台层 MQ 封装 | `backend/internal/ragplatform/mq/publisher.go`、`backend/internal/ragplatform/mq/consumer.go` |

## 2. 先用业务场景讲清楚它为什么存在

用户上传一份 PDF 后，前端最关心的是“文件有没有收下”。但对 RAG 系统来说，真正耗时的是后面这一串：

1. 从 `storage_path` 读取原始文件。
2. 调文档解析器，把 PDF、DOCX、HTML 等转成规范 Markdown。
3. 做 canonical 归一化，并保存 normalized sidecar。
4. 按文件类型选择切块策略。
5. 给每个文档片段补齐租户、知识库、文档、切分策略、调试内容等元数据。
6. 调 embedding 模型生成向量。
7. 写入知识库对应的 Milvus Collection。
8. 更新 `kb_ingest_job` 和 `kb_document` 的状态。

如果把这些都放进上传接口里同步执行，上传请求会很容易超时；更麻烦的是，一旦 Milvus 或 embedding 服务短暂抖动，用户只会看到“上传失败”，而系统无法清楚知道失败发生在哪个阶段。

异步队列带来的能力是：

| 问题 | 队列带来的能力 | 本项目落点 |
|---|---|---|
| 上传请求容易超时 | 上传只创建任务并发布消息 | `PublishKnowledgeIngest` |
| 入库失败无法追踪 | 每次处理都有一条任务记录 | `KBIngestJob` |
| 临时网络失败 | 可延迟重试 | `retrying`、`next_retry_at` |
| 重复消息或多个 Consumer 并发 | 用状态抢占保证幂等 | `ClaimForProcessing` |
| 运维需要暂停入库 | 全局暂停后 Consumer 跳过新消息 | `PauseKnowledgeIngest`、`ResumeKnowledgeIngest` |
| 消息丢了或重试消息没发出去 | 定时补偿扫描到期任务 | `StartRetryCompensator` |

## 3. 先补齐必须懂的基础概念

### 3.1 队列

队列就是把“要做的事”先放起来，再由后台 worker 慢慢处理。本项目里的消息类型叫 `knowledge_ingest`，对应的 payload 是 `KnowledgeIngestPayload`。

它不是文档内容本身，而是一张“任务领取单”：告诉 Consumer 去处理哪个 `job_id`、哪个 `document_id`、哪个 `kb_id`，以及从哪个 `file_path` 读文件。

### 3.2 Consumer

Consumer 是消费队列消息的后台处理器。它不是页面请求处理器，而是长时间运行的任务执行逻辑。

本项目真正的 Consumer 入口是 `HandleKnowledgeIngest`。它先检查是否暂停，再解析 payload，再判断任务是否已终态，然后抢占任务，最后才进入 `ingestKnowledgeDocument`。

### 3.3 幂等

幂等的意思是：同一个任务被重复投递或重复消费时，不应该产生重复写库或错误状态。

本项目靠两层保护实现：

| 层次 | 保护点 | 作用 |
|---|---|---|
| 处理前检查 | `shouldHandleKnowledgeJob` 跳过 `completed/dead/canceled` | 终态任务不重复入库 |
| 状态抢占 | `ClaimForProcessing` 只允许 `pending/retrying -> processing` | 多个 Consumer 只有一个能真正处理 |

### 3.4 死信

死信可以理解成“重试也救不回来的任务”。本项目里对应 `dead` 状态。

例如 embedding 服务连续超时，任务会先进入 `retrying`；如果 `retry_count + 1` 超过 `MaxRetryCount`，`handleKnowledgeIngestFailure` 会先标记 `failed`，再通过 `UpdateStatusFrom(..., dead, ..., failed)` 进入 `dead`。这表示系统不再自动重试，需要人工介入。

### 3.5 暂停和恢复

暂停不是删除任务，也不是清空 Redis Stream。`PauseKnowledgeIngest` 只是把进程内的 `ingestPaused` 设为 true。Consumer 收到消息后会先检查 `IsKnowledgeIngestPaused()`，如果暂停就直接返回。

这也意味着：暂停适合短时间运维保护，例如 Milvus 维护、embedding 服务限流；恢复后要观察是否还有 `pending/retrying` 任务需要补偿扫描重新发布。

## 4. 本项目真实功能链路总览

### 4.0 DDD 重构后的真实消费链

本节是最容易被旧教程误读的一处：队列、任务认领、重试、终态保护仍由 `ragqueue.Consumer` 管理；真正的“解析 → 切块 → 写索引”已经由 Consumer 通过 `ingestKnowledgeDocumentViaService` 委托给 Document 应用层。

```mermaid
flowchart TD
  A[ragqueue 收到 knowledge_ingest] --> B[HandleKnowledgeIngest]
  B --> C[校验 payload 与终态]
  C --> D[ClaimForProcessing]
  D --> E[ingestKnowledgeDocumentViaService]
  E --> F[NewIngestServiceFromGlobals]
  F --> G[IngestDocumentService.Ingest]
  G --> H[归一化 → 切块 → Milvus 写入]
  H --> I[Consumer 更新 job/document 完成状态]
  G -- 失败 --> J[Consumer 重试、退避或 dead]
```

| 边界 | 当前负责人 | 代码位置 |
|---|---|---|
| 消息传输 | `ragqueue` / Redis Stream | `backend/internal/ragqueue/queue.go`、`redis_stream.go` |
| Claim、幂等、重试、ACK 前状态 | Consumer | `backend/internal/ragqueue/consumer.go` |
| 入库业务编排 | `IngestDocumentService` | `backend/internal/contexts/document/application/ingest_service.go` |
| 组装适配器 | Document infrastructure | `backend/internal/contexts/document/infrastructure/factory.go` |
| 解析/切块/索引底座 | documentparser、milvus | 对应原有基础设施目录，仍然有效 |

旧函数 `ingestKnowledgeDocument` 仍保留为兼容实现，但 `HandleKnowledgeIngest` 当前调用的是 `ingestKnowledgeDocumentViaService`。AI 阅读提示词应要求它以调用点为准，而不是因为看见两个函数就猜测流量分配；还要明确 `IngestDocumentService` 不负责 claim/retry/ack，错误分类会返回 Consumer，由 Consumer 决定重试和状态迁移。

### 4.1 异步入库架构图

```mermaid
flowchart TD
  A[上传接口创建文档] --> B[kb_document: pending]
  A --> C[kb_ingest_job: pending]
  C --> D[PublishKnowledgeIngest]
  D --> E[MessageQueue: Redis Stream 或内存队列]
  E --> F[HandleKnowledgeIngest]
  F --> G[ClaimForProcessing]
  G --> H[ingestKnowledgeDocument]
  H --> I[切块和补元数据]
  I --> J[IndexerService.Store 写 Milvus]
  J --> K[kb_document 与 job: completed]
  H --> L[handleKnowledgeIngestFailure]
```

这条链路的入口数据是 `KnowledgeIngestPayload`，出口不是“返回给用户的内容”，而是数据库状态和 Milvus 向量数据。后续检索链路读到的是已经写入 Collection 的文档片段。

### 4.2 Consumer 主流程图

```mermaid
flowchart TD
  A[收到 knowledge_ingest message] --> B{IsKnowledgeIngestPaused}
  B -->|是| C[记录日志后跳过]
  B -->|否| D[parseKnowledgeIngestPayload]
  D -->|payload 错| E[记录 failed 指标后跳过]
  D -->|payload 正常| F{shouldHandleKnowledgeJob}
  F -->|completed/dead/canceled| G[终态任务跳过]
  F -->|可处理| H[ClaimForProcessing]
  H -->|抢占失败| I[状态不匹配跳过]
  H -->|抢占成功| J[文档状态 processing]
  J --> K[ingestKnowledgeDocument]
  K -->|成功| L[更新 chunk_count 和 completed]
  K -->|失败| M[handleKnowledgeIngestFailure]
```

### 4.3 入库任务状态机

```mermaid
stateDiagram-v2
  [*] --> pending: 上传创建任务
  pending --> processing: ClaimForProcessing
  retrying --> processing: ClaimForProcessing
  processing --> completed: Store 成功
  processing --> failed: 不可重试错误
  processing --> retrying: 可重试错误且未超上限
  retrying --> failed: 补偿发布失败或再次失败
  failed --> retrying: 人工 MarkRetrying
  failed --> dead: 超过 MaxRetryCount
  dead --> retrying: 人工重试
  pending --> canceled: 人工取消
  processing --> canceled: 人工取消
  retrying --> canceled: 人工取消
  failed --> canceled: 人工取消
```

状态机要重点看两个文件：状态定义和转移表在 `backend/internal/model/kb_ingest_job.go`，状态推进调用点主要在 `backend/internal/ragqueue/consumer.go`。

### 4.4 失败重试、死信和补偿扫描

```mermaid
flowchart TD
  A[ingestKnowledgeDocument 返回错误] --> B[getKnowledgeIngestErrorCode]
  B --> C{isKnowledgeIngestRetryable}
  C -->|payload 或 parse| D[UpdateFailureState: failed]
  C -->|embedding/Milvus/unknown| E{是否有临时故障信号}
  E -->|否| D
  E -->|是| F{EnableIngestRetry}
  F -->|关闭| D
  F -->|开启| G{retry_count + 1 > MaxRetryCount}
  G -->|是| H[failed 后转 dead]
  G -->|否| I[UpdateFailureState: retrying + next_retry_at]
  I --> J[RetryCompensator 扫描到期任务]
  J --> K[PublishKnowledgeIngest 重新投递]
  K --> L[等待 Consumer 再次抢占]
```

这里的“可重试”不是看错误类型名字就结束。`embedding_error`、`milvus_write_error`、`unknown_error` 还要包含 `timeout`、`deadline exceeded`、`connection reset`、`network` 等临时故障信号，才会进入自动重试。

### 4.5 暂停和恢复链路

```mermaid
flowchart LR
  A[运维调用 PauseKnowledgeIngest] --> B[ingestPaused=true]
  B --> C[Consumer 收到消息]
  C --> D{IsKnowledgeIngestPaused}
  D -->|true| E[跳过本次处理]
  F[运维调用 ResumeKnowledgeIngest] --> G[ingestPaused=false]
  G --> H[后续消息继续处理]
  G --> I[RetryCompensator 扫描 retrying 到期任务]
```

暂停恢复要注意一个边界：`ingestPaused` 是进程内变量，不是数据库字段。如果部署多个后端实例，需要确认 pause/resume 的调用方式是否覆盖所有 Consumer 实例。

## 5. 本项目核心代码精读

### 5.1 队列 payload

文件：`backend/internal/ragqueue/queue.go`

```go
// KnowledgeIngestPayload 是“上传链路 -> 后台 Consumer”的交接契约。
// 它不携带文档正文，只携带定位任务、文档、知识库和原始文件的最小信息。
// 下游的 HandleKnowledgeIngest、ingestKnowledgeDocument、RetryCompensator 都依赖这些字段。
// 如果字段含义被改错，轻则任务无法入库，重则写错租户、知识库或 Milvus Collection。
type KnowledgeIngestPayload struct {
	// UserID 是旧链路里的用户字段；parseKnowledgeIngestPayload 会用 OperatorAdminID 覆盖它。
	// 下游日志和元数据仍会读 payload.UserID，因此这里的兼容处理不能随意删除。
	UserID uint `json:"user_id"`

	// OperatorAdminID 表示实际操作者。
	// 如果消息里没有传，Consumer 会回退到 UserID；如果两者都为空，payload 会被判定非法。
	OperatorAdminID uint `json:"operator_admin_id,omitempty"`

	// KBID 决定写入哪个知识库，也用于解析 vector_collection。
	// 如果写错，后续检索会在错误知识库里看到或看不到文档。
	KBID uint64 `json:"kb_id"`

	// DocumentID 用来读取 kb_document 记录、更新文档状态和 chunk_count。
	// 如果写错，任务状态可能成功，但页面上的目标文档仍然失败或卡住。
	DocumentID uint64 `json:"document_id"`

	// JobID 是状态机主键。
	// ClaimForProcessing、失败重试、死信、排障筛选都依赖它，重复消息也靠它做幂等保护。
	JobID uint64 `json:"job_id"`

	// FilePath 指向已经落盘或对象存储映射后的原始文件。
	// extractNormalizedKnowledgeDocument 会从这里读文件；为空会在 payload 校验阶段直接失败。
	FilePath string `json:"file_path"`

	// FileType 决定解析器和切块分支，例如 markdown 走结构化切分，pdf 走 provider 解析。
	// 改错会导致解析器选错，常见后果是 parse_error 或切块质量下降。
	FileType string `json:"file_type"`

	// Collection 是可选的目标 Milvus Collection。
	// 为空时会通过知识库记录或 DefaultKnowledgeBaseCollectionName 推导；写错会把向量写到错误集合。
	Collection string `json:"collection,omitempty"`
}
```

这段代码的重点不是字段多，而是字段要同时服务三件事：处理链路定位、状态机推进、后续检索隔离。

### 5.2 发布入库消息

文件：`backend/internal/ragqueue/queue.go`

```go
// PublishKnowledgeIngest 位于上传/补偿链路和队列之间。
// 上游已经创建了 KBIngestJob，这里只负责把任务定位信息投递给 MessageQueue。
func PublishKnowledgeIngest(ctx context.Context, payload KnowledgeIngestPayload) error {
	mq := GetMessageQueue()

	// 先把结构体转成 map，是为了复用 Message.Payload 的通用队列格式。
	// 下游 parseKnowledgeIngestPayload 会再转回结构体并做必填校验。
	// 如果这里绕过结构体直接拼 map，很容易漏掉 json tag 或数值类型兼容问题。
	payloadBytes, _ := json.Marshal(payload)
	var payloadMap map[string]interface{}
	if err := json.Unmarshal(payloadBytes, &payloadMap); err != nil {
		// 这里返回错误给上游；补偿扫描会据此把任务标记为 failed 并设置下一次重试时间。
		return errors.New("failed to marshal message payload")
	}

	message := &Message{
		// MessageTypeKnowledgeIngest 会映射到 Redis Stream key: interview:stream:knowledge_ingest。
		// 如果类型改错，Consumer 订阅不到，任务会一直停在 pending/retrying。
		Type:    MessageTypeKnowledgeIngest,
		Payload: payloadMap,
	}

	log.Printf("[RAG Queue] publishing message type=%s", MessageTypeKnowledgeIngest)
	return mq.Publish(ctx, message)
}
```

发布函数本身不做入库，这是一个边界：它只负责“把任务放进队列”，不应该顺手读取文件或写 Milvus。这样上传链路和后台处理链路才不会重新耦合。

### 5.3 Consumer 入口和幂等保护

文件：`backend/internal/ragqueue/consumer.go`

```go
// HandleKnowledgeIngest 是 knowledge_ingest 消息的 Consumer 入口。
// 它处在 RAG 入库后台链路的最前面，负责暂停保护、payload 校验、终态跳过和状态抢占。
func HandleKnowledgeIngest(ctx context.Context, message *Message) error {
	// pause/resume 是运维保护开关。
	// 暂停时直接返回 nil，表示本次 Consumer 不再继续处理；不要在这里写 failed，否则暂停会污染任务状态。
	if IsKnowledgeIngestPaused() {
		log.Printf("[KB Ingest] Skipping knowledge ingest because it's paused")
		return nil
	}

	start := time.Now()

	// payload 校验是写库前的第一道边界。
	// 下游读取文档、更新 job、解析 collection 都依赖这些 ID 和 file_path；坏 payload 不能进入状态机。
	payload, err := parseKnowledgeIngestPayload(message.Payload)
	if err != nil {
		log.Printf("[KB Ingest] payload parse failed: err=%v", err)
		metrics.ObserveIngest(time.Since(start), string(model.KBIngestJobStatusFailed), string(knowledgeIngestErrorTypePayload))
		return nil
	}

	// 终态跳过保证重复消息不会把 completed/dead/canceled 任务重新写库。
	// 如果删除这个判断，Redis Stream 的重复投递可能导致同一文档片段被再次写入 Milvus。
	if !shouldHandleKnowledgeJob(payload.JobID) {
		return nil
	}

	// ClaimForProcessing 是并发 Consumer 的抢占点。
	// 只有 pending/retrying 能进入 processing；下游 ingestKnowledgeDocument 只应该由抢占成功的一方执行。
	claimed, claimErr := model.KBIngestJobDao.ClaimForProcessing(payload.JobID)
	if claimErr != nil {
		log.Printf("[KB Ingest] failed to claim job for processing: job_id=%d err=%v", payload.JobID, claimErr)
		return nil
	}
	if !claimed {
		log.Printf("[KB Ingest] job claim ignored due to state mismatch: job_id=%d", payload.JobID)
		return nil
	}

	// 文档状态给页面和排障使用；任务状态给后台状态机使用。
	// 两者都要维护，否则会出现 job completed 但页面仍显示 processing 的错位。
	if updateErr := model.KBDocumentDao.UpdateStatus(payload.DocumentID, model.KBDocumentStatusProcessing, ""); updateErr != nil {
		log.Printf("[KB Ingest] failed to update document status to processing: document_id=%d err=%v", payload.DocumentID, updateErr)
	}

	totalChunks, ingestStats, ingestErr := ingestKnowledgeDocument(ctx, payload)
	if ingestErr != nil {
		handleKnowledgeIngestFailure(payload, ingestErr, start)
		return nil
	}

	if updateErr := model.KBDocumentDao.UpdateChunkCount(payload.DocumentID, totalChunks); updateErr != nil {
		log.Printf("[KB Ingest] failed to update chunk_count: job_id=%d document_id=%d err=%v", payload.JobID, payload.DocumentID, updateErr)
	}

	// 完成状态也带 from guard，只允许 processing -> completed。
	// 如果任务中途被取消，这里不会把 canceled 覆盖成 completed。
	updated, updateErr := model.KBIngestJobDao.UpdateStatusFrom(
		payload.JobID,
		model.KBIngestJobStatusCompleted,
		"",
		model.KBIngestJobStatusProcessing,
	)
	if updateErr != nil {
		log.Printf("[KB Ingest] failed to update job completed: job_id=%d err=%v", payload.JobID, updateErr)
	} else if updated {
		if docErr := model.KBDocumentDao.UpdateStatus(payload.DocumentID, model.KBDocumentStatusCompleted, ""); docErr != nil {
			log.Printf("[KB Ingest] failed to update document completed: document_id=%d err=%v", payload.DocumentID, docErr)
		}
	} else {
		log.Printf("[KB Ingest] skip complete update due to non-processing state: job_id=%d", payload.JobID)
	}

	logKnowledgeIngest(payload, string(model.KBIngestJobStatusCompleted), "", totalChunks, ingestStats, time.Since(start))
	metrics.ObserveIngest(time.Since(start), string(model.KBIngestJobStatusCompleted), "none")
	return nil
}
```

这段代码的学习重点是：真正重活不在入口函数里，入口函数主要守住状态机和幂等边界。

### 5.4 payload 校验

文件：`backend/internal/ragqueue/consumer.go`

```go
// parseKnowledgeIngestPayload 是队列消息进入状态机前的契约校验。
// 它把 Redis Stream 中的 map 转回强类型结构，避免下游拿到半残缺字段。
func parseKnowledgeIngestPayload(raw map[string]interface{}) (KnowledgeIngestPayload, error) {
	payloadBytes, err := json.Marshal(raw)
	if err != nil {
		return KnowledgeIngestPayload{}, fmt.Errorf("failed to marshal payload: %w", err)
	}

	var payload KnowledgeIngestPayload
	if err := json.Unmarshal(payloadBytes, &payload); err != nil {
		return KnowledgeIngestPayload{}, fmt.Errorf("invalid knowledge_ingest payload: %w", err)
	}

	// OperatorAdminID 是新语义，UserID 是兼容字段。
	// 下游 baseMeta 会使用操作者 ID；如果这里不回填，老消息可能因为 operator_admin_id 为空被误判失败。
	if payload.OperatorAdminID == 0 {
		payload.OperatorAdminID = payload.UserID
	}

	// 这些字段都是入库链路的硬依赖：没有 job_id 无法推进状态，没有 file_path 无法读源文件。
	// 这里失败只记录指标，不进入 failed/retrying，因为坏消息可能根本找不到可信任务。
	if payload.OperatorAdminID == 0 || payload.KBID == 0 || payload.DocumentID == 0 || payload.JobID == 0 || strings.TrimSpace(payload.FilePath) == "" {
		return KnowledgeIngestPayload{}, fmt.Errorf(
			"invalid knowledge_ingest payload values: operator_admin_id=%d kb_id=%d document_id=%d job_id=%d file_path=%q",
			payload.OperatorAdminID, payload.KBID, payload.DocumentID, payload.JobID, payload.FilePath,
		)
	}

	// 统一 UserID，保证日志、指标和元数据里看到的是实际操作者。
	// 如果这里保留两个不同值，排查“谁触发了入库”时会出现口径不一致。
	payload.UserID = payload.OperatorAdminID
	return payload, nil
}
```

这里有一个容易误解的点：payload 错不是普通解析失败。它可能连 `job_id` 都没有，所以 Consumer 不能随便写某条任务为 failed，只能记录日志和指标。

### 5.5 真正的入库处理

文件：`backend/internal/ragqueue/consumer.go`

```go
// ingestKnowledgeDocument 是后台入库主干：读文档、归一化、切块、补元数据、写 Milvus。
// 它不直接修改 job 状态；状态成功或失败由 HandleKnowledgeIngest 和 handleKnowledgeIngestFailure 处理。
func ingestKnowledgeDocument(ctx context.Context, payload KnowledgeIngestPayload) (int, knowledgeIngestStats, error) {
	manager, err := milvus.GetMilvusManager()
	if err != nil {
		// Milvus 管理器拿不到，后续无法切块和写索引。
		// 这类错误会被分类为 milvus_write_error，并由失败链路判断是否可重试。
		return 0, knowledgeIngestStats{}, buildKnowledgeIngestError(knowledgeIngestErrorTypeMilvus, "failed to get milvus manager", err)
	}
	if manager.GetChunkingStrategy() == nil || manager.GetIndexerService() == nil {
		return 0, knowledgeIngestStats{}, buildKnowledgeIngestError(knowledgeIngestErrorTypeMilvus, "milvus services are not initialized", nil)
	}

	// DocumentID 是从 payload 来的交接字段。
	// 下游需要 docRecord.FileName 选择解析语义，也需要 docRecord.TenantID 做租户兜底。
	docRecord, err := model.KBDocumentDao.GetByID(payload.DocumentID)
	if err != nil {
		return 0, knowledgeIngestStats{}, buildKnowledgeIngestError(knowledgeIngestErrorTypeUnknown, "failed to load source document", err)
	}

	// 这里是“原始文件 -> 规范文档”的边界。
	// normalizedPath 会写入 chunk 元数据，后续排障可以反查 normalized sidecar；删掉会降低解析问题定位能力。
	normalizedDoc, normalizedPath, err := extractNormalizedKnowledgeDocument(ctx, payload.FilePath, payload.FileType, docRecord.FileName)
	if err != nil {
		return 0, knowledgeIngestStats{}, buildKnowledgeIngestError(knowledgeIngestErrorTypeParse, "failed to normalize source document", err)
	}

	kbRecord, err := model.KBKnowledgeBaseDao.GetByID(payload.KBID)
	if err != nil {
		return 0, knowledgeIngestStats{}, buildKnowledgeIngestError(knowledgeIngestErrorTypeUnknown, "failed to load knowledge base", err)
	}
	tenantID := kbRecord.TenantID
	if tenantID == 0 {
		// 知识库没有 tenant_id 时，用文档 tenant_id 兜底。
		// 后续检索和权限过滤依赖 tenant_id，不能让它静默丢失。
		tenantID = docRecord.TenantID
	}

	collection, err := resolveKnowledgeBaseCollectionForIngest(payload.KBID, payload.Collection)
	if err != nil {
		return 0, knowledgeIngestStats{}, buildKnowledgeIngestError(knowledgeIngestErrorTypeMilvus, "failed to resolve knowledge base collection", err)
	}

	// baseMeta 是“每个 chunk 都要继承”的检索元数据。
	// 后续 Milvus 写入、检索过滤、调试定位都会读取这些字段；乱改会造成跨知识库污染或无法追踪来源。
	baseMeta := milvus.NewKBDocumentMetadata(tenantID, payload.OperatorAdminID, payload.KBID, payload.DocumentID, docRecord.FileName)
	sourceFileType := chunkmeta.NormalizeSourceFileType(payload.FileType, docRecord.FileName)
	baseMeta.SourceFileType = sourceFileType
	baseMeta.SplitStrategy = chunkmeta.DefaultSplitStrategyForSourceType(sourceFileType)
	baseMeta.SplitVersion = chunkmeta.VersionForStrategy(baseMeta.SplitStrategy)
	baseMeta.Extra["collection"] = collection
	baseMeta.Extra["normalized_path"] = normalizedPath

	chunks, err := manager.GetChunkingStrategy().Split(ctx, chunking.Request{
		// normalizedDoc 是解析归一化后的文档，不是原始二进制文件。
		// 切块器依赖规范 Markdown 和表格等结构信息，直接传原始内容会破坏切块质量。
		Document: normalizedDoc,
		BaseMeta: baseMeta.ToMap(),
		// NormalizedPath 让切块和后续调试都能知道 sidecar 在哪里。
		NormalizedPath: normalizedPath,
	})
	if err != nil {
		errorCode := classifyKnowledgeIngestError(err)
		return 0, knowledgeIngestStats{}, buildKnowledgeIngestError(errorCode, "failed to split knowledge document", err)
	}
	if len(chunks) == 0 {
		// 空 chunk 不能写入 Milvus，否则后续检索不到内容但任务可能被误标 completed。
		return 0, knowledgeIngestStats{}, buildKnowledgeIngestError(knowledgeIngestErrorTypeParse, "empty chunks after split", nil)
	}

	totalChunks := len(chunks)
	for i, chunk := range chunks {
		if chunk == nil {
			continue
		}
		if chunk.ID == "" {
			// chunk ID 连接 kb、document、chunk 序号。
			// 下游索引和排障会用它定位片段；如果 ID 不稳定或重复，可能覆盖或混淆向量记录。
			chunk.ID = fmt.Sprintf("kb_%d_doc_%d_chunk_%d_%d", payload.KBID, payload.DocumentID, i, time.Now().UnixNano())
		}
	}

	// PrepareChunksForIndexing 会准备用于向量化和调试的内容。
	// 注意这里处理的是“文档片段 embedding”，不是查询时的 query embedding；两者必须保持同一模型空间。
	chunkmeta.PrepareChunksForIndexing(chunks, chunkmeta.ContextOptions{
		Enabled:               config.Global.DocumentSplitter.ContextualEmbeddingEnabled,
		Strategy:              config.Global.DocumentSplitter.ContextualEmbeddingStrategy,
		MaxPrefixChars:        config.Global.DocumentSplitter.ContextualEmbeddingMaxPrefixChars,
		MaxContentChars:       config.Global.DocumentSplitter.ContextualEmbeddingMaxContentChars,
		SaveContentForDebug:   config.Global.DocumentSplitter.SaveEmbeddingContentForDebug,
		StoredContentMaxChars: config.Global.DocumentSplitter.EmbeddingContentMaxLength,
	})

	ingestStats := summarizeKnowledgeChunks(chunks)
	indexerService := manager.GetIndexerService()
	if strings.TrimSpace(collection) != "" {
		// 指定 collection 时要创建面向该集合的 indexer。
		// 如果忽略这个分支，向量可能写到默认集合，导致知识库检索读不到新文档。
		indexerService, err = manager.NewIndexerServiceForCollection(ctx, collection)
		if err != nil {
			return 0, knowledgeIngestStats{}, buildKnowledgeIngestError(knowledgeIngestErrorTypeMilvus, "failed to create collection-specific indexer", err)
		}
	}

	if _, err := indexerService.Store(ctx, chunks); err != nil {
		errorCode := classifyKnowledgeIngestError(err)
		return 0, knowledgeIngestStats{}, buildKnowledgeIngestError(errorCode, "failed to store chunks to milvus", err)
	}

	return totalChunks, ingestStats, nil
}
```

这段代码串起了前面几节的主题：解析、归一化、切块、上下文增强、向量索引。它最重要的契约是：文档片段内容、片段元数据、embedding 向量必须一一对应，不能在中间丢字段、改 collection 或重排 chunk 而不更新 ID。

### 5.6 失败重试和死信

文件：`backend/internal/ragqueue/consumer.go`

```go
// handleKnowledgeIngestFailure 是入库失败后的状态分流器。
// 它不重做入库，只决定任务进入 failed、retrying 还是 dead，并同步文档失败状态。
func handleKnowledgeIngestFailure(payload KnowledgeIngestPayload, ingestErr error, startedAt time.Time) {
	errorCode := getKnowledgeIngestErrorCode(ingestErr)
	errorDetail := ingestErr.Error()
	retryable := isKnowledgeIngestRetryable(errorCode, ingestErr)

	// 不可重试错误或重试开关关闭时，直接 failed。
	// parse_error 常见于坏文件或不支持格式，反复重试只会浪费队列资源。
	if !config.Global.RAG.FeatureFlags.EnableIngestRetry || !retryable {
		if err := model.KBIngestJobDao.UpdateFailureState(
			payload.JobID,
			model.KBIngestJobStatusFailed,
			errorDetail,
			string(errorCode),
			errorDetail,
			nil,
			false,
		); err != nil {
			log.Printf("[KB Ingest] failed to mark failed: job_id=%d err=%v", payload.JobID, err)
		}
		_ = model.KBDocumentDao.UpdateStatus(payload.DocumentID, model.KBDocumentStatusFailed, errorDetail)
		logKnowledgeIngest(payload, string(model.KBIngestJobStatusFailed), errorDetail, 0, knowledgeIngestStats{}, time.Since(startedAt))
		metrics.ObserveIngest(time.Since(startedAt), string(model.KBIngestJobStatusFailed), string(errorCode))
		return
	}

	job, err := model.KBIngestJobDao.GetByID(payload.JobID)
	if err != nil {
		// 连 job 都读不到时，无法可靠计算 retry_count，只能回退到 failed。
		// 如果这里继续重试，会制造没有状态依据的循环。
		log.Printf("[KB Ingest Retry] failed to load job, fallback to failed: job_id=%d err=%v", payload.JobID, err)
		_ = model.KBIngestJobDao.UpdateFailureState(
			payload.JobID,
			model.KBIngestJobStatusFailed,
			errorDetail,
			string(errorCode),
			errorDetail,
			nil,
			false,
		)
		_ = model.KBDocumentDao.UpdateStatus(payload.DocumentID, model.KBDocumentStatusFailed, errorDetail)
		logKnowledgeIngest(payload, string(model.KBIngestJobStatusFailed), errorDetail, 0, knowledgeIngestStats{}, time.Since(startedAt))
		metrics.ObserveIngest(time.Since(startedAt), string(model.KBIngestJobStatusFailed), string(errorCode))
		return
	}

	nextRetryCount := job.RetryCount + 1
	maxRetryCount := resolveKnowledgeRetryCount()
	if nextRetryCount > maxRetryCount {
		// 超过上限后先 failed 再 dead，是为了遵守模型层状态机。
		// 如果直接 processing -> dead，UpdateStatusFrom 会被状态转移表拒绝。
		if err := model.KBIngestJobDao.UpdateFailureState(
			payload.JobID,
			model.KBIngestJobStatusFailed,
			errorDetail,
			string(errorCode),
			errorDetail,
			nil,
			false,
		); err != nil {
			log.Printf("[KB Ingest Retry] failed to mark failed before dead: job_id=%d err=%v", payload.JobID, err)
		}
		if _, err := model.KBIngestJobDao.UpdateStatusFrom(
			payload.JobID,
			model.KBIngestJobStatusDead,
			errorDetail,
			model.KBIngestJobStatusFailed,
		); err != nil {
			log.Printf("[KB Ingest Retry] failed to mark dead: job_id=%d err=%v", payload.JobID, err)
		}
		_ = model.KBDocumentDao.UpdateStatus(payload.DocumentID, model.KBDocumentStatusFailed, errorDetail)
		logKnowledgeIngest(payload, string(model.KBIngestJobStatusDead), errorDetail, 0, knowledgeIngestStats{}, time.Since(startedAt))
		metrics.ObserveIngest(time.Since(startedAt), string(model.KBIngestJobStatusDead), string(errorCode))
		return
	}

	delay := calculateKnowledgeRetryBackoff(nextRetryCount)
	nextRetryAt := time.Now().Add(delay)
	if err := model.KBIngestJobDao.UpdateFailureState(
		payload.JobID,
		model.KBIngestJobStatusRetrying,
		errorDetail,
		string(errorCode),
		errorDetail,
		&nextRetryAt,
		true,
	); err != nil {
		log.Printf("[KB Ingest Retry] failed to mark retrying: job_id=%d err=%v", payload.JobID, err)
	}
	_ = model.KBDocumentDao.UpdateStatus(payload.DocumentID, model.KBDocumentStatusFailed, errorDetail)

	log.Printf(
		"[KB Ingest Retry] job_id=%d retry_count=%d max_retry=%d next_retry_at=%s backoff_ms=%d error_code=%s error=%q",
		payload.JobID,
		nextRetryCount,
		maxRetryCount,
		nextRetryAt.Format(time.RFC3339),
		delay.Milliseconds(),
		errorCode,
		errorDetail,
	)
	logKnowledgeIngest(payload, string(model.KBIngestJobStatusRetrying), errorDetail, 0, knowledgeIngestStats{}, time.Since(startedAt))
	metrics.ObserveIngest(time.Since(startedAt), string(model.KBIngestJobStatusRetrying), string(errorCode))
}
```

失败链路的核心判断是：坏文件不要重试，临时基础设施故障才重试；重试次数超过上限后进入死信。

### 5.7 补偿扫描重新投递

文件：`backend/internal/ragqueue/consumer.go`

```go
// runKnowledgeRetryCompensation 是 retrying 任务的兜底扫描。
// 它解决的是“任务已经标记 retrying，但重试消息没有可靠送达”的问题。
func runKnowledgeRetryCompensation(ctx context.Context) {
	now := time.Now()
	jobs, err := model.KBIngestJobDao.ListRetryDueJobs(knowledgeRetryScannerBatchSize, now)
	if err != nil {
		log.Printf("[KB Retry Scanner] failed to list due jobs: err=%v", err)
		return
	}
	if len(jobs) == 0 {
		return
	}

	for _, job := range jobs {
		if job == nil {
			continue
		}

		// 只有 status=retrying 且 next_retry_at 到期的任务能被扫描器领取。
		// 如果不做这个 guard，多个扫描器可能同时重复投递同一个任务。
		claimed, err := model.KBIngestJobDao.MarkPendingForRetry(job.ID, now)
		if err != nil {
			log.Printf("[KB Retry Scanner] failed to claim job: job_id=%d err=%v", job.ID, err)
			continue
		}
		if !claimed {
			continue
		}

		doc, err := model.KBDocumentDao.GetByID(job.DocumentID)
		if err != nil {
			// 原始文档记录丢失时，再投递也无法读取 file_path。
			// 这里转 dead，避免 retrying 永久卡住。
			detail := fmt.Sprintf("source document not found during retry compensation: %v", err)
			_ = model.KBIngestJobDao.UpdateFailureState(
				job.ID,
				model.KBIngestJobStatusDead,
				detail,
				string(knowledgeIngestErrorTypeUnknown),
				detail,
				nil,
				false,
			)
			log.Printf("[KB Retry Scanner] mark job dead because document missing: job_id=%d document_id=%d", job.ID, job.DocumentID)
			continue
		}

		payload := KnowledgeIngestPayload{
			UserID:     job.UserID,
			KBID:       job.KbID,
			DocumentID: job.DocumentID,
			JobID:      job.ID,
			FilePath:   doc.StoragePath,
			FileType:   doc.FileType,
			// 重试时重新解析 collection，避免知识库 collection 首次创建后 payload 缺失。
			Collection: resolveKnowledgeBaseCollectionNameForRetry(job.KbID),
		}

		if err := PublishKnowledgeIngest(ctx, payload); err != nil {
			// 重新投递失败通常是队列临时问题。
			// 设置 fallback next_retry_at，让扫描器稍后再尝试，避免任务无声丢失。
			detail := fmt.Sprintf("failed to republish ingest task: %v", err)
			nextRetryAt := time.Now().Add(knowledgeRetryScannerFallbackBackoff)
			_ = model.KBIngestJobDao.UpdateFailureState(
				job.ID,
				model.KBIngestJobStatusFailed,
				detail,
				string(knowledgeIngestErrorTypeUnknown),
				detail,
				&nextRetryAt,
				false,
			)
			log.Printf("[KB Retry Scanner] failed to republish: job_id=%d err=%v", job.ID, err)
			continue
		}

		// 文档状态回到 pending，让页面能看出它已重新进入等待处理。
		// 后续 Consumer 抢占成功后会再更新为 processing。
		_ = model.KBDocumentDao.UpdateStatus(job.DocumentID, model.KBDocumentStatusPending, "")
		log.Printf("[KB Retry Scanner] republished job: job_id=%d document_id=%d retry_count=%d", job.ID, job.DocumentID, job.RetryCount)
	}
}
```

补偿扫描不是“又一个 Consumer”。它只负责把到期的 `retrying` 任务重新发布到队列，真正入库仍然回到 `HandleKnowledgeIngest`。

## 6. 专业字段和设计细节拆解

| 字段或状态 | 人话解释 | 谁写 | 谁读 | 改错后果 |
|---|---|---|---|---|
| `pending` | 等待后台处理 | 上传链路创建 `KBIngestJob`；补偿扫描会把文档状态回到 pending | `ClaimForProcessing`、列表页、排障查询 | 如果任务没有进入 pending，Consumer 抢占不到 |
| `processing` | Consumer 已经领取任务 | `ClaimForProcessing`；文档状态由 `UpdateStatus(...Processing...)` 写入 | `UpdateStatusFrom(...completed..., processing)`、运维观察 | 如果绕过它，重复消息可能并发写 Milvus |
| `completed` | 入库完成，可被检索 | `HandleKnowledgeIngest` 在 `Store` 成功后写 | 页面、检索可用性判断、终态跳过 | 如果提前写，用户会搜到不完整或不存在的向量 |
| `failed` | 本轮处理失败 | `handleKnowledgeIngestFailure`、补偿投递失败分支 | 页面、人工重试入口、错误筛选 | 如果所有错误都 failed，不会自动恢复临时故障 |
| `retrying` | 等待下一次自动重试 | `UpdateFailureState(...Retrying...)` | `ListRetryDueJobs`、`MarkPendingForRetry`、Consumer 抢占 | 如果 `next_retry_at` 丢失，补偿扫描找不到任务 |
| `dead` | 超过重试上限或源文档缺失 | `handleKnowledgeIngestFailure`、补偿扫描源文档缺失分支 | 终态跳过、人工介入列表 | 如果不进入 dead，坏任务会长期占用队列和告警 |
| `canceled` | 人工取消，不再继续处理 | `MarkCanceled` | `shouldHandleKnowledgeJob`、终态跳过 | 如果 Consumer 不跳过 canceled，用户取消后仍可能写库 |
| `retry_count` | 已重试次数 | `UpdateFailureState` 在 `incrementRetry=true` 时递增 | `handleKnowledgeIngestFailure` | 如果不递增，任务可能无限重试 |
| `last_error_code` | 错误分类，如 `parse_error`、`embedding_error` | `UpdateFailureState` | 列表筛选、排障、指标 | 如果分类太粗，无法区分坏文件和基础设施故障 |
| `last_error_detail` | 具体错误详情 | `UpdateFailureState` | 页面和日志排查 | 如果截断或清空，无法定位解析页码、网络错误或 collection 问题 |
| `next_retry_at` | 下次允许重试的时间 | `handleKnowledgeIngestFailure` | `ListRetryDueJobs` | 如果时间太早会打爆下游，太晚会拖慢恢复 |
| `started_at` | 开始处理时间 | `updateStatusWithGuard` 进入 `processing` 时写 | 运维判断卡住任务 | 如果不写，无法区分“刚开始”和“卡很久” |
| `finished_at` | 结束时间 | 进入 `completed/failed/dead/canceled` 时写 | 耗时统计、问题复盘 | 如果错误写入，耗时指标会失真 |
| `vector_collection` | 知识库目标向量集合 | `resolveKnowledgeBaseCollectionForIngest` 可回写知识库记录 | `NewIndexerServiceForCollection`、检索链路 | 如果 collection 错，文档写入后检索不到或串库 |
| `normalized_path` | 归一化 sidecar 路径 | `ingestKnowledgeDocument` 写入 chunk metadata | 排障、调试、切块复盘 | 如果丢失，解析质量问题很难复盘 |

几个容易混淆的边界：

| 边界 | 正确理解 |
|---|---|
| `kb_ingest_job.status` vs `kb_document.status` | 前者是后台任务状态机，后者是页面和文档可用状态；两者要同步，但不是同一张表 |
| `failed` vs `dead` | `failed` 还能人工或自动转 `retrying`，`dead` 表示自动重试已经放弃 |
| `FilePath` vs `normalized_path` | `FilePath` 是原始文件入口，`normalized_path` 是解析归一化后的 sidecar |
| 文档 embedding vs 查询 embedding | 本节写的是文档片段向量；查询时的问题向量在检索链路生成，二者必须使用兼容模型空间 |
| Redis Stream ACK vs 任务 completed | ACK 只表示队列消息处理函数返回成功，不等于文档已经可检索；真正可检索看 job 和 document 状态 |

## 7. 当时 AI 为什么可能会这样设计

1. 上传和处理解耦，保护用户请求体验，避免大文件解析拖垮上传接口。
2. 用 `KBIngestJob` 做显式状态机，让失败、重试、取消、死信都有可观察记录。
3. 用 `ClaimForProcessing` 处理重复消息和多 Consumer 并发，比依赖队列“刚好只投一次”更稳。
4. 把 parse、embedding、Milvus、unknown 错误分类，方便决定哪些失败可以重试。
5. 用 `retrying + next_retry_at + RetryCompensator` 防止消息丢失后任务永久卡住。
6. 保留 `OperatorAdminID` 回填 `UserID`，说明代码在兼容旧消息格式和新操作者语义。
7. 在 chunk 元数据里保存 `collection`、`normalized_path`、切分策略和版本，方便后续检索过滤、质量评估和问题复盘。
8. 成功和失败都记录日志、指标、耗时、chunk 统计，让生产环境能判断是解析慢、切块异常还是写库失败。

## 8. 如何让 AI 在本项目里复现或扩展这个功能

### 8.1 阅读类 Prompt

```text
请只阅读当前项目的异步知识库入库实现，先不要改代码。

重点文件：
`backend/internal/ragqueue/queue.go`
`backend/internal/ragqueue/redis_stream.go`
`backend/internal/ragqueue/consumer.go`
`backend/internal/model/kb_ingest_job.go`
`backend/internal/model/kb_document.go`

请输出：
1. `KnowledgeIngestPayload` 每个字段由谁写、谁读、改错后果。
2. `HandleKnowledgeIngest` 从收到消息到 completed 的真实调用链。
3. `KBIngestJob` 状态机，包括 pending、processing、failed、retrying、dead、canceled。
4. 自动重试和补偿扫描分别解决什么问题。
5. 不能破坏的契约清单。
```

### 8.2 设计类 Prompt

```text
请为当前项目的入库 Consumer 设计“按租户限速”方案，先不要实现。

要求：
1. 说明限速应该放在 `HandleKnowledgeIngest` 的哪个位置，为什么不能放在 `ingestKnowledgeDocument` 之后。
2. 说明 `pending/retrying/processing` 状态如何兼容，避免抢占后长时间占住任务。
3. 说明 Redis Stream ACK、重复投递、补偿扫描会受到什么影响。
4. 说明需要新增哪些指标、日志字段和配置项。
5. 给出回滚方案和测试清单。
```

### 8.3 实现类 Prompt

```text
请在当前项目中实现一个小改动：为 `runKnowledgeRetryCompensation` 增加更清晰的日志字段。

限制：
1. 只修改 `backend/internal/ragqueue/consumer.go` 和必要测试。
2. 不改变 `KBIngestJob` 状态机。
3. 不改变 `PublishKnowledgeIngest` 的 payload 契约。
4. 日志必须包含 `job_id`、`document_id`、`retry_count`、`next_retry_at`、`collection`。
5. 说明每个新增日志字段的排障价值。

实现后请列出受影响测试，并说明为什么不会导致重复入库。
```

### 8.4 Review 类 Prompt

```text
请以代码审查方式检查我对异步入库 Consumer 的改动。

请重点审查：
1. 是否破坏 `pending/retrying -> processing -> completed` 的状态转移。
2. 是否仍然跳过 `completed/dead/canceled`。
3. 是否可能在 Redis Stream 重复投递时重复写 Milvus。
4. 是否区分 `parse_error`、`embedding_error`、`milvus_write_error`、`unknown_error`。
5. 是否正确维护 `retry_count`、`next_retry_at`、`last_error_code`。
6. 是否同步更新 `kb_document.status` 和 `chunk_count`。
7. 是否保留日志、指标和回滚可能性。

请按严重程度列出问题，并给出文件、函数、原因和建议修复方式。
```

### 8.5 测试类 Prompt

```text
请为当前项目的异步入库队列与 Consumer 补测试方案，先输出测试设计，再实现。

必须覆盖：
1. `parseKnowledgeIngestPayload` 缺少 `job_id`、`file_path`、`operator_admin_id` 的失败分支。
2. `shouldHandleKnowledgeJob` 跳过 `completed/dead/canceled`。
3. `ClaimForProcessing` 只允许 `pending/retrying` 进入 `processing`。
4. `handleKnowledgeIngestFailure` 对不可重试 parse 错误进入 `failed`。
5. 可重试 Milvus/embedding 临时错误进入 `retrying` 并写 `next_retry_at`。
6. 超过 `MaxRetryCount` 后进入 `dead`。
7. 补偿扫描只重新投递到期的 `retrying` 任务。

请说明每个测试需要的数据库准备、配置开关、断言字段和不应发生的副作用。
```

## 9. 如何检查 AI 写得对不对

| 检查项 | 具体检查方法 | 正确表现 | 错误信号 |
|---|---|---|---|
| payload 契约 | 看 `KnowledgeIngestPayload` 和 `parseKnowledgeIngestPayload` | 必填字段仍校验，`OperatorAdminID` 能从 `UserID` 回填 | 空 `job_id` 或空 `file_path` 继续入库 |
| 终态跳过 | 看 `shouldHandleKnowledgeJob` | `completed/dead/canceled` 直接返回 false | 死信或已完成任务被重新处理 |
| 抢占状态 | 看 `ClaimForProcessing` | 只允许 `pending/retrying -> processing` | 多 Consumer 同时写同一文档 |
| 完成状态 guard | 看 `UpdateStatusFrom(...completed..., processing)` | 只有 processing 能 completed | canceled 被覆盖成 completed |
| 文档状态同步 | 搜 `KBDocumentDao.UpdateStatus` | processing、completed、failed 都有对应更新 | 页面状态与 job 状态不一致 |
| 错误分类 | 看 `getKnowledgeIngestErrorCode`、`classifyKnowledgeIngestError` | parse、embedding、Milvus、unknown 分开 | 所有错误都 unknown，无法筛选 |
| 自动重试 | 看 `EnableIngestRetry`、`isKnowledgeIngestRetryable` | 临时 embedding/Milvus 错误才 retrying | 坏文件反复 retrying |
| 死信上限 | 看 `resolveKnowledgeRetryCount` 和 `nextRetryCount` | 超上限进入 dead | retry_count 无限增加 |
| 补偿扫描 | 看 `ListRetryDueJobs`、`MarkPendingForRetry`、`PublishKnowledgeIngest` | 只扫描到期 retrying 任务 | 未到期任务被重复发布 |
| Collection 隔离 | 看 `resolveKnowledgeBaseCollectionForIngest` | 有 collection 就用指定集合，否则从知识库推导 | 向量写入默认集合导致检索不到 |
| 元数据完整性 | 看 `baseMeta`、`PrepareChunksForIndexing` | chunk 带 tenant、kb、document、collection、normalized_path | 检索过滤、排障、来源追踪缺字段 |
| 指标和日志 | 看 `metrics.ObserveIngest`、`logKnowledgeIngest` | 成功、失败、retrying、dead 都能观测 | 生产只能看到“失败”，不知道阶段 |
| 测试覆盖 | 看 `consumer_test.go`、`consumer_parser_test.go` 以及新增测试 | 状态机、重试、补偿、解析都有断言 | 只测 happy path |

Review 时可以按这个顺序查：先状态机，再幂等，再失败重试，最后看观测和测试。异步入库最怕的是“偶尔成功”，但在重复投递、下游超时、人工取消时悄悄写错状态。

## 10. 常见问题和排障方法

| 现象 | 可能原因 | 查看位置 | 排障信号 | 修复成功的样子 |
|---|---|---|---|---|
| 上传后一直 `pending` | 消息未发布、Consumer 未订阅、Redis Stream consumer group 异常 | `PublishKnowledgeIngest` 日志、`RedisStreamQueue.Subscribe` 日志、Redis Stream backlog 指标 | 看不到 `[RAG Queue] publishing message` 或 backlog 持续增加 | job 进入 `processing`，随后 completed/failed/retrying |
| Consumer 有日志但任务不动 | 入库被暂停 | `IsKnowledgeIngestPaused`、日志 `[KB Ingest] Skipping knowledge ingest because it's paused` | 所有消息都被跳过，没有状态推进 | resume 后新消息继续处理，retrying 任务由补偿扫描重新投递 |
| payload 解析失败 | 消息字段缺失或类型不兼容 | `parseKnowledgeIngestPayload` 日志、失败指标 `invalid_payload` | 日志出现 `invalid knowledge_ingest payload` 或 `file_path=""` | 上游发布完整 payload，坏消息不再出现 |
| 任务进入 `processing` 后卡住 | 解析器、embedding、Milvus 调用长时间不返回，或进程退出 | `started_at`、Consumer 日志、下游服务日志 | `started_at` 很久以前，缺少完成/失败日志 | 下游恢复后任务 completed；必要时人工取消或重试 |
| 任务直接 `failed` | 不可重试错误，如坏文件、空 chunk、解析失败 | `last_error_code`、`last_error_detail`、error sidecar | `parse_error`、`empty chunks after split`、provider 页码错误 | 修复文件或解析配置后人工重试成功 |
| 任务反复 `retrying` | embedding/Milvus 网络抖动或服务不可用 | `last_error_code`、`next_retry_at`、`retry_count`、下游服务健康 | 错误详情包含 `timeout`、`connection reset`、`deadline exceeded` | 下游恢复后补偿扫描重新投递并 completed |
| 任务进入 `dead` | 重试次数超过 `MaxRetryCount`，或补偿时源文档记录丢失 | `retry_count`、`MaxRetryCount`、`last_error_detail` | `retry_count` 已达上限，日志有 `mark dead` | 人工确认原因后 `MarkRetrying`，或修复源文档记录 |
| 页面显示失败但 job 是 `retrying` | 代码会在 retrying 时把文档状态设为 failed，用 job 表示下一次自动重试 | `kb_document.status`、`kb_ingest_job.status` | document failed，job retrying，`next_retry_at` 有值 | 到期后文档回到 pending/processing，最终 completed |
| 入库 completed 但检索不到 | collection 写错、chunk 元数据缺失、Milvus 写入和检索集合不一致 | `vector_collection`、chunk metadata、`resolveKnowledgeBaseCollectionForIngest` | job completed，Milvus 目标集合无对应 document_id | 修正 collection 后重新入库，目标集合能查到 chunk |
| 重复消息导致重复入库 | 终态跳过或状态抢占被改坏 | `shouldHandleKnowledgeJob`、`ClaimForProcessing`、Milvus chunk ID | 同一 `document_id` 出现重复 chunk 或多个 Consumer 同时成功 | 只有一个 Consumer 抢占成功，重复消息被跳过 |
| 补偿扫描不工作 | `next_retry_at` 为空、时间未到、扫描器未启动 | `StartRetryCompensator`、`ListRetryDueJobs`、scanner 日志 | 没有 `[KB Retry Scanner] started` 或 due jobs 为 0 | 到期 retrying 任务被 republished |
| ACK 了但任务失败 | Handler 返回 nil，失败状态写入 job；ACK 只代表消息处理完成 | Redis Stream ACK、job 状态 | Stream pending 下降，但 job failed/retrying/dead | 通过 job 状态和错误字段继续排障，而不是只看 ACK |

排障时不要只看一个表。最小闭环是：Redis Stream 是否有消息、Consumer 是否收到、`kb_ingest_job.status` 是否推进、`kb_document.status` 是否同步、Milvus 目标 Collection 是否有 chunk。

## 11. 本节总结和练习

三个要点：

1. Consumer 是知识库入库闭环的执行核心，但它首先守的是状态机和幂等边界。
2. `pending/retrying -> processing -> completed` 是成功主线；`failed/retrying/dead/canceled` 是生产环境必须认真维护的异常主线。
3. `job_id`、`document_id`、`last_error_code`、`last_error_detail`、`next_retry_at`、`vector_collection` 是排查异步入库的关键字段。

练习：

1. 阅读 `backend/internal/ragqueue/consumer.go` 的 `HandleKnowledgeIngest`，画出从收到消息到 `completed` 的调用链，并标出每一步写了哪张表。
2. 阅读 `backend/internal/model/kb_ingest_job.go` 的 `kbIngestJobTransitions`，解释为什么超出重试上限时要先 `failed` 再 `dead`。
3. 阅读 `handleKnowledgeIngestFailure`，列出哪些错误不会重试，哪些错误只有包含临时故障信号才重试。
4. 阅读 `runKnowledgeRetryCompensation`，说明它为什么要重新读取 `KBDocument`，以及 `StoragePath` 丢失会导致什么后果。
5. 让 AI 根据第 9 章检查表审查一次 Consumer 改动，然后你人工核对它有没有漏掉 `completed/dead/canceled` 跳过逻辑和 collection 隔离。
