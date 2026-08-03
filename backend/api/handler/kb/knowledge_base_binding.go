// Package kb（知识库绑定模块）提供知识库检索目标绑定、多 collection 合并和知识库删除 Handler。
package kb

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"interview-agents/api/response"
	"interview-agents/internal/config"
	"interview-agents/internal/contexts/kb/application"
	retrievalapp "interview-agents/internal/contexts/retrieval/application"
	retrievalinfra "interview-agents/internal/contexts/retrieval/infrastructure"
	kbdto "interview-agents/internal/contexts/kb/interfaces"
	myerrors "interview-agents/internal/errors"
	"interview-agents/internal/middleware"
	"interview-agents/internal/milvus"
	"interview-agents/internal/model"

	"github.com/cloudwego/eino/schema"
	"github.com/cloudwego/hertz/pkg/app"
)

// kbRetrieveTarget 知识库检索目标，按 collection 分组的 KB ID 列表。
type kbRetrieveTarget struct {
	Collection string   // Milvus collection 名称
	KBIDs      []uint64 // 属于该 collection 的知识库 ID 列表
}

func ensureKnowledgeBaseCollectionAssigned(kb *model.KBKnowledgeBase) (string, error) {
	if kb == nil {
		return "", fmt.Errorf("knowledge base is nil")
	}

	collection := strings.TrimSpace(kb.VectorCollection)
	if collection != "" {
		return collection, nil
	}

	collection = milvus.DefaultKnowledgeBaseCollectionName(kb.ID)
	if err := model.KBKnowledgeBaseDao.UpdateByID(kb.ID, map[string]interface{}{
		"vector_collection": collection,
	}); err != nil {
		return "", err
	}
	kb.VectorCollection = collection
	return collection, nil
}

func resolveKnowledgeBaseCollectionByID(kbID uint64) string {
	if kbID == 0 {
		return strings.TrimSpace(config.Global.Milvus.GetCollection("knowledge"))
	}

	kb, err := model.KBKnowledgeBaseDao.GetByID(kbID)
	if err == nil && kb != nil {
		collection, assignErr := ensureKnowledgeBaseCollectionAssigned(kb)
		if assignErr == nil {
			return collection
		}
	}

	fallback := strings.TrimSpace(config.Global.Milvus.GetCollection("knowledge"))
	if fallback == "" {
		fallback = strings.TrimSpace(config.Global.Milvus.CollectionName)
	}
	return fallback
}

func buildKnowledgeBaseRetrieveTargets(kbIDs []uint64) ([]kbRetrieveTarget, string, error) {
	if len(kbIDs) == 0 {
		return nil, "", nil
	}

	kbs, err := model.KBKnowledgeBaseDao.ListByIDs(kbIDs)
	if err != nil {
		return nil, "", err
	}

	byID := make(map[uint64]*model.KBKnowledgeBase, len(kbs))
	for _, kb := range kbs {
		if kb != nil {
			byID[kb.ID] = kb
		}
	}

	targets := make([]kbRetrieveTarget, 0)
	byCollection := make(map[string]int)
	collections := make([]string, 0)
	for _, kbID := range kbIDs {
		kb := byID[kbID]
		if kb == nil {
			continue
		}
		collection, err := ensureKnowledgeBaseCollectionAssigned(kb)
		if err != nil {
			return nil, "", err
		}
		if index, ok := byCollection[collection]; ok {
			targets[index].KBIDs = append(targets[index].KBIDs, kbID)
			continue
		}
		byCollection[collection] = len(targets)
		targets = append(targets, kbRetrieveTarget{
			Collection: collection,
			KBIDs:      []uint64{kbID},
		})
		collections = append(collections, collection)
	}

	if len(targets) == 0 {
		return nil, "", nil
	}

	label := targets[0].Collection
	if len(collections) > 1 {
		label = "multi:" + strings.Join(collections, ",")
	}
	return targets, label, nil
}

// searchKnowledgeBaseTarget 是旧路径回滚函数（当前未被调用）。
// Wave 6：参数从 *retrieval.RetrieverService 改为 *retrievalinfra.DenseRetrieverAdapter，
// 返回类型从 *retrieval.SearchResult 改为 *retrievalapp.SearchResult，
// 通过 adapter 做类型转换，handler 不再直接引用 internal/milvus/retrieval 数据类型。
func searchKnowledgeBaseTarget(
	ctx context.Context,
	manager *milvus.MilvusManager,
	denseAdapter *retrievalinfra.DenseRetrieverAdapter,
	useHybrid bool,
	query string,
	topK int,
	target kbRetrieveTarget,
	requestID string,
	queryType string,
	experimentDecision retrievalapp.ExperimentDecision,
) (*retrievalapp.SearchResult, error) {
	expr := buildKBFilterExpr(target.KBIDs)
	activeKBID := uint64(0)
	if len(target.KBIDs) == 1 {
		activeKBID = target.KBIDs[0]
	}

	if useHybrid {
		searchOpts := &retrievalapp.RetrieveOptions{
			TopK:             topK,
			Collection:       target.Collection,
			Expr:             expr,
			KBScope:          "global",
			ActiveGlobalKBID: activeKBID,
			RequestID:        requestID,
			OriginalQuery:    query,
			QueryType:        queryType,
			ExperimentID:     experimentDecision.ExperimentID,
			StrategyVersion:  experimentDecision.CandidateVersion,
			ReleaseID:        experimentDecision.ExperimentID,
		}
		if experimentDecision.Matched {
			searchOpts.ForceRewriteOff = experimentDecision.Override.ForceRewriteOff
			if experimentDecision.Override.CandidateTopK > 0 {
				searchOpts.CandidateTopK = experimentDecision.Override.CandidateTopK
			}
		}
		hybridAdapter := retrievalinfra.NewHybridRetrieverAdapter(manager.GetHybridRetriever())
		result, err := hybridAdapter.SearchRaw(ctx, query, retrievalapp.RetrieveOptionsFromApp(searchOpts))
		if err != nil {
			return nil, err
		}
		return retrievalapp.SearchResultToApp(result), nil
	}

	searchOpts := &retrievalapp.RetrieveOptions{
		TopK:             topK,
		Collection:       target.Collection,
		Expr:             expr,
		KBScope:          "global",
		ActiveGlobalKBID: activeKBID,
	}
	result, err := denseAdapter.SearchRaw(ctx, query, retrievalapp.RetrieveOptionsFromApp(searchOpts))
	if err != nil {
		return nil, err
	}
	return retrievalapp.SearchResultToApp(result), nil
}

func mergeKnowledgeBaseSearchResults(results []*retrievalapp.SearchResult, collectionLabel string, topK int, useHybrid bool) *retrievalapp.SearchResult {
	merged := &retrievalapp.SearchResult{
		Documents: []*schema.Document{},
	}
	if len(results) == 0 {
		return merged
	}

	merged.Metrics = results[0].Metrics
	merged.Metrics.CollectionVersion = collectionLabel
	merged.Metrics.EmbeddingMs = 0
	merged.Metrics.SearchMs = 0
	merged.Metrics.PostprocessMs = 0
	merged.Metrics.RerankMs = 0
	merged.Metrics.HitCount = 0
	merged.Metrics.TruncatedCount = 0
	merged.Metrics.DenseHits = 0
	merged.Metrics.SparseHits = 0
	merged.Metrics.DenseParticipation = 0
	merged.Metrics.SparseParticipation = 0
	merged.Metrics.PrimaryDenseCount = 0
	merged.Metrics.PrimarySparseCount = 0
	merged.Metrics.DualRouteFinalCount = 0
	merged.Metrics.DenseContribution = 0
	merged.Metrics.SparseContribution = 0
	merged.Metrics.SparseCandidateBefore = 0
	merged.Metrics.SparseCandidateAfter = 0

	candidateTopK := 0
	docs := make([]*schema.Document, 0)
	for _, result := range results {
		if result == nil {
			continue
		}
		docs = append(docs, result.Documents...)
		merged.Metrics.EmbeddingMs += result.Metrics.EmbeddingMs
		merged.Metrics.SearchMs += result.Metrics.SearchMs
		merged.Metrics.PostprocessMs += result.Metrics.PostprocessMs
		merged.Metrics.RerankMs += result.Metrics.RerankMs
		merged.Metrics.HitCount += result.Metrics.HitCount
		merged.Metrics.TruncatedCount += result.Metrics.TruncatedCount
		merged.Metrics.DenseHits += result.Metrics.DenseHits
		merged.Metrics.SparseHits += result.Metrics.SparseHits
		merged.Metrics.DenseParticipation += result.Metrics.DenseParticipation
		merged.Metrics.SparseParticipation += result.Metrics.SparseParticipation
		merged.Metrics.PrimaryDenseCount += result.Metrics.PrimaryDenseCount
		merged.Metrics.PrimarySparseCount += result.Metrics.PrimarySparseCount
		merged.Metrics.DualRouteFinalCount += result.Metrics.DualRouteFinalCount
		merged.Metrics.DenseContribution += result.Metrics.DenseContribution
		merged.Metrics.SparseContribution += result.Metrics.SparseContribution
		merged.Metrics.SparseCandidateBefore += result.Metrics.SparseCandidateBefore
		merged.Metrics.SparseCandidateAfter += result.Metrics.SparseCandidateAfter
		if result.Metrics.CandidateTopK > candidateTopK {
			candidateTopK = result.Metrics.CandidateTopK
		}
	}

	sortRetrieveDocsByDisplayScore(docs)
	if topK > 0 && len(docs) > topK {
		docs = docs[:topK]
	}

	merged.Documents = docs
	merged.Metrics.CandidateTopK = candidateTopK
	merged.Metrics.FinalTopK = len(docs)
	finalSummary := summarizeMergedKnowledgeBaseRoutes(docs)
	merged.Metrics.DenseParticipation = finalSummary.DenseParticipation
	merged.Metrics.SparseParticipation = finalSummary.SparseParticipation
	merged.Metrics.PrimaryDenseCount = finalSummary.PrimaryDenseCount
	merged.Metrics.PrimarySparseCount = finalSummary.PrimarySparseCount
	merged.Metrics.DualRouteFinalCount = finalSummary.DualRouteFinalCount
	merged.Metrics.DenseContribution = finalSummary.PrimaryDenseCount
	merged.Metrics.SparseContribution = finalSummary.PrimarySparseCount
	if merged.Metrics.RetrieverVersion == "" {
		if useHybrid {
			merged.Metrics.RetrieverVersion = retrievalapp.HybridRetrieverVersion
		} else {
			merged.Metrics.RetrieverVersion = retrievalapp.DenseRetrieverVersion
		}
	}
	return merged
}

// mergedRouteSummary 合并检索结果的路由参与统计摘要。
type mergedRouteSummary struct {
	DenseParticipation  int
	SparseParticipation int
	PrimaryDenseCount   int
	PrimarySparseCount  int
	DualRouteFinalCount int
}

func summarizeMergedKnowledgeBaseRoutes(docs []*schema.Document) mergedRouteSummary {
	summary := mergedRouteSummary{}
	for _, doc := range docs {
		if doc == nil || doc.MetaData == nil {
			continue
		}
		routeContrib, _ := doc.MetaData["route_contrib"].(map[string]interface{})
		if _, ok := routeContrib["dense"]; ok {
			summary.DenseParticipation++
		}
		if _, ok := routeContrib["sparse"]; ok {
			summary.SparseParticipation++
		}
		if _, ok := routeContrib["dense"]; ok {
			if _, dual := routeContrib["sparse"]; dual {
				summary.DualRouteFinalCount++
			}
		}
		switch strings.ToLower(strings.TrimSpace(getStringMetadata(doc.MetaData, "route"))) {
		case "sparse":
			summary.PrimarySparseCount++
		default:
			summary.PrimaryDenseCount++
		}
	}
	return summary
}

func readRetrieveDocScore(doc *schema.Document) float64 {
	if doc == nil {
		return 0
	}
	if score := getFloat64Metadata(doc.MetaData, "rerank_score"); score > 0 {
		return score
	}
	return getFloat64Metadata(doc.MetaData, "score")
}

func sortRetrieveDocsByDisplayScore(docs []*schema.Document) {
	sort.SliceStable(docs, func(i, j int) bool {
		return readRetrieveDocScore(docs[i]) > readRetrieveDocScore(docs[j])
	})
}

// DeleteKnowledgeBase 处理删除知识库的请求。
// 请求：需登录，路径参数 kb_id；校验 actor 访问权限后调用 KBService().Delete，
// 有活跃任务返回 400，成功返回 DeleteKBResponse（含 vector_collection 信息）。
func DeleteKnowledgeBase(ctx context.Context, c *app.RequestContext) {
	userID := middleware.GetUserID(c)
	if userID == 0 {
		response.Unauthorized(ctx, c, "Authorization token is required")
		return
	}

	kbID, err := parseUint64(c.Param("kb_id"), "kb_id")
	if err != nil {
		response.BadRequest(ctx, c, err.Error())
		return
	}

	factory := getKBFactory()
	if factory == nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("KB factory not initialized", nil))
		return
	}

	result, err := factory.KBService().Delete(ctx, kbID, actorScope(c), getOperationReason(c))
	if err != nil {
		switch {
		case errors.Is(err, application.ErrKBNotFound):
			response.ErrorFromErr(ctx, c, myerrors.NewNotFoundError("knowledge base"))
		case errors.Is(err, application.ErrKBHasActiveJobs):
			response.BadRequest(ctx, c, "knowledge base has active ingest jobs, cancel or wait for them first")
		default:
			response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to delete knowledge base", err))
		}
		return
	}

	response.Success(ctx, c, kbdto.DeleteKBResponse{
		KBID:             result.KBID,
		Deleted:          true,
		VectorCollection: result.VectorCollection,
	})
}
