package domain

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

type defaultProfileForKB struct{}

func (defaultProfileForKB) ResolveDefaultProfile(ids []uint64) string {
	if slices.Contains(ids, uint64(9)) {
		return " DEEP_STUDY "
	}
	return "unknown"
}

func TestProfileResolution(t *testing.T) {
	for _, tc := range []struct {
		input, name, source      string
		d, s                     float64
		c, k, lo, hi, budget     int
		score, density, coverage float64
		study                    bool
	}{
		{"", "standard", "system_default", .55, .45, 24, 8, 1, 10, 3600, .35, .30, .35, false},
		{"  ", "standard", "system_default", .55, .45, 24, 8, 1, 10, 3600, .35, .30, .35, false},
		{" Standard ", "standard", "request", .55, .45, 24, 8, 1, 10, 3600, .35, .30, .35, false},
		{" STRICT_POLICY ", "strict_policy", "request", .35, .65, 30, 6, 1, 8, 2600, .45, .35, .45, false},
		{" DEEP_study ", "deep_study", "request", .60, .40, 48, 10, 2, 16, 4800, .15, .10, .15, true},
	} {
		p, err := ResolveStrategyProfile(tc.input)
		if err != nil || p.Name != tc.name || p.Source != tc.source || p.RequestedName != tc.input || p.DenseWeight != tc.d || p.SparseWeight != tc.s || p.CandidateTopK != tc.c || p.TokenBudget != tc.budget || !p.EvidenceGateEnabled || p.EvidenceMinRerankScore != tc.score || p.EvidenceMinDensity != tc.density || p.EvidenceMinCitationCoverage != tc.coverage || p.AllowMultiHop != tc.study || p.AllowTreeNavigation != (tc.name != StrategyProfileStandard) {
			t.Fatalf("%q: %+v, %v", tc.input, p, err)
		}
		if ResolveEffectiveTopK(p, -1) != tc.k || ResolveEffectiveTopK(p, 1) != tc.lo || ResolveEffectiveTopK(p, 42) != tc.hi || ResolveEffectiveTopK(p, 3) != 3 {
			t.Fatalf("TopK: %+v", p)
		}
	}
	for _, bad := range []string{"strict_polcy", "fast"} {
		_, err := ResolveStrategyProfile(bad)
		if !errors.Is(err, ErrInvalidStrategyProfile) || !strings.Contains(err.Error(), bad) || !strings.Contains(err.Error(), "standard, strict_policy, deep_study") {
			t.Fatal(err)
		}
	}
	r := ProfileResolver{DefaultProfileProvider: defaultProfileForKB{}}
	for _, tc := range []struct {
		req          string
		kb           uint64
		name, source string
	}{{"", 9, "deep_study", "kb_default"}, {"strict_policy", 9, "strict_policy", "request"}, {"", 1, "standard", "system_default"}} {
		p, err := r.Resolve(tc.req, []uint64{tc.kb})
		if err != nil || p.Name != tc.name || p.Source != tc.source {
			t.Fatal(p, err)
		}
	}
}
