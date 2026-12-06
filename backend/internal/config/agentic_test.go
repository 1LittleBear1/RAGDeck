package config

import (
	"gopkg.in/yaml.v3"
	"testing"
)

func TestAgenticConfigDefaultsAndBounds(t *testing.T) {
	c := DefaultAgenticRetrievalConfig()
	want := AgenticRetrievalConfig{true, 2, 3, 2000, 4500, 800, 1200, .6, 2, 1, 1, 24}
	if c != want {
		t.Fatal(c)
	}
	for _, key := range []string{"max_hops: -1", "max_hops: 3", "max_sub_queries: 0", "max_sub_queries: 4", "fast_timeout_ms: 0", "agentic_timeout_ms: -1", "min_remaining_ms_for_hop: -1", "planner_timeout_ms: 0", "sufficiency_min_top_score: 1.1", "sufficiency_min_top_score: .nan", "sufficiency_min_hits: 0", "window_expand_before: -1", "window_expand_after: -1", "max_merged_candidates: 0"} {
		c := want
		if err := yaml.Unmarshal([]byte(key), &c); err != nil {
			t.Fatal(err)
		}
		if c.validate() == nil {
			t.Fatal(key)
		}
	}
	if err := yaml.Unmarshal([]byte("enabled: false\nmax_hops: 0"), &c); err != nil {
		t.Fatal(err)
	}
	if c.Enabled || c.MaxHops != 0 || c.validate() != nil {
		t.Fatal(c)
	}
}
