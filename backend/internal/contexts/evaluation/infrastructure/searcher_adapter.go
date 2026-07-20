// Package infrastructure 提供评估层检索适配器，将 domain.Searcher 接口
// 桥接到 Milvus retrieval 检索服务。
package infrastructure

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"interview-agents/internal/config"
	"interview-agents/internal/contexts/evaluation/domain"
	"interview-agents/internal/milvus"
	"interview-agents/internal/milvus/retrieval"

	"github.com/cloudwego/eino/schema"
)

// DefaultEvalRunExecutor 默认评估运行执行器，构建 Runner 并执行评估。
type DefaultEvalRunExecutor struct{}

// NewEvalRunExecutor 创建默认评估运行执行器。
func NewEvalRunExecutor() domain.EvalRunExecutor {
	return &DefaultEvalRunExecutor{}
}

// Execute 执行评估运行，构建 Searcher 工厂并调用 domain.Runner。
func (e *DefaultEvalRunExecutor) Execute(ctx context.Context, spec domain.RunExecutionSpec, dataset []domain.DatasetCase) (*domain.Report, error) {
	manager, err := milvus.GetMilvusManager()
	if err != nil {
		return nil, err
	}

	cfg := &config.Global
	runner := &domain.Runner{
		Factory: func(profile domain.StrategyProfile) (domain.Searcher, error) {
			return buildSearcher(cfg, manager, profile, cfg.Milvus.CollectionName)
		},
	}
	return runner.Run(ctx, dataset, spec.Profiles, spec.GateThresholds, spec.BaselineProfile, spec.CandidateProfile)
}

// retrievalSearcher 检索搜索器适配器，实现 domain.Searcher 接口。
// 根据策略配置选择 dense 或 hybrid 模式执行检索。
type retrievalSearcher struct {
	profile    domain.StrategyProfile
	retriever  *retrieval.RetrieverService
	hybrid     *retrieval.HybridRetriever
	collection string
	timeout    time.Duration
}

// buildSearcher 根据策略配置构建检索搜索器。
// hybrid 模式下配置 DenseWeight/SparseWeight/DynamicTopK/Reranker/QueryRewriter 等参数。
func buildSearcher(cfg *config.Config, manager *milvus.MilvusManager, profile domain.StrategyProfile, collection string) (domain.Searcher, error) {
	searcher := &retrievalSearcher{
		profile:    profile,
		retriever:  manager.GetRetrieverService(),
		collection: collection,
		timeout:    time.Duration(cfg.RAG.Thresholds.RetrieveTimeoutMS) * time.Millisecond,
	}
	if searcher.timeout <= 0 {
		searcher.timeout = 3 * time.Second
	}

	if strings.EqualFold(profile.Mode, "hybrid") {
		candidateTopK := cfg.RAG.Phase2.CandidateTopK
		if candidateTopK <= 0 {
			candidateTopK = cfg.Milvus.TopK * 2
		}
		if profile.CandidateTopK > 0 {
			candidateTopK = profile.CandidateTopK
		}
		denseWeight := cfg.RAG.Phase2.HybridDenseWeight
		if profile.DenseWeight > 0 {
			denseWeight = profile.DenseWeight
		}
		sparseWeight := cfg.RAG.Phase2.HybridSparseWeight
		if profile.SparseWeight > 0 {
			sparseWeight = profile.SparseWeight
		}
		hybridConfig := &retrieval.HybridRetrieverConfig{
			CandidateTopK: candidateTopK,
			DenseWeight:   denseWeight,
			SparseWeight:  sparseWeight,
			SparseConfig: &retrieval.SparseRetrieverConfig{
				DefaultTopK: candidateTopK,
			},
			DynamicTopK: retrieval.DynamicTopKConfig{
				Enabled:         profile.EnableDynamicTopK,
				MinTopK:         fallbackInt(profile.MinTopK, cfg.RAG.Phase2.MinTopK),
				MaxTopK:         fallbackInt(profile.MaxTopK, cfg.RAG.Phase2.MaxTopK),
				TokenBudget:     fallbackInt(profile.TokenBudget, cfg.RAG.Phase2.TokenBudget),
				MinAnswerChunks: fallbackInt(profile.MinAnswerChunks, cfg.RAG.Phase2.MinAnswerChunks),
			},
		}
		hybridConfig.RerankerImpl = retrieval.NewJaccardReranker(&retrieval.JaccardRerankerConfig{
			TopK:      candidateTopK,
			ModelName: retrieval.DefaultRerankModelJaccardV1,
			Version:   retrieval.DefaultRerankVersion,
		})
		if profile.EnableAdvancedRerank {
			timeout := time.Duration(fallbackInt(profile.RerankTimeoutMS, cfg.RAG.Phase2.RerankTimeoutMS)) * time.Millisecond
			modelName := strings.TrimSpace(profile.RerankModel)
			if modelName == "" {
				modelName = cfg.RAG.Phase2.RerankModel
			}
			hybridConfig.RerankerImpl = retrieval.NewConfigurableReranker(
				modelName,
				timeout,
				retrieval.NewJaccardReranker(&retrieval.JaccardRerankerConfig{
					TopK:      candidateTopK,
					ModelName: modelName,
					Version:   modelName,
				}),
				hybridConfig.RerankerImpl,
			)
		}
		if profile.EnableQueryRewrite {
			hybridConfig.QueryRewriter = retrieval.NewControlledQueryRewriter(&retrieval.QueryRewriterConfig{
				MaxExpansions: fallbackInt(profile.RewriteMaxExpansions, cfg.RAG.Phase2.RewriteMaxExpansions),
			})
		}
		hybridRetriever, err := retrieval.NewHybridRetriever(manager.GetRetrieverService(), hybridConfig)
		if err != nil {
			return nil, err
		}
		searcher.hybrid = hybridRetriever
	}
	return searcher, nil
}

// Search 执行检索搜索，根据配置选择 hybrid 或 dense 模式。
// 返回 domain.SearchOutcome，包含检索结果、引用信息和路由统计。
func (s *retrievalSearcher) Search(ctx context.Context, item domain.DatasetCase) (domain.SearchOutcome, error) {
	queryCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	topK := item.TopK
	if topK <= 0 {
		topK = 5
	}
	collection := s.collection
	if strings.TrimSpace(item.Collection) != "" {
		collection = strings.TrimSpace(item.Collection)
	}
	opts := &retrieval.RetrieveOptions{
		TopK:             topK,
		CandidateTopK:    max(topK, s.profile.CandidateTopK),
		Collection:       collection,
		KBScope:          "global",
		ActiveGlobalKBID: firstKBID(item.KBIDs),
		OriginalQuery:    item.Query,
		Expr:             buildKBFilterExpr(item.KBIDs),
		RequestID:        domain.BuildEvalRequestID(s.profile.Name, item.ID),
	}

	var docs []*schema.Document
	var err error
	if s.hybrid != nil {
		docs, err = s.hybrid.Search(queryCtx, item.Query, opts)
	} else {
		docs, err = s.retriever.RetrieveWithOptions(queryCtx, item.Query, opts)
	}
	if err != nil {
		return domain.SearchOutcome{}, err
	}

	results := make([]domain.RetrievedItem, 0, len(docs))
	outcome := domain.SearchOutcome{}
	for _, doc := range docs {
		if doc == nil {
			continue
		}
		metadata := doc.MetaData
		route := readString(metadata, "route")
		results = append(results, domain.RetrievedItem{
			ResultID: normalizeResultID(doc),
			Score:    readFloat(metadata, "score"),
			Route:    route,
			Citation: domain.CitationTarget{
				DocumentID: readUint64(metadata, "document_id"),
				ChunkID:    firstNonEmpty(doc.ID, readString(metadata, "chunk_id")),
				FileName:   readString(metadata, "file_name"),
			},
			Source:    readSource(metadata),
			RawFields: cloneMap(metadata),
		})
		outcome.Refused = outcome.Refused || readBool(metadata, "refused")
		outcome.RefusalReason = firstNonEmpty(outcome.RefusalReason, readString(metadata, "refusal_reason"))
		outcome.CitationSupportScore = maxFloat(outcome.CitationSupportScore, readFloat(metadata, "citation_support_score"))
		outcome.ParentFillCount = max(outcome.ParentFillCount, readInt(metadata, "parent_fill_count"))
		outcome.RewriteApplied = outcome.RewriteApplied || readBool(metadata, "rewrite_applied")
		outcome.ModelRewriteApplied = outcome.ModelRewriteApplied || readBool(metadata, "model_rewrite_applied")
		switch strings.ToLower(route) {
		case "dense":
			outcome.DenseContribution++
		case "sparse":
			outcome.SparseContribution++
		}
	}
	outcome.Items = results
	return outcome, nil
}

// normalizeResultID 标准化检索结果 ID，优先使用 doc.ID，回退到 chunk_id 或 document_id。
func normalizeResultID(doc *schema.Document) string {
	if doc == nil {
		return ""
	}
	if strings.TrimSpace(doc.ID) != "" {
		return strings.TrimSpace(doc.ID)
	}
	if chunkID := readString(doc.MetaData, "chunk_id"); chunkID != "" {
		return chunkID
	}
	if documentID := readUint64(doc.MetaData, "document_id"); documentID > 0 {
		return strconv.FormatUint(documentID, 10)
	}
	return ""
}

// buildKBFilterExpr 根据 KB ID 列表构建 Milvus 过滤表达式。
func buildKBFilterExpr(kbIDs []uint64) string {
	if len(kbIDs) == 0 {
		return ""
	}
	conditions := make([]string, 0, len(kbIDs))
	for _, id := range kbIDs {
		if id > 0 {
			conditions = append(conditions, fmt.Sprintf("metadata['kb_id'] == %d", id))
		}
	}
	if len(conditions) == 0 {
		return ""
	}
	if len(conditions) == 1 {
		return conditions[0]
	}
	return "(" + strings.Join(conditions, " || ") + ")"
}

// firstKBID 返回切片中第一个非零 KB ID。
func firstKBID(ids []uint64) uint64 {
	for _, id := range ids {
		if id > 0 {
			return id
		}
	}
	return 0
}

// fallbackInt 当 primary > 0 时返回 primary，否则返回 fallback。
func fallbackInt(primary, fallback int) int {
	if primary > 0 {
		return primary
	}
	return fallback
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// firstNonEmpty 返回参数列表中第一个非空字符串。
func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

// readFloat 从元数据 map 中读取浮点数值，兼容多种数值类型。
func readFloat(metadata map[string]interface{}, key string) float64 {
	if metadata == nil {
		return 0
	}
	switch value := metadata[key].(type) {
	case float64:
		return value
	case float32:
		return float64(value)
	case int:
		return float64(value)
	case int64:
		return float64(value)
	}
	return 0
}

// readInt 从元数据 map 中读取整数值，兼容多种数值类型。
func readInt(metadata map[string]interface{}, key string) int {
	if metadata == nil {
		return 0
	}
	switch value := metadata[key].(type) {
	case int:
		return value
	case int32:
		return int(value)
	case int64:
		return int(value)
	case uint:
		return int(value)
	case uint32:
		return int(value)
	case uint64:
		return int(value)
	case float32:
		return int(value)
	case float64:
		return int(value)
	}
	return 0
}

// readString 从元数据 map 中读取字符串值，自动去除首尾空白。
func readString(metadata map[string]interface{}, key string) string {
	if metadata == nil {
		return ""
	}
	if value, ok := metadata[key]; ok && value != nil {
		return strings.TrimSpace(fmt.Sprint(value))
	}
	return ""
}

// readUint64 从元数据 map 中读取 uint64 值，兼容多种数值类型。
func readUint64(metadata map[string]interface{}, key string) uint64 {
	if metadata == nil {
		return 0
	}
	switch value := metadata[key].(type) {
	case uint64:
		return value
	case uint32:
		return uint64(value)
	case int:
		if value >= 0 {
			return uint64(value)
		}
	case int64:
		if value >= 0 {
			return uint64(value)
		}
	case float64:
		if value >= 0 {
			return uint64(value)
		}
	}
	return 0
}

// readBool 从元数据 map 中读取布尔值，支持字符串 "true" 转换。
func readBool(metadata map[string]interface{}, key string) bool {
	if metadata == nil {
		return false
	}
	switch value := metadata[key].(type) {
	case bool:
		return value
	case string:
		return strings.EqualFold(strings.TrimSpace(value), "true")
	}
	return false
}

// readSource 从元数据 map 中读取 source 子 map 并深拷贝。
func readSource(metadata map[string]interface{}) map[string]interface{} {
	if metadata == nil {
		return nil
	}
	source, ok := metadata["source"].(map[string]interface{})
	if !ok || source == nil {
		return nil
	}
	return cloneMap(source)
}

// cloneMap 深拷贝 map，防止外部修改影响内部状态。
func cloneMap(source map[string]interface{}) map[string]interface{} {
	if source == nil {
		return nil
	}
	cloned := make(map[string]interface{}, len(source))
	for key, value := range source {
		cloned[key] = value
	}
	return cloned
}

// maxFloat 返回两个 float64 中的较大值。
func maxFloat(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
