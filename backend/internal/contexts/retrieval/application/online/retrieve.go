package online

import (
	"context"
	"errors"
	"log"
	"strings"
	"time"

	authpkg "interview-agents/internal/auth"
	"interview-agents/internal/config"
	governanceinfra "interview-agents/internal/contexts/governance/infrastructure"
	kbapp "interview-agents/internal/contexts/kb/application"
	kbdomain "interview-agents/internal/contexts/kb/domain"
	kbinfra "interview-agents/internal/contexts/kb/infrastructure"
	retrievalapp "interview-agents/internal/contexts/retrieval/application"
	retrievaldomain "interview-agents/internal/contexts/retrieval/domain"
	"interview-agents/internal/contexts/retrieval/infrastructure/engine"
	record "interview-agents/internal/contexts/retrieval/infrastructure/record"
	myerrors "interview-agents/internal/errors"
	"interview-agents/internal/model"
	"interview-agents/internal/observability/metrics"
)

// Request 接收已经解析和授权的检索输入，不持有 HTTP 上下文。
type Request struct {
	Platform                          model.KBRetrieveLog
	Query, RetrievalMode              string
	EnableTreeNavigation              *bool
	TopK                              int
	Debug, ForceRefresh, DisableCache bool
}

func (req Request) applyIdentity(row *model.KBRetrieveLog) {
	p := &req.Platform
	row.TenantID = p.TenantID
	row.AppID = p.AppID
	row.APIKeyID = p.APIKeyID
	row.AuthType = p.AuthType
	row.IsLegacy = p.IsLegacy
	row.PermissionResult = p.PermissionResult
	row.SourceAPI = p.SourceAPI
}

type Result struct {
	Items          []RetrieveItem
	Metrics        retrievalapp.SearchMetrics
	CitationCheck  *retrievalapp.CitationCheckResult
	Refusal        *retrievalapp.RefusalPayload
	Status, Reason string
	Err            error
}

func fail(reason string, err error) Result { return Result{Status: "error", Reason: reason, Err: err} }

// Retrieve 根据已授权范围选择发布策略、执行检索并记录审计事实。
func Retrieve(ctx context.Context, req Request, scope retrievalapp.AuthorizedRetrieveScope, profile retrievaldomain.StrategyProfileSpec, filter retrievaldomain.CompiledMetadataFilter, mode, requestID string) Result {
	identity := authpkg.GetIdentity(ctx)
	userID := identity.UserID
	kbIDs := scope.KBIDs()
	if !config.Global.RAG.Enabled {
		return fail("rag_disabled", errors.New("RAG is disabled"))
	}
	executor, hybridReady, why := engine.OnlineExecutor()
	if why == "milvus_not_initialized" {
		return fail(why, errors.New("Milvus is not initialized"))
	}
	if why != "" {
		return fail(why, errors.New("Retriever is not initialized"))
	}
	phase2Available := config.Global.RAG.FeatureFlags.EnableHybridRetrieval && hybridReady
	releaseSvc := governanceinfra.NewReleaseGovernanceService()
	releaseDecision := releaseSvc.Decide(ctx, config.Global.RAG, phase2Available, userID, identity.Role)
	useHybrid := releaseDecision.UsePhase2 && hybridReady

	traceThresholds := retrievalapp.BuildDebugTraceThresholds()
	traceThresholds.MinRerankScore, traceThresholds.MinDensity, traceThresholds.MinCitationCoverage = profile.EvidenceMinRerankScore, profile.EvidenceMinDensity, profile.EvidenceMinCitationCoverage
	topK := retrievaldomain.ResolveEffectiveTopK(profile, req.TopK)
	experimentAdapter := governanceinfra.NewExperimentAdapter(&config.Global)
	experimentDecision := experimentAdapter.Decide(ctx, &config.Global, userID, identity.Role, kbIDs, req.Query, requestID, topK)
	queryType := FirstNonEmptyString(experimentDecision.Override.QueryType, "general")
	binder := kbapp.NewCollectionBindingService(kbinfra.NewKBRepositoryAdapter(), kbdomain.CollectionAssignmentPolicy{})
	targets, collection, err := binder.BuildRetrieveTargets(ctx, kbIDs)
	if err != nil {
		return fail("db_error", myerrors.NewDBError("failed to resolve knowledge base collections", err))
	}
	expr := BuildKBFilterExpr(kbIDs)
	retrieveTimeout := ResolveRetrieveTimeout()
	retrieveCtx, cancel := context.WithTimeout(ctx, retrieveTimeout)
	defer cancel()
	start := time.Now()

	executorTargets := make([]retrievalapp.RetrieveTargetSpec, len(targets))
	for i, t := range targets {
		executorTargets[i] = retrievalapp.RetrieveTargetSpec{
			Collection: t.Collection,
			KBIDs:      t.KBIDs,
		}
	}
	if !config.Global.RAG.Agentic.Enabled {
		mode = retrievaldomain.RetrievalModeFast
	}
	searchParent := retrieveCtx
	if mode != retrievaldomain.RetrievalModeFast {
		// 缓存预查沿用单轮超时，多跳预算从实际检索开始计时。
		searchParent = ctx
		retrieveTimeout = time.Duration(config.Global.RAG.Agentic.AgenticTimeoutMS) * time.Millisecond
	}
	searchResult, searchErr := executor.ExecuteSearch(searchParent, retrievalapp.ExecuteSearchParams{
		RetrievalMode: req.RetrievalMode, EnableTreeNavigation: req.EnableTreeNavigation, TenantID: identity.TenantID, AuthorizedKBIDs: kbIDs, ReleaseVersion: releaseDecision.Stage + "/" + releaseDecision.Strategy, Debug: req.Debug, ForceRefresh: req.ForceRefresh, DisableCache: req.DisableCache, Profile: profile, MetadataFilter: filter,
		Query:              req.Query,
		TopK:               topK,
		RequestID:          requestID,
		QueryType:          queryType,
		UseHybrid:          useHybrid,
		Targets:            executorTargets,
		Collection:         collection,
		ExperimentDecision: experimentDecision,
	})
	durationMs := time.Since(start).Milliseconds()
	if searchResult == nil {
		searchResult = &retrievalapp.SearchResult{}
	}
	searchResult.Metrics.Strategy = releaseDecision.Strategy
	searchResult.Metrics.ReleaseStage = releaseDecision.Stage
	searchResult.Metrics.ReleaseReason = releaseDecision.Reason
	searchResult.Metrics.QueryType = queryType
	searchResult.Metrics.ExperimentID = experimentDecision.ExperimentID
	switch experimentDecision.Group {
	case retrievalapp.ExperimentGroupCandidate, retrievalapp.ExperimentGroupShadow:
		searchResult.Metrics.StrategyVersion = FirstNonEmptyString(experimentDecision.CandidateVersion, searchResult.Metrics.StrategyVersion)
	case retrievalapp.ExperimentGroupBaseline:
		searchResult.Metrics.StrategyVersion = FirstNonEmptyString(experimentDecision.BaselineVersion, searchResult.Metrics.StrategyVersion)
	}
	searchResult.Metrics.ReleaseID = FirstNonEmptyString(experimentDecision.ExperimentID, searchResult.Metrics.ReleaseID)
	searchResult.Metrics.ExperimentGroup = experimentDecision.Group
	searchResult.Metrics.CollectionVersion = FirstNonEmptyString(searchResult.Metrics.CollectionVersion, collection)
	if searchResult.Metrics.RetrieverVersion == "" {
		if useHybrid {
			searchResult.Metrics.RetrieverVersion = retrievalapp.HybridRetrieverVersion
		} else {
			searchResult.Metrics.RetrieverVersion = retrievalapp.DenseRetrieverVersion
		}
	}
	if searchErr != nil {
		metricsStatus, metricsErrorCode := ClassifyRetrieveError(searchErr, searchParent)
		metrics.ObserveRetrieveStrategy(searchResult.Metrics.Strategy, searchResult.Metrics.ReleaseStage, releaseDecision.Reason, metricsStatus)
		metrics.ObserveRetrieveEmptyReason(searchResult.Metrics.Strategy, searchResult.Metrics.ReleaseStage, FirstNonEmptyString(searchResult.Metrics.EmptyReason, retrievalapp.EmptyReasonAfterRetrieve))
		errorStatus := ClassifyRetrieveResultStatus(metricsStatus)
		retrieveLog := &model.KBRetrieveLog{
			RequestID:               requestID,
			ExperimentID:            searchResult.Metrics.ExperimentID,
			ExperimentGroup:         searchResult.Metrics.ExperimentGroup,
			StrategyVersion:         searchResult.Metrics.StrategyVersion,
			FusionStrategy:          searchResult.Metrics.FusionStrategy,
			RRFK:                    searchResult.Metrics.RRFK,
			IndexVersion:            searchResult.Metrics.IndexVersion,
			CollectionVersion:       searchResult.Metrics.CollectionVersion,
			CostTraceID:             searchResult.Metrics.CostTraceID,
			AuditTraceID:            searchResult.Metrics.AuditTraceID,
			ReleaseID:               searchResult.Metrics.ReleaseID,
			UserID:                  userID,
			KBIDs:                   FormatKBIDs(kbIDs),
			Query:                   req.Query,
			FinalQuery:              FirstNonEmptyString(searchResult.Metrics.FinalQuery, req.Query),
			Expr:                    expr,
			TopK:                    topK,
			CandidateTopK:           searchResult.Metrics.CandidateTopK,
			FinalTopK:               searchResult.Metrics.FinalTopK,
			TokenBudget:             searchResult.Metrics.TokenBudget,
			ContextTokens:           searchResult.Metrics.ContextTokens,
			QueryType:               queryType,
			TruncateReason:          searchResult.Metrics.TruncateReason,
			Rewrite:                 searchResult.Metrics.RewriteQuery,
			RewriteStrategy:         searchResult.Metrics.RewriteStrategy,
			RewriteApplied:          searchResult.Metrics.RewriteApplied,
			Strategy:                searchResult.Metrics.Strategy,
			ReleaseStage:            searchResult.Metrics.ReleaseStage,
			ReleaseReason:           searchResult.Metrics.ReleaseReason,
			Routes:                  ResolveRetrieveRoutes(useHybrid),
			Collection:              collection,
			RetrieverVersion:        searchResult.Metrics.RetrieverVersion,
			EmptyReason:             FirstNonEmptyString(searchResult.Metrics.EmptyReason, retrievalapp.EmptyReasonAfterRetrieve),
			ParentChildEnabled:      searchResult.Metrics.ParentChildEnabled,
			ParentFillStrategy:      searchResult.Metrics.ParentFillStrategy,
			ParentFillCount:         searchResult.Metrics.ParentFillCount,
			ParentFillFallback:      searchResult.Metrics.ParentFillFallback,
			ParentFillTokens:        searchResult.Metrics.ParentFillTokens,
			TopKDecisionReason:      searchResult.Metrics.TopKDecisionReason,
			EvidenceGateResult:      searchResult.Metrics.EvidenceGateResult,
			RefusalReason:           searchResult.Metrics.RefusalReason,
			CitationSupported:       searchResult.Metrics.CitationSupported,
			CitationSupportScore:    searchResult.Metrics.CitationSupportScore,
			RewriteGainBucket:       retrievalapp.ClassifyRewriteGainBucket(searchResult.Metrics, 0, string(errorStatus)),
			UnsupportedClaimCount:   searchResult.Metrics.UnsupportedClaimCount,
			CitationCheckVersion:    searchResult.Metrics.CitationCheckVersion,
			CitationCheckLatencyMs:  searchResult.Metrics.CitationCheckLatencyMs,
			EvidenceGateError:       searchResult.Metrics.EvidenceGateError,
			CitationCheckError:      searchResult.Metrics.CitationCheckError,
			SemanticCacheEnabled:    searchResult.Metrics.SemanticCacheEnabled,
			SemanticCacheHit:        searchResult.Metrics.SemanticCacheHit,
			SemanticCacheLookupMs:   searchResult.Metrics.SemanticCacheLookupMs,
			SemanticCacheSimilarity: searchResult.Metrics.SemanticCacheSimilarity,
			SemanticCacheEntryID:    searchResult.Metrics.SemanticCacheEntryID,
			SemanticCacheReason:     searchResult.Metrics.SemanticCacheReason,
			EmbeddingCacheEnabled:   searchResult.Metrics.EmbeddingCacheEnabled,
			EmbeddingCacheHit:       searchResult.Metrics.EmbeddingCacheHit,
			EmbeddingCacheLookupMs:  searchResult.Metrics.EmbeddingCacheLookupMs,
			EmbeddingCacheReason:    searchResult.Metrics.EmbeddingCacheReason,
			ResultStatus:            errorStatus,
			ErrorCode:               metricsErrorCode,
			ErrorMsg:                searchErr.Error(),
			EmbeddingMs:             searchResult.Metrics.EmbeddingMs,
			SearchMs:                searchResult.Metrics.SearchMs,
			PostprocessMs:           searchResult.Metrics.PostprocessMs,
			RerankMs:                searchResult.Metrics.RerankMs,
			RerankModel:             searchResult.Metrics.RerankModel,
			DenseHits:               searchResult.Metrics.DenseHits,
			SparseHits:              searchResult.Metrics.SparseHits,
			DenseParticipation:      searchResult.Metrics.DenseParticipation,
			SparseParticipation:     searchResult.Metrics.SparseParticipation,
			PrimaryDenseCount:       searchResult.Metrics.PrimaryDenseCount,
			PrimarySparseCount:      searchResult.Metrics.PrimarySparseCount,
			DualRouteFinalCount:     searchResult.Metrics.DualRouteFinalCount,
			DenseContribution:       searchResult.Metrics.DenseContribution,
			SparseContribution:      searchResult.Metrics.SparseContribution,
			SparseCandidateBefore:   searchResult.Metrics.SparseCandidateBefore,
			SparseCandidateAfter:    searchResult.Metrics.SparseCandidateAfter,
			DurationMs:              durationMs,
			TimeoutMs:               retrieveTimeout.Milliseconds(),
		}
		if retrieveLog.SemanticCacheHit {
			retrieveLog.Routes = "semantic_cache"
		}
		req.applyIdentity(retrieveLog)
		retrieveLog.DebugTrace = retrievalapp.EncodeDebugTraceResponse(retrievalapp.BuildDebugTraceResponse(
			retrievalapp.BuildDebugTraceLogInput(retrieveLog),
			searchResult.Metrics,
			nil,
			searchResult.Debug,
			traceThresholds,
		))
		record.PersistRetrieveLog(retrieveLog, record.DefaultLogTimeout)
		costTrace := BuildRetrieveCostTrace(retrieveLog)
		record.PersistCostTrace(costTrace)
		if costTrace != nil {
			metrics.ObserveSemanticCacheSavedCost(costTrace.CacheSavedRetrievalCost, costTrace.CacheSavedRerankCost)
		}
		return Result{Status: metricsStatus, Reason: metricsErrorCode, Err: myerrors.NewMilvusError("knowledge retrieve failed", searchErr)}
	}

	docs := searchResult.Documents
	searchMetrics := searchResult.Metrics
	retrievalapp.AnnotateRetrieveDocs(docs, collection, searchMetrics.RetrieverVersion, useHybrid)
	SortRetrieveDocsByDisplayScore(docs)

	allowedKBs := make(map[uint64]struct{}, len(kbIDs))
	for _, id := range kbIDs {
		allowedKBs[id] = struct{}{}
	}

	queryLower := strings.ToLower(req.Query)
	items := make([]RetrieveItem, 0, len(docs))
	for _, doc := range docs {
		if doc == nil {
			continue
		}

		documentID := GetUint64Metadata(doc.MetaData, "document_id")
		if documentID == 0 {
			continue
		}
		storedDoc, err := record.Document(documentID)
		if err != nil || storedDoc == nil {
			continue
		}
		if _, ok := allowedKBs[storedDoc.KbID]; !ok {
			continue
		}

		route := FirstNonEmptyString(GetStringMetadata(doc.MetaData, "route"), ResolvePrimaryRoute(useHybrid))
		items = append(items, RetrieveItem{
			Content: doc.Content,
			Score:   ResolveRetrieveItemScore(doc),
			Citation: Citation{
				KBID:          storedDoc.KbID,
				DocumentID:    documentID,
				ChunkID:       FirstNonEmptyString(doc.ID, GetStringMetadata(doc.MetaData, "chunk_id")),
				FileName:      FirstNonEmptyString(GetStringMetadata(doc.MetaData, "file_name"), storedDoc.FileName),
				ChunkIndex:    GetIntMetadata(doc.MetaData, "chunk_index"),
				SnippetOffset: ComputeSnippetOffset(doc.Content, queryLower),
			},
			Source: Source{
				RetrievalChannel: GetStringMetadata(doc.MetaData, "retrieval_channel"), TreeNodeKey: GetStringMetadata(doc.MetaData, "tree_node_key"), TreeSectionPath: GetStringMetadata(doc.MetaData, "tree_section_path"), TreeReason: GetStringMetadata(doc.MetaData, "tree_reason"),
				Route:                   route,
				Collection:              FirstNonEmptyString(GetStringMetadata(doc.MetaData, "collection"), collection),
				RetrieverVersion:        FirstNonEmptyString(GetStringMetadata(doc.MetaData, "retriever_version"), searchMetrics.RetrieverVersion),
				SplitStrategy:           GetStringMetadata(doc.MetaData, "split_strategy"),
				SplitVersion:            GetStringMetadata(doc.MetaData, "split_version"),
				SourceFileType:          GetStringMetadata(doc.MetaData, "source_file_type"),
				EmbeddingBuildStrategy:  GetStringMetadata(doc.MetaData, "embedding_build_strategy"),
				ContextVersion:          GetStringMetadata(doc.MetaData, "context_version"),
				EmbeddingContentHash:    GetStringMetadata(doc.MetaData, "embedding_content_hash"),
				ContextPrefixHash:       GetStringMetadata(doc.MetaData, "context_prefix_hash"),
				SemanticSplitEnabled:    GetBoolMetadata(doc.MetaData, "semantic_split_enabled"),
				SemanticBreakpoint:      GetStringMetadata(doc.MetaData, "semantic_breakpoint_method"),
				AgenticChunkingMode:     GetStringMetadata(doc.MetaData, "agentic_chunking_mode"),
				AgenticShadowGenerated:  GetBoolMetadata(doc.MetaData, "agentic_shadow_generated"),
				AgenticShadowCandidates: GetIntMetadata(doc.MetaData, "agentic_shadow_candidate_count"),
				ParentChildAvailable:    GetBoolMetadata(doc.MetaData, "parent_child_available"),
				ParentID:                GetStringMetadata(doc.MetaData, "parent_id"),
				ChildID:                 FirstNonEmptyString(GetStringMetadata(doc.MetaData, "child_id"), FirstNonEmptyString(doc.ID, GetStringMetadata(doc.MetaData, "chunk_id"))),
				SectionTitle:            GetStringMetadata(doc.MetaData, "section_title"),
				HierarchyPath:           GetStringMetadata(doc.MetaData, "hierarchy_path"),
				ParentFillStrategy:      GetStringMetadata(doc.MetaData, "parent_fill_strategy"),
				ParentFillTokens:        GetIntMetadata(doc.MetaData, "parent_fill_tokens"),
				ParentFillReason:        GetStringMetadata(doc.MetaData, "parent_fill_reason"),
				CitationSupported:       GetBoolMetadata(doc.MetaData, "citation_supported"),
				CitationSupportScore:    GetFloat64Metadata(doc.MetaData, "citation_support_score"),
				CitationCheckVersion:    GetStringMetadata(doc.MetaData, "citation_check_version"),
				LowSupportCitation:      GetBoolMetadata(doc.MetaData, "low_support_citation"),
			},
		})
	}

	evidenceOutcome := retrievalapp.ResolveEvidenceGateOutcome(req.Query, docs, searchMetrics, retrievalapp.ProfileEvidenceGate(profile))
	searchMetrics.EvidenceGateResult = evidenceOutcome.Result
	searchMetrics.RefusalReason = evidenceOutcome.RefusalReason
	searchMetrics.CitationSupportScore = evidenceOutcome.CitationSupportScore
	searchMetrics.EvidenceGateError = evidenceOutcome.Error
	citationCheck := retrievalapp.BuildCitationCheckResponse(searchMetrics)
	refusal := retrievalapp.BuildStandardRefusalPayload(evidenceOutcome)

	resultStatus := model.RetrieveResultStatusSuccess
	emptyReason := searchMetrics.EmptyReason
	if refusal != nil {
		items = []RetrieveItem{}
		resultStatus = model.RetrieveResultStatusFilteredOut
		emptyReason = retrievalapp.EmptyReasonEvidenceRefusal
	} else if len(items) == 0 {
		if searchMetrics.HitCount > 0 {
			resultStatus = model.RetrieveResultStatusFilteredOut
			emptyReason = FirstNonEmptyString(emptyReason, retrievalapp.EmptyReasonAfterFilter)
		} else {
			resultStatus = model.RetrieveResultStatusNoResult
			emptyReason = FirstNonEmptyString(emptyReason, retrievalapp.EmptyReasonAfterRetrieve)
		}
	} else {
		emptyReason = FirstNonEmptyString(emptyReason, retrievalapp.EmptyReasonNone)
	}
	searchMetrics.EmptyReason = emptyReason

	metrics.ObserveRetrieveStrategy(searchMetrics.Strategy, searchMetrics.ReleaseStage, searchMetrics.ReleaseReason, string(resultStatus))
	metrics.ObserveRetrieveEmptyReason(searchMetrics.Strategy, searchMetrics.ReleaseStage, emptyReason)
	metrics.ObserveRetrieveRewrite(searchMetrics.Strategy, searchMetrics.ReleaseStage, searchMetrics.RewriteApplied || ExtractRewriteApplied(docs))
	if searchMetrics.RerankMs > 0 {
		metrics.ObserveRetrieveRerank(searchMetrics.Strategy, searchMetrics.ReleaseStage, FirstNonEmptyString(searchMetrics.RerankModel, "none"), "ok", time.Duration(searchMetrics.RerankMs)*time.Millisecond)
	}
	metrics.ObserveRetrieveRouteContribution("dense", searchMetrics.Strategy, searchMetrics.ReleaseStage, CountRoute(items, "dense"))
	metrics.ObserveRetrieveRouteContribution("sparse", searchMetrics.Strategy, searchMetrics.ReleaseStage, CountRoute(items, "sparse"))

	retrieveLog := &model.KBRetrieveLog{
		RequestID:               requestID,
		ExperimentID:            searchMetrics.ExperimentID,
		ExperimentGroup:         searchMetrics.ExperimentGroup,
		StrategyVersion:         searchMetrics.StrategyVersion,
		FusionStrategy:          searchMetrics.FusionStrategy,
		RRFK:                    searchMetrics.RRFK,
		IndexVersion:            searchMetrics.IndexVersion,
		CollectionVersion:       searchMetrics.CollectionVersion,
		CostTraceID:             searchMetrics.CostTraceID,
		AuditTraceID:            searchMetrics.AuditTraceID,
		ReleaseID:               searchMetrics.ReleaseID,
		UserID:                  userID,
		KBIDs:                   FormatKBIDs(kbIDs),
		Query:                   req.Query,
		FinalQuery:              FirstNonEmptyString(searchMetrics.FinalQuery, ExtractFinalQuery(docs), req.Query),
		Expr:                    expr,
		TopK:                    topK,
		CandidateTopK:           searchMetrics.CandidateTopK,
		FinalTopK:               searchMetrics.FinalTopK,
		TokenBudget:             searchMetrics.TokenBudget,
		ContextTokens:           searchMetrics.ContextTokens,
		QueryType:               queryType,
		TruncateReason:          searchMetrics.TruncateReason,
		Rewrite:                 FirstNonEmptyString(searchMetrics.RewriteQuery, ExtractRewriteQuery(docs)),
		RewriteStrategy:         FirstNonEmptyString(searchMetrics.RewriteStrategy, ExtractRewriteStrategy(docs)),
		RewriteApplied:          searchMetrics.RewriteApplied || ExtractRewriteApplied(docs),
		Strategy:                searchMetrics.Strategy,
		ReleaseStage:            searchMetrics.ReleaseStage,
		ReleaseReason:           searchMetrics.ReleaseReason,
		Routes:                  ResolveRetrieveRoutes(useHybrid),
		Collection:              collection,
		RetrieverVersion:        searchMetrics.RetrieverVersion,
		EmptyReason:             emptyReason,
		ParentChildEnabled:      searchMetrics.ParentChildEnabled,
		ParentFillStrategy:      searchMetrics.ParentFillStrategy,
		ParentFillCount:         searchMetrics.ParentFillCount,
		ParentFillFallback:      searchMetrics.ParentFillFallback,
		ParentFillTokens:        searchMetrics.ParentFillTokens,
		TopKDecisionReason:      searchMetrics.TopKDecisionReason,
		FinalCount:              len(items),
		TruncatedCount:          searchMetrics.TruncatedCount,
		DenseHits:               searchMetrics.DenseHits,
		SparseHits:              searchMetrics.SparseHits,
		DenseParticipation:      searchMetrics.DenseParticipation,
		SparseParticipation:     searchMetrics.SparseParticipation,
		PrimaryDenseCount:       searchMetrics.PrimaryDenseCount,
		PrimarySparseCount:      searchMetrics.PrimarySparseCount,
		DualRouteFinalCount:     searchMetrics.DualRouteFinalCount,
		DenseContribution:       searchMetrics.DenseContribution,
		SparseContribution:      searchMetrics.SparseContribution,
		SparseCandidateBefore:   searchMetrics.SparseCandidateBefore,
		SparseCandidateAfter:    searchMetrics.SparseCandidateAfter,
		EvidenceGateResult:      searchMetrics.EvidenceGateResult,
		RefusalReason:           searchMetrics.RefusalReason,
		CitationSupported:       searchMetrics.CitationSupported,
		CitationSupportScore:    searchMetrics.CitationSupportScore,
		RewriteGainBucket:       retrievalapp.ClassifyRewriteGainBucket(searchMetrics, len(items), string(resultStatus)),
		UnsupportedClaimCount:   searchMetrics.UnsupportedClaimCount,
		CitationCheckVersion:    searchMetrics.CitationCheckVersion,
		CitationCheckLatencyMs:  searchMetrics.CitationCheckLatencyMs,
		EvidenceGateError:       searchMetrics.EvidenceGateError,
		CitationCheckError:      searchMetrics.CitationCheckError,
		SemanticCacheEnabled:    searchMetrics.SemanticCacheEnabled,
		SemanticCacheHit:        searchMetrics.SemanticCacheHit,
		SemanticCacheLookupMs:   searchMetrics.SemanticCacheLookupMs,
		SemanticCacheSimilarity: searchMetrics.SemanticCacheSimilarity,
		SemanticCacheEntryID:    searchMetrics.SemanticCacheEntryID,
		SemanticCacheReason:     searchMetrics.SemanticCacheReason,
		EmbeddingCacheEnabled:   searchMetrics.EmbeddingCacheEnabled,
		EmbeddingCacheHit:       searchMetrics.EmbeddingCacheHit,
		EmbeddingCacheLookupMs:  searchMetrics.EmbeddingCacheLookupMs,
		EmbeddingCacheReason:    searchMetrics.EmbeddingCacheReason,
		ResultStatus:            resultStatus,
		EmbeddingMs:             searchMetrics.EmbeddingMs,
		SearchMs:                searchMetrics.SearchMs,
		PostprocessMs:           searchMetrics.PostprocessMs,
		RerankMs:                searchMetrics.RerankMs,
		RerankModel:             searchMetrics.RerankModel,
		DurationMs:              durationMs,
		TimeoutMs:               retrieveTimeout.Milliseconds(),
	}
	if retrieveLog.SemanticCacheHit {
		retrieveLog.Routes = "semantic_cache"
	}
	req.applyIdentity(retrieveLog)
	if searchMetrics.SemanticCacheHit {
		searchResult.Debug = retrievalapp.BuildSemanticCacheDebugTrace(retrievalapp.SemanticCacheTraceInput{Query: req.Query, Items: ToDebugDocuments(items), LookupMs: searchMetrics.SemanticCacheLookupMs})
	}
	retrieveLog.DebugTrace = retrievalapp.EncodeDebugTraceResponse(retrievalapp.BuildDebugTraceResponse(
		retrievalapp.BuildDebugTraceLogInput(retrieveLog),
		searchMetrics,
		items,
		searchResult.Debug,
		traceThresholds,
	))
	record.PersistRetrieveLog(retrieveLog, record.DefaultLogTimeout)
	costTrace := BuildRetrieveCostTrace(retrieveLog)
	record.PersistCostTrace(costTrace)
	if costTrace != nil {
		metrics.ObserveSemanticCacheSavedCost(costTrace.CacheSavedRetrievalCost, costTrace.CacheSavedRerankCost)
	}

	if config.Global.RAG.FeatureFlags.EnableRetrieveAudit {
		log.Printf(
			"[KB Retrieve] source_api=legacy_kb request_id=%s strategy=%s release_stage=%s release_reason=%q query=%q final_query=%q rewrite=%q rewrite_strategy=%q rewrite_applied=%t rewrite_gain_bucket=%q semantic_cache_enabled=%t semantic_cache_hit=%t semantic_cache_reason=%q semantic_cache_entry_id=%s semantic_cache_similarity=%.4f semantic_cache_lookup_ms=%d user_id=%d kb_ids=%v kb_scope=%q expr=%q topk=%d candidate_topk=%d final_topk=%d token_budget=%d truncate_reason=%q topk_decision_reason=%q parent_child_enabled=%t parent_fill_strategy=%q parent_fill_count=%d evidence_gate_result=%q refusal_reason=%q citation_supported=%t citation_support_score=%.4f unsupported_claim_count=%d citation_check_version=%q citation_check_latency_ms=%d citation_check_error=%q evidence_gate_error=%q routes=%q final_count=%d hit_count=%d truncated_count=%d empty_reason=%s dense_hits=%d sparse_hits=%d dense_contrib=%d sparse_contrib=%d rerank_ms=%d duration_ms=%d embedding_ms=%d search_ms=%d postprocess_ms=%d timeout_ms=%d result_status=%s",
			requestID,
			retrieveLog.Strategy,
			retrieveLog.ReleaseStage,
			retrieveLog.ReleaseReason,
			req.Query,
			retrieveLog.FinalQuery,
			retrieveLog.Rewrite,
			retrieveLog.RewriteStrategy,
			retrieveLog.RewriteApplied,
			retrieveLog.RewriteGainBucket,
			retrieveLog.SemanticCacheEnabled,
			retrieveLog.SemanticCacheHit,
			retrieveLog.SemanticCacheReason,
			retrieveLog.SemanticCacheEntryID,
			retrieveLog.SemanticCacheSimilarity,
			retrieveLog.SemanticCacheLookupMs,
			userID,
			kbIDs,
			"global",
			expr,
			topK,
			searchMetrics.CandidateTopK,
			searchMetrics.FinalTopK,
			searchMetrics.TokenBudget,
			searchMetrics.TruncateReason,
			retrieveLog.TopKDecisionReason,
			retrieveLog.ParentChildEnabled,
			retrieveLog.ParentFillStrategy,
			retrieveLog.ParentFillCount,
			retrieveLog.EvidenceGateResult,
			retrieveLog.RefusalReason,
			retrieveLog.CitationSupported,
			retrieveLog.CitationSupportScore,
			retrieveLog.UnsupportedClaimCount,
			retrieveLog.CitationCheckVersion,
			retrieveLog.CitationCheckLatencyMs,
			retrieveLog.CitationCheckError,
			retrieveLog.EvidenceGateError,
			retrieveLog.Routes,
			len(items),
			searchMetrics.HitCount,
			searchMetrics.TruncatedCount,
			retrieveLog.EmptyReason,
			retrieveLog.DenseHits,
			retrieveLog.SparseHits,
			retrieveLog.DenseContribution,
			retrieveLog.SparseContribution,
			retrieveLog.RerankMs,
			durationMs,
			searchMetrics.EmbeddingMs,
			searchMetrics.SearchMs,
			searchMetrics.PostprocessMs,
			retrieveTimeout.Milliseconds(),
			string(resultStatus),
		)
	}

	searchResult.ConfirmVisibleEvidence(refusal == nil && len(items) > 0 && len(items) == len(docs))
	return Result{Items: items, Metrics: searchMetrics, CitationCheck: citationCheck, Refusal: refusal, Status: "success", Reason: "none"}
}
