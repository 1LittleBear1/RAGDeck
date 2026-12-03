package domain

import (
	"regexp"
	"strings"
)

const (
	RetrievalModeFast           = "fast"
	RetrievalModeAuto           = "auto"
	RetrievalModeAgentic        = "agentic"
	AgenticActionSubQuerySearch = "sub_query_search"
	AgenticActionRewriteSearch  = "rewrite_search"
	AgenticActionExpandWindow   = "expand_window"
	AgenticActionTreeNavigate   = "tree_navigate"
	AgenticActionStop           = "stop"
)

func AgenticActions() []string {
	return []string{AgenticActionSubQuerySearch, AgenticActionRewriteSearch, AgenticActionExpandWindow, AgenticActionTreeNavigate, AgenticActionStop}
}
func QueryFingerprint(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
func NewAgenticQueries(queries []string, history []string, limit int) []string {
	seen := map[string]bool{}
	for _, q := range history {
		seen[QueryFingerprint(q)] = true
	}
	var out []string
	for _, q := range queries {
		if len(out) >= limit {
			break
		}
		key := QueryFingerprint(q)
		if key == "" || seen[key] || len([]rune(q)) > 4000 {
			continue
		}
		seen[key] = true
		out = append(out, strings.TrimSpace(q))
	}
	return out
}

// PlannerEvidenceSummary 只传问题中也出现的词组，避免把商家原文及其联系方式发给规划模型。
func PlannerEvidenceSummary(query, content string) string {
	var terms []string
	body := strings.ToLower(content)
	seen := map[string]bool{}
	for _, word := range strings.Fields(strings.ToLower(query)) {
		runes := []rune(word)
		for i := 0; i+1 < len(runes); i++ {
			term := string(runes[i : i+2])
			if !seen[term] && strings.Contains(body, term) {
				terms = append(terms, term)
				seen[term] = true
				if len(terms) == 12 {
					return strings.Join(terms, " ")
				}
			}
		}
	}
	return strings.Join(terms, " ")
}

type RouteDecision struct {
	Split  bool
	Reason string
}

var comparisonCue = regexp.MustCompile(`(?i)区别|对比|差异|分别|还是|以及|同时|相比|比较|不同|\b(vs\.?|versus|compare|and)\b`)
var divider = regexp.MustCompile(`(?i)以及|同时|还是|与|和|、|\b(vs\.?|versus|and)\b|对比`)
var comparisonTail = regexp.MustCompile(`(?:的)?(?:区别|差异|对比|分别|不同).*$`)

func SplitComparisonQueries(query string, maxSub int) []string {
	if maxSub < 2 || !comparisonCue.MatchString(query) {
		return nil
	}
	q := strings.TrimSpace(query)
	for _, prefix := range []string{"对比", "比较", "compare "} {
		q = strings.TrimPrefix(q, prefix)
	}
	parts := divider.Split(q, -1)
	var out []string
	seen := map[string]bool{}
	for _, p := range parts {
		p = strings.Trim(comparisonTail.ReplaceAllString(p, ""), " ，,。？?")
		key := strings.ToLower(p)
		if p != "" && !seen[key] {
			out = append(out, p)
			seen[key] = true
		}
		if len(out) >= maxSub {
			break
		}
	}
	if len(out) < 2 {
		return nil
	}
	return out
}
func EvaluateInitialRoute(query, mode string) RouteDecision {
	if mode == RetrievalModeFast {
		return RouteDecision{Reason: "fast"}
	}
	if len(SplitComparisonQueries(query, 3)) > 1 {
		return RouteDecision{true, "comparison_split"}
	}
	return RouteDecision{Reason: "initial_then_assess"}
}

type SufficiencyReport struct {
	Sufficient bool
	TopScore   float64
	ValidHits  int
	Reason     string
}

func EvaluateEvidenceSufficiency(query string, candidates []CandidateDoc, minTopScore float64, minHits int) SufficiencyReport {
	var r SufficiencyReport
	var body strings.Builder
	for _, c := range candidates {
		if strings.TrimSpace(c.Content) == "" {
			continue
		}
		r.ValidHits++
		r.TopScore = max(r.TopScore, c.Score)
		body.WriteString(strings.ToLower(c.Content))
		body.WriteByte('\n')
	}
	switch {
	case r.ValidHits == 0:
		r.Reason = "empty_hits"
	case r.TopScore < minTopScore:
		r.Reason = "low_top_score"
	case r.ValidHits < minHits:
		r.Reason = "insufficient_hits"
	default:
		for _, aspect := range SplitComparisonQueries(query, 3) {
			subject, _, ok := strings.Cut(aspect, "版")
			if ok {
				aspect = subject + "版"
			}
			if !strings.Contains(body.String(), strings.ToLower(aspect)) {
				r.Reason = "missing_comparison_aspect"
				return r
			}
		}
		r.Sufficient = true
		r.Reason = "sufficient"
	}
	return r
}

type AgenticStepTrace struct {
	Hop             int      `json:"hop"`
	Phase           string   `json:"phase"`
	Action          string   `json:"action"`
	Reason          string   `json:"reason"`
	SubQueries      []string `json:"sub_queries"`
	InputCandidates int      `json:"input_candidates"`
	AddedCandidates int      `json:"added_candidates"`
	LatencyMs       int64    `json:"latency_ms"`
	Degraded        bool     `json:"degraded"`
	DegradeReason   string   `json:"degrade_reason"`
}

type AgenticMetrics struct {
	AgenticEnabled  bool               `json:"agentic_enabled"`
	RequestedMode   string             `json:"requested_mode"`
	EffectiveMode   string             `json:"effective_mode"`
	RouteReason     string             `json:"route_reason"`
	HopCount        int                `json:"hop_count"`
	PlannerCalls    int                `json:"planner_calls"`
	SubQueryCount   int                `json:"sub_query_count"`
	StopReason      string             `json:"stop_reason"`
	BudgetExhausted bool               `json:"budget_exhausted"`
	DegradeReason   string             `json:"degrade_reason"`
	TotalLatencyMs  int64              `json:"total_latency_ms"`
	Steps           []AgenticStepTrace `json:"steps"`
}
