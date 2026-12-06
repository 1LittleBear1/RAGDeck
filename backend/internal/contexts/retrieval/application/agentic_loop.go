package application

import (
	"context"
	"errors"
	"fmt"
	"golang.org/x/sync/errgroup"
	"interview-agents/internal/config"
	d "interview-agents/internal/contexts/retrieval/domain"
	"slices"
	"sort"
	"strings"
	"time"
)

type RoundExecOptions struct {
	SkipTree bool
	TopK     int
	Mode     string
	Scope    d.TreeNavigateRequest
}
type RoundExecResult struct {
	Candidates []d.CandidateDoc
	Metrics    SearchMetrics
	Debug      *DebugTrace
}
type RoundExecutor func(context.Context, string, RoundExecOptions) (RoundExecResult, error)
type AgenticLoop struct {
	StepObserver   func(d.AgenticStepTrace)
	Config         config.AgenticRetrievalConfig
	Planner        d.AgenticPlannerPort
	WindowExpander d.ChunkWindowExpanderPort
	TreeNavigator  d.TreeNavigatorPort
	Reranker       d.RerankerPort
}
type LoopResult struct {
	Candidates []d.CandidateDoc
	Rounds     []RoundExecResult
	Metrics    d.AgenticMetrics
}
type loopState struct {
	observer func(d.AgenticStepTrace)
	LoopResult
	query   string
	scope   d.TreeNavigateRequest
	history []string
	actions map[string]bool
}

func (l AgenticLoop) Run(parent context.Context, query string, profile d.StrategyProfileSpec, requested string, scope d.TreeNavigateRequest, round RoundExecutor) (out LoopResult, err error) {
	if err = parent.Err(); err != nil {
		return
	}
	c := l.Config
	mode, hops, err := d.ResolveRetrievalMode(profile, requested)
	if err != nil {
		return out, err
	}
	if !c.Enabled {
		mode = d.RetrievalModeFast
	}
	hops = min(hops, c.MaxHops)
	budget := c.AgenticTimeoutMS
	if mode == d.RetrievalModeFast {
		budget = c.FastTimeoutMS
	}
	ctx, cancel := context.WithTimeout(parent, time.Duration(budget)*time.Millisecond)
	defer cancel()
	start := time.Now()
	route := d.EvaluateInitialRoute(query, mode)
	s := loopState{observer: l.StepObserver, query: query, scope: scope, actions: map[string]bool{}}
	m := &s.Metrics
	m.RequestedMode, m.EffectiveMode, m.AgenticEnabled, m.RouteReason = requested, mode, c.Enabled, route.Reason
	s.trace(0, "route", "", route.Reason, nil, 0, 0, start, "")
	defer func() {
		if parent.Err() != nil {
			err = parent.Err()
			m.StopReason = "parent_canceled"
		} else if err != nil && m.StopReason == "" {
			m.StopReason = "retrieval_error"
		}
		s.trace(m.HopCount, "stop", d.AgenticActionStop, m.StopReason, nil, len(s.Candidates), 0, time.Now(), "")
		m.TotalLatencyMs = time.Since(start).Milliseconds()
		out = s.LoopResult
	}()
	queries := []string{query}
	if mode != d.RetrievalModeFast {
		// 任何额外读取都必须有显式租户和授权知识库。
		if scope.TenantID == 0 || len(scope.AllowedKBIDs) == 0 || slices.Contains(scope.AllowedKBIDs, uint64(0)) {
			return out, errors.New("多跳检索缺少有效授权范围")
		}
		if route.Split && hops > 0 {
			if split := d.SplitComparisonQueries(query, c.MaxSubQueries); len(split) > 1 {
				queries = split
			}
		}
	}
	opts := RoundExecOptions{Mode: mode, Scope: scope}
	s.history = append(s.history, queries...)
	stage := time.Now()
	results, roundErr := runQueries(ctx, round, queries, opts)
	initial := s.collect(results)
	if len(queries) > 1 {
		m.SubQueryCount += len(queries)
	}
	s.Candidates = initial
	if mode != d.RetrievalModeFast {
		s.Candidates, _ = mergeCandidates(nil, initial, c.MaxMergedCandidates)
	}
	action := ""
	if len(queries) > 1 {
		action = d.AgenticActionSubQuerySearch
	}
	s.trace(0, "initial", action, "", queries, 0, len(s.Candidates), stage, errorReason(roundErr))
	if parent.Err() != nil {
		return out, parent.Err()
	}
	if errors.Is(roundErr, context.Canceled) {
		return out, roundErr
	}
	if len(results) == 0 && roundErr != nil {
		return out, roundErr
	}
	if mode == d.RetrievalModeFast {
		m.StopReason = "fast_single_round"
		return out, ctx.Err()
	}
	for hop := 1; hop <= hops; hop++ {
		if parent.Err() != nil {
			return out, parent.Err()
		}
		deadline, _ := ctx.Deadline()
		if ctx.Err() != nil || time.Until(deadline) < time.Duration(c.MinRemainingMSForHop)*time.Millisecond {
			s.exhaust()
			break
		}
		report := d.EvaluateEvidenceSufficiency(query, s.Candidates, c.SufficiencyMinTopScore, c.SufficiencyMinHits)
		if report.Sufficient {
			m.StopReason = "evidence_sufficient"
			break
		}
		stage = time.Now()
		plan, degradation := l.plan(ctx, &s, hops-hop+1)
		s.trace(hop, "plan", plan.Action, report.Reason, plan.SubQueries, len(s.Candidates), 0, stage, degradation)
		if parent.Err() != nil {
			return out, parent.Err()
		}
		if ctx.Err() != nil {
			s.exhaust()
			break
		}
		if time.Until(deadline) < time.Duration(c.MinRemainingMSForHop)*time.Millisecond {
			s.exhaust()
			break
		}
		if plan.Action == d.AgenticActionStop {
			m.StopReason = "planner_stop"
			if degradation != "" {
				m.StopReason = "planner_degraded_fallback"
			}
			break
		}
		var qs []string
		switch plan.Action {
		case d.AgenticActionSubQuerySearch:
			qs = plan.SubQueries
		case d.AgenticActionRewriteSearch:
			qs = []string{plan.RewriteQuery}
		}
		key := fmt.Sprintf("%s/%d/%d", plan.Action, plan.TargetDocID, plan.TargetChunkIndex)
		if plan.Action == d.AgenticActionRewriteSearch || plan.Action == d.AgenticActionSubQuerySearch {
			qs = d.NewAgenticQueries(qs, s.history, c.MaxSubQueries)
			if len(qs) == 0 {
				m.StopReason = "duplicate_action_early_stop"
				break
			}
			s.history = append(s.history, qs...)
		} else if s.actions[key] {
			m.StopReason = "duplicate_action_early_stop"
			break
		}
		s.actions[key] = true
		m.HopCount = hop
		stage = time.Now()
		var more []d.CandidateDoc
		var actionErr error
		// 去重与预算检查通过后再通知，避免把未执行的计划展示为工具调用。
		if l.StepObserver != nil {
			l.StepObserver(d.AgenticStepTrace{Hop: hop, Phase: "tool_start", Action: plan.Action})
		}
		switch plan.Action {
		case d.AgenticActionSubQuerySearch, d.AgenticActionRewriteSearch:
			opts.SkipTree = true
			opts.TopK = c.MaxMergedCandidates
			batch, e := runQueries(ctx, round, qs, opts)
			actionErr = e
			more = s.collect(batch)
			m.SubQueryCount += len(qs)
		case d.AgenticActionExpandWindow:
			more, actionErr = l.WindowExpander.Expand(ctx, d.ChunkWindowExpandRequest{TenantID: scope.TenantID, AllowedKBIDs: scope.AllowedKBIDs, MetadataFilter: scope.MetadataFilter, DocumentID: plan.TargetDocID, ChunkIndex: plan.TargetChunkIndex, Before: c.WindowExpandBefore, After: c.WindowExpandAfter})
		case d.AgenticActionTreeNavigate:
			r := scope
			r.Query = query
			tree, e := l.TreeNavigator.Navigate(ctx, r)
			actionErr = e
			more = tree.Candidates
		}
		s.trace(hop, "execute", plan.Action, plan.Reason, qs, len(s.Candidates), 0, stage, errorReason(actionErr))
		if parent.Err() != nil {
			return out, parent.Err()
		}
		if errors.Is(actionErr, context.Canceled) {
			return out, actionErr
		}
		before := len(s.Candidates)
		stage = time.Now()
		merged, added := mergeCandidates(s.Candidates, more, c.MaxMergedCandidates)
		improved := len(merged) > 0 && (before == 0 || merged[0].Score > s.Candidates[0].Score)
		s.Candidates = merged
		s.trace(hop, "merge", plan.Action, "", nil, before, added, stage, "")
		if ctx.Err() != nil {
			s.exhaust()
			break
		}
		if added == 0 && !improved {
			m.StopReason = "no_progress_early_stop"
			break
		}
	}
	if m.StopReason == "" {
		m.StopReason = "max_hops"
		if d.EvaluateEvidenceSufficiency(query, s.Candidates, c.SufficiencyMinTopScore, c.SufficiencyMinHits).Sufficient {
			m.StopReason = "evidence_sufficient"
		}
	}
	if !m.BudgetExhausted && parent.Err() == nil && ctx.Err() == nil && l.Reranker != nil && (m.HopCount > 0 || len(queries) > 1) && len(s.Candidates) > 0 {
		ranked, _, e := l.Reranker.Rerank(ctx, query, slices.Clone(s.Candidates))
		if errors.Is(e, context.Canceled) {
			return out, e
		}
		if e == nil && ctx.Err() == nil && len(ranked) > 0 {
			s.Candidates = ranked[:min(c.MaxMergedCandidates, len(ranked))]
		} else if e != nil {
			m.DegradeReason = errorReason(e)
		}
	}
	if ctx.Err() != nil {
		s.exhaust()
	}
	return out, nil
}

func runQueries(ctx context.Context, run RoundExecutor, qs []string, opts RoundExecOptions) ([]RoundExecResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(qs) == 1 {
		v, err := run(ctx, qs[0], opts)
		if err != nil {
			return nil, err
		}
		return []RoundExecResult{v}, nil
	}
	group, children := errgroup.WithContext(ctx)
	type slot struct {
		result RoundExecResult
		err    error
	}
	slots := make([]slot, len(qs))
	for i, q := range qs {
		if err := children.Err(); err != nil {
			slots[i].err = err
			continue
		}
		group.Go(func() error {
			if err := children.Err(); err != nil {
				slots[i].err = err
				return err
			}
			slots[i].result, slots[i].err = run(children, q, opts)
			// 单路失败仍等待其余路径，取消由父上下文广播。
			return nil
		})
	}
	waitErr := group.Wait()
	var results []RoundExecResult
	for _, v := range slots {
		if v.err == nil {
			results = append(results, v.result)
		} else {
			waitErr = errors.Join(waitErr, v.err)
		}
	}
	return results, waitErr
}
func (s *loopState) collect(results []RoundExecResult) []d.CandidateDoc {
	var docs []d.CandidateDoc
	for _, r := range results {
		docs = append(docs, r.Candidates...)
		r.Candidates = nil
		s.Rounds = append(s.Rounds, r)
	}
	return docs
}
func (s *loopState) trace(hop int, phase, action, reason string, qs []string, before, added int, start time.Time, degradation string) {
	s.Metrics.Steps = append(s.Metrics.Steps, d.AgenticStepTrace{Hop: hop, Phase: phase, Action: action, Reason: reason, SubQueries: qs, InputCandidates: before, AddedCandidates: added, LatencyMs: time.Since(start).Milliseconds(), Degraded: degradation != "", DegradeReason: degradation})
	if s.observer != nil {
		step := s.Metrics.Steps[len(s.Metrics.Steps)-1]
		step.SubQueries = slices.Clone(step.SubQueries)
		s.observer(step)
	}
	if degradation != "" {
		s.Metrics.DegradeReason = degradation
	}
}
func (s *loopState) exhaust() {
	s.Metrics.BudgetExhausted = true
	s.Metrics.StopReason = "budget_exhausted_fallback"
}
func errorReason(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func (l AgenticLoop) plan(ctx context.Context, s *loopState, remaining int) (d.AgenticPlanDecision, string) {
	allowed := []string{d.AgenticActionSubQuerySearch, d.AgenticActionRewriteSearch, d.AgenticActionStop}
	var evidence []d.AgenticEvidence
	for _, c := range s.Candidates {
		if c.Citation.DocumentID > 0 && c.Citation.ChunkIndex >= 0 && slices.Contains(s.scope.AllowedKBIDs, c.Citation.KBID) {
			evidence = append(evidence, d.AgenticEvidence{Summary: d.PlannerEvidenceSummary(s.query, c.Content), DocumentID: c.Citation.DocumentID, ChunkIndex: c.Citation.ChunkIndex, Score: c.Score})
		}
	}
	if l.WindowExpander != nil && len(evidence) > 0 {
		allowed = append(allowed, d.AgenticActionExpandWindow)
	}
	if l.TreeNavigator != nil {
		allowed = append(allowed, d.AgenticActionTreeNavigate)
	}
	reason := "planner_unconfigured"
	if l.Planner != nil {
		s.Metrics.PlannerCalls++
		pc, cancel := context.WithTimeout(ctx, time.Duration(l.Config.PlannerTimeoutMS)*time.Millisecond)
		p, err := l.Planner.Plan(pc, d.AgenticPlanRequest{Query: s.query, Evidence: evidence, History: s.history, AllowedActions: allowed, RemainingHops: remaining})
		pe := pc.Err()
		cancel()
		switch {
		case pe != nil:
			reason = pe.Error()
		case err != nil:
			reason = err.Error()
		case !slices.Contains(allowed, p.Action):
			reason = "invalid_planner_action"
		case p.Action == d.AgenticActionExpandWindow && !slices.ContainsFunc(evidence, func(e d.AgenticEvidence) bool {
			return e.DocumentID == p.TargetDocID && e.ChunkIndex == p.TargetChunkIndex
		}):
			reason = "invalid_window_target"
		default:
			return p, ""
		}
	}
	if l.WindowExpander != nil && len(evidence) > 0 {
		return d.AgenticPlanDecision{Action: d.AgenticActionExpandWindow, TargetDocID: evidence[0].DocumentID, TargetChunkIndex: evidence[0].ChunkIndex}, reason
	}
	qs := d.SplitComparisonQueries(s.query, l.Config.MaxSubQueries)
	if len(qs) == 0 {
		q := strings.TrimSpace(strings.TrimRight(strings.TrimPrefix(s.query, "请问"), "？?。"))
		if q != s.query {
			qs = []string{q}
		}
	}
	if len(qs) > 0 {
		return d.AgenticPlanDecision{Action: d.AgenticActionSubQuerySearch, SubQueries: qs}, reason
	}
	return d.AgenticPlanDecision{Action: d.AgenticActionStop}, reason
}
func candidateKey(c d.CandidateDoc) string {
	if c.Citation.DocumentID > 0 && c.Citation.ChunkIndex >= 0 {
		return fmt.Sprintf("doc:%d/%d", c.Citation.DocumentID, c.Citation.ChunkIndex)
	}
	if c.Citation.ChunkID != "" {
		return "id:" + c.Citation.ChunkID
	}
	return "id:" + c.ID
}
func mergeCandidates(old, more []d.CandidateDoc, limit int) ([]d.CandidateDoc, int) {
	pool := slices.Clone(old)
	index := map[string]int{}
	for i, c := range old {
		index[candidateKey(c)] = i
	}
	for _, c := range more {
		key := candidateKey(c)
		if i, ok := index[key]; ok {
			if c.Score > pool[i].Score {
				pool[i] = c
			}
			continue
		}
		index[key] = len(pool)
		pool = append(pool, c)
	}
	sort.SliceStable(pool, func(i, j int) bool { return pool[i].Score > pool[j].Score })
	pool = pool[:min(limit, len(pool))]
	oldKeys := map[string]bool{}
	for _, c := range old {
		oldKeys[candidateKey(c)] = true
	}
	added := 0
	for _, c := range pool {
		if !oldKeys[candidateKey(c)] {
			added++
		}
	}
	return pool, added
}
