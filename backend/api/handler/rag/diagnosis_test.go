package rag

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	authpkg "interview-agents/internal/auth"
	retrievalapp "interview-agents/internal/contexts/retrieval/application"
	retrievalinfra "interview-agents/internal/contexts/retrieval/infrastructure"
	"interview-agents/internal/model"
	"interview-agents/internal/service"

	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"github.com/cloudwego/hertz/pkg/protocol"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

const diagnosisTestRequestID = "req_diag_contract_001"

// apiKeyAuthRepoFailureStub 模拟 API Key 查询时的数据库故障。
type apiKeyAuthRepoFailureStub struct {
	err error
}

func (s *apiKeyAuthRepoFailureStub) GetByKeyHash(keyHash string) (*model.RAGAPIKey, error) {
	return nil, s.err
}

// openDiagnosisTestDB 创建内存数据库并迁移诊断接口需要的表。
func openDiagnosisTestDB(t *testing.T) *gorm.DB {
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

// initDiagnosisHandlerForTest 在测试中充当组合根，注入认证服务与诊断应用服务。
func initDiagnosisHandlerForTest(t *testing.T, authService diagnosisAuthenticator, diagnoser retrievalDiagnoser) {
	t.Helper()
	InitDiagnosisHandler(authService, diagnoser)
	originalQuota := consumeDailyAPICallQuota
	consumeDailyAPICallQuota = func(tenantID uint64) error { return nil }
	t.Cleanup(func() {
		InitDiagnosisHandler(nil, nil)
		consumeDailyAPICallQuota = originalQuota
	})
}

// newDiagnosisAppService 组装带作用域查询与审计的诊断应用服务。
func newDiagnosisAppService(t *testing.T, db *gorm.DB) retrievalDiagnoser {
	t.Helper()
	traces, audit, available := retrievalinfra.NewDiagnosisPorts(db)
	if !available {
		t.Fatal("diagnosis ports should be available")
	}
	return retrievalapp.NewDiagnosisService(traces, audit)
}

func setupDiagnosisHandlerDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := openDiagnosisTestDB(t)
	initDiagnosisHandlerForTest(t, service.NewAPIKeyAuthServiceFromDB(db), newDiagnosisAppService(t, db))
	return db
}

func seedDiagnosisAPIKey(
	t *testing.T,
	db *gorm.DB,
	id uint64,
	tenantID uint64,
	status string,
	expiresAt *time.Time,
	permissions []string,
	kbIDs []uint64,
) string {
	t.Helper()
	key, hash, prefix, err := authpkg.GenerateAPIKey()
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	record := &model.RAGAPIKey{
		ID:          id,
		TenantID:    tenantID,
		UserID:      11,
		AppID:       "pi-agent",
		KeyHash:     hash,
		KeyPrefix:   prefix,
		Name:        "pi",
		Permissions: authpkg.EncodeAPIKeyPermissions(permissions, kbIDs),
		Status:      status,
		ExpiresAt:   expiresAt,
	}
	if err := db.Create(record).Error; err != nil {
		t.Fatalf("seed api key: %v", err)
	}
	return key
}

// warningTraceJSON 构造一个会触发 TOPK_TRUNCATION_RISK 的 Trace。
func warningTraceJSON(t *testing.T) string {
	t.Helper()
	trace := retrievalapp.DebugTraceResponse{
		RequestID:      diagnosisTestRequestID,
		DebugAvailable: true,
		OriginalQuery:  "试用期员工如何审批？",
		RewrittenQuery: "试用期员工审批流程",
		TopKDecision: retrievalapp.DebugTraceTopKDecisionResponse{
			CandidateTopK: 20,
			FinalTopK:     2,
		},
		RerankResults: retrievalapp.DebugTraceRerankResponse{
			Before: []retrievalapp.DebugDocument{
				{ChunkID: "c1", Score: 0.95, Content: "机密正文"},
				{ChunkID: "c2", Score: 0.90, Content: "机密正文"},
			},
			After: []retrievalapp.DebugDocument{
				{ChunkID: "c1", RerankScore: 0.95, Content: "机密正文"},
				{ChunkID: "c2", RerankScore: 0.90, Content: "机密正文"},
				{ChunkID: "c3", RerankScore: 0.88, Content: "机密正文", Metadata: map[string]interface{}{"secret": "value"}},
			},
		},
		EvidenceGate:   retrievalapp.DebugTraceEvidenceGateResponse{EvidenceGateResult: "pass"},
		StageDurations: map[string]int64{"rewrite": 12, "retrieval": 48, "rerank": 35},
	}
	encoded := retrievalapp.EncodeDebugTraceResponse(trace)
	if encoded == "" {
		t.Fatal("encode trace failed")
	}
	return encoded
}

func seedDiagnosisRetrieveLog(t *testing.T, db *gorm.DB, log *model.KBRetrieveLog) {
	t.Helper()
	if err := db.Create(log).Error; err != nil {
		t.Fatalf("seed retrieve log: %v", err)
	}
}

func performDiagnosisRequest(t *testing.T, key, requestID, detail string) *protocol.Response {
	t.Helper()
	h := server.Default()
	h.GET("/v1/retrieve/:request_id/diagnosis", GetRetrieveDiagnosis)

	path := "/v1/retrieve/" + requestID + "/diagnosis"
	if detail != "" {
		path += "?detail=" + detail
	}
	headers := []ut.Header{{Key: "Authorization", Value: "Bearer " + key}}
	return ut.PerformRequest(h.Engine, http.MethodGet, path, nil, headers...).Result()
}

func decodeDiagnosisBody(t *testing.T, body []byte) map[string]interface{} {
	t.Helper()
	var payload map[string]interface{}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("decode body: %v body=%s", err, body)
	}
	return payload
}

// collectJSONKeys 递归收集 JSON 结构的字段路径，用于契约结构比对。
func collectJSONKeys(prefix string, value interface{}, keys *[]string) {
	switch typed := value.(type) {
	case map[string]interface{}:
		for key, nested := range typed {
			path := key
			if prefix != "" {
				path = prefix + "." + key
			}
			*keys = append(*keys, path)
			collectJSONKeys(path, nested, keys)
		}
	case []interface{}:
		for _, nested := range typed {
			collectJSONKeys(prefix+"[]", nested, keys)
		}
	}
}

func TestGetRetrieveDiagnosisReturnsCompactContract(t *testing.T) {
	db := setupDiagnosisHandlerDB(t)
	key := seedDiagnosisAPIKey(t, db, 3, 1, "active", nil,
		[]string{"retrieve", "diagnosis:read"}, []uint64{7})
	seedDiagnosisRetrieveLog(t, db, &model.KBRetrieveLog{
		RequestID:  diagnosisTestRequestID,
		TenantID:   1,
		APIKeyID:   3,
		UserID:     11,
		KBIDs:      "7",
		Query:      "试用期员工如何审批？",
		DebugTrace: warningTraceJSON(t),
		FinalCount: 2,
	})

	resp := performDiagnosisRequest(t, key, diagnosisTestRequestID, "compact")
	if resp.StatusCode() != http.StatusOK {
		t.Fatalf("status = %d body = %s", resp.StatusCode(), resp.Body())
	}

	payload := decodeDiagnosisBody(t, resp.Body())
	if payload["code"] != float64(0) || payload["message"] != "success" {
		t.Fatalf("envelope = %v", payload)
	}
	data, ok := payload["data"].(map[string]interface{})
	if !ok {
		t.Fatalf("data shape = %s", resp.Body())
	}
	if data["request_id"] != diagnosisTestRequestID {
		t.Fatalf("request_id = %v", data["request_id"])
	}
	if data["diagnostic_version"] != "retrieval-diagnosis-v1" {
		t.Fatalf("diagnostic_version = %v", data["diagnostic_version"])
	}
	if data["trace_version"] != "trace-v2" {
		t.Fatalf("trace_version = %v", data["trace_version"])
	}
	if data["status"] != "warning" {
		t.Fatalf("status = %v findings = %v", data["status"], data["findings"])
	}
	findings, ok := data["findings"].([]interface{})
	if !ok || len(findings) == 0 {
		t.Fatalf("findings = %v", data["findings"])
	}

	// 响应不得包含候选正文、metadata、过滤表达式或 API Key。
	body := string(resp.Body())
	for _, forbidden := range []string{"机密正文", "metadata", "secret", "expr", key} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("response leaked %q: %s", forbidden, body)
		}
	}

	// 与冻结 fixture 的字段结构保持一致。
	fixture, err := os.ReadFile(filepath.Join("testdata", "retrieve_diagnosis_compact.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	fixturePayload := decodeDiagnosisBody(t, fixture)

	var responseKeys, fixtureKeys []string
	collectJSONKeys("", payload, &responseKeys)
	collectJSONKeys("", fixturePayload, &fixtureKeys)
	// stage_durations_ms 的键由实际 Trace 决定，只比对结构性字段。
	responseKeys = filterStageDurationKeys(responseKeys)
	fixtureKeys = filterStageDurationKeys(fixtureKeys)
	sort.Strings(responseKeys)
	sort.Strings(fixtureKeys)
	if strings.Join(responseKeys, ",") != strings.Join(fixtureKeys, ",") {
		t.Fatalf("contract keys mismatch\nresponse=%v\nfixture=%v", responseKeys, fixtureKeys)
	}
}

func filterStageDurationKeys(keys []string) []string {
	result := make([]string, 0, len(keys))
	for _, key := range keys {
		if strings.HasPrefix(key, "data.summary.stage_durations_ms.") {
			continue
		}
		result = append(result, key)
	}
	return result
}

func TestGetRetrieveDiagnosisRejectsAuthenticationFailures(t *testing.T) {
	db := setupDiagnosisHandlerDB(t)
	past := time.Now().Add(-time.Hour)
	revokedKey := seedDiagnosisAPIKey(t, db, 4, 1, "revoked", nil, []string{"retrieve", "diagnosis:read"}, []uint64{7})
	expiredKey := seedDiagnosisAPIKey(t, db, 5, 1, "active", &past, []string{"retrieve", "diagnosis:read"}, []uint64{7})
	inactiveKey := seedDiagnosisAPIKey(t, db, 6, 1, "inactive", nil, []string{"retrieve", "diagnosis:read"}, []uint64{7})
	legacyKey := seedDiagnosisAPIKey(t, db, 7, 1, "active", nil, []string{"retrieve"}, []uint64{7})

	tests := []struct {
		name       string
		key        string
		wantStatus int
		wantCode   string
	}{
		{name: "格式非法", key: "rag_short", wantStatus: 401, wantCode: authpkg.ErrCodeInvalidAPIKey},
		{name: "Key 不存在", key: "rag_ffffffffffffffffffffffffffffffff", wantStatus: 401, wantCode: authpkg.ErrCodeInvalidAPIKey},
		{name: "已撤销", key: revokedKey, wantStatus: 401, wantCode: authpkg.ErrCodeAPIKeyRevoked},
		{name: "已过期", key: expiredKey, wantStatus: 401, wantCode: authpkg.ErrCodeAPIKeyExpired},
		{name: "不可用", key: inactiveKey, wantStatus: 401, wantCode: authpkg.ErrCodeAPIKeyInactive},
		{name: "缺少 diagnosis:read", key: legacyKey, wantStatus: 403, wantCode: authpkg.ErrCodePermissionDenied},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := performDiagnosisRequest(t, tt.key, diagnosisTestRequestID, "compact")
			if resp.StatusCode() != tt.wantStatus {
				t.Fatalf("status = %d want %d body=%s", resp.StatusCode(), tt.wantStatus, resp.Body())
			}
			if got := retrieveErrorCode(t, resp.Body()); got != tt.wantCode {
				t.Fatalf("error_code = %q want %q body=%s", got, tt.wantCode, resp.Body())
			}
		})
	}
}

func TestGetRetrieveDiagnosisEnforcesScopeAndTraceState(t *testing.T) {
	db := setupDiagnosisHandlerDB(t)
	key := seedDiagnosisAPIKey(t, db, 3, 1, "active", nil,
		[]string{"retrieve", "diagnosis:read"}, []uint64{7})

	seedDiagnosisRetrieveLog(t, db, &model.KBRetrieveLog{
		RequestID: "req_other_tenant", TenantID: 2, APIKeyID: 3, UserID: 11,
		KBIDs: "7", Query: "其他租户", DebugTrace: warningTraceJSON(t),
	})
	seedDiagnosisRetrieveLog(t, db, &model.KBRetrieveLog{
		RequestID: "req_other_key", TenantID: 1, APIKeyID: 9, UserID: 11,
		KBIDs: "7", Query: "其他 Key", DebugTrace: warningTraceJSON(t),
	})
	seedDiagnosisRetrieveLog(t, db, &model.KBRetrieveLog{
		RequestID: "req_out_of_scope", TenantID: 1, APIKeyID: 3, UserID: 11,
		KBIDs: "8", Query: "越权知识库", DebugTrace: warningTraceJSON(t),
	})
	seedDiagnosisRetrieveLog(t, db, &model.KBRetrieveLog{
		RequestID: "req_trace_pending", TenantID: 1, APIKeyID: 3, UserID: 11,
		KBIDs: "7", Query: "Trace 未就绪", DebugTrace: "",
	})
	seedDiagnosisRetrieveLog(t, db, &model.KBRetrieveLog{
		RequestID: "req_trace_broken", TenantID: 1, APIKeyID: 3, UserID: 11,
		KBIDs: "7", Query: "Trace 无法解码", DebugTrace: "{not-json",
	})

	tests := []struct {
		name       string
		requestID  string
		detail     string
		wantStatus int
		wantCode   string
	}{
		{name: "跨租户返回 404", requestID: "req_other_tenant", detail: "compact", wantStatus: 404, wantCode: errCodeTraceNotFound},
		{name: "跨 API Key 返回 404", requestID: "req_other_key", detail: "compact", wantStatus: 404, wantCode: errCodeTraceNotFound},
		{name: "请求不存在返回 404", requestID: "req_missing", detail: "compact", wantStatus: 404, wantCode: errCodeTraceNotFound},
		{name: "越权知识库返回 403", requestID: "req_out_of_scope", detail: "compact", wantStatus: 403, wantCode: authpkg.ErrCodePermissionDenied},
		{name: "Trace 未就绪返回 409", requestID: "req_trace_pending", detail: "compact", wantStatus: 409, wantCode: errCodeTraceNotReady},
		{name: "Trace 解码失败返回 500", requestID: "req_trace_broken", detail: "compact", wantStatus: 500, wantCode: errCodeDiagnosisFailed},
		{name: "detail 非法返回 400", requestID: "req_trace_pending", detail: "full", wantStatus: 400, wantCode: errCodeInvalidRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := performDiagnosisRequest(t, key, tt.requestID, tt.detail)
			if resp.StatusCode() != tt.wantStatus {
				t.Fatalf("status = %d want %d body=%s", resp.StatusCode(), tt.wantStatus, resp.Body())
			}
			if got := retrieveErrorCode(t, resp.Body()); got != tt.wantCode {
				t.Fatalf("error_code = %q want %q body=%s", got, tt.wantCode, resp.Body())
			}
			if strings.Contains(string(resp.Body()), "机密正文") {
				t.Fatalf("error response leaked trace content: %s", resp.Body())
			}
		})
	}
}

func TestGetRetrieveDiagnosisRejectsQuotaExceeded(t *testing.T) {
	db := setupDiagnosisHandlerDB(t)
	key := seedDiagnosisAPIKey(t, db, 3, 1, "active", nil,
		[]string{"retrieve", "diagnosis:read"}, []uint64{7})
	seedDiagnosisRetrieveLog(t, db, &model.KBRetrieveLog{
		RequestID: diagnosisTestRequestID, TenantID: 1, APIKeyID: 3, UserID: 11,
		KBIDs: "7", Query: "配额", DebugTrace: warningTraceJSON(t),
	})

	consumeCalls := 0
	consumeDailyAPICallQuota = func(tenantID uint64) error {
		consumeCalls++
		if tenantID != 1 {
			t.Fatalf("tenant_id = %d", tenantID)
		}
		return fmt.Errorf("quota exceeded")
	}

	resp := performDiagnosisRequest(t, key, diagnosisTestRequestID, "compact")
	if resp.StatusCode() != 429 || retrieveErrorCode(t, resp.Body()) != authpkg.ErrCodeQuotaExceeded {
		t.Fatalf("status = %d body = %s", resp.StatusCode(), resp.Body())
	}
	if consumeCalls != 1 {
		t.Fatalf("quota consume calls = %d, want 1", consumeCalls)
	}
}

func TestGetRetrieveDiagnosisRecordsAuditEvent(t *testing.T) {
	db := setupDiagnosisHandlerDB(t)
	key := seedDiagnosisAPIKey(t, db, 3, 1, "active", nil,
		[]string{"retrieve", "diagnosis:read"}, []uint64{7})
	seedDiagnosisRetrieveLog(t, db, &model.KBRetrieveLog{
		RequestID: diagnosisTestRequestID, TenantID: 1, APIKeyID: 3, UserID: 11,
		KBIDs: "7", Query: "审计", DebugTrace: warningTraceJSON(t), FinalCount: 2,
	})

	if resp := performDiagnosisRequest(t, key, diagnosisTestRequestID, ""); resp.StatusCode() != http.StatusOK {
		t.Fatalf("status = %d body = %s", resp.StatusCode(), resp.Body())
	}

	var events []model.KBAuditEvent
	if err := db.Where("request_id = ?", diagnosisTestRequestID).Find(&events).Error; err != nil {
		t.Fatalf("query audit events: %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("audit events = %d", len(events))
	}
	if events[0].Action != "retrieval_diagnosis_read" || events[0].TenantID != 1 {
		t.Fatalf("audit event = %+v", events[0])
	}
	if strings.Contains(events[0].AfterData, key) {
		t.Fatal("audit event must not store API key")
	}
}

func TestGetRetrieveDiagnosisReturnsServiceUnavailableForDependencyFailures(t *testing.T) {
	validKeyFormat := "rag_0123456789abcdef0123456789abcdef"

	t.Run("依赖未注入", func(t *testing.T) {
		initDiagnosisHandlerForTest(t, nil, nil)

		resp := performDiagnosisRequest(t, validKeyFormat, diagnosisTestRequestID, "compact")
		assertServiceUnavailable(t, resp)
	})

	t.Run("数据库未初始化", func(t *testing.T) {
		initDiagnosisHandlerForTest(t, service.NewAPIKeyAuthServiceFromDB(nil), nil)

		resp := performDiagnosisRequest(t, validKeyFormat, diagnosisTestRequestID, "compact")
		assertServiceUnavailable(t, resp)
	})

	t.Run("API Key 查询数据库故障", func(t *testing.T) {
		db := openDiagnosisTestDB(t)
		failingAuth := service.NewAPIKeyAuthService(&apiKeyAuthRepoFailureStub{err: errors.New("database unavailable")})
		initDiagnosisHandlerForTest(t, failingAuth, newDiagnosisAppService(t, db))

		resp := performDiagnosisRequest(t, validKeyFormat, diagnosisTestRequestID, "compact")
		assertServiceUnavailable(t, resp)
	})
}

// assertServiceUnavailable 断言响应为 503 SERVICE_UNAVAILABLE。
func assertServiceUnavailable(t *testing.T, resp *protocol.Response) {
	t.Helper()
	if resp.StatusCode() != 503 {
		t.Fatalf("status = %d want 503 body = %s", resp.StatusCode(), resp.Body())
	}
	if got := retrieveErrorCode(t, resp.Body()); got != errCodeServiceUnavailable {
		t.Fatalf("error_code = %q want %q body = %s", got, errCodeServiceUnavailable, resp.Body())
	}
}
