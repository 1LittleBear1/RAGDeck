package ragrouter

import (
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"testing"
)

func TestPublicAPIRoutesAndWiring(t *testing.T) {
	h := server.Default()
	registerRAGPublicRoutes(h.Group(""))
	t.Cleanup(func() { InitMCPPublicAPIHandler(nil, false) })
	for _, ready := range []bool{false, true} {
		want := 503
		if ready {
			InitMCPPublicAPIHandler(openDiagnosisWiringTestDB(t), true)
			want = 401
		} else {
			InitMCPPublicAPIHandler(nil, false)
		}
		for _, route := range []struct{ method, path string }{
			{"GET", "/v1/ingest-jobs/1"}, {"POST", "/v1/ingest-jobs/1/cancel"},
			{"GET", "/v1/knowledge-bases"}, {"GET", "/v1/docs/1/outline"}, {"GET", "/v1/docs/1/chunks/window?chunk_index=0"}, {"POST", "/v1/knowledge-bases/1/ingest"},
		} {
			res := ut.PerformRequest(h.Engine, route.method, route.path, nil).Result()
			if res.StatusCode() != want {
				t.Fatalf("%s %s 得到 %d，期望 %d", route.method, route.path, res.StatusCode(), want)
			}
		}
	}
}
