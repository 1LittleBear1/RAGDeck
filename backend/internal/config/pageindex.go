package config

import (
	"fmt"
	"math"
)

type PageIndexConfig struct {
	Enabled              bool    `yaml:"enabled"`
	MinChunksForSummary  int     `yaml:"min_chunks_for_summary"`
	MaxSummaryChars      int     `yaml:"max_summary_chars"`
	SummaryConcurrency   int     `yaml:"summary_concurrency"`
	SummaryTimeoutMS     int     `yaml:"summary_timeout_ms"`
	NavTimeoutMS         int     `yaml:"nav_timeout_ms"`
	MaxCandidateDocs     int     `yaml:"max_candidate_docs"`
	MaxTreeNodesInPrompt int     `yaml:"max_tree_nodes_in_prompt"`
	MaxSelectedNodes     int     `yaml:"max_selected_nodes"`
	MaxChunksPerNode     int     `yaml:"max_chunks_per_node"`
	MaxTreeChunks        int     `yaml:"max_tree_chunks"`
	TreeRRFWeight        float64 `yaml:"tree_rrf_weight"`
}

func DefaultPageIndexConfig() PageIndexConfig {
	return PageIndexConfig{Enabled: true, MinChunksForSummary: 12, MaxSummaryChars: 120, SummaryConcurrency: 2, SummaryTimeoutMS: 8000, NavTimeoutMS: 1500, MaxCandidateDocs: 3, MaxTreeNodesInPrompt: 100, MaxSelectedNodes: 3, MaxChunksPerNode: 4, MaxTreeChunks: 10, TreeRRFWeight: 0.9}
}
func (p PageIndexConfig) validate() error {
	if p.MinChunksForSummary <= 0 {
		return fmt.Errorf("rag.pageindex.min_chunks_for_summary 必须是正数")
	}
	if p.MaxSummaryChars <= 0 {
		return fmt.Errorf("rag.pageindex.max_summary_chars 必须是正数")
	}
	if p.SummaryConcurrency <= 0 {
		return fmt.Errorf("rag.pageindex.summary_concurrency 必须是正数")
	}
	if p.SummaryTimeoutMS <= 0 {
		return fmt.Errorf("rag.pageindex.summary_timeout_ms 必须是正数")
	}
	if p.NavTimeoutMS <= 0 {
		return fmt.Errorf("rag.pageindex.nav_timeout_ms 必须是正数")
	}
	if p.MaxCandidateDocs <= 0 {
		return fmt.Errorf("rag.pageindex.max_candidate_docs 必须是正数")
	}
	if p.MaxTreeNodesInPrompt <= 0 {
		return fmt.Errorf("rag.pageindex.max_tree_nodes_in_prompt 必须是正数")
	}
	if p.MaxSelectedNodes <= 0 {
		return fmt.Errorf("rag.pageindex.max_selected_nodes 必须是正数")
	}
	if p.MaxChunksPerNode <= 0 {
		return fmt.Errorf("rag.pageindex.max_chunks_per_node 必须是正数")
	}
	if p.MaxTreeChunks <= 0 {
		return fmt.Errorf("rag.pageindex.max_tree_chunks 必须是正数")
	}
	if p.TreeRRFWeight <= 0 || math.IsNaN(p.TreeRRFWeight) || math.IsInf(p.TreeRRFWeight, 0) {
		return fmt.Errorf("rag.pageindex.tree_rrf_weight 必须是正数")
	}
	return nil
}
