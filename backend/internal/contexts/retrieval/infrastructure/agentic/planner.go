package agentic

import (
	"context"
	"encoding/json"
	"errors"
	"interview-agents/internal/config"
	"interview-agents/internal/contexts/retrieval/domain"
	"interview-agents/internal/pageindexchat"
	"io"
	"slices"
	"strings"
	"time"
)

type chatPort interface {
	Complete(context.Context, string, string) (string, error)
}
type Planner struct {
	chat    chatPort
	timeout time.Duration
	maxSub  int
}

func NewPlanner(cfg *config.Config) domain.AgenticPlannerPort {
	chat := pageindexchat.New(cfg)
	if chat == nil {
		return nil
	}
	return &Planner{chat, time.Duration(cfg.RAG.Agentic.PlannerTimeoutMS) * time.Millisecond, cfg.RAG.Agentic.MaxSubQueries}
}
func (p *Planner) Plan(ctx context.Context, r domain.AgenticPlanRequest) (domain.AgenticPlanDecision, error) {
	var d domain.AgenticPlanDecision
	ctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()
	input, err := json.Marshal(r)
	if err != nil {
		return d, err
	}
	reply, err := p.chat.Complete(ctx, "只从 AllowedActions 选一个补查动作。证据含定位、分数及与问题重合的短语。仅返回 JSON，字段 action, reason, sub_queries, rewrite_query, target_doc_id, target_chunk_index。窗口位置只能来自已有证据。", string(input))
	if ctx.Err() != nil {
		return d, ctx.Err()
	}
	if err != nil {
		return d, err
	}
	reply = strings.TrimSpace(reply)
	const fence = "\x60\x60\x60"
	if strings.HasPrefix(reply, fence) && strings.HasSuffix(reply, fence) {
		reply = strings.TrimSpace(strings.TrimPrefix(strings.TrimSuffix(strings.TrimPrefix(reply, fence), fence), "json"))
	}
	dec := json.NewDecoder(strings.NewReader(reply))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		return d, errors.New("invalid_planner_json")
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return d, errors.New("invalid_planner_json")
	}
	if !slices.Contains(domain.AgenticActions(), d.Action) || !slices.Contains(r.AllowedActions, d.Action) {
		return d, errors.New("invalid_planner_action")
	}
	d.SubQueries = domain.NewAgenticQueries(d.SubQueries, nil, p.maxSub)
	d.RewriteQuery = strings.TrimSpace(d.RewriteQuery)
	if d.Action == domain.AgenticActionSubQuerySearch && len(d.SubQueries) == 0 || d.Action == domain.AgenticActionRewriteSearch && (d.RewriteQuery == "" || len([]rune(d.RewriteQuery)) > 4000) || d.Action == domain.AgenticActionExpandWindow && (d.TargetDocID == 0 || d.TargetChunkIndex < 0) {
		return d, errors.New("invalid_planner_arguments")
	}
	return d, nil
}
