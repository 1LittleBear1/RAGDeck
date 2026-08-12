// Package benchmark 提供 Milvus 索引参数基准测试能力。
//
// 主要能力：
//   - 定义索引 profile 和查询用例的数据结构
//   - 执行多 profile 批量基准测试，采集召回率与延迟指标
//   - 生成优化建议与回滚方案
//
// 典型使用场景：在 RAG 检索链路中对比不同索引参数（HNSW/IVF）的召回率与延迟表现。
package benchmark

import "time"

// IndexFamily 索引族类型，区分 HNSW 和 IVF_FLAT 两种索引构建策略。
type IndexFamily string

const (
	IndexFamilyHNSW IndexFamily = "HNSW"      // HNSW 图索引，适用于高召回场景
	IndexFamilyIVF  IndexFamily = "IVF_FLAT"  // IVF_FLAT 倒排索引，适用于低内存场景
)

// QueryCase 单条查询用例，包含查询文本、期望返回条数和相关文档 ID 列表。
type QueryCase struct {
	ID          string   `json:"id"`
	Query       string   `json:"query"`
	TopK        int      `json:"top_k"`
	RelevantIDs []string `json:"relevant_ids"`
}

// HNSWParams HNSW 索引参数，控制图构建与搜索行为。
type HNSWParams struct {
	M              int `json:"m"`
	EfConstruction int `json:"ef_construction"`
	EfSearch       int `json:"ef_search"`
}

// IVFParams IVF_FLAT 索引参数，控制聚类分片数与搜索探测数。
type IVFParams struct {
	NList  int `json:"nlist"`
	NProbe int `json:"nprobe"`
}

// IndexProfile 索引参数配置档案，描述一个完整的索引构建与搜索参数组合。
type IndexProfile struct {
	Name       string      `json:"name"`
	Label      string      `json:"label"`
	Family     IndexFamily `json:"family"`
	MetricType string      `json:"metric_type"`
	IsBaseline bool        `json:"is_baseline"`
	Notes      string      `json:"notes,omitempty"`
	HNSW       *HNSWParams `json:"hnsw,omitempty"`
	IVF        *IVFParams  `json:"ivf,omitempty"`
}

// QueryMetrics 单条查询的度量结果，包含延迟和各项召回质量指标。
type QueryMetrics struct {
	QueryID    string        `json:"query_id"`
	Query      string        `json:"query"`
	TopK       int           `json:"top_k"`
	Latency    time.Duration `json:"latency"`
	RecallAtK  float64       `json:"recall_at_k"`
	MRR        float64       `json:"mrr"`
	NDCG       float64       `json:"ndcg"`
	ResultIDs  []string      `json:"result_ids"`
	RelevantID []string      `json:"relevant_ids"`
}

// ResourceUsage 基准测试运行期间的进程资源消耗快照，包含 CPU 时间和堆内存指标。
type ResourceUsage struct {
	ProcessCPUUserMS   int64   `json:"process_cpu_user_ms"`
	ProcessCPUSystemMS int64   `json:"process_cpu_system_ms"`
	HeapAllocMB        float64 `json:"heap_alloc_mb"`
	HeapSysMB          float64 `json:"heap_sys_mb"`
}

// AggregateMetrics 所有查询用例的聚合度量，包含平均召回率、延迟分位数和资源消耗。
type AggregateMetrics struct {
	RecallAtK    float64       `json:"recall_at_k"`
	MRR          float64       `json:"mrr"`
	NDCG         float64       `json:"ndcg"`
	P50LatencyMS float64       `json:"p50_latency_ms"`
	P95LatencyMS float64       `json:"p95_latency_ms"`
	AvgLatencyMS float64       `json:"avg_latency_ms"`
	TotalLatency time.Duration `json:"total_latency"`
	Resources    ResourceUsage `json:"resources"`
}

// ProfileResult 单个索引配置档案的基准测试结果，包含聚合指标和逐条查询明细。
type ProfileResult struct {
	Profile IndexProfile     `json:"profile"`
	Metrics AggregateMetrics `json:"metrics"`
	Queries []QueryMetrics   `json:"queries"`
}

// Recommendation 索引优化建议，包含推荐 profile、基线对比、风险说明和回滚步骤。
type Recommendation struct {
	RecommendedProfile string   `json:"recommended_profile"`
	BaselineProfile    string   `json:"baseline_profile"`
	Reasons            []string `json:"reasons"`
	Risks              []string `json:"risks"`
	RollbackSteps      []string `json:"rollback_steps"`
}

// Report 基准测试完整报告，包含所有 profile 的测试结果和优化建议。
type Report struct {
	DatasetSize     int             `json:"dataset_size"`
	GeneratedAt     time.Time       `json:"generated_at"`
	Results         []ProfileResult `json:"results"`
	Recommendation  Recommendation  `json:"recommendation"`
	ProfilesScanned []string        `json:"profiles_scanned"`
}
