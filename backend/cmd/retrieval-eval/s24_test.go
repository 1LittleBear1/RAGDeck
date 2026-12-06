package main

import (
	d "interview-agents/internal/contexts/evaluation/domain"
	infra "interview-agents/internal/contexts/evaluation/infrastructure"
	"testing"
)

func TestS24Presets(t *testing.T) {
	b, err := infra.LoadProfileBundle("../../scripts/evaluation/s24_demo_corpus/profiles_s24_ablation.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = d.ValidateStrategyProfiles(b.Profiles); err != nil {
		t.Fatal(err)
	}
	p := b.Profiles
	if len(p) != 5 || !p[0].Baseline || p[0].Mode != "dense" || !p[1].SkipRerank || p[2].SkipRerank || p[3].DomainProfile != "standard" || p[4].DomainProfile != "strict_policy" {
		t.Fatal(p)
	}
	for _, s := range p[1:] {
		if s.FusionStrategy != "rrf_v1" || s.Mode != "hybrid" {
			t.Fatal(s)
		}
	}
}
