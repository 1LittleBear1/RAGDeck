package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"interview-agents/internal/contexts/retrieval/domain"
	"interview-agents/internal/model"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func setupDiagnosisTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:%s?mode=memory&cache=shared", t.Name())), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&model.KBRetrieveLog{}, &model.KBAuditEvent{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

func seedRetrieveLog(t *testing.T, db *gorm.DB, log *model.KBRetrieveLog) {
	t.Helper()
	if err := db.Create(log).Error; err != nil {
		t.Fatalf("seed retrieve log: %v", err)
	}
}

func TestRetrieveTraceRepositoryFindTraceUsesScopedQuery(t *testing.T) {
	db := setupDiagnosisTestDB(t)
	seedRetrieveLog(t, db, &model.KBRetrieveLog{
		RequestID:  "req_owned",
		TenantID:   1,
		APIKeyID:   3,
		UserID:     11,
		KBIDs:      "7,9",
		Query:      "试用期审批",
		DebugTrace: `{"request_id":"req_owned","debug_available":true}`,
		FinalCount: 2,
	})
	seedRetrieveLog(t, db, &model.KBRetrieveLog{
		RequestID:  "req_other_tenant",
		TenantID:   2,
		APIKeyID:   3,
		UserID:     12,
		KBIDs:      "7",
		Query:      "其他租户",
		DebugTrace: `{"request_id":"req_other_tenant","debug_available":true}`,
	})
	seedRetrieveLog(t, db, &model.KBRetrieveLog{
		RequestID:  "req_other_key",
		TenantID:   1,
		APIKeyID:   4,
		UserID:     13,
		KBIDs:      "7",
		Query:      "其他 API Key",
		DebugTrace: `{"request_id":"req_other_key","debug_available":true}`,
	})

	repo := NewRetrieveTraceRepository(db)

	record, err := repo.FindTrace(context.Background(), domain.TraceScope{TenantID: 1, APIKeyID: 3, RequestID: "req_owned"})
	if err != nil {
		t.Fatalf("FindTrace() error = %v", err)
	}
	if record.RequestID != "req_owned" || record.FinalCount != 2 || record.UserID != 11 {
		t.Fatalf("record = %+v", record)
	}
	if len(record.KBIDs) != 2 || record.KBIDs[0] != 7 || record.KBIDs[1] != 9 {
		t.Fatalf("kb_ids = %v", record.KBIDs)
	}
	if record.RawTrace == "" {
		t.Fatal("raw trace should be loaded")
	}

	scopeMisses := []domain.TraceScope{
		{TenantID: 1, APIKeyID: 3, RequestID: "req_other_tenant"},
		{TenantID: 1, APIKeyID: 3, RequestID: "req_other_key"},
		{TenantID: 1, APIKeyID: 3, RequestID: "req_missing"},
		{TenantID: 0, APIKeyID: 3, RequestID: "req_owned"},
		{TenantID: 1, APIKeyID: 0, RequestID: "req_owned"},
		{TenantID: 1, APIKeyID: 3, RequestID: "  "},
	}
	for _, scope := range scopeMisses {
		if _, err := repo.FindTrace(context.Background(), scope); !errors.Is(err, domain.ErrTraceNotFound) {
			t.Fatalf("scope %+v error = %v, want ErrTraceNotFound", scope, err)
		}
	}
}

func TestRetrieveTraceRepositoryRejectsUnavailableDB(t *testing.T) {
	repo := NewRetrieveTraceRepository(nil)

	_, err := repo.FindTrace(context.Background(), domain.TraceScope{TenantID: 1, APIKeyID: 3, RequestID: "req"})
	if err == nil || errors.Is(err, domain.ErrTraceNotFound) {
		t.Fatalf("error = %v, want dependency error", err)
	}
}

func TestDiagnosisAuditAdapterRecordsMetadataOnly(t *testing.T) {
	db := setupDiagnosisTestDB(t)
	adapter := NewDiagnosisAuditAdapter(db)

	err := adapter.RecordDiagnosisRead(context.Background(), domain.DiagnosisAuditEvent{
		RequestID:    "req_owned",
		TenantID:     1,
		APIKeyID:     3,
		UserID:       11,
		KBIDs:        []uint64{7, 9},
		Status:       domain.DiagnosisStatusWarning,
		FindingCodes: []string{domain.FindingCodeTopKTruncationRisk},
		Result:       "success",
	})
	if err != nil {
		t.Fatalf("RecordDiagnosisRead() error = %v", err)
	}

	var records []model.KBAuditEvent
	if err := db.Find(&records).Error; err != nil {
		t.Fatalf("query audit events: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("audit records = %d", len(records))
	}
	record := records[0]
	if record.Action != diagnosisAuditAction || record.ResourceType != diagnosisAuditResourceType {
		t.Fatalf("audit record = %+v", record)
	}
	if record.RequestID != "req_owned" || record.TenantID != 1 || record.UserID != 11 || record.KBID != 7 {
		t.Fatalf("audit record scope = %+v", record)
	}

	var payload map[string]interface{}
	if err := json.Unmarshal([]byte(record.AfterData), &payload); err != nil {
		t.Fatalf("decode after data: %v", err)
	}
	if payload["status"] != domain.DiagnosisStatusWarning {
		t.Fatalf("payload = %v", payload)
	}
	if payload["diagnostic_version"] != domain.DiagnosticVersion {
		t.Fatalf("payload version = %v", payload)
	}
}

func TestDiagnosisAuditAdapterRejectsUnavailableDB(t *testing.T) {
	adapter := NewDiagnosisAuditAdapter(nil)

	if err := adapter.RecordDiagnosisRead(context.Background(), domain.DiagnosisAuditEvent{RequestID: "req"}); err == nil {
		t.Fatal("expected dependency error")
	}
}

func TestNewDiagnosisPortsRequiresDB(t *testing.T) {
	if _, _, ok := NewDiagnosisPorts(nil); ok {
		t.Fatal("nil db should not build diagnosis ports")
	}
	traces, audit, ok := NewDiagnosisPorts(setupDiagnosisTestDB(t))
	if !ok || traces == nil || audit == nil {
		t.Fatal("valid db should build diagnosis ports")
	}
}
