package retrieval

import (
	"context"
	"interview-agents/internal/contexts/retrieval/domain"
	"slices"
	"sync"
	"time"
)

func (c *HybridRetrieverConfig) startTree(ctx context.Context, req *HybridSearchRequest) (func() (domain.TreeNavigateResult, domain.TreeNavMetrics), context.CancelFunc) {
	if req.TreeBatch != nil {
		return func() (domain.TreeNavigateResult, domain.TreeNavMetrics) {
			out, m := req.TreeBatch()
			var scoped []domain.CandidateDoc
			for _, doc := range out.Candidates {
				if slices.Contains(req.TreeRequest.AllowedKBIDs, doc.Citation.KBID) {
					scoped = append(scoped, doc)
				}
			}
			out.Candidates = scoped
			return out, m
		}, func() {}
	}
	p := c.PageIndex
	profile, err := domain.ResolveStrategyProfile(req.StrategyProfile)
	enabled := err == nil && p.Enabled && profile.TreeEnabled(req.EnableTreeNavigation)
	status := "disabled"
	if enabled && c.TreeNavigator == nil {
		status = "skipped_no_model"
	}
	if enabled && (req.Category != "" || req.Language != "" || req.MetadataFilterExpr != "" && !req.TreeRequest.MetadataFilter.Applied) {
		status = "skipped_filter"
	}
	if !enabled || c.TreeNavigator == nil || status == "skipped_filter" {
		return func() (domain.TreeNavigateResult, domain.TreeNavMetrics) {
			reason := ""
			if enabled {
				reason = status
			}
			return domain.TreeNavigateResult{}, domain.TreeNavMetrics{TreeNavEnabled: enabled, TreeNavStatus: status, TreeNavDegradeReason: reason}
		}, func() {}
	}
	r := req.TreeRequest
	r.Query = req.OriginalQuery
	r.MaxDocs = p.MaxCandidateDocs
	r.MaxSelectedNodes = p.MaxSelectedNodes
	r.MaxNodesInPrompt = p.MaxTreeNodesInPrompt
	r.MaxTotalChunks = p.MaxTreeChunks
	r.MaxChunksPerNode = p.MaxChunksPerNode
	start := time.Now()
	navCtx, cancel := context.WithTimeout(ctx, time.Duration(p.NavTimeoutMS)*time.Millisecond)
	ch := make(chan domain.TreeNavigateResult, 1)
	go func() {
		var out domain.TreeNavigateResult
		defer func() {
			if recover() != nil {
				out = domain.TreeNavigateResult{Status: "error", DegradeReason: "navigator_panic"}
			}
			out.LatencyMs = time.Since(start).Milliseconds()
			if navCtx.Err() != nil {
				out = treeCanceled(navCtx.Err(), out.LatencyMs)
			}
			if len(out.Candidates) == 0 && out.DegradeReason == "" {
				out.DegradeReason = out.Status
			}
			ch <- out
		}()
		res, err := c.TreeNavigator.Navigate(navCtx, r)
		out = res
		if err != nil {
			out.Status = "error"
			out.Candidates = nil
			if out.DegradeReason == "" {
				out.DegradeReason = "navigator_error"
			}
		} else if len(out.Candidates) == 0 && out.Status == "" {
			out.Status = "empty"
		} else if out.Status == "" {
			out.Status = "ok"
		}
	}()
	return func() (domain.TreeNavigateResult, domain.TreeNavMetrics) {
		var out domain.TreeNavigateResult
		select {
		case out = <-ch:
		default:
			select {
			case out = <-ch:
			case <-navCtx.Done():
				out = treeCanceled(navCtx.Err(), min(time.Since(start).Milliseconds(), int64(p.NavTimeoutMS)))
			}
		}
		return out, domain.TreeNavMetrics{
			TreeNavEnabled: true, TreeNavStatus: out.Status, TreeNavLatencyMs: out.LatencyMs,
			TreeNavDegradeReason: out.DegradeReason, TreeNavCandidateDocs: out.CandidateDocCount,
			TreeNavSelectedNodes: out.SelectedNodes, TreeNavHits: len(out.Candidates),
		}
	}, cancel
}

func treeCanceled(err error, ms int64) domain.TreeNavigateResult {
	status := "canceled"
	if err == context.DeadlineExceeded {
		status = "timeout"
	}
	return domain.TreeNavigateResult{Status: status, DegradeReason: status, LatencyMs: ms}
}

// StartTreeBatch 对跨集合请求只选一次目录；各集合随后仅融合本集合授权范围内的证据。
func (h *HybridRetriever) StartTreeBatch(ctx context.Context, r domain.TreeNavigateRequest, profile string, override *bool) (func() (domain.TreeNavigateResult, domain.TreeNavMetrics), context.CancelFunc) {
	wait, cancel := h.config.startTree(ctx, &HybridSearchRequest{TreeRequest: r, OriginalQuery: r.Query, StrategyProfile: profile, EnableTreeNavigation: override})
	return sync.OnceValues(wait), cancel
}
