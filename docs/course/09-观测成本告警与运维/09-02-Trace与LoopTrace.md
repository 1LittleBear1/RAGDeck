# 09-02 Trace 与 LoopTrace

指标告诉我们“系统整体慢了或错了”，Trace 告诉我们“这一次请求到底慢在哪一步”。这一节用项目里的 LoopTrace 接入讲清楚阶段级追踪为什么是 RAG 排障的核心能力。

## 1. 学完这一节你应该能看懂什么

| 能力 | 对应项目文件 |
|---|---|
| 看懂 LoopTrace 客户端如何按环境变量初始化 | `backend/internal/observability/looptrace/client.go` |
| 区分普通日志、指标和 Trace 的边界 | `backend/internal/observability/looptrace/client.go` |
| 理解检索 Debug Trace 和外部 Trace 的关系 | `backend/api/handler/kb/retrieval_debug_trace_v2.go` |
| 知道 trace header 如何跨服务传递 | `backend/internal/observability/looptrace/client.go` |
| 能把一次检索拆成阶段级 span | `docs/loop-engineering-application.md` |
| 能把 Trace 用于团队复盘 | `docs/loop-engineering-meeting-share-job-value.md` |

## 2. 先用业务场景讲清楚它为什么存在

用户说：“刚才那次检索等了 5 秒，最后还没有结果。”指标只能告诉我们 P95 是否变高，日志可能散在多个模块里。Trace 的价值是把这一次请求串起来：

```text
请求进入 -> 权限校验 -> 语义缓存查询 -> query rewrite -> 向量召回 -> rerank -> evidence gate -> 返回
```

如果每个阶段都有 span，排障时就能看到慢点是缓存查询、向量数据库、rerank 模型，还是后处理。RAG 链路比普通 CRUD 更需要 Trace，因为它跨模型、向量库、策略、缓存、权限和成本记录。

## 3. 先补齐必须懂的基础概念

| 概念 | 通俗解释 | 项目里的映射 |
|---|---|---|
| Trace | 一次请求的完整调用轨迹 | CozeLoop/LoopTrace |
| Span | Trace 里的一个阶段 | `StartSpan(ctx, name, spanType, ...)` |
| Trace header | 跨服务传递追踪上下文的请求头 | `TraceHeaders(ctx)` |
| 普通日志 | 一条独立事件记录 | `log.Printf` |
| 指标 | 可聚合的数值趋势 | `rag_retrieve_duration_seconds` |
| Debug Trace | 给业务排查看的检索阶段细节 | `retrieval_debug_trace_v2.go` |

边界要记住：指标适合看趋势，日志适合查事件，Trace 适合还原单次请求的阶段路径。

## 4. 本项目真实功能链路总览

### 4.0 DDD 重构后的 Trace 定位

`LoopTrace` 客户端仍属于观测基础设施，检索调试 Trace 仍由 Handler 链路生产；Governance 领域中的 `trace.go` 描述治理动作需要的追踪契约。三者用途相连，但不是同一个 Trace 存储实现。

| 类型 | 当前代码 | 用途 |
|---|---|---|
| 外部 LoopTrace 上报 | `backend/internal/observability/looptrace/client.go` | 将链路事件发送到观测后端 |
| 检索调试视图 | `backend/api/handler/kb/retrieval_debug_trace_v2.go` | 展示路由、召回、重排、证据门等调试信息 |
| 治理追踪契约 | `backend/internal/contexts/governance/domain/trace.go` | 让发布、实验和补偿动作共享 trace/request 标识语义 |
| 治理接口转换 | `backend/internal/contexts/governance/interfaces/converter.go` | 在领域对象和 HTTP DTO 之间转换 |

```mermaid
flowchart TD
  A[一次检索 request_id] --> B[检索调试 Trace]
  A --> C[LoopTrace 观测事件]
  A --> D[Governance 治理动作 trace_id]
  D --> E[实验/发布/补偿审计链]
```

阅读顺序：`retrieval_debug_trace_v2.go` → `looptrace/client.go` → `contexts/governance/domain/trace.go` → 涉及的 Governance 应用服务。让 AI 扩展 Trace 时，要求它先区分实时调试、外部观测、治理审计三类数据，再决定字段放置位置，避免把供应商客户端引入领域层。

### 4.1 架构图

```mermaid
flowchart TD
  Env[环境变量 COZELOOP_*] --> Init[looptrace.InitFromEnv]
  Init --> Client[CozeLoop Client]
  Handler[检索 Handler] --> Span[StartSpan]
  Span --> Common[ApplyCommonFields]
  Common --> Remote[LoopTrace 平台]
  Span --> Headers[TraceHeaders]
  Headers --> Downstream[下游服务/模型调用]
```

### 4.2 主流程图

```mermaid
flowchart TD
  A[请求进入] --> B{LoopTrace 是否启用}
  B -->|否| C[原 ctx 继续执行]
  B -->|是| D[创建根 Span]
  D --> E[写入 service/env/user/thread/tags]
  E --> F[阶段 Span: cache/rewrite/search/rerank]
  F --> G[异常或耗时写入 Trace]
  G --> H[排障复盘]
```

链路入口在 `looptrace.InitFromEnv`，业务代码通过 `StartSpan` 创建阶段。`TraceHeaders` 让上游/下游服务可以共享同一次请求的上下文。

## 5. 本项目核心代码精读

文件：`backend/internal/observability/looptrace/client.go`

```go
func InitFromEnv() error {
	initOnce.Do(func() {
		rawEnabled := strings.TrimSpace(os.Getenv(envEnabled))
		if rawEnabled == "" {
			return
		}

		// 这里是运维开关边界：未配置或显式 false 时，不影响主链路。
		// 如果改成默认强制启用，Trace 平台异常可能拖累检索请求。
		parsedEnabled, err := strconv.ParseBool(rawEnabled)
		if err != nil {
			initErr = fmt.Errorf("parse %s failed: %w", envEnabled, err)
			return
		}
		if !parsedEnabled {
			return
		}

		serviceName = strings.TrimSpace(os.Getenv(envServiceName))
		deploymentEnv = strings.TrimSpace(os.Getenv(envDeploymentEnv))

		// SDK 读取 API Base、Workspace、Token；本层只补业务启用开关和公共维度。
		// 这样不同环境可以用配置切换，而不是改代码重新发布。
		client, err = cozeloop.NewClient(
			cozeloop.WithPromptTrace(true),
		)
		if err != nil {
			initErr = err
			return
		}

		enabled = true
		log.Printf("[CozeLoop] initialized, service=%q env=%q", serviceName, deploymentEnv)
	})

	return initErr
}
```

文件：`backend/internal/observability/looptrace/client.go`

```go
func StartSpan(ctx context.Context, name, spanType string, opts ...cozeloop.StartSpanOption) (context.Context, cozeloop.Span, bool) {
	// 这里保持“无 Trace 也能跑”的契约。
	// 下游业务必须检查第三个返回值或 span 是否为空，不能假设 Trace 一定存在。
	if !Enabled() {
		return ctx, nil, false
	}
	ctx, span := client.StartSpan(ctx, name, spanType, opts...)
	return ctx, span, true
}

func ApplyCommonFields(ctx context.Context, span cozeloop.Span, userID, threadID string, tags map[string]interface{}) {
	if span == nil {
		return
	}
	// 公共字段让不同服务、环境、用户会话可以在 Trace 平台聚合筛选。
	// 如果每个调用点自己写，字段名很容易不一致，排障时就无法统一查询。
	if serviceName != "" {
		span.SetServiceName(ctx, serviceName)
	}
	if deploymentEnv != "" {
		span.SetDeploymentEnv(ctx, deploymentEnv)
	}
	if userID != "" {
		span.SetUserID(ctx, userID)
	}
	if threadID != "" {
		span.SetThreadID(ctx, threadID)
	}
	if len(tags) > 0 {
		span.SetTags(ctx, tags)
	}
}
```

## 6. 专业字段和设计细节拆解

| 字段/函数 | 含义 | 设计意义 |
|---|---|---|
| `COZELOOP_ENABLED` | 是否启用 LoopTrace | 让生产、测试、本地可以分别控制 |
| `COZELOOP_SERVICE_NAME` | 服务名 | 用于跨服务筛选 |
| `COZELOOP_DEPLOYMENT_ENV` | 环境名 | 区分 dev/staging/prod |
| `StartSpan` | 开启阶段追踪 | 记录一个阶段的开始和结束 |
| `TraceHeaders` | 输出追踪头 | 下游服务继续同一条 Trace |
| `ApplyCommonFields` | 补公共字段 | 防止每个调用点重复写样板代码 |

对 RAG 来说，推荐的 span 划分是：`auth`、`semantic_cache`、`rewrite`、`retrieve_dense`、`retrieve_sparse`、`fusion`、`rerank`、`evidence_gate`、`cost_trace`。

## 7. 当时 AI 为什么可能会这样设计

这个模块把启用开关做成环境变量，可能是为了避免 Trace 平台成为主链路强依赖。`StartSpan` 返回 `bool`，说明设计上允许无 Trace 运行；`ApplyCommonFields` 把公共字段集中处理，说明团队希望 Trace 可查询、可聚合，而不是只留零散 span。

这符合企业系统的常见取舍：观测要尽量全，但不能因为观测系统故障导致核心检索不可用。

## 8. 如何让 AI 在本项目里复现或扩展这个功能

读代码 prompt：

```text
请阅读 `backend/internal/observability/looptrace/client.go` 和检索相关 Handler。
请先不要改代码，输出：
1. LoopTrace 当前如何启用和关闭。
2. StartSpan 的降级契约是什么。
3. 一次 RAG 检索最适合拆成哪些 span。
4. 哪些字段应该进入 tags，哪些字段不能进入 tags。
5. 如何把 trace_id 和 Admin Debug Trace 关联起来。
```

扩展 prompt：

```text
请为检索链路补阶段级 LoopTrace。
要求：
- Trace 未启用时不改变现有行为。
- 每个 span 名称稳定可枚举。
- tags 只放 tenant/kb/strategy/route 这类低敏可聚合字段。
- 错误要写入当前 span，但仍按原有错误处理返回。
- 补充人工验收步骤。
```

## 9. 如何检查 AI 写得对不对

| 检查项 | 为什么重要 |
|---|---|
| Trace 关闭时链路是否仍能跑 | 观测不能变成强依赖 |
| span 名称是否稳定 | 不稳定名称无法聚合 |
| 是否避免记录完整 query 和敏感内容 | Trace 平台可能被更多人查看 |
| 是否把上下文传给下游 | 跨服务追踪才完整 |
| 是否和指标互补 | Trace 看单次，指标看趋势 |
| 是否保留原错误处理 | 不能为了 Trace 改变业务语义 |

## 10. 常见问题和排障方法

| 症状 | 可能原因 | 查看位置 | 健康表现 |
|---|---|---|---|
| Trace 平台没有数据 | `COZELOOP_ENABLED` 未配置或为 false | 环境变量、`InitFromEnv` 日志 | 启动日志出现 initialized |
| 请求报错但 Trace 缺阶段 | 只建根 span，未拆子阶段 | 检索 Handler | 能看到 cache/search/rerank 阶段 |
| 跨服务断链 | 未传 `TraceHeaders` | 下游 HTTP/gRPC 调用处 | 同一 trace 下有多个服务 span |
| Trace 泄露敏感信息 | tags 写入完整 query/文档内容 | span tag 设置处 | tags 只含稳定业务维度 |
| 本地调试受影响 | 默认启用远端 Trace | 环境变量 | 未配置时直接跳过 |

## 11. 本节总结和练习

三个要点：

1. Trace 用来还原单次请求路径，尤其适合定位慢阶段。
2. LoopTrace 的启用必须可关闭，不能阻塞主检索链路。
3. RAG 的 span 应按阶段拆，而不是只包一个大函数。

练习：

1. 给一次 `/v1/retrieve` 设计 8 个 span，并说明每个 span 应该带哪些 tags。
2. 阅读 `client.go`，解释为什么 `StartSpan` 要返回 `bool`。
3. 让 AI 给 rerank 阶段补 Trace，然后你检查它有没有把完整 query 写入 tags。

