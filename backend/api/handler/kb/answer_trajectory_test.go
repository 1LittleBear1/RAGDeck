package kb

import (
	"context"
	"github.com/cloudwego/hertz/pkg/common/ut"
	a "interview-agents/internal/contexts/answer/application"
	d "interview-agents/internal/contexts/answer/domain"
	"strings"
	"testing"
)

type tenantFixtures struct {
	a.TrajectoryRepository
	t *testing.T
}

func (f tenantFixtures) List(ctx context.Context, q a.TrajectoryListQuery) ([]d.AnswerTrajectory, int64, error) {
	if q.TenantID != 3 || q.PageSize != 50 || q.Page != 2 || q.ConversationID != "abc" || q.FinishReason != "completed" || q.StrategyProfile != "standard" {
		f.t.Error(q)
	}
	return []d.AnswerTrajectory{{TenantID: q.TenantID, RequestID: "own"}}, 1, nil
}
func (f tenantFixtures) GetByRequestID(ctx context.Context, tenant uint64, id string) (*d.AnswerTrajectory, error) {
	if tenant != 3 {
		f.t.Fatal(tenant)
	}
	if id != "own" {
		return nil, a.ErrTrajectoryNotFound
	}
	return &d.AnswerTrajectory{TenantID: tenant, Usage: d.TokenUsage{CachedTokens: 7}, Steps: []byte("[]"), Citations: []byte("[]")}, nil
}
func TestTenantTrajectoryRoutes(t *testing.T) {
	prev := trajectoryQueries
	InitTrajectoryHandler(tenantFixtures{t: t})
	defer InitTrajectoryHandler(prev)
	h := newAnswerTestServer()
	const path = "/api/admin/answer/trajectories"
	h.GET(path, ListAnswerTrajectories)
	h.GET(path+"/:request_id", GetAnswerTrajectory)
	for _, tc := range []struct {
		url      string
		status   int
		contains string
	}{
		{"?tenant_id=9&page=2&page_size=90&finish_reason=completed&conversation_id=abc&strategy_profile=standard", 200, `"request_id":"own"`},
		{"/other?tenant_id=9", 404, "问答轨迹不存在"}, {"/own", 200, `"cached_tokens":7`}, {"?page=-1", 400, "page"}, {"?page_size=bogus", 400, "page_size"},
	} {
		res := ut.PerformRequest(h.Engine, "GET", path+tc.url, nil).Result()
		if res.StatusCode() != tc.status || !strings.Contains(string(res.Body()), tc.contains) {
			t.Fatal(res.StatusCode(), string(res.Body()))
		}
	}
}
