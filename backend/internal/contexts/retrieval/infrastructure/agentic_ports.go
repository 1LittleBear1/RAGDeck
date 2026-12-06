package infrastructure

import (
	"interview-agents/internal/config"
	"interview-agents/internal/contexts/retrieval/domain"
	"interview-agents/internal/contexts/retrieval/infrastructure/agentic"
	"interview-agents/internal/contexts/retrieval/infrastructure/pageindex"
	"interview-agents/internal/milvus/retrieval"
)

// AgenticPorts 在现有检索适配层组装只读能力，应用状态机只持有领域端口。
type AgenticPorts struct {
	Planner  domain.AgenticPlannerPort
	Window   domain.ChunkWindowExpanderPort
	Tree     domain.TreeNavigatorPort
	Reranker domain.RerankerPort
}

func NewAgenticPorts(cfg *config.Config, engine *retrieval.HybridRetriever, enableTree bool) AgenticPorts {
	p := AgenticPorts{Planner: agentic.NewPlanner(cfg), Window: agentic.NewWindowExpander()}
	if engine != nil {
		if enableTree {
			p.Tree = pageindex.New(cfg)
		}
		if r := engine.ConfiguredReranker(); r != nil {
			p.Reranker = NewRerankerAdapter(r)
		}
	}
	return p
}
