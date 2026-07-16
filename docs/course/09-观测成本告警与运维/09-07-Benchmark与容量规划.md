# 09-07 Benchmark 与容量规划

这一节讲怎么用 benchmark 做容量规划。Evaluation 更关注结果质量，Benchmark 更关注性能、资源和索引参数取舍。企业 RAG 上线后，两者都要有。

## 1. 学完这一节你应该能看懂什么

| 能力 | 对应项目文件 |
|---|---|
| 看懂 benchmark 命令入口 | `backend/cmd/retrieval-benchmark/main.go` |
| 看懂 benchmark Runner 如何执行多组 profile | `backend/internal/milvus/benchmark/runner.go` |
| 看懂 benchmark 数据结构 | `backend/internal/milvus/benchmark/types.go` |
| 看懂默认索引 profile | `backend/internal/milvus/benchmark/profiles.go` |
| 看懂报告模板 | `backend/docs/rag/kb-l6-index-benchmark-report-template.md` |
| 区分 benchmark 和 evaluation | `backend/cmd/retrieval-eval` |

## 2. 先用业务场景讲清楚它为什么存在

团队准备把知识库从 10 万 chunk 扩到 1000 万 chunk。只看离线质量评测是不够的，因为线上还会遇到：

1. P95 延迟是否还能接受。
2. HNSW/IVF 参数哪个更适合。
3. 高召回 profile 会不会吃掉太多内存。
4. 扩容前需要多少 Milvus 资源。
5. 候选索引能否安全切换。

Benchmark 的任务是把这些问题变成可比较的数据：Recall@K、MRR、nDCG、P50/P95、CPU、内存、推荐 profile 和回滚步骤。

## 3. 先补齐必须懂的基础概念

| 概念 | 通俗解释 | 项目里的字段 |
|---|---|---|
| Benchmark | 测性能和资源的基准测试 | `retrieval-benchmark` |
| Evaluation | 测答案或召回质量的评测 | `retrieval-eval` |
| Profile | 一组索引参数方案 | `IndexProfile` |
| Recall@K | 前 K 条里命中相关结果的比例 | `RecallAtK` |
| MRR | 第一个相关结果越靠前越好 | `MRR` |
| nDCG | 排序质量指标 | `NDCG` |
| P95 延迟 | 95% 查询快于该值 | `P95LatencyMS` |
| Warmup | 正式计时前预热 | `Runner.Warmup` |

Benchmark 不等于“跑得越快越好”。如果低延迟来自牺牲召回，就可能让 RAG 回答质量下降。

## 4. 本项目真实功能链路总览

### 4.0 DDD 重构后的 Benchmark 与治理关系

Benchmark 仍是 Milvus 运维工具，不属于 Governance 领域实现。它产出容量和性能证据；Governance 的 `GateDataCollector` 与 `GateService` 则基于线上时间窗数据做发布/验收门禁。离线压测结果可以支持决策，但当前代码不能被描述为“Benchmark Runner 直接调用 GateService”。

| 责任 | 当前代码 |
|---|---|
| 压测模型与执行器 | `backend/internal/milvus/benchmark/types.go`、`runner.go` |
| 压测档位 | `backend/internal/milvus/benchmark/profiles.go` |
| 命令入口 | `backend/cmd/retrieval-benchmark/main.go` |
| 治理门计算 | `backend/internal/contexts/governance/application/gate_service.go` |
| 线上数据聚合 | `backend/internal/contexts/governance/infrastructure/gate_data_collector.go` |
| 治理领域指标 | `backend/internal/contexts/governance/domain/metric.go`、`gate.go` |

```mermaid
flowchart LR
  A[Benchmark Profile] --> B[Runner]
  B --> C[吞吐/延迟/资源报告]
  C -.人工或流水线证据.-> D[容量规划与发布评审]
  E[线上业务数据] --> F[GateDataCollector]
  F --> G[GateService]
  G --> D
```

建议阅读顺序：`profiles.go` → `types.go` → `runner.go` → 命令入口；再单独阅读 `gate_data_collector.go` 和 `gate_service.go`，对比离线压测与线上门禁口径。AI 提示词应明确要求标注数据来源，除非源码新增了显式调用，否则不能画出 Benchmark 自动触发 Governance 门禁的实线调用关系。

### 4.1 架构图

```mermaid
flowchart TD
  Cmd[retrieval-benchmark main.go] --> Config[加载 config]
  Cmd --> Dataset[加载 QueryCase 数据集]
  Cmd --> Profiles[加载 IndexProfile]
  Profiles --> Harness[MilvusProfileHarness]
  Harness --> Runner[benchmark.Runner]
  Runner --> Report[JSON/Markdown 报告]
  Report --> Lifecycle[Index Lifecycle 切换决策]
```

### 4.2 主流程图

```mermaid
flowchart TD
  A[读取 profiles] --> B[校验参数]
  B --> C[应用索引 profile]
  C --> D[创建 Searcher]
  D --> E[Warmup 预热]
  E --> F[逐条 QueryCase 搜索]
  F --> G[计算 Recall/MRR/nDCG/Latency]
  G --> H[聚合 P50/P95/资源]
  H --> I[生成推荐与回滚步骤]
```

## 5. 本项目核心代码精读

文件：`backend/cmd/retrieval-benchmark/main.go`

```go
func main() {
	configPath := flag.String("config", "config.yaml", "Path to backend config file")
	datasetPath := flag.String("dataset", "scripts/evaluation/index_benchmark_dataset.example.json", "Benchmark dataset JSON path")
	profilesPath := flag.String("profiles", "", "Optional profile JSON path")
	outputPrefix := flag.String("output", "docs/index-benchmark-report", "Output file prefix without extension")
	collection := flag.String("collection", "", "Override collection name")
	flag.Parse()

	cfg, err := config.LoadConfig(*configPath)
	exitIfErr(err)

	ctx := context.Background()
	manager, err := milvus.InitMilvusManager(ctx, cfg)
	exitIfErr(err)
	defer manager.Close()

	profiles := benchmark.DefaultProfiles()
	if *profilesPath != "" {
		// profiles 文件让团队可以在不改代码的情况下扫描不同索引参数。
		// 这对容量规划很重要，因为参数试验通常需要多轮。
		profiles, err = benchmark.LoadProfiles(*profilesPath)
		exitIfErr(err)
	}

	targetCollection := cfg.Milvus.CollectionName
	if *collection != "" {
		targetCollection = *collection
	}

	dataset, err := benchmark.LoadDataset(*datasetPath)
	exitIfErr(err)

	baseRetriever := &milvusRetriever.RetrieverConfig{
		Client:       manager.Client,
		Collection:   targetCollection,
		VectorField:  "vector",
		OutputFields: []string{"id", "content", "metadata"},
		MetricType:   entity.MetricType(cfg.Milvus.MetricType),
		TopK:         cfg.Milvus.TopK,
		Embedding:    manager.EmbeddingService.GetEmbedder(),
	}
	harness := &benchmark.MilvusProfileHarness{
		Client:        manager.Client,
		Collection:    targetCollection,
		VectorField:   "vector",
		IndexName:     benchmark.DefaultIndexName,
		BaseRetriever: baseRetriever,
	}

	// Runner 会对同一 dataset 跑多组 profile，保证 profile 之间可以横向比较。
	runner := &benchmark.Runner{
		Factory: harness.SearcherFactory(),
		Applier: harness,
		Warmup:  1,
	}
	report, err := runner.Run(ctx, dataset, profiles)
	exitIfErr(err)

	jsonPath := *outputPrefix + ".json"
	mdPath := *outputPrefix + ".md"
	exitIfErr(benchmark.SaveReportJSON(jsonPath, report))
	exitIfErr(benchmark.SaveReportMarkdown(mdPath, report))
}
```

文件：`backend/internal/milvus/benchmark/runner.go`

```go
func (r *Runner) Run(ctx context.Context, dataset []QueryCase, profiles []IndexProfile) (*Report, error) {
	if len(dataset) == 0 {
		return nil, fmt.Errorf("benchmark dataset is empty")
	}
	if len(profiles) == 0 {
		return nil, fmt.Errorf("benchmark profiles are empty")
	}
	if r.Factory == nil {
		return nil, fmt.Errorf("searcher factory is required")
	}

	results := make([]ProfileResult, 0, len(profiles))
	scanned := make([]string, 0, len(profiles))

	for _, profile := range profiles {
		if err := ValidateProfile(profile); err != nil {
			return nil, err
		}
		if r.Applier != nil {
			// 这里是真正改变候选索引参数的地方。
			// 如果直接跳过 ApplyProfile，报告可能比较的不是目标参数，而是同一个线上索引。
			if err := r.Applier.ApplyProfile(ctx, profile); err != nil {
				return nil, fmt.Errorf("apply profile %s: %w", profile.Name, err)
			}
		}
		searcher, err := r.Factory(profile)
		if err != nil {
			return nil, fmt.Errorf("create searcher for %s: %w", profile.Name, err)
		}

		for i := 0; i < r.Warmup && i < len(dataset); i++ {
			_, _ = searcher.Search(ctx, dataset[i].Query, normalizedTopK(dataset[i]))
		}

		before := captureResourceSnapshot()
		queryMetrics := make([]QueryMetrics, 0, len(dataset))
		latencies := make([]time.Duration, 0, len(dataset))
		totalLatency := time.Duration(0)

		for _, item := range dataset {
			topK := normalizedTopK(item)
			start := time.Now()
			resultIDs, err := searcher.Search(ctx, item.Query, topK)
			latency := time.Since(start)
			if err != nil {
				return nil, fmt.Errorf("profile %s query %s failed: %w", profile.Name, item.ID, err)
			}

			// 每条 query 同时记录质量和延迟。
			// 容量规划不能只看平均耗时，也不能只看 Recall。
			queryMetrics = append(queryMetrics, QueryMetrics{
				QueryID:    item.ID,
				Query:      item.Query,
				TopK:       topK,
				Latency:    latency,
				RecallAtK:  computeRecallAtK(item.RelevantIDs, resultIDs, topK),
				MRR:        computeMRR(item.RelevantIDs, resultIDs, topK),
				NDCG:       computeNDCG(item.RelevantIDs, resultIDs, topK),
				ResultIDs:  resultIDs,
				RelevantID: item.RelevantIDs,
			})
			latencies = append(latencies, latency)
			totalLatency += latency
		}
		after := captureResourceSnapshot()

		results = append(results, ProfileResult{
			Profile: profile,
			Metrics: aggregateQueryMetrics(queryMetrics, latencies, totalLatency, before, after),
			Queries: queryMetrics,
		})
		scanned = append(scanned, profile.Name)
	}

	SortResults(results)
	report := &Report{
		DatasetSize:     len(dataset),
		GeneratedAt:     time.Now(),
		Results:         results,
		ProfilesScanned: scanned,
	}
	report.Recommendation = BuildRecommendation(results)
	return report, nil
}
```

## 6. 专业字段和设计细节拆解

| 字段 | 含义 | 决策用途 |
|---|---|---|
| `IndexFamilyHNSW` | 图索引，通常召回好、内存较高 | 高质量检索 |
| `IndexFamilyIVF` | 聚类倒排，可能更省资源 | 大规模低延迟 |
| `M` | HNSW 图连接数 | 越大召回可能更好，资源更高 |
| `EfSearch` | HNSW 搜索宽度 | 越大召回更高，延迟更高 |
| `NList` | IVF 聚类数量 | 影响召回和构建 |
| `NProbe` | IVF 查询探测簇数 | 越大召回更高，延迟更高 |
| `Warmup` | 预热查询数 | 降低冷启动噪声 |
| `RollbackSteps` | 回滚步骤 | 报告要能指导上线失败后的恢复 |

## 7. 当时 AI 为什么可能会这样设计

Runner 把 `SearcherFactory` 和 `ProfileApplier` 抽成接口，可能是为了让 benchmark 既能跑真实 Milvus，也能在测试中用 fake searcher。报告里同时输出 recommendation、risks、rollback_steps，说明它不仅是性能脚本，而是要服务索引生命周期决策。

默认 profile 同时包含 HNSW 和 IVF，是为了让课程展示“质量、延迟、资源”的取舍，而不是只调一个参数。

## 8. 如何让 AI 在本项目里复现或扩展这个功能

读代码 prompt：

```text
请阅读 `backend/cmd/retrieval-benchmark/main.go`、`backend/internal/milvus/benchmark`。
请输出：
1. benchmark 的输入、执行、输出分别是什么。
2. `QueryCase`、`IndexProfile`、`ProfileResult`、`Report` 的关系。
3. Benchmark 和 Evaluation 的区别。
4. 默认 profiles 的参数取舍。
5. 如何把 benchmark report 接入 Index Lifecycle 切换门禁。
```

扩展 prompt：

```text
请为 benchmark 报告增加容量规划建议。
要求：
- 基于 P95、QPS 目标、CPU/Heap 资源估算扩容建议。
- 不改变现有 JSON 字段语义，可以新增 `capacity_plan`。
- Markdown 报告要包含风险和回滚步骤。
- 补充 Runner 单元测试。
```

## 9. 如何检查 AI 写得对不对

| 检查项 | 为什么重要 |
|---|---|
| 是否同一 dataset 比较多组 profile | 横向对比才公平 |
| 是否先 ApplyProfile | 否则 profile 结果不可信 |
| 是否记录 P95 而不只平均值 | 线上用户受尾延迟影响 |
| 是否保留质量指标 | 低延迟不能牺牲召回 |
| 是否有资源快照 | 容量规划需要 CPU/内存 |
| 是否输出回滚步骤 | Benchmark 要服务上线决策 |

## 10. 常见问题和排障方法

| 症状 | 可能原因 | 查看位置 | 成功修复 |
|---|---|---|---|
| benchmark 报 dataset empty | 数据集文件为空或路径错 | `LoadDataset`、命令参数 | dataset 有 query 和 relevant_ids |
| 所有 profile 结果一样 | 未真正应用 profile | `ApplyProfile` | 不同 profile 指标有差异 |
| P95 偶发很高 | 冷启动或样本太少 | Warmup、数据集规模 | 增加预热和样本 |
| 推荐 profile 质量高但很慢 | recommendation 权重未覆盖延迟约束 | `BuildRecommendation` | 报告标出风险或 gate 拒绝 |
| 无法用于容量规划 | 缺资源指标 | `captureResourceSnapshot` | 报告有 CPU/Heap |

## 11. 本节总结和练习

三个要点：

1. Evaluation 看质量，Benchmark 看性能、资源和索引参数取舍。
2. Benchmark 报告要能指导上线、容量规划和回滚。
3. Index Lifecycle 的切换决策应该参考 benchmark，而不是只看单次 smoke。

练习：

1. 阅读 `DefaultProfiles`，解释每个 profile 的取舍。
2. 用 Mermaid 画出 `Runner.Run` 的执行流程。
3. 让 AI 设计 `capacity_plan` 字段，你检查它是否同时考虑 P95、QPS、CPU/内存和回滚。
