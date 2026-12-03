package config

import (
	"errors"
	"math"
)

type AgenticRetrievalConfig struct {
	Enabled                bool    `yaml:"enabled"`
	MaxHops                int     `yaml:"max_hops"`
	MaxSubQueries          int     `yaml:"max_sub_queries"`
	FastTimeoutMS          int     `yaml:"fast_timeout_ms"`
	AgenticTimeoutMS       int     `yaml:"agentic_timeout_ms"`
	MinRemainingMSForHop   int     `yaml:"min_remaining_ms_for_hop"`
	PlannerTimeoutMS       int     `yaml:"planner_timeout_ms"`
	SufficiencyMinTopScore float64 `yaml:"sufficiency_min_top_score"`
	SufficiencyMinHits     int     `yaml:"sufficiency_min_hits"`
	WindowExpandBefore     int     `yaml:"window_expand_before"`
	WindowExpandAfter      int     `yaml:"window_expand_after"`
	MaxMergedCandidates    int     `yaml:"max_merged_candidates"`
}

func DefaultAgenticRetrievalConfig() AgenticRetrievalConfig {
	return AgenticRetrievalConfig{Enabled: true, MaxHops: 2, MaxSubQueries: 3, FastTimeoutMS: 2000, AgenticTimeoutMS: 4500, MinRemainingMSForHop: 800, PlannerTimeoutMS: 1200, SufficiencyMinTopScore: 0.6, SufficiencyMinHits: 2, WindowExpandBefore: 1, WindowExpandAfter: 1, MaxMergedCandidates: 24}
}
func (a AgenticRetrievalConfig) validate() error {
	if a.MaxHops < 0 || a.MaxHops > 2 || a.MaxSubQueries < 1 || a.MaxSubQueries > 3 {
		return errors.New("rag.agentic 跳数或子查询数超出范围")
	}
	if min(a.FastTimeoutMS, a.AgenticTimeoutMS, a.PlannerTimeoutMS) <= 0 || a.MinRemainingMSForHop < 0 || max(a.FastTimeoutMS, a.AgenticTimeoutMS, a.PlannerTimeoutMS, a.MinRemainingMSForHop) > 2147483647 {
		return errors.New("rag.agentic 时间预算无效")
	}
	if math.IsNaN(a.SufficiencyMinTopScore) || a.SufficiencyMinTopScore < 0 || a.SufficiencyMinTopScore > 1 || min(a.SufficiencyMinHits, a.MaxMergedCandidates) < 1 || min(a.WindowExpandBefore, a.WindowExpandAfter) < 0 {
		return errors.New("rag.agentic 证据或窗口配置无效")
	}
	return nil
}
