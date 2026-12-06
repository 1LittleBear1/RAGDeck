package infrastructure

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/cloudwego/eino/schema"

	"interview-agents/internal/contexts/retrieval/domain"
	retrieval "interview-agents/internal/milvus/retrieval"
)

// SchemaDocToCandidate 将 Eino schema.Document 转换为 domain.CandidateDoc。
// 提取 metadata 中的 score、route、citation、source 等字段到领域类型。
func SchemaDocToCandidate(doc *schema.Document) domain.CandidateDoc {
	if doc == nil {
		return domain.CandidateDoc{}
	}
	candidate := domain.NewCandidateDoc(doc.ID, doc.Content, readFloatMetadata(doc.MetaData, "score"))
	candidate.Metadata = cloneMetadata(doc.MetaData)
	candidate.Route = readStringMetadata(doc.MetaData, "route")
	candidate.Citation = domain.CitationInfo{
		KBID:       readUint64Metadata(doc.MetaData, "kb_id"),
		DocumentID: readUint64Metadata(doc.MetaData, "document_id"),
		ChunkID:    firstNonEmpty(doc.ID, readStringMetadata(doc.MetaData, "chunk_id")),
		FileName:   readStringMetadata(doc.MetaData, "file_name"),
		ChunkIndex: readIntMetadata(doc.MetaData, "chunk_index"),
	}
	candidate.Source = domain.SourceInfo{
		Route:            readStringMetadata(doc.MetaData, "route"),
		Collection:       readStringMetadata(doc.MetaData, "collection"),
		RetrieverVersion: readStringMetadata(doc.MetaData, "retriever_version"),
	}
	return candidate
}

// SchemaDocsToCandidates 批量转换 schema.Document 列表。
func SchemaDocsToCandidates(docs []*schema.Document) []domain.CandidateDoc {
	if len(docs) == 0 {
		return nil
	}
	result := make([]domain.CandidateDoc, 0, len(docs))
	for _, doc := range docs {
		if doc == nil {
			continue
		}
		result = append(result, SchemaDocToCandidate(doc))
	}
	return result
}

// CandidateToSchemaDoc 将 domain.CandidateDoc 转换回 Eino schema.Document。
// 用于调用需要 schema.Document 的现有基础设施（如 reranker）。
func CandidateToSchemaDoc(c domain.CandidateDoc) *schema.Document {
	doc := &schema.Document{
		ID:      c.ID,
		Content: c.Content,
	}
	if c.Metadata != nil {
		doc.MetaData = cloneMetadata(c.Metadata)
	} else {
		doc.MetaData = make(map[string]interface{})
	}
	// 确保分数写入 metadata
	if c.Score > 0 {
		doc.MetaData["score"] = c.Score
	}
	if c.Route != "" {
		doc.MetaData["route"] = c.Route
	}
	if c.Source.Collection != "" {
		doc.MetaData["collection"] = c.Source.Collection
	}
	return doc
}

// CandidatesToSchemaDocs 批量转换 CandidateDoc 列表。
func CandidatesToSchemaDocs(candidates []domain.CandidateDoc) []*schema.Document {
	if len(candidates) == 0 {
		return nil
	}
	result := make([]*schema.Document, 0, len(candidates))
	for _, c := range candidates {
		result = append(result, CandidateToSchemaDoc(c))
	}
	return result
}

// IntentToOptions 将 domain.RetrieveIntent 转换为 retrieval.RetrieveOptions。
func IntentToOptions(intent domain.RetrieveIntent) *retrieval.RetrieveOptions {
	return &retrieval.RetrieveOptions{
		TopK:             intent.TopK,
		CandidateTopK:    intent.CandidateTopK,
		Collection:       intent.Collection,
		RequestID:        intent.RequestID,
		KBScope:          intent.KBScope,
		AllowedKBIDs:     append([]uint64(nil), intent.KBIDs...),
		ActiveGlobalKBID: intent.ActiveGlobalKBID,
		Expr:             intent.Expr,
		OriginalQuery:    intent.OriginalQuery,
		RewriteQuery:     intent.RewriteQuery,
		FinalQuery:       intent.FinalQuery,
		RewriteStrategy:  intent.RewriteStrategy,
		RewriteApplied:   intent.RewriteApplied,
		QueryType:        intent.QueryType,
		ForceRewriteOff:  intent.ForceRewriteOff,
		ExperimentID:     intent.ExperimentID,
		StrategyVersion:  intent.StrategyVersion,
		ReleaseID:        intent.ReleaseID,
	}
}

// TopKDecisionToDomain 将 retrieval.TopKDecision 转换为 domain.RetrieveDecision。
func TopKDecisionToDomain(d retrieval.TopKDecision) domain.RetrieveDecision {
	return domain.RetrieveDecision{
		CandidateTopK:          d.CandidateTopK,
		RequestedTopK:          d.RequestedTopK,
		FinalTopK:              d.FinalTopK,
		TokenBudget:            d.TokenBudget,
		TokenBudgetRemaining:   d.TokenBudgetRemaining,
		EstimatedContextTokens: d.EstimatedContextTokens,
		TruncateReason:         d.TruncateReason,
		PolicyVersion:          d.PolicyVersion,
		ScoreDistribution:      d.ScoreDistribution,
		RerankGap:              d.RerankGap,
		EvidenceDensity:        d.EvidenceDensity,
		DecisionReason:         d.DecisionReason,
	}
}

// EvidenceOutcomeToDomain 将 retrieval.EvidenceGateOutcome 转换为 domain.EvidenceGateResult。
func EvidenceOutcomeToDomain(o retrieval.EvidenceGateOutcome) domain.EvidenceGateResult {
	return domain.EvidenceGateResult{
		Result:               o.Result,
		RefusalReason:        o.RefusalReason,
		CitationSupportScore: o.CitationSupportScore,
		Error:                o.Error,
	}
}

// FusedDocToDomain 将 retrieval.FusedDocument 转换为 domain.FusedCandidate。
func FusedDocToDomain(f *retrieval.FusedDocument) domain.FusedCandidate {
	if f == nil {
		return domain.FusedCandidate{}
	}
	return domain.FusedCandidate{
		Doc:          SchemaDocToCandidate(f.Doc),
		Key:          f.Key,
		Score:        f.Score,
		PrimaryRoute: f.PrimaryRoute,
		Strategy:     f.FusionStrategy,
	}
}

// RerankResultToDomain 将 retrieval.RerankResult 转换为 domain 类型的候选列表和重排元数据。
func RerankResultToDomain(r *retrieval.RerankResult) ([]domain.CandidateDoc, domain.RerankMeta) {
	if r == nil {
		return nil, domain.RerankMeta{}
	}
	return SchemaDocsToCandidates(r.Documents), domain.RerankMeta{
		Model:    r.Model,
		Version:  r.Version,
		Fallback: r.Fallback,
		Reason:   r.Reason,
	}
}

// --- 内部辅助函数 ---

func readFloatMetadata(metadata map[string]interface{}, key string) float64 {
	if metadata == nil {
		return 0
	}
	value, ok := metadata[key]
	if !ok || value == nil {
		return 0
	}
	switch v := value.(type) {
	case float64:
		return v
	case float32:
		return float64(v)
	case int:
		return float64(v)
	case int32:
		return float64(v)
	case int64:
		return float64(v)
	}
	return 0
}

func readStringMetadata(metadata map[string]interface{}, key string) string {
	if metadata == nil {
		return ""
	}
	value, ok := metadata[key]
	if !ok || value == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(value))
}

func readUint64Metadata(metadata map[string]interface{}, key string) uint64 {
	if metadata == nil {
		return 0
	}
	value, ok := metadata[key]
	if !ok || value == nil {
		return 0
	}
	switch v := value.(type) {
	case uint64:
		return v
	case uint32:
		return uint64(v)
	case int:
		if v >= 0 {
			return uint64(v)
		}
	case int64:
		if v >= 0 {
			return uint64(v)
		}
	case float64:
		if v >= 0 {
			return uint64(v)
		}
	case string:
		if n, err := strconv.ParseUint(v, 10, 64); err == nil {
			return n
		}
	}
	return 0
}

func readIntMetadata(metadata map[string]interface{}, key string) int {
	if metadata == nil {
		return 0
	}
	value, ok := metadata[key]
	if !ok || value == nil {
		return 0
	}
	switch v := value.(type) {
	case int:
		return v
	case int32:
		return int(v)
	case int64:
		return int(v)
	case uint:
		return int(v)
	case uint32:
		return int(v)
	case uint64:
		return int(v)
	case float32:
		return int(v)
	case float64:
		return int(v)
	}
	return 0
}

func cloneMetadata(source map[string]interface{}) map[string]interface{} {
	if source == nil {
		return make(map[string]interface{})
	}
	cloned := make(map[string]interface{}, len(source))
	for key, value := range source {
		cloned[key] = value
	}
	return cloned
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
