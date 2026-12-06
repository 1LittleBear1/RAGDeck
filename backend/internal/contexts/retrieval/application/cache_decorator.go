package application

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"slices"
	"strconv"
	"time"

	"interview-agents/internal/auth"
	"interview-agents/internal/config"
	"interview-agents/internal/contexts/retrieval/domain"
	"interview-agents/internal/observability/metrics"
)

// 全部入口共享后台预算，饱和时直接放弃本次续期或回填。
var cacheSlots = make(chan struct{}, 32)

// CacheDecorator 在真实检索前查询精确键，仅对本轮允许复用的证据安排回填。
type CacheDecorator struct {
	adapter                      domain.CachePort
	enabled, stub, agentic, tree bool
	lookup, backfill             time.Duration
}

func (d CacheDecorator) async(ctx context.Context, f func(context.Context) error) {
	select {
	case cacheSlots <- struct{}{}:
	default:
		return
	}
	go func() {
		defer func() { <-cacheSlots }()
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), d.backfill)
		defer cancel()
		if err := f(ctx); err != nil {
			log.Printf("C0 后台写入失败: %v", err)
		}
	}()
}
func sortedSet[S ~[]E, E ~string | ~uint64](in S) S {
	out := slices.Clone(in)
	slices.Sort(out)
	return slices.Compact(out)
}

// fingerprint 将身份、最终授权范围和实际引擎配置纳入同一快照。
func (d CacheDecorator) fingerprint(ctx context.Context, p ExecuteSearchParams) (domain.ExactScope, string, error) {
	var s domain.ExactScope
	id, ok := auth.GetIdentityOk(ctx)
	ids := sortedSet(p.AuthorizedKBIDs)
	if !ok || id == nil || id.AuthType == "" || id.UserID == 0 || id.TenantID == 0 || p.TenantID != id.TenantID || len(ids) == 0 || ids[0] == 0 || p.TopK <= 0 || p.Profile.Name == "" || p.QueryType == "" || p.ReleaseVersion == "" {
		return s, "invalid_scope", nil
	}
	switch id.AuthType {
	case auth.AuthTypeJWT, auth.AuthTypeDevAdminBypass, auth.AuthTypeInternalAgent:
	case auth.AuthTypeAPIKey:
		if id.APIKeyID == 0 || id.AppID == "" {
			return s, "invalid_scope", nil
		}
	default:
		return s, "invalid_scope", nil
	}
	bindings := map[uint64]string{}
	for _, t := range p.Targets {
		if t.Collection == "" {
			return s, "invalid_scope", nil
		}
		for _, kb := range t.KBIDs {
			if !slices.Contains(ids, kb) {
				return s, "invalid_scope", nil
			}
			if prior, ok := bindings[kb]; ok && prior != t.Collection {
				return s, "invalid_scope", nil
			}
			bindings[kb] = t.Collection
		}
	}
	if len(bindings) != len(ids) {
		return s, "invalid_scope", nil
	}
	digest, err := domain.CacheDigest([]any{id.AuthType, id.TenantID, id.UserID, id.Role, id.AppID, id.APIKeyID, sortedSet(id.Permissions), sortedSet(id.KBIDs), ids})
	if err != nil {
		return s, "", err
	}
	phase2 := config.Global.RAG.Phase2
	phase2.RerankAPIKey = ""
	strategy, err := domain.CacheDigest([]any{config.Global.RAG.Environment, config.Global.RAG.FeatureFlags, phase2, config.Global.Embedding.Provider, config.Global.Embedding.Model, config.Global.RAG.Phase3, config.Global.RAG.PageIndex, p.ReleaseVersion, p.ExperimentDecision, p.Profile, p.UseHybrid, p.RetrievalMode, d.tree && p.Profile.TreeEnabled(p.EnableTreeNavigation)})
	if err != nil {
		return s, "", err
	}
	profile := p.Profile.Name
	if d.stub {
		profile = "bench_stub/" + profile
	}
	filter := p.MetadataFilter.Digest
	if filter == "" {
		if p.MetadataFilter.Applied || p.MetadataFilter.Expr != "" {
			return s, "invalid_scope", nil
		}
		filter = "none"
	}
	version, err := d.adapter.Version(ctx, id.TenantID, ids, bindings)
	if err != nil {
		return s, "", err
	}
	s = domain.ExactScope{TenantID: id.TenantID, KBIDs: ids, CollectionVersion: version, StrategyProfile: profile, StrategyVersion: strategy, PermissionDigest: digest, MetadataFilterDigest: filter, QueryType: p.QueryType}
	if err := s.Validate(); err != nil {
		return s, "invalid_scope", nil
	}
	return s, "", nil
}

// Search 在授权之后、任何 Embedding 调用之前查找精确快照。
func (d CacheDecorator) Search(ctx context.Context, p ExecuteSearchParams, run func(context.Context, ExecuteSearchParams) (*SearchResult, error)) (*SearchResult, error) {
	reason := "miss"
	q := domain.NormalizeExactCacheQuery(p.Query)
	mode, _, modeErr := domain.ResolveRetrievalMode(p.Profile, p.RetrievalMode)
	var scope domain.ExactScope
	var elapsed int64
	var hit *domain.CacheHit
	var result *SearchResult
	switch {
	case !d.enabled || d.adapter == nil || p.DisableCache:
		reason = "disabled"
	case p.Debug:
		reason = "debug_bypass"
	case p.ForceRefresh:
		reason = "force_refresh"
	case q == "":
		reason = "invalid_scope"
	case modeErr != nil || (d.agentic && mode != domain.RetrievalModeFast) || p.ExperimentDecision.ShadowMode || p.ExperimentDecision.Group == ExperimentGroupShadow:
		reason = "dynamic_bypass"
	default:
		start := time.Now()
		lookup, cancel := context.WithTimeout(ctx, d.lookup)
		var why string
		var err error
		scope, why, err = d.fingerprint(lookup, p)
		if why != "" {
			reason = why
		} else if err == nil {
			hit, err = d.adapter.Get(lookup, scope, q, p.TopK)
		}
		if hit != nil && err == nil {
			var cached SearchResult
			err = decodeExactSnapshot(hit.Payload, &cached)
			if err == nil && len(cached.Documents) > 0 {
				result = &cached
				reason = "hit_exact"
			} else if err == nil {
				err = errors.New("缓存快照为空")
			}
		}
		if err == nil {
			err = lookup.Err()
		}
		if err != nil {
			reason = "lookup_error"
			var timeout interface{ Timeout() bool }
			if errors.Is(err, context.DeadlineExceeded) || errors.Is(lookup.Err(), context.DeadlineExceeded) || (errors.As(err, &timeout) && timeout.Timeout()) {
				reason = "lookup_timeout"
			}
			result = nil
			log.Printf("C0 查询降级 request_id=%s reason=%s err=%v", p.RequestID, reason, err)
		}
		cancel()
		elapsed = time.Since(start).Milliseconds()
	}
	var err error
	if result == nil {
		result, err = run(ctx, p)
		if reason == "miss" && err == nil && ctx.Err() == nil && result != nil && len(result.Documents) > 0 {
			m := result.Metrics
			gate := ResolveEvidenceGateOutcome(p.Query, result.Documents, m, ProfileEvidenceGate(p.Profile))
			if !gate.Refused() && gate.Error == "" && gate.Result != EvidenceGateResultDegradedPass && m.EvidenceGateError == "" && m.CitationCheckError == "" && !m.RerankFallback && m.DegradeReason == "" && (result.Debug == nil || !result.Debug.Degradation.Enabled) {
				// 先序列化独立快照，调用方会在返回后更新文档元数据和指标。
				snapshot := *result
				snapshot.Debug = nil
				data, encErr := json.Marshal(snapshot)
				if encErr != nil {
					log.Printf("C0 快照编码失败: %v", encErr)
				} else {
					result.confirmCache = func() {
						if ctx.Err() == nil {
							d.async(ctx, func(bg context.Context) error { return d.adapter.Put(bg, scope, q, p.TopK, data) })
						}
					}
				}
			}
		}
	} else {
		d.async(ctx, func(bg context.Context) error { return hit.Touch(bg) })
		m := &result.Metrics
		m.OriginalQuery = p.Query
		m.CostTraceID = ""
		m.AuditTraceID = ""
		m.TopKPolicyVersion = "exact_v2"
		m.SemanticCacheEntryID = hit.EntryID
		m.SemanticCacheSimilarity = 1
		m.SemanticCacheHighestSimilarity = 1
		m.SemanticCacheCandidateCount = 1
		m.SearchMs = 0
		m.SparseMs = 0
		m.PostprocessMs = 0
		m.EmbeddingMs = 0
		m.RerankMs = 0
		m.CitationCheckLatencyMs = 0
		m.EmbeddingCacheHit = false
		m.EmbeddingCacheEnabled = false
		m.EmbeddingCacheLookupMs = 0
		m.EmbeddingCacheReason = "skipped_cache_hit"
		m.TreeNavMetrics = domain.TreeNavMetrics{TreeNavStatus: "skipped_cache_hit"}
		m.AgenticMetrics = domain.AgenticMetrics{RequestedMode: p.RetrievalMode, EffectiveMode: domain.RetrievalModeFast, StopReason: "hit_exact"}
		result.Debug = BuildSemanticCacheDebugTrace(SemanticCacheTraceInput{Query: p.Query, LookupMs: elapsed})
	}
	if result == nil && err != nil {
		result = &SearchResult{}
	}
	if result != nil {
		m := &result.Metrics
		m.SemanticCacheEnabled = d.enabled
		m.SemanticCacheHit = reason == "hit_exact"
		m.SemanticCacheReason = reason
		m.SemanticCacheLookupMs = elapsed
		m.SemanticCacheThreshold = 1
		metrics.ObserveSemanticCacheLookup(d.enabled, m.SemanticCacheHit, reason, time.Duration(elapsed)*time.Millisecond, m.SemanticCacheSimilarity)
	}
	return result, err
}

// decodeExactSnapshot 保留大整数文档编号，避免 JSON 的浮点解码改变引用归属。
func decodeExactSnapshot(raw []byte, result *SearchResult) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(result); err != nil {
		return err
	}
	for _, doc := range result.Documents {
		if doc == nil {
			return errors.New("缓存快照中存在空文档")
		}
		for k, v := range doc.MetaData {
			n, ok := v.(json.Number)
			if !ok {
				continue
			}
			if k == "document_id" || k == "kb_id" {
				u, err := strconv.ParseUint(n.String(), 10, 64)
				if err != nil {
					return err
				}
				doc.MetaData[k] = u
				continue
			}
			f, err := n.Float64()
			if err != nil {
				return err
			}
			doc.MetaData[k] = f
		}
	}
	return nil
}
