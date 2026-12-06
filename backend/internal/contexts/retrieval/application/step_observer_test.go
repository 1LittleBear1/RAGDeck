package application

import (
	"context"
	"interview-agents/internal/config"
	d "interview-agents/internal/contexts/retrieval/domain"
	"reflect"
	"testing"
)

func TestAgenticStepObserverDuringSearch(t *testing.T) {
	var observed []d.AgenticStepTrace
	cfg := config.Config{}
	cfg.RAG.Agentic = config.DefaultAgenticRetrievalConfig()
	result, err := ExecuteSearchRounds(context.Background(), &cfg, ExecuteSearchParams{RetrievalMode: "fast", Query: "问题", StepObserver: func(s d.AgenticStepTrace) { observed = append(observed, s) }}, nil, func(context.Context, string, RoundExecOptions) (*SearchResult, error) {
		if len(observed) != 1 || observed[0].Phase != "route" {
			t.Fatal(observed)
		}
		return &SearchResult{}, nil
	})
	if err != nil || len(observed) != 3 || observed[1].Phase != "initial" || observed[2].Phase != "stop" || !reflect.DeepEqual(result.Metrics.Steps, observed) {
		t.Fatal(err, observed)
	}
}

// 重复的补查计划可见，但只给真正执行的工具发开始通知。
func TestObserverOnlyStartsExecutedPlan(t *testing.T) {
	for _, tc := range []struct {
		rewrite string
		want    int
	}{{"首轮问题", 0}, {"补充问题", 1}} {
		starts, executions := 0, 0
		loop := AgenticLoop{Config: config.DefaultAgenticRetrievalConfig(), Planner: fixedPlan(d.AgenticPlanDecision{Action: d.AgenticActionRewriteSearch, RewriteQuery: tc.rewrite}), StepObserver: func(s d.AgenticStepTrace) {
			if s.Phase == "tool_start" {
				starts++
			}
		}}
		_, err := loop.Run(context.Background(), "首轮问题", loopProfile(t, "deep_study"), "agentic", testScope(), func(ctx context.Context, q string, opts RoundExecOptions) (RoundExecResult, error) {
			if q != "首轮问题" {
				executions++
				if starts != executions {
					t.Fatal("开始通知未在执行前到达")
				}
			}
			return RoundExecResult{}, nil
		})
		if err != nil || starts != tc.want || executions != tc.want {
			t.Fatal(err, starts, executions)
		}
	}
}
