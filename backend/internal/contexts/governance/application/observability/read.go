package observability

import (
	"time"

	queries "interview-agents/internal/contexts/governance/infrastructure/observations"
	record "interview-agents/internal/contexts/retrieval/infrastructure/record"
	"interview-agents/internal/model"
)

func IsNotFound(err error) bool { return queries.IsNotFound(err) }
func Available() bool           { return queries.Available() }

func RetrieveLog(id string) (*model.KBRetrieveLog, error) { return queries.RetrieveLog(id) }
func RetrieveLogs(f model.KBRetrieveLogListFilter) ([]*model.KBRetrieveLog, int64, error) {
	return queries.RetrieveLogs(f)
}
func OperationLogs(id uint64) ([]*model.KBJobOperationLog, error) { return queries.OperationLogs(id) }
func IngestLogs(tenantID uint64, userID uint, kbID *uint64, status *model.KBIngestJobStatus, errorCode *string, startTime, endTime *time.Time, page, pageSize int) ([]*model.KBIngestJob, int64, error) {
	return queries.IngestLogs(tenantID, userID, kbID, status, errorCode, startTime, endTime, page, pageSize)
}
func Dashboard(tenantID uint64, userID uint) (DashboardStatsResponse, error) {
	return queries.Dashboard(tenantID, userID)
}

type DashboardStatsResponse = queries.DashboardStatsResponse

func AuditEvents(f model.KBAuditEventListFilter) ([]*model.KBAuditEvent, int64, error) {
	return queries.AuditEvents(f)
}
func AuditEvent(id uint64) (*model.KBAuditEvent, error) { return queries.AuditEvent(id) }

func RecordAudit(event *model.KBAuditEvent) { record.PersistAuditEvent(event) }
