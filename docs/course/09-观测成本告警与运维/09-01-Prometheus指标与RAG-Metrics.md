# 09-01 Prometheus 指标与 RAG Metrics

这一节讲的是：RAG 系统上线后，团队怎样用指标知道它是否还健康。指标不是“锦上添花的报表”，而是告警、回滚、容量规划和成本治理的共同语言。

## 1. 学完这一节你应该能看懂什么

| 能力 | 对应项目文件 |
|---|---|
| 看懂 RAG 检索、入库、缓存、策略、消费者队列的指标定义 | `backend/internal/observability/metrics/rag_metrics.go` |
| 知道 Prometheus 文本格式如何对外暴露 | `backend/internal/observability/metrics/rag_metrics.go` |
| 能把检索链路里的异常映射成 `status`、`error_code`、`route` 等标签 | `backend/api/handler/kb/handler.go` |
| 能解释指标如何支撑告警中心和治理门禁 | `backend/api/handler/kb/handler_alerts.go` |
| 能从 Admin 页面理解运维视角要看的指标 | `admin/src/components/admin/dashboard-page.tsx`、`admin/src/components/admin/quality-monitor-page.tsx` |
| 能参考任务文档继续补 OpenTelemetry | `docs/docs_teach/TASK-003-opentelemetry-tracing.md` |

## 2. 先用业务场景讲清楚它为什么存在

假设今天上线了新的混合检索策略。前 30 分钟用户反馈“回答变慢了，还经常找不到资料”。如果系统没有指标，团队只能翻日志、猜代码、回滚整个版本。

有指标后，排查会变成一组更具体的问题：

| 问题 | 对应指标 |
|---|---|
| 整体请求是否变慢 | `rag_retrieve_duration_seconds` |
| 是哪条召回路线变慢 | `rag_retrieve_route_duration_seconds{route=...}` |
| 是不是结果为空变多 | `rag_retrieve_empty_reason_total` |
| 是否只有某个策略版本异常 | `rag_retrieve_strategy_total{strategy=...,release_stage=...}` |
| 语义缓存是否失效 | `rag_semantic_cache_requests_total`、`rag_semantic_cache_lookup_duration_seconds` |
| 入库队列是否积压 | `rag_consumer_backlog`、`rag_consumer_pending`、`rag_consumer_lag` |

企业级 RetrievalOps 平台需要的不是“请求量曲线”一个指标，而是能回答“哪里坏了、影响谁、该不该回滚”的指标体系。

## 3. 先补齐必须懂的基础概念

| 概念 | 通俗解释 | 项目里的名字 |
|---|---|---|
| 指标（metric） | 被系统持续记录的数值，如请求数、耗时、命中数 | `prometheus.CounterVec`、`prometheus.HistogramVec` |
| 计数器（counter） | 只增不减，适合记录请求总数、错误总数 | `rag_retrieve_requests_total` |
| 直方图（histogram） | 统计一组耗时或数量的分布，适合算 P95 | `rag_retrieve_duration_seconds` |
| 标签（label） | 指标的维度，如 `status=success` | `status`、`error_code`、`route` |
| P95 | 95% 请求都快于这个耗时，用来衡量尾延迟 | 由 Prometheus 根据 histogram 计算 |
| 空结果原因 | 检索没返回结果时的归因 | `empty_reason` |
| 路线（route） | dense、hybrid、semantic_cache 等召回来源 | `route` |

一个关键原则：标签不能随便塞高基数字段。比如 `request_id` 每次都不同，如果放进 Prometheus label，会让指标维度爆炸。项目里选择 `status`、`error_code`、`route`、`strategy` 这类有限集合，就是为了让指标可聚合。

## 4. 本项目真实功能链路总览

### 4.0 DDD 重构后的观测与治理边界

Prometheus 指标采集仍是平台级基础设施，真实实现位于 `internal/observability/metrics`；Governance 上下文不会替代计数器和直方图，而是把运行数据聚合为发布/验收门禁。阅读时要区分“观测信号”和“治理决策”。

| 责任 | 当前代码 |
|---|---|
| RAG 指标定义与记录 | `backend/internal/observability/metrics/rag_metrics.go` |
| Handler/Consumer 埋点 | `backend/api/handler/kb/handler.go`、`backend/internal/ragqueue/consumer.go` |
| 治理门应用服务 | `backend/internal/contexts/governance/application/gate_service.go` |
| 指标数据聚合适配 | `backend/internal/contexts/governance/infrastructure/gate_data_collector.go` |
| 治理指标契约 | `backend/internal/contexts/governance/domain/metric.go`、`gate.go` |

```mermaid
flowchart LR
  A[请求与入库埋点] --> B[Prometheus RAG Metrics]
  A --> C[业务日志/DAO 数据]
  C --> D[GateDataCollector]
  D --> E[Governance GateService]
  E --> F[门禁结果/派生告警]
```

建议先读 `rag_metrics.go` 理解实时指标，再读 `gate_data_collector.go` 理解治理门使用了哪些持久化数据，最后读 `gate_service.go`。AI 提示词必须要求它说明数据来源、时间窗和聚合口径，不能把 Prometheus 指标与 Governance 门禁字段当成同一份数据。

### 4.1 架构图

```mermaid
flowchart TD
  R[检索/入库/缓存/策略代码] --> M[metrics 观测函数]
  M --> P[Prometheus Collector]
  P --> H[PrometheusHandler]
  H --> S[/metrics 文本输出]
  S --> A[告警规则]
  S --> D[Dashboard/运维面板]
  A --> G[治理门禁与回滚判断]
```

### 4.2 主流程图

```mermaid
flowchart TD
  A[一次检索请求开始] --> B[记录开始时间]
  B --> C{链路是否成功}
  C -->|成功| D[ObserveRetrieve success]
  C -->|失败| E[ObserveRetrieve error + error_code]
  D --> F[记录 result_count]
  E --> G[IncError retrieve]
  F --> H[Prometheus 聚合耗时和数量分布]
  G --> H
  H --> I[告警/回滚/复盘使用]
```

链路起点通常在业务处理函数里，终点是 `metrics.PrometheusHandler` 暴露的文本。Prometheus 抓取后，告警规则和 Dashboard 才能消费这些数据。

## 5. 本项目核心代码精读

文件：`backend/internal/observability/metrics/rag_metrics.go`

```go
func ObserveRetrieve(duration time.Duration, status, errorCode string, resultCount int) {
	registerCollectors()

	// 这里是检索请求主链路的统一指标入口。
	// status 和 error_code 会被告警与回滚规则聚合，所以必须是有限、稳定、可枚举的值。
	s := sanitizeLabel(status, "unknown")
	e := sanitizeLabel(errorCode, "none")

	// Counter 负责回答“发生了多少次”，后续可以按错误码计算错误率。
	retrieveRequestsTotal.WithLabelValues(s, e).Inc()

	// Histogram 负责回答“慢不慢”，Prometheus 可以基于 bucket 计算 P95/P99。
	retrieveDuration.WithLabelValues(s).Observe(duration.Seconds())

	// resultCount 让空结果率和召回数量分布可以被观察。
	// 如果去掉它，质量问题会退化成只能看日志，无法做趋势告警。
	if resultCount >= 0 {
		retrieveResultCount.Observe(float64(resultCount))
	}

	// 错误指标被单独汇总到 rag_errors_total。
	// 下游告警不用理解每条业务链路，只需要按 scope/error_code 聚合。
	if e != "none" {
		errorTotal.WithLabelValues("retrieve", e).Inc()
	}
}
```

这段代码的设计重点是“业务链路不直接操作 Prometheus collector”，而是调用语义化函数。这样以后新增 OpenTelemetry、日志采样或远端指标系统时，不需要把所有业务代码翻一遍。

文件：`backend/internal/observability/metrics/rag_metrics.go`

```go
func PrometheusHandler(ctx context.Context, c *app.RequestContext) {
	registerCollectors()
	mfs, err := prometheus.DefaultGatherer.Gather()
	if err != nil {
		c.SetStatusCode(500)
		c.Header("Content-Type", "text/plain; charset=utf-8")
		_, _ = c.Write([]byte("failed to gather prometheus metrics"))
		return
	}

	var buf bytes.Buffer
	encoder := expfmt.NewEncoder(&buf, expfmt.FmtText)
	for _, mf := range mfs {
		if encodeErr := encoder.Encode(mf); encodeErr != nil {
			c.SetStatusCode(500)
			c.Header("Content-Type", "text/plain; charset=utf-8")
			_, _ = c.Write([]byte("failed to encode prometheus metrics"))
			return
		}
	}

	// 这里输出 Prometheus 0.0.4 文本格式。
	// 如果 Content-Type 或编码不正确，Prometheus 抓取可能失败，告警也会失去数据源。
	c.SetStatusCode(200)
	c.Header("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	_, _ = c.Write(buf.Bytes())
}
```

## 6. 专业字段和设计细节拆解

| 字段/指标 | 含义 | 常见误解 |
|---|---|---|
| `status` | 本次链路成功还是失败 | 不要放 HTTP 原始状态文本，保持稳定枚举 |
| `error_code` | 失败原因 | 不要把完整错误消息放进 label |
| `route` | dense、hybrid、semantic_cache 等路线 | route 是召回来源，不等于策略版本 |
| `strategy` | 当前生效策略 | 策略可以包含多条 route |
| `release_stage` | internal、canary、full 等发布阶段 | 用来判断是否只影响灰度流量 |
| `empty_reason` | 空结果原因 | 空结果不是错误，但它是质量风险 |
| `consumer_lag` | Redis Stream 消费滞后 | 入库积压会影响新知识可检索性 |

指标设计最容易犯的错是把“调试字段”当成“聚合维度”。`request_id`、完整 query、文档标题适合日志和 Trace，不适合 Prometheus label。

## 7. 当时 AI 为什么可能会这样设计

这个指标模块把 collector 初始化、标签清洗和业务观测函数放在一起，可能是为了三个目标：

1. 让业务代码调用 `ObserveRetrieve` 这类函数，不直接依赖 Prometheus 细节。
2. 用 `sanitizeLabel` 控制标签格式，减少 label 不规范导致的查询混乱。
3. 把检索、入库、缓存、消费者队列放进同一个观测模块，便于告警中心和 Dashboard 统一消费。

它不是最复杂的可观测性平台，但已经具备企业级 RAG 运维的几个关键锚点：错误率、延迟、空结果率、缓存命中率、队列积压、策略发布状态。

## 8. 如何让 AI 在本项目里复现或扩展这个功能

可以这样给 AI 下任务：

```text
请先阅读 `backend/internal/observability/metrics/rag_metrics.go`、检索 Handler 和告警 Handler。
不要先改代码。请输出：
1. 当前已有 RAG 指标清单。
2. 每个指标对应的业务问题。
3. 哪些标签是稳定低基数，哪些字段不能作为 label。
4. 如果我要给 rerank fallback 增加指标，应该新增哪个 Observe 函数、在哪些调用点打点、如何测试。
5. 如果指标异常，应该如何支撑告警和回滚。
```

扩展实现 prompt：

```text
请在保持现有 `metrics` 包风格的前提下，为 rerank fallback 增加指标。
要求：
- 不引入高基数 label。
- 新增语义化 Observe 函数，不让业务代码直接操作 collector。
- 补充单元测试或至少提供可验证的 Prometheus 文本输出样例。
- 说明该指标如何被告警中心使用。
```

## 9. 如何检查 AI 写得对不对

| 检查项 | 为什么重要 |
|---|---|
| 是否使用 `registerCollectors()` | 避免测试或启动顺序导致 collector 未初始化 |
| label 是否低基数 | 防止 Prometheus 存储和查询被打爆 |
| 是否区分 `route` 和 `strategy` | 防止定位错误：路线慢不等于策略坏 |
| 是否记录失败 `error_code` | 告警需要按原因聚合 |
| 是否保留空结果指标 | 空结果是 RAG 质量问题，不一定是异常 |
| 是否有 Prometheus handler 输出 | 指标只有被抓取才有运维价值 |
| 是否能被告警规则消费 | 指标不是为了好看，是为了决策 |

## 10. 常见问题和排障方法

| 症状 | 可能原因 | 查看位置 | 修复成功的表现 |
|---|---|---|---|
| Dashboard 没数据 | `/metrics` 没注册路由或抓取失败 | `PrometheusHandler`、路由注册 | Prometheus 能看到 `rag_` 前缀指标 |
| 指标维度暴涨 | 把 query/request_id 放进 label | 新增 collector 定义 | label 集合回到稳定范围 |
| 错误率看不到 | 失败分支没有调用 Observe | 检索 Handler 的 defer/错误分支 | `rag_errors_total` 随失败递增 |
| 空结果无法告警 | 没记录 `empty_reason` | `ObserveRetrieveEmptyReason` 调用点 | 空结果原因按策略可聚合 |
| 缓存问题定位不了 | 只记录整体延迟，没有缓存命中指标 | `ObserveSemanticCacheLookup` | 能区分 hit/miss/disabled |

## 11. 本节总结和练习

三个要点：

1. RAG 指标要围绕质量、延迟、成本和稳定性设计。
2. Prometheus label 必须稳定、低基数、能聚合。
3. 指标最终要服务告警、回滚和复盘，不是只服务 Dashboard。

练习：

1. 阅读 `rag_metrics.go`，列出所有 `rag_retrieve_` 指标并写出它们回答的问题。
2. 找到检索链路里调用指标的位置，判断失败分支是否也会记录。
3. 让 AI 为“rerank 超时 fallback”设计一组指标，然后你用本节清单审查它有没有高基数 label。

