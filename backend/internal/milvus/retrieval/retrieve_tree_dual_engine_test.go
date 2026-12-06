package retrieval

import (
	"context"
	"errors"
	"interview-agents/internal/config"
	"interview-agents/internal/contexts/retrieval/domain"
	"testing"
	"time"
)

type navFunc func(context.Context, domain.TreeNavigateRequest) (domain.TreeNavigateResult, error)

func (f navFunc) Navigate(ctx context.Context, r domain.TreeNavigateRequest) (domain.TreeNavigateResult, error) {
	return f(ctx, r)
}
func TestTreeRouteParallelGateAndDeadline(t *testing.T) {
	cfg := HybridRetrieverConfig{PageIndex: config.DefaultPageIndexConfig()}
	cfg.PageIndex.NavTimeoutMS = 50
	on, off := true, false
	for _, tc := range []struct {
		name     string
		override *bool
		on       bool
	}{{"standard", nil, false}, {"strict_policy", nil, true}, {"deep_study", nil, true}, {"standard", &on, true}, {"deep_study", &off, false}} {
		entered := make(chan struct{})
		release := make(chan struct{})
		cfg.TreeNavigator = navFunc(func(ctx context.Context, r domain.TreeNavigateRequest) (domain.TreeNavigateResult, error) {
			close(entered)
			select {
			case <-release:
			case <-ctx.Done():
			}
			return domain.TreeNavigateResult{Status: "empty"}, nil
		})
		wait, cancel := cfg.startTree(context.Background(), &HybridSearchRequest{StrategyProfile: tc.name, EnableTreeNavigation: tc.override})
		if tc.on {
			select {
			case <-entered:
			case <-time.After(time.Second):
				t.Fatal("未并行启动")
			}
		}
		close(release)
		_, m := wait()
		cancel()
		if m.TreeNavEnabled != tc.on {
			t.Fatal(tc, m)
		}
	}
	for _, mode := range []string{"timeout", "error", "canceled"} {
		done := make(chan struct{})
		ctx, stop := context.WithCancel(context.Background())
		cfg.TreeNavigator = navFunc(func(ctx context.Context, r domain.TreeNavigateRequest) (domain.TreeNavigateResult, error) {
			defer close(done)
			if mode != "error" {
				select {
				case <-ctx.Done():
				case <-time.After(3 * time.Second):
				}
			}
			return domain.TreeNavigateResult{}, errors.New("原始错误")
		})
		start := time.Now()
		wait, cancel := cfg.startTree(ctx, &HybridSearchRequest{StrategyProfile: "deep_study"})
		if mode == "canceled" {
			stop()
		}
		_, m := wait()
		cancel()
		stop()
		if m.TreeNavStatus != mode || m.TreeNavDegradeReason == "" || m.TreeNavHits != 0 || time.Since(start) > 500*time.Millisecond {
			t.Fatal(mode, m, time.Since(start))
		}
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatal("树协程未退出")
		}
	}
}

func TestHardTreeDeadlineAndSharedCollectionBudget(t *testing.T) {
	cfg := HybridRetrieverConfig{PageIndex: config.DefaultPageIndexConfig()}
	cfg.PageIndex.NavTimeoutMS = 50
	entered, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	cfg.TreeNavigator = navFunc(func(ctx context.Context, r domain.TreeNavigateRequest) (domain.TreeNavigateResult, error) {
		close(entered)
		defer close(done)
		<-release
		return domain.TreeNavigateResult{}, nil
	})
	wait, cancel := cfg.startTree(context.Background(), &HybridSearchRequest{StrategyProfile: "deep_study"})
	<-entered
	start := time.Now()
	_, m := wait()
	close(release)
	cancel()
	if m.TreeNavStatus != "timeout" || time.Since(start) > 500*time.Millisecond {
		t.Fatal(m)
	}
	<-done
	calls := 0
	cfg.TreeNavigator = navFunc(func(ctx context.Context, r domain.TreeNavigateRequest) (domain.TreeNavigateResult, error) {
		calls++
		return domain.TreeNavigateResult{Status: "ok", Candidates: []domain.CandidateDoc{{Citation: domain.CitationInfo{KBID: 1}}, {Citation: domain.CitationInfo{KBID: 2}}}}, nil
	})
	h := HybridRetriever{config: &cfg}
	batch, end := h.StartTreeBatch(context.Background(), domain.TreeNavigateRequest{TenantID: 1, AllowedKBIDs: []uint64{1, 2}}, "strict_policy", nil)
	defer end()
	for _, id := range []uint64{1, 2} {
		target, stop := cfg.startTree(context.Background(), &HybridSearchRequest{TreeBatch: batch, TreeRequest: domain.TreeNavigateRequest{AllowedKBIDs: []uint64{id}}})
		out, m := target()
		stop()
		if len(out.Candidates) != 1 || out.Candidates[0].Citation.KBID != id || m.TreeNavHits != 2 {
			t.Fatal(out, m)
		}
	}
	if calls != 1 {
		t.Fatal(calls)
	}
}
