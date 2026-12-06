package domain

import (
	"errors"
	"testing"
)

func TestPlannerEvidenceSummary(t *testing.T) {
	summary := PlannerEvidenceSummary("退款例外", "仅提供退款，联系账号 merchant-private")
	if summary != "退款" {
		t.Fatal(summary)
	}
}
func TestAgenticProfiles(t *testing.T) {
	for _, tc := range []struct {
		profile, request, mode string
		hops                   int
	}{{"standard", "", "fast", 0}, {"strict_policy", "", "auto", 1}, {"deep_study", "", "agentic", 2}, {"standard", "agentic", "agentic", 1}, {"deep_study", "auto", "auto", 2}, {"strict_policy", "fast", "fast", 0}} {
		p, e := ResolveStrategyProfile(tc.profile)
		if e != nil {
			t.Fatal(e)
		}
		mode, h, e := ResolveRetrievalMode(p, tc.request)
		if e != nil || mode != tc.mode || h != tc.hops {
			t.Fatal(tc, mode, h, e)
		}
	}
	if _, _, err := ResolveRetrievalMode(StrategyProfileSpec{}, "unsafe"); !errors.Is(err, ErrInvalidRetrievalMode) {
		t.Fatal(err)
	}
}
func TestAgenticRoutingAndSufficiency(t *testing.T) {
	q := "Pro版和青春版售后区别"
	for _, v := range []string{q, "A vs B", "比较 A 与 B 的差异", "退货以及换货", "质保同时维修"} {
		if !EvaluateInitialRoute(v, "auto").Split || len(SplitComparisonQueries(v, 2)) != 2 || EvaluateInitialRoute(v, "fast").Split {
			t.Fatal(v)
		}
	}
	docs := []CandidateDoc{{Content: "Pro版保修", Score: 0.9}, {Content: "不同渠道"}}
	for _, tc := range []struct {
		docs  []CandidateDoc
		score float64
		hits  int
		want  string
	}{{nil, .6, 2, "empty_hits"}, {docs, 1, 2, "low_top_score"}, {docs, .6, 3, "insufficient_hits"}, {docs, .6, 2, "missing_comparison_aspect"}, {append(docs, CandidateDoc{Content: "青春版"}), .6, 2, "sufficient"}} {
		r := EvaluateEvidenceSufficiency(q, tc.docs, tc.score, tc.hits)
		if r.Reason != tc.want || r.Sufficient != (tc.want == "sufficient") {
			t.Fatal(r)
		}
	}
}
