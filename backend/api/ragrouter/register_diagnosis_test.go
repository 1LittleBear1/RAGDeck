package ragrouter

import (
	"fmt"
	"testing"

	rag "interview-agents/api/handler/rag"
	"interview-agents/internal/model"

	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

// TestInitRetrievalDiagnosisHandlerWiresDependencies 验证组合根在数据库就绪时完成装配，
// 未就绪时不注入依赖，接口返回 503。
func TestInitRetrievalDiagnosisHandlerWiresDependencies(t *testing.T) {
	t.Cleanup(func() { rag.InitDiagnosisHandler(nil, nil) })

	h := server.Default()
	h.GET("/v1/retrieve/:request_id/diagnosis", rag.GetRetrieveDiagnosis)

	InitRetrievalDiagnosisHandler(nil)
	unwiredResponse := ut.PerformRequest(
		h.Engine,
		consts.MethodGet,
		"/v1/retrieve/req_wiring/diagnosis?detail=compact",
		nil,
		ut.Header{Key: "Authorization", Value: "Bearer rag_0123456789abcdef0123456789abcdef"},
	).Result()
	if unwiredResponse.StatusCode() != consts.StatusServiceUnavailable {
		t.Fatalf("unwired status = %d, want 503 body=%s", unwiredResponse.StatusCode(), unwiredResponse.Body())
	}

	db := openDiagnosisWiringTestDB(t)
	InitRetrievalDiagnosisHandler(db)
	wiredResponse := ut.PerformRequest(
		h.Engine,
		consts.MethodGet,
		"/v1/retrieve/req_wiring/diagnosis?detail=compact",
		nil,
		ut.Header{Key: "Authorization", Value: "Bearer rag_0123456789abcdef0123456789abcdef"},
	).Result()
	// 装配成功后不再返回 503，而是走正常认证流程（该 Key 不存在 → 401）。
	if wiredResponse.StatusCode() != consts.StatusUnauthorized {
		t.Fatalf("wired status = %d, want 401 body=%s", wiredResponse.StatusCode(), wiredResponse.Body())
	}
}

func openDiagnosisWiringTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:%s?mode=memory&cache=shared", t.Name())), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&model.RAGAPIKey{}, &model.KBRetrieveLog{}, &model.KBAuditEvent{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}
