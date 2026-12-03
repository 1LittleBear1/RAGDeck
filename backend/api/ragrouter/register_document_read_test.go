package ragrouter

import (
	"testing"

	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
)

func TestDocumentReadRoutes(t *testing.T) {
	h := server.Default()
	for _, group := range []struct {
		prefix string
		admin  bool
	}{{"/api/kb", false}, {"/api/admin/kb", true}} {
		registerKBGroup(h.Group(group.prefix), group.admin)
		for _, suffix := range []string{"/docs/1/outline", "/docs/1/chunks/window?chunk_index=0"} {
			path := group.prefix + suffix
			res := ut.PerformRequest(h.Engine, "GET", path, nil).Result()
			if res.StatusCode() != 401 {
				t.Fatalf("%s 的未登录请求得到 %d", path, res.StatusCode())
			}
		}
	}
}
