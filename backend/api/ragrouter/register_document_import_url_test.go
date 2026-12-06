package ragrouter

import (
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"testing"
)

func TestURLImportRouteCoexistsWithDocumentRoutes(t *testing.T) {
	h := server.Default()
	for _, prefix := range []string{"/api/kb", "/api/admin/kb"} {
		registerKBGroup(h.Group(prefix), prefix == "/api/admin/kb")
		for _, r := range []struct{ method, path string }{{"POST", "/2/docs/import-url"}, {"DELETE", "/bases/2"}, {"GET", "/docs/2/outline"}, {"POST", "/documents/upload"}} {
			res := ut.PerformRequest(h.Engine, r.method, prefix+r.path, nil).Result()
			if res.StatusCode() != 401 {
				t.Fatalf("%s %s%s 返回 %d", r.method, prefix, r.path, res.StatusCode())
			}
		}
	}
}
