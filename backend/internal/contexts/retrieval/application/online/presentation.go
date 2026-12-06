package online

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"interview-agents/internal/config"
	retrievalapp "interview-agents/internal/contexts/retrieval/application"
	myerrors "interview-agents/internal/errors"
	"interview-agents/internal/model"
)

const defaultRetrieveTimeout = 3 * time.Second

type Citation struct {
	KBID          uint64 `json:"kb_id"`                    // 知识库 ID
	DocumentID    uint64 `json:"document_id"`              // 文档 ID
	ChunkID       string `json:"chunk_id"`                 // 分块 ID
	FileName      string `json:"file_name"`                // 源文件名
	ChunkIndex    int    `json:"chunk_index"`              // 分块索引
	SnippetOffset int    `json:"snippet_offset,omitempty"` // 匹配片段在分块内的偏移量
}

// source 检索结果溯源信息，记录命中文本片段的检索路由、切分策略、Parent-Child 关系及引用校验等元数据。
type Source struct {
	RetrievalChannel        string  `json:"retrieval_channel,omitempty"`
	TreeNodeKey             string  `json:"tree_node_key,omitempty"`
	TreeSectionPath         string  `json:"tree_section_path,omitempty"`
	TreeReason              string  `json:"tree_reason,omitempty"`
	Route                   string  `json:"route"`                          // 检索路由（dense/sparse/hybrid）
	Collection              string  `json:"collection"`                     // Milvus collection 名称
	RetrieverVersion        string  `json:"retriever_version"`              // 检索器版本
	SplitStrategy           string  `json:"split_strategy"`                 // 切分策略
	SplitVersion            string  `json:"split_version"`                  // 切分版本
	SourceFileType          string  `json:"source_file_type"`               // 源文件类型
	EmbeddingBuildStrategy  string  `json:"embedding_build_strategy"`       // 向量构建策略
	ContextVersion          string  `json:"context_version"`                // 上下文版本
	EmbeddingContentHash    string  `json:"embedding_content_hash"`         // 向量内容哈希
	ContextPrefixHash       string  `json:"context_prefix_hash"`            // 上下文前缀哈希
	SemanticSplitEnabled    bool    `json:"semantic_split_enabled"`         // 是否启用语义切分
	SemanticBreakpoint      string  `json:"semantic_breakpoint_method"`     // 语义断点方法
	AgenticChunkingMode     string  `json:"agentic_chunking_mode"`          // Agentic 切分模式
	AgenticShadowGenerated  bool    `json:"agentic_shadow_generated"`       // 是否生成 Agentic 影子切分
	AgenticShadowCandidates int     `json:"agentic_shadow_candidate_count"` // Agentic 影子候选数量
	ParentChildAvailable    bool    `json:"parent_child_available"`         // 是否有 Parent-Child 关系
	ParentID                string  `json:"parent_id"`                      // 父分块 ID
	ChildID                 string  `json:"child_id"`                       // 子分块 ID
	SectionTitle            string  `json:"section_title"`                  // 章节标题
	HierarchyPath           string  `json:"hierarchy_path"`                 // 层级路径
	ParentFillStrategy      string  `json:"parent_fill_strategy"`           // 父填充策略
	ParentFillTokens        int     `json:"parent_fill_tokens"`             // 父填充 token 数
	ParentFillReason        string  `json:"parent_fill_reason"`             // 父填充原因
	CitationSupported       bool    `json:"citation_supported"`             // 是否支持引用
	CitationSupportScore    float64 `json:"citation_support_score"`         // 引用支持度评分
	CitationCheckVersion    string  `json:"citation_check_version"`         // 引用校验版本
	LowSupportCitation      bool    `json:"low_support_citation"`           // 是否为低支持度引用
}

// retrieveItem 单条检索结果，包含命中文本内容、相关性评分、引用来源和溯源信息。
type RetrieveItem struct {
	Content  string   `json:"content"`  // 命中文本内容
	Score    float64  `json:"score"`    // 相关性评分
	Citation Citation `json:"citation"` // 引用来源
	Source   Source   `json:"source"`   // 溯源信息
}

func ResolveRetrieveItemScore(doc *retrievalapp.SearchDocument) float64 {
	return ReadRetrieveDocScore(doc)
}

func ResolveAppErrorCode(err error, fallback string) string {
	if err == nil {
		return fallback
	}
	var appErr *myerrors.AppError
	if errors.As(err, &appErr) && appErr != nil {
		return strings.ToLower(string(appErr.Code))
	}
	return fallback
}

func ResolveRetrieveRoutes(useHybrid bool) string {
	if useHybrid {
		return "dense+sparse"
	}
	return "dense"
}

func ResolvePrimaryRoute(useHybrid bool) string {
	if useHybrid {
		return "hybrid"
	}
	return "dense"
}

func ExtractFinalQuery(docs []*retrievalapp.SearchDocument) string {
	return GetStringMetadataFromDocs(docs, "final_query")
}

func ExtractRewriteQuery(docs []*retrievalapp.SearchDocument) string {
	return GetStringMetadataFromDocs(docs, "rewrite_query")
}

func ExtractRewriteStrategy(docs []*retrievalapp.SearchDocument) string {
	return GetStringMetadataFromDocs(docs, "rewrite_strategy")
}

func ExtractRewriteApplied(docs []*retrievalapp.SearchDocument) bool {
	for _, doc := range docs {
		if doc == nil || doc.MetaData == nil {
			continue
		}
		if value, ok := doc.MetaData["rewrite_applied"]; ok {
			switch v := value.(type) {
			case bool:
				return v
			case string:
				return strings.EqualFold(strings.TrimSpace(v), "true")
			}
		}
	}
	return false
}

func GetStringMetadataFromDocs(docs []*retrievalapp.SearchDocument, key string) string {
	for _, doc := range docs {
		if value := GetStringMetadata(doc.MetaData, key); value != "" {
			return value
		}
	}
	return ""
}
func ClassifyRetrieveError(err error, retrieveCtx context.Context) (string, string) {
	if err == nil {
		return "success", "none"
	}
	errText := strings.ToLower(err.Error())
	if errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(retrieveCtx.Err(), context.DeadlineExceeded) ||
		strings.Contains(errText, "timeout") ||
		strings.Contains(errText, "deadline exceeded") {
		return "timeout", "timeout"
	}
	return "error", "milvus_error"
}

func ResolveRetrieveTimeout() time.Duration {
	timeoutMs := config.Global.RAG.Thresholds.RetrieveTimeoutMS
	if timeoutMs <= 0 {
		return defaultRetrieveTimeout
	}
	return time.Duration(timeoutMs) * time.Millisecond
}
func BuildKBFilterExpr(kbIDs []uint64) string {
	if len(kbIDs) == 0 {
		return ""
	}
	if len(kbIDs) == 1 {
		return fmt.Sprintf("metadata['kb_id'] == %d", kbIDs[0])
	}

	conditions := make([]string, 0, len(kbIDs))
	for _, id := range kbIDs {
		if id == 0 {
			continue
		}
		conditions = append(conditions, fmt.Sprintf("metadata['kb_id'] == %d", id))
	}
	if len(conditions) == 0 {
		return ""
	}
	return "(" + strings.Join(conditions, " || ") + ")"
}

func GetUint64Metadata(metadata map[string]interface{}, key string) uint64 {
	if metadata == nil {
		return 0
	}
	switch value := metadata[key].(type) {
	case uint64:
		return value
	case uint32:
		return uint64(value)
	case uint:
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
	case float32:
		if value >= 0 {
			return uint64(value)
		}
	case string:
		parsed, err := strconv.ParseUint(strings.TrimSpace(value), 10, 64)
		if err == nil {
			return parsed
		}
	}
	return 0
}

func GetIntMetadata(metadata map[string]interface{}, key string) int {
	if metadata == nil {
		return 0
	}
	switch value := metadata[key].(type) {
	case int:
		return value
	case int64:
		return int(value)
	case uint64:
		return int(value)
	case float64:
		return int(value)
	case float32:
		return int(value)
	case string:
		parsed, err := strconv.Atoi(strings.TrimSpace(value))
		if err == nil {
			return parsed
		}
	}
	return 0
}

func GetFloat64Metadata(metadata map[string]interface{}, key string) float64 {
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
	case uint64:
		return float64(value)
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if err == nil {
			return parsed
		}
	}
	return 0
}

func GetBoolMetadata(metadata map[string]interface{}, key string) bool {
	if metadata == nil {
		return false
	}
	value, ok := metadata[key]
	if !ok || value == nil {
		return false
	}
	switch v := value.(type) {
	case bool:
		return v
	case string:
		return strings.EqualFold(strings.TrimSpace(v), "true")
	default:
		return strings.EqualFold(strings.TrimSpace(fmt.Sprint(v)), "true")
	}
}

func GetStringMetadata(metadata map[string]interface{}, key string) string {
	if metadata == nil {
		return ""
	}
	switch value := metadata[key].(type) {
	case string:
		return value
	case []byte:
		return string(value)
	default:
		if value != nil {
			return fmt.Sprint(value)
		}
	}
	return ""
}

func FirstNonEmptyString(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func FirstNonEmptyFloat(primary float64, fallback float64) float64 {
	if primary > 0 {
		return primary
	}
	return fallback
}

func MaxInt(a int, b int) int {
	if b > a {
		return b
	}
	return a
}

func MaxInt64(a int64, b int64) int64 {
	if b > a {
		return b
	}
	return a
}

func MaxFloat64(a float64, b float64) float64 {
	if b > a {
		return b
	}
	return a
}

func ComputeSnippetOffset(content, queryLower string) int {
	if queryLower == "" || content == "" {
		return -1
	}
	idx := strings.Index(strings.ToLower(content), queryLower)
	if idx >= 0 {
		return idx
	}
	words := strings.Fields(queryLower)
	if len(words) > 0 {
		idx = strings.Index(strings.ToLower(content), words[0])
		if idx >= 0 {
			return idx
		}
	}
	return -1
}

// toDebugDocuments 把公共检索结果转换为 Debug Trace 文档快照。
// 只保留排名诊断需要的引用与分数，不写入正文，避免 Trace 携带完整候选内容。
func ToDebugDocuments(items []RetrieveItem) []retrievalapp.DebugDocument {
	if len(items) == 0 {
		return nil
	}
	documents := make([]retrievalapp.DebugDocument, 0, len(items))
	for _, item := range items {
		documents = append(documents, retrievalapp.DebugDocument{
			DocumentID: item.Citation.DocumentID,
			ChunkID:    item.Citation.ChunkID,
			FileName:   item.Citation.FileName,
			Route:      item.Source.Route,
			Score:      item.Score,
			Collection: item.Source.Collection,
		})
	}
	return documents
}

// retrieveLogPersistTimeout 同步写入检索日志的最长等待时间。
// 数据库卡顿时不能无限阻塞 /v1/retrieve：超时后立即返回，写入仍在后台继续，
// 同时记录超时并进入补偿队列。测试可覆盖该变量。
func BuildRetrieveCostTrace(logEntry *model.KBRetrieveLog) *model.KBCostTrace {
	if logEntry == nil {
		return nil
	}
	kbID := FirstKBIDFromCSV(logEntry.KBIDs)
	embeddingTokens := MaxInt(logEntry.CandidateTopK*24, 0)
	completionTokens := MaxInt(logEntry.FinalCount*48, 0)
	retrievalCostEstimate := float64(logEntry.DenseHits+logEntry.SparseHits) * 0.00002
	rerankCostEstimate := float64(MaxInt(logEntry.CandidateTopK, logEntry.FinalTopK)) * 0.00003
	if logEntry.SemanticCacheHit && logEntry.SemanticCacheReason == "hit_exact" {
		embeddingTokens = 0
	}
	embeddingCost := float64(embeddingTokens) * 0.0000008
	llmCost := float64(logEntry.ContextTokens+completionTokens) * 0.0000015
	vectorStorageCost := float64(MaxInt(logEntry.FinalCount, 1)) * 0.000005
	retrievalCost := retrievalCostEstimate
	rerankCost := rerankCostEstimate
	cacheSavedRetrievalCost := 0.0
	cacheSavedRerankCost := 0.0
	if logEntry.SemanticCacheHit {
		cacheSavedRetrievalCost = retrievalCostEstimate
		cacheSavedRerankCost = rerankCostEstimate
		retrievalCost = 0
		rerankCost = 0
	}
	totalCost := embeddingCost + retrievalCost + rerankCost + llmCost + vectorStorageCost

	return &model.KBCostTrace{
		RequestID:               logEntry.RequestID,
		CostTraceID:             FirstNonEmptyString(logEntry.CostTraceID, logEntry.RequestID),
		KBID:                    kbID,
		UserID:                  logEntry.UserID,
		ExperimentID:            logEntry.ExperimentID,
		StrategyVersion:         logEntry.StrategyVersion,
		QueryType:               logEntry.QueryType,
		EmbeddingTokens:         embeddingTokens,
		ContextTokens:           logEntry.ContextTokens,
		CompletionTokens:        completionTokens,
		RetrievalCandidateCount: logEntry.DenseHits + logEntry.SparseHits,
		RerankCandidateCount:    MaxInt(logEntry.CandidateTopK, logEntry.FinalTopK),
		LLMModel:                FirstNonEmptyString(logEntry.RerankModel, "rag-answer-estimator"),
		EmbeddingCost:           embeddingCost,
		RetrievalCost:           retrievalCost,
		RerankCost:              rerankCost,
		CacheSavedRetrievalCost: cacheSavedRetrievalCost,
		CacheSavedRerankCost:    cacheSavedRerankCost,
		LLMCost:                 llmCost,
		VectorStorageCost:       vectorStorageCost,
		TotalCost:               totalCost,
	}
}

func FirstKBIDFromCSV(raw string) uint64 {
	for _, part := range strings.Split(strings.TrimSpace(raw), ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		value, err := strconv.ParseUint(part, 10, 64)
		if err == nil {
			return value
		}
	}
	return 0
}
func ClassifyRetrieveResultStatus(metricsStatus string) model.RetrieveResultStatus {
	switch metricsStatus {
	case "timeout":
		return model.RetrieveResultStatusTimeout
	case "error":
		return model.RetrieveResultStatusError
	default:
		return model.RetrieveResultStatusSuccess
	}
}

func FormatKBIDs(ids []uint64) string {
	if len(ids) == 0 {
		return ""
	}
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.FormatUint(id, 10)
	}
	return strings.Join(parts, ",")
}

// buildDebugTraceLogInput 从 KBRetrieveLog 提取调试追踪所需的日志字段。
// 避免 application 层直接依赖 model.KBRetrieveLog（GORM 模型）。
func CountRoute(items []RetrieveItem, route string) int {
	total := 0
	for _, item := range items {
		if strings.EqualFold(strings.TrimSpace(item.Source.Route), route) {
			total++
		}
	}
	return total
}

func ReadRetrieveDocScore(doc *retrievalapp.SearchDocument) float64 {
	if doc == nil {
		return 0
	}
	if score := GetFloat64Metadata(doc.MetaData, "rerank_score"); score > 0 {
		return score
	}
	return GetFloat64Metadata(doc.MetaData, "score")
}

func SortRetrieveDocsByDisplayScore(docs []*retrievalapp.SearchDocument) {
	sort.SliceStable(docs, func(i, j int) bool {
		return ReadRetrieveDocScore(docs[i]) > ReadRetrieveDocScore(docs[j])
	})
}
