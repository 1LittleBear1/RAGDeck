package observations

import (
	"errors"
	"fmt"
	"strings"
	"time"

	myerrors "interview-agents/internal/errors"
	"interview-agents/internal/model"
	"interview-agents/internal/repository"

	"gorm.io/gorm"
)

func applyActorIsolationScope(query *gorm.DB, tenantID uint64, userID uint, tenantColumn, userColumn string) *gorm.DB {
	if tenantID > 0 {
		return query.Where(
			fmt.Sprintf("(%s = ? OR (%s = 0 AND %s = ?))", tenantColumn, tenantColumn, userColumn),
			tenantID,
			userID,
		)
	}
	if userID > 0 {
		return query.Where(fmt.Sprintf("%s = ?", userColumn), userID)
	}
	return query.Where("1 = 0")
}

func IsNotFound(err error) bool { return errors.Is(err, gorm.ErrRecordNotFound) }
func Available() bool           { return repository.GetDB() != nil }
func RetrieveLog(id string) (*model.KBRetrieveLog, error) {
	return model.KBRetrieveLogDao.GetByRequestID(id)
}
func RetrieveLogs(f model.KBRetrieveLogListFilter) ([]*model.KBRetrieveLog, int64, error) {
	return model.KBRetrieveLogDao.ListWithFilter(f)
}
func OperationLogs(id uint64) ([]*model.KBJobOperationLog, error) {
	return model.KBJobOperationLogDao.ListByJobID(id)
}
func ReleaseLogs(since time.Time) ([]*model.KBRetrieveLog, error) {
	var logs []*model.KBRetrieveLog
	err := repository.GetDB().Where("created_at >= ?", since).Order("created_at DESC").Find(&logs).Error
	return logs, err
}
func IngestLogs(tenantID uint64, userID uint, kbID *uint64, status *model.KBIngestJobStatus, errorCode *string, startTime, endTime *time.Time, page, pageSize int) ([]*model.KBIngestJob, int64, error) {
	var items []*model.KBIngestJob
	var total int64
	query := applyActorIsolationScope(
		repository.GetDB().Model(&model.KBIngestJob{}),
		tenantID,
		userID,
		"tenant_id",
		"user_id",
	)
	if kbID != nil {
		query = query.Where("kb_id = ?", *kbID)
	}
	if status != nil {
		query = query.Where("status = ?", *status)
	}
	if errorCode != nil && strings.TrimSpace(*errorCode) != "" {
		query = query.Where("last_error_code = ?", strings.TrimSpace(*errorCode))
	}
	if startTime != nil {
		query = query.Where("created_at >= ?", *startTime)
	}
	if endTime != nil {
		query = query.Where("created_at <= ?", *endTime)
	}
	err := query.Count(&total).Error
	if err == nil {
		err = query.Offset((page - 1) * pageSize).
			Limit(pageSize).
			Order("created_at DESC").
			Find(&items).Error
	}
	return items, total, err
}

type DashboardStatsResponse struct {
	KBCount            int64 `json:"kb_count"`             // 知识库总数
	DocumentCount      int64 `json:"document_count"`       // 文档总数（未软删）
	ProcessingJobCount int64 `json:"processing_job_count"` // 处理中任务数（pending/processing/retrying）
	FailedJobCount     int64 `json:"failed_job_count"`     // 失败任务数（failed/dead）
}

func Dashboard(tenantID uint64, userID uint) (DashboardStatsResponse, error) {
	var kbCount int64
	err := applyActorIsolationScope(
		repository.GetDB().Model(&model.KBKnowledgeBase{}),
		tenantID,
		userID,
		"tenant_id",
		"user_id",
	).Count(&kbCount).Error
	if err != nil {
		return DashboardStatsResponse{}, myerrors.NewDBError("failed to count knowledge bases", err)
	}

	var docCount int64
	err = applyActorIsolationScope(
		repository.GetDB().Model(&model.KBDocument{}).Where("deleted = 0"),
		tenantID,
		userID,
		"tenant_id",
		"user_id",
	).Count(&docCount).Error
	if err != nil {
		return DashboardStatsResponse{}, myerrors.NewDBError("failed to count documents", err)
	}

	var processingCount int64
	err = applyActorIsolationScope(
		repository.GetDB().Model(&model.KBIngestJob{}).Where("status IN ?", []model.KBIngestJobStatus{
			model.KBIngestJobStatusPending,
			model.KBIngestJobStatusProcessing,
			model.KBIngestJobStatusRetrying,
		}),
		tenantID,
		userID,
		"tenant_id",
		"user_id",
	).Count(&processingCount).Error
	if err != nil {
		return DashboardStatsResponse{}, myerrors.NewDBError("failed to count processing jobs", err)
	}

	var failedCount int64
	err = applyActorIsolationScope(
		repository.GetDB().Model(&model.KBIngestJob{}).Where("status IN ?", []model.KBIngestJobStatus{
			model.KBIngestJobStatusFailed,
			model.KBIngestJobStatusDead,
		}),
		tenantID,
		userID,
		"tenant_id",
		"user_id",
	).Count(&failedCount).Error
	if err != nil {
		return DashboardStatsResponse{}, myerrors.NewDBError("failed to count failed jobs", err)
	}

	return DashboardStatsResponse{
		KBCount:            kbCount,
		DocumentCount:      docCount,
		ProcessingJobCount: processingCount,
		FailedJobCount:     failedCount,
	}, nil
}

func RetrieveWindow(start, end time.Time, id *uint64) ([]*model.KBRetrieveLog, error) {
	return model.KBRetrieveLogDao.ListByCreatedAt(start, end, id)
}
func CostWindow(start, end time.Time, id *uint64) ([]*model.KBCostTrace, error) {
	return model.KBCostTraceDao.ListByCreatedAt(start, end, id)
}
func IngestWindow(start, end time.Time, id *uint64) ([]*model.KBIngestJob, error) {
	return model.KBIngestJobDao.ListByCreatedAt(start, end, id)
}

func AuditEvents(f model.KBAuditEventListFilter) ([]*model.KBAuditEvent, int64, error) {
	return model.KBAuditEventDao.ListWithFilter(f)
}
func AuditEvent(id uint64) (*model.KBAuditEvent, error) { return model.KBAuditEventDao.GetByID(id) }
