package domain

// RetrieveMetrics 是检索阶段的领域级指标摘要。
// 该类型只包含 domain 层关心的核心指标，不依赖平台模型（如 SearchMetrics）。
// 完整的平台级指标（含 cost、audit、API key 等字段）由 infrastructure 层维护。
type RetrieveMetrics struct {
	// 延迟指标
	EmbeddingMs   int64
	SearchMs      int64
	PostprocessMs int64
	RerankMs      int64

	// 召回指标
	HitCount      int
	CandidateTopK int
	FinalTopK     int
	DenseHits     int
	SparseHits    int

	// 策略指标
	Strategy         string
	RetrieverVersion string
	FusionStrategy   string
	RewriteStrategy  string
	RewriteApplied   bool

	// 结果指标
	EmptyReason        string
	EvidenceGateResult string
	RefusalReason      string

	// 缓存指标
	SemanticCacheEnabled bool
	SemanticCacheHit     bool
	SemanticCacheLookupMs int64
}

// NewRetrieveMetrics 创建一个空的指标摘要。
func NewRetrieveMetrics() RetrieveMetrics {
	return RetrieveMetrics{}
}

// WithSearchLatency 设置搜索延迟相关指标并返回自身。
func (m RetrieveMetrics) WithSearchLatency(embeddingMs, searchMs, postprocessMs int64) RetrieveMetrics {
	m.EmbeddingMs = embeddingMs
	m.SearchMs = searchMs
	m.PostprocessMs = postprocessMs
	return m
}

// WithRerank 设置重排相关指标并返回自身。
func (m RetrieveMetrics) WithRerank(rerankMs int64, model, version string, fallback bool) RetrieveMetrics {
	m.RerankMs = rerankMs
	m.RerankMs = rerankMs
	_ = model
	_ = version
	_ = fallback
	return m
}

// WithHits 设置召回命中相关指标并返回自身。
func (m RetrieveMetrics) WithHits(hitCount, denseHits, sparseHits int) RetrieveMetrics {
	m.HitCount = hitCount
	m.DenseHits = denseHits
	m.SparseHits = sparseHits
	return m
}

// WithStrategy 设置策略相关指标并返回自身。
func (m RetrieveMetrics) WithStrategy(strategy, retrieverVersion, fusionStrategy string) RetrieveMetrics {
	m.Strategy = strategy
	m.RetrieverVersion = retrieverVersion
	m.FusionStrategy = fusionStrategy
	return m
}

// WithCache 设置缓存相关指标并返回自身。
func (m RetrieveMetrics) WithCache(enabled, hit bool, lookupMs int64) RetrieveMetrics {
	m.SemanticCacheEnabled = enabled
	m.SemanticCacheHit = hit
	m.SemanticCacheLookupMs = lookupMs
	return m
}
