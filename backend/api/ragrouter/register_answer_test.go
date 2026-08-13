package ragrouter

import (
	"bytes"
	"testing"

	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
)

func TestAnswerStreamRouteIsAdminOnly(t *testing.T) {
	h := server.Default()
	registerKBGroup(h.Group("/api/kb"), false)
	registerKBGroup(h.Group("/api/admin/kb"), true)
	body := []byte(`{"query":"问题","kb_ids":[1]}`)

	publicResponse := ut.PerformRequest(
		h.Engine,
		consts.MethodPost,
		"/api/kb/answers/stream",
		&ut.Body{Body: bytes.NewReader(body), Len: len(body)},
	).Result()
	if publicResponse.StatusCode() != consts.StatusNotFound {
		t.Fatalf("public route status = %d, want 404", publicResponse.StatusCode())
	}

	adminResponse := ut.PerformRequest(
		h.Engine,
		consts.MethodPost,
		"/api/admin/kb/answers/stream",
		&ut.Body{Body: bytes.NewReader(body), Len: len(body)},
	).Result()
	if adminResponse.StatusCode() != consts.StatusUnauthorized {
		t.Fatalf("admin route status = %d, want 401", adminResponse.StatusCode())
	}
}
