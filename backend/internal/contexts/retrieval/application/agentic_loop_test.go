package application

import (
	"context"
	"errors"
	"interview-agents/internal/config"
	d "interview-agents/internal/contexts/retrieval/domain"
	"reflect"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type planFunc func(context.Context, d.AgenticPlanRequest) (d.AgenticPlanDecision, error)

func (f planFunc) Plan(ctx context.Context, r d.AgenticPlanRequest) (d.AgenticPlanDecision, error) {
	return f(ctx, r)
}

type expandFunc func(context.Context, d.ChunkWindowExpandRequest) ([]d.CandidateDoc, error)

func (f expandFunc) Expand(ctx context.Context, r d.ChunkWindowExpandRequest) ([]d.CandidateDoc, error) {
	return f(ctx, r)
}
func testScope() d.TreeNavigateRequest {
	return d.TreeNavigateRequest{TenantID: 3, AllowedKBIDs: []uint64{8}, MetadataFilter: d.CompiledMetadataFilter{Applied: true, Digest: "测试"}}
}
func loopProfile(t *testing.T, name string) d.StrategyProfileSpec {
	t.Helper()
	p, err := d.ResolveStrategyProfile(name)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
func chunk(idx int, body string, score float64) d.CandidateDoc {
	return d.CandidateDoc{Content: body, Score: score, Citation: d.CitationInfo{KBID: 8, DocumentID: 6, ChunkIndex: idx}}
}
func fixedPlan(p d.AgenticPlanDecision) planFunc {
	return func(context.Context, d.AgenticPlanRequest) (d.AgenticPlanDecision, error) { return p, nil }
}
func TestAgenticFastAndSplit(t *testing.T) {
	for _, tc := range []struct {
		mode    string
		enabled bool
		calls   int
	}{{"", true, 1}, {"fast", true, 1}, {"agentic", false, 1}, {"agentic", true, 2}} {
		t.Run(tc.mode+string(rune('0'+tc.calls)), func(t *testing.T) {
			l := AgenticLoop{Config: config.DefaultAgenticRetrievalConfig()}
			l.Config.Enabled = tc.enabled
			l.Planner = planFunc(func(context.Context, d.AgenticPlanRequest) (d.AgenticPlanDecision, error) {
				t.Fatal("充分证据或快路径调用了规划器")
				return d.AgenticPlanDecision{}, nil
			})
			var calls atomic.Int32
			q := "Pro版和青春版售后区别"
			out, e := l.Run(context.Background(), q, loopProfile(t, "standard"), tc.mode, testScope(), func(ctx context.Context, query string, o RoundExecOptions) (RoundExecResult, error) {
				calls.Add(1)
				if !reflect.DeepEqual(o.Scope, testScope()) {
					return RoundExecResult{}, errors.New("范围丢失")
				}
				doc := chunk(1, "Pro版保修", .9)
				if query != "Pro版" {
					doc = chunk(2, "青春版售后", .8)
				}
				return RoundExecResult{Candidates: []d.CandidateDoc{doc, doc}}, nil
			})
			if e != nil || int(calls.Load()) != tc.calls || out.Metrics.PlannerCalls != 0 || len(out.Metrics.Steps) < 3 {
				t.Fatal(e, out.Metrics)
			}
			if tc.calls == 2 && (len(out.Candidates) != 2 || out.Metrics.StopReason != "evidence_sufficient") {
				t.Fatal(out)
			}
		})
	}
}
func TestAgenticRepairAndEarlyStop(t *testing.T) {
	for _, tc := range []struct {
		action, q, stop string
		gain            bool
		hops            int
	}{{"rewrite_search", "例外", "evidence_sufficient", true, 1}, {"rewrite_search", " FAQ ", "duplicate_action_early_stop", false, 0}, {"sub_query_search", "重复证据", "no_progress_early_stop", false, 1}, {"恶意动作", "", "planner_degraded_fallback", false, 0}} {
		l := AgenticLoop{Config: config.DefaultAgenticRetrievalConfig(), Planner: fixedPlan(d.AgenticPlanDecision{Action: tc.action, RewriteQuery: tc.q, SubQueries: []string{tc.q}})}
		out, err := l.Run(context.Background(), "faq", loopProfile(t, "strict_policy"), "", testScope(), func(ctx context.Context, q string, o RoundExecOptions) (RoundExecResult, error) {
			c := chunk(1, "主条款", .3)
			if q == "例外" {
				if !o.SkipTree || !reflect.DeepEqual(o.Scope, testScope()) {
					return RoundExecResult{}, errors.New("补查范围错误")
				}
				c = chunk(2, "例外条款", .9)
			}
			return RoundExecResult{Candidates: []d.CandidateDoc{c}}, nil
		})
		if err != nil || out.Metrics.StopReason != tc.stop || out.Metrics.HopCount != tc.hops || tc.gain != (len(out.Candidates) == 2) {
			t.Fatal(tc, out, err)
		}
	}
}
func TestAgenticWindowFallbackAndForgedTarget(t *testing.T) {
	for _, kind := range []string{"无模型", "超时", "伪造文档", "非法输出"} {
		l := AgenticLoop{Config: config.DefaultAgenticRetrievalConfig()}
		l.Config.PlannerTimeoutMS = 5
		switch kind {
		case "超时":
			l.Planner = planFunc(func(ctx context.Context, _ d.AgenticPlanRequest) (d.AgenticPlanDecision, error) {
				<-ctx.Done()
				return d.AgenticPlanDecision{}, ctx.Err()
			})
		case "伪造文档":
			l.Planner = fixedPlan(d.AgenticPlanDecision{Action: "expand_window", TargetDocID: 999})
		case "非法输出":
			l.Planner = planFunc(func(context.Context, d.AgenticPlanRequest) (d.AgenticPlanDecision, error) {
				return d.AgenticPlanDecision{}, errors.New("invalid_planner_json")
			})
		}
		l.WindowExpander = expandFunc(func(ctx context.Context, r d.ChunkWindowExpandRequest) ([]d.CandidateDoc, error) {
			if r.DocumentID != 6 || r.ChunkIndex != 1 || r.TenantID != 3 || !slices.Equal(r.AllowedKBIDs, []uint64{8}) || r.MetadataFilter.Digest != "测试" {
				t.Fatal(r)
			}
			return []d.CandidateDoc{chunk(2, "例外", .85)}, nil
		})
		out, err := l.Run(context.Background(), "政策", loopProfile(t, "strict_policy"), "", testScope(), func(context.Context, string, RoundExecOptions) (RoundExecResult, error) {
			return RoundExecResult{Candidates: []d.CandidateDoc{chunk(1, "主条款", .3)}}, nil
		})
		if err != nil || out.Metrics.DegradeReason == "" || len(out.Candidates) != 2 || out.Metrics.HopCount != 1 {
			t.Fatal(kind, out, err)
		}
	}
}
func TestAgenticBudgetFallback(t *testing.T) {
	l := AgenticLoop{Config: config.DefaultAgenticRetrievalConfig(), Planner: fixedPlan(d.AgenticPlanDecision{Action: "rewrite_search", RewriteQuery: "补查"})}
	l.Config.MinRemainingMSForHop = 1
	l.Config.AgenticTimeoutMS = 80
	start := time.Now()
	out, err := l.Run(context.Background(), "政策", loopProfile(t, "deep_study"), "", testScope(), func(ctx context.Context, q string, o RoundExecOptions) (RoundExecResult, error) {
		if q == "补查" {
			<-ctx.Done()
			return RoundExecResult{}, ctx.Err()
		}
		return RoundExecResult{Candidates: []d.CandidateDoc{chunk(1, "一", .2), chunk(2, "二", .3)}}, nil
	})
	if err != nil || len(out.Candidates) != 2 || !out.Metrics.BudgetExhausted || out.Metrics.StopReason != "budget_exhausted_fallback" || time.Since(start) > 220*time.Millisecond {
		t.Fatal(out, err, time.Since(start))
	}
	t.Logf("预算 %dms，保留 %d 块，实际 %v", l.Config.AgenticTimeoutMS, len(out.Candidates), time.Since(start))
}

type treeFunc func(context.Context, d.TreeNavigateRequest) (d.TreeNavigateResult, error)

func (f treeFunc) Navigate(ctx context.Context, r d.TreeNavigateRequest) (d.TreeNavigateResult, error) {
	return f(ctx, r)
}

type rankFunc func([]d.CandidateDoc) []d.CandidateDoc

func (f rankFunc) Rerank(ctx context.Context, q string, v []d.CandidateDoc) ([]d.CandidateDoc, d.RerankMeta, error) {
	return f(v), d.RerankMeta{}, ctx.Err()
}
func TestAgenticTreeScopeMergeCapAndRerank(t *testing.T) {
	l := AgenticLoop{Config: config.DefaultAgenticRetrievalConfig(), Planner: fixedPlan(d.AgenticPlanDecision{Action: d.AgenticActionTreeNavigate})}
	l.Config.MaxMergedCandidates = 2
	l.Config.MaxHops = 1
	l.TreeNavigator = treeFunc(func(ctx context.Context, r d.TreeNavigateRequest) (d.TreeNavigateResult, error) {
		if r.TenantID != 3 || !slices.Equal(r.AllowedKBIDs, []uint64{8}) || r.MetadataFilter.Digest != "测试" || r.Query != "政策" {
			t.Fatal(r)
		}
		return d.TreeNavigateResult{Candidates: []d.CandidateDoc{chunk(1, "提高分数", .7), chunk(3, "补充", .8), chunk(4, "低分", .1)}}, nil
	})
	ranked := 0
	l.Reranker = rankFunc(func(v []d.CandidateDoc) []d.CandidateDoc {
		ranked++
		if len(v) != 2 || v[0].Citation.ChunkIndex != 3 || v[1].Citation.ChunkIndex != 1 {
			t.Fatal(v)
		}
		slices.Reverse(v)
		v[0].Score = .95
		return v
	})
	out, err := l.Run(context.Background(), "政策", loopProfile(t, "deep_study"), "", testScope(), func(context.Context, string, RoundExecOptions) (RoundExecResult, error) {
		return RoundExecResult{Candidates: []d.CandidateDoc{chunk(1, "已有", .3), chunk(2, "次要", .2)}}, nil
	})
	if err != nil || ranked != 1 || out.Candidates[0].Score != .95 || out.Metrics.HopCount != 1 {
		t.Fatal(out, err)
	}
}
func TestAgenticSingleBranchFailure(t *testing.T) {
	l := AgenticLoop{Config: config.DefaultAgenticRetrievalConfig()}
	r, err := l.Run(context.Background(), "A vs B", loopProfile(t, "strict_policy"), "", testScope(), func(ctx context.Context, q string, o RoundExecOptions) (RoundExecResult, error) {
		if q == "B" {
			return RoundExecResult{}, errors.New("单路失败")
		}
		return RoundExecResult{Candidates: []d.CandidateDoc{chunk(1, "A", .8)}}, nil
	})
	if err != nil || len(r.Candidates) != 1 || !r.Metrics.Steps[1].Degraded {
		t.Fatal(r, err)
	}
}

type blockedRoutes struct {
	entered chan struct{}
	exited  atomic.Int32
}

func (b *blockedRoutes) Retrieve(ctx context.Context, q string, i d.RetrieveIntent) ([]d.CandidateDoc, error) {
	b.entered <- struct{}{}
	<-ctx.Done()
	b.exited.Add(1)
	return nil, ctx.Err()
}
func (b *blockedRoutes) RetrieveSparse(ctx context.Context, q string, i d.RetrieveIntent) ([]d.CandidateDoc, error) {
	return b.Retrieve(ctx, q, i)
}
func TestCoreCancellationJoinsBothRoutes(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	b := &blockedRoutes{entered: make(chan struct{}, 2)}
	svc := NewRetrieveCoreService(RetrieveCoreDeps{DenseRetriever: b, SparseRetriever: b})
	done := make(chan error, 1)
	go func() { _, err := svc.Retrieve(ctx, d.RetrieveIntent{}); done <- err }()
	for range 2 {
		select {
		case <-b.entered:
		case <-time.After(time.Second):
			t.Fatal("召回未启动")
		}
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) || b.exited.Load() != 2 {
			t.Fatal(err, b.exited.Load())
		}
	case <-time.After(150 * time.Millisecond):
		t.Fatal("并发召回未退出")
	}
	_, err := (&RetrieveExecutor{}).ExecuteSearch(ctx, ExecuteSearchParams{UseHybrid: true, Targets: []RetrieveTargetSpec{{}, {}}})
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
func TestAgenticConcurrentCancellationNoLeak(t *testing.T) {
	for _, delay := range []time.Duration{50 * time.Millisecond, 500 * time.Millisecond} {
		t.Run(delay.String(), func(t *testing.T) { checkConcurrentCancel(t, delay) })
	}
}
func checkConcurrentCancel(t *testing.T, delay time.Duration) {
	baseline := runtime.NumGoroutine()
	const runs = 20
	ready := make(chan context.Context, 30)
	done := make(chan error, runs)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	slow := func(child context.Context) error {
		ready <- child
		select {
		case <-child.Done():
			return child.Err()
		case <-time.After(5 * time.Second):
			return errors.New("未收到取消")
		}
	}
	profile := loopProfile(t, "deep_study")
	var wg sync.WaitGroup
	for i := range runs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			l := AgenticLoop{Config: config.DefaultAgenticRetrievalConfig(), Planner: planFunc(func(pc context.Context, _ d.AgenticPlanRequest) (d.AgenticPlanDecision, error) {
				return d.AgenticPlanDecision{}, slow(pc)
			})}
			q := "政策"
			if i%2 == 0 {
				q = "A vs B"
			}
			_, err := l.Run(ctx, q, profile, "", testScope(), func(rc context.Context, query string, o RoundExecOptions) (RoundExecResult, error) {
				if query != "政策" {
					return RoundExecResult{}, slow(rc)
				}
				return RoundExecResult{}, nil
			})
			done <- err
		}()
	}
	var children []context.Context
	for range 30 {
		select {
		case child := <-ready:
			children = append(children, child)
		case <-time.After(2 * time.Second):
			t.Fatal("未进入全部阻塞点")
		}
	}
	time.Sleep(delay)
	start := time.Now()
	cancel()
	for range runs {
		select {
		case e := <-done:
			if !errors.Is(e, context.Canceled) {
				t.Fatal(e)
			}
		case <-time.After(150 * time.Millisecond):
			t.Fatal("取消超时")
		}
	}
	wg.Wait()
	elapsed := time.Since(start)
	if elapsed >= 150*time.Millisecond {
		t.Fatal(elapsed)
	}
	for _, child := range children {
		select {
		case <-child.Done():
		default:
			t.Fatal("子上下文仍存活")
		}
	}
	until := time.Now().Add(150 * time.Millisecond)
	for runtime.NumGoroutine() > baseline && time.Now().Before(until) {
		time.Sleep(time.Millisecond)
	}
	after := runtime.NumGoroutine()
	if after > baseline {
		t.Fatalf("协程 %d -> %d", baseline, after)
	}
	t.Logf("%d 个并发请求，%d 个阻塞点，取消至全部返回 %v，协程 %d -> %d", runs, len(children), elapsed, baseline, after)
}
