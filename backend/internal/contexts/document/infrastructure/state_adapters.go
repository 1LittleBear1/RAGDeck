package infrastructure

import (
	"fmt"
	"time"

	"interview-agents/internal/contexts/document/domain"
	"interview-agents/internal/model"
	"interview-agents/internal/observability/metrics"
)

// JobStateAdapter 包装 model.KBIngestJobDao 的 JobStatePort 适配器
type JobStateAdapter struct{}

// NewJobStateAdapter 创建 Job 状态适配器
func NewJobStateAdapter() *JobStateAdapter {
	return &JobStateAdapter{}
}

// ClaimForProcessing 抢占 Job 为 processing 状态
func (a *JobStateAdapter) ClaimForProcessing(jobID uint64) (bool, error) {
	return model.KBIngestJobDao.ClaimForProcessing(jobID)
}

// IsTerminal 检查 Job 是否已处于终态
func (a *JobStateAdapter) IsTerminal(jobID uint64) (bool, error) {
	job, err := model.KBIngestJobDao.GetByID(jobID)
	if err != nil {
		return false, err
	}
	switch job.Status {
	case model.KBIngestJobStatusCompleted, model.KBIngestJobStatusDead, model.KBIngestJobStatusCanceled:
		return true, nil
	default:
		return false, nil
	}
}

// MarkCompleted 标记 Job 为 completed（仅当当前为 processing 时生效）
func (a *JobStateAdapter) MarkCompleted(jobID uint64) (bool, error) {
	return model.KBIngestJobDao.UpdateStatusFrom(
		jobID,
		model.KBIngestJobStatusCompleted,
		"",
		model.KBIngestJobStatusProcessing,
	)
}

// MarkFailed 标记 Job 为 failed
func (a *JobStateAdapter) MarkFailed(jobID uint64, errorDetail, errorCode string) error {
	return model.KBIngestJobDao.UpdateFailureState(
		jobID,
		model.KBIngestJobStatusFailed,
		errorDetail,
		errorCode,
		errorDetail,
		nil,
		false,
	)
}

// MarkRetrying 标记 Job 为 retrying，并设置下次重试时间
func (a *JobStateAdapter) MarkRetrying(jobID uint64, errorDetail, errorCode string, nextRetryAt time.Time) error {
	return model.KBIngestJobDao.UpdateFailureState(
		jobID,
		model.KBIngestJobStatusRetrying,
		errorDetail,
		errorCode,
		errorDetail,
		&nextRetryAt,
		true,
	)
}

// MarkDead 标记 Job 为 dead（先标记 failed 再标记 dead）
func (a *JobStateAdapter) MarkDead(jobID uint64, errorDetail, errorCode string) error {
	if err := model.KBIngestJobDao.UpdateFailureState(
		jobID,
		model.KBIngestJobStatusFailed,
		errorDetail,
		errorCode,
		errorDetail,
		nil,
		false,
	); err != nil {
		return fmt.Errorf("failed to mark failed before dead: %w", err)
	}
	_, err := model.KBIngestJobDao.UpdateStatusFrom(
		jobID,
		model.KBIngestJobStatusDead,
		errorDetail,
		model.KBIngestJobStatusFailed,
	)
	return err
}

// DocumentStatusAdapter 包装 model.KBDocumentDao 的 DocumentStatusPort 适配器
type DocumentStatusAdapter struct{}

// NewDocumentStatusAdapter 创建文档状态适配器
func NewDocumentStatusAdapter() *DocumentStatusAdapter {
	return &DocumentStatusAdapter{}
}

// UpdateStatus 更新文档状态
func (a *DocumentStatusAdapter) UpdateStatus(documentID uint64, status, errorMsg string) error {
	return model.KBDocumentDao.UpdateStatus(documentID, toDocumentStatus(status), errorMsg)
}

// UpdateChunkCount 更新文档的 chunk 数量
func (a *DocumentStatusAdapter) UpdateChunkCount(documentID uint64, count int) error {
	return model.KBDocumentDao.UpdateChunkCount(documentID, count)
}

// toDocumentStatus 将 domain 状态字符串转换为 model.KBDocumentStatus
func toDocumentStatus(status string) model.KBDocumentStatus {
	switch status {
	case domain.DocumentStatusPending:
		return model.KBDocumentStatusPending
	case domain.DocumentStatusProcessing:
		return model.KBDocumentStatusProcessing
	case domain.DocumentStatusCompleted:
		return model.KBDocumentStatusCompleted
	case domain.DocumentStatusFailed:
		return model.KBDocumentStatusFailed
	default:
		return model.KBDocumentStatus(status)
	}
}

// MetricsAdapter 包装 observability/metrics 的 MetricsPort 适配器
type MetricsAdapter struct{}

// NewMetricsAdapter 创建 metrics 适配器
func NewMetricsAdapter() *MetricsAdapter {
	return &MetricsAdapter{}
}

// ObserveIngest 上报入库耗时和状态
func (a *MetricsAdapter) ObserveIngest(duration time.Duration, status, errorType string) {
	metrics.ObserveIngest(duration, status, errorType)
}
