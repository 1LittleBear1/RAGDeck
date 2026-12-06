// kb_ingest_job.go 定义文档摄入任务的 GORM 模型、状态枚举、状态机转换规则与 DAO，
// 记录任务的生命周期、重试与清洗报告，是文档入库流程的核心数据结构。
package model

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
)

// KBIngestJobStatus 摄入任务状态类型。
type KBIngestJobStatus string

// 摄入任务状态常量：pending（待处理）、processing（处理中）、completed（已完成）、failed（失败）、retrying（重试中）、dead（死信）、canceled（已取消）。
const (
	KBIngestJobStatusPending    KBIngestJobStatus = "pending"
	KBIngestJobStatusProcessing KBIngestJobStatus = "processing"
	KBIngestJobStatusCompleted  KBIngestJobStatus = "completed"
	KBIngestJobStatusFailed     KBIngestJobStatus = "failed"
	KBIngestJobStatusRetrying   KBIngestJobStatus = "retrying"
	KBIngestJobStatusDead       KBIngestJobStatus = "dead"
	KBIngestJobStatusCanceled   KBIngestJobStatus = "canceled"
)

// KBIngestJobDao 摄入任务的全局 DAO 实例。
var KBIngestJobDao _KBIngestJob

// ErrInvalidKBIngestJobTransition 摄入任务状态机非法转换错误。
var ErrInvalidKBIngestJobTransition = errors.New("invalid kb ingest job status transition")

// KBIngestJobListFilter 摄入任务列表过滤条件，支持按用户、知识库、状态、错误码与时间区间筛选并分页。
type KBIngestJobListFilter struct {
	UserID    *uint
	KBID      *uint64
	Status    *KBIngestJobStatus
	ErrorCode *string
	StartTime *time.Time
	EndTime   *time.Time
	Page      int
	PageSize  int
}

var kbIngestJobTransitions = map[KBIngestJobStatus]map[KBIngestJobStatus]struct{}{
	KBIngestJobStatusPending: {
		KBIngestJobStatusProcessing: {},
		KBIngestJobStatusFailed:     {},
		KBIngestJobStatusCanceled:   {},
	},
	KBIngestJobStatusProcessing: {
		KBIngestJobStatusCompleted: {},
		KBIngestJobStatusFailed:    {},
		KBIngestJobStatusRetrying:  {},
		KBIngestJobStatusCanceled:  {},
	},
	KBIngestJobStatusFailed: {
		KBIngestJobStatusRetrying: {},
		KBIngestJobStatusDead:     {},
		KBIngestJobStatusCanceled: {},
	},
	KBIngestJobStatusRetrying: {
		KBIngestJobStatusProcessing: {},
		KBIngestJobStatusFailed:     {},
		KBIngestJobStatusDead:       {},
		KBIngestJobStatusCanceled:   {},
	},
	KBIngestJobStatusDead: {
		KBIngestJobStatusRetrying: {},
	},
}

type (
	// _KBIngestJob 摄入任务的 DAO 类型，封装 kb_ingest_job 表的读写。
	_KBIngestJob struct{}
	// KBIngestJob 摄入任务模型，记录任务状态、重试信息、清洗报告与质量评级。
	KBIngestJob struct {
		ID              uint64            `json:"id" gorm:"primaryKey;autoIncrement"`
		TenantID        uint64            `json:"tenant_id" gorm:"index"`
		KbID            uint64            `json:"kb_id" gorm:"index;not null"`
		SnapshotVersion uint32            `gorm:"not null;default:0" json:"snapshot_version"`
		LeaseUntil      *time.Time        `gorm:"precision:3;index:idx_kb_ingest_job_status_lease,priority:2" json:"lease_until,omitempty"`
		DocumentID      uint64            `json:"document_id" gorm:"index;not null"`
		UserID          uint              `json:"user_id" gorm:"index;not null"`
		Status          KBIngestJobStatus `json:"status" gorm:"index:idx_kb_ingest_job_status_lease,priority:1;size:20;not null;default:'pending';index"`
		RetryCount      int               `json:"retry_count" gorm:"default:0"`
		ErrorMsg        string            `json:"error_msg" gorm:"size:500"`
		NextRetryAt     *time.Time        `json:"next_retry_at" gorm:"index"`
		LastErrorCode   string            `json:"last_error_code" gorm:"size:64;index"`
		LastErrorDetail string            `json:"last_error_detail" gorm:"size:1000"`
		OperatorID      uint              `json:"operator_id" gorm:"index;default:0"`
		Operation       string            `json:"operation" gorm:"size:64"`
		OperationReason string            `json:"operation_reason" gorm:"size:500"`
		OperatedAt      *time.Time        `json:"operated_at"`
		StartedAt       *time.Time        `json:"started_at"`
		FinishedAt      *time.Time        `json:"finished_at"`
		CleaningReport  *string           `json:"cleaning_report" gorm:"type:json"`
		QualityGrade    *string           `json:"quality_grade" gorm:"size:20"`
		CreatedAt       time.Time         `json:"created_at" gorm:"autoCreateTime:milli"`
		UpdatedAt       time.Time         `json:"updated_at" gorm:"autoUpdateTime:milli"`
	}
)

// TableName 指定 KBIngestJob 对应的数据库表名。
func (KBIngestJob) TableName() string {
	return "kb_ingest_job"
}

// Create 写入一条摄入任务记录。
func (d *_KBIngestJob) Create(job *KBIngestJob) error {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	return getDB().Create(job).Error
}

// GetByID 按主键 ID 查询摄入任务。
func (d *_KBIngestJob) GetByID(id uint64) (*KBIngestJob, error) {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	var job KBIngestJob
	err := getDB().Where("id = ?", id).First(&job).Error
	if err != nil {
		return nil, err
	}
	return &job, nil
}

// GetLatestByDocumentID 按文档 ID 查询最新一条摄入任务（创建时间倒序取首条）。
func (d *_KBIngestJob) GetLatestByDocumentID(documentID uint64) (*KBIngestJob, error) {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	var job KBIngestJob
	err := getDB().Where("document_id = ?", documentID).
		Order("created_at DESC").
		First(&job).Error
	if err != nil {
		return nil, err
	}
	return &job, nil
}

// ListByKbID 按知识库 ID 分页查询摄入任务，可选按状态过滤，返回列表与总数。
func (d *_KBIngestJob) ListByKbID(kbID uint64, status *KBIngestJobStatus, page, pageSize int) ([]*KBIngestJob, int64, error) {
	return d.ListWithFilter(KBIngestJobListFilter{
		KBID:     &kbID,
		Status:   status,
		Page:     page,
		PageSize: pageSize,
	})
}

// ListWithFilter 按过滤条件分页查询摄入任务，返回列表与总数。
func (d *_KBIngestJob) ListWithFilter(filter KBIngestJobListFilter) ([]*KBIngestJob, int64, error) {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	if filter.Page <= 0 {
		filter.Page = 1
	}
	if filter.PageSize <= 0 {
		filter.PageSize = 10
	}

	var list []*KBIngestJob
	var total int64

	query := applyKBIngestJobFilters(getDB().Model(&KBIngestJob{}), filter)
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	err := query.Offset((filter.Page - 1) * filter.PageSize).
		Limit(filter.PageSize).
		Order("created_at DESC").
		Find(&list).Error
	if err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

// ListByUserID 按用户 ID 分页查询摄入任务，可选按状态过滤，返回列表与总数。
func (d *_KBIngestJob) ListByUserID(userID uint, status *KBIngestJobStatus, page, pageSize int) ([]*KBIngestJob, int64, error) {
	return d.ListWithFilter(KBIngestJobListFilter{
		UserID:   &userID,
		Status:   status,
		Page:     page,
		PageSize: pageSize,
	})
}

// List 全局分页查询摄入任务，可选按状态过滤，返回列表与总数。
func (d *_KBIngestJob) List(status *KBIngestJobStatus, page, pageSize int) ([]*KBIngestJob, int64, error) {
	return d.ListWithFilter(KBIngestJobListFilter{
		Status:   status,
		Page:     page,
		PageSize: pageSize,
	})
}

// ListByCreatedAt 按创建时间区间查询摄入任务，可选按知识库 ID 过滤，按创建时间正序返回（不分页）。
func (d *_KBIngestJob) ListByCreatedAt(startTime, endTime time.Time, kbID *uint64) ([]*KBIngestJob, error) {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}

	var list []*KBIngestJob
	query := getDB().Model(&KBIngestJob{}).
		Where("created_at >= ? AND created_at <= ?", startTime, endTime)
	if kbID != nil {
		query = query.Where("kb_id = ?", *kbID)
	}

	err := query.Order("created_at ASC").Find(&list).Error
	if err != nil {
		return nil, err
	}
	return list, nil
}

// ListPendingJobs 查询待处理任务，按创建时间正序返回，limit 为返回条数上限。
func (d *_KBIngestJob) ListPendingJobs(limit int) ([]*KBIngestJob, error) {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	var list []*KBIngestJob
	err := getDB().Where("status = ?", KBIngestJobStatusPending).
		Order("created_at ASC").
		Limit(limit).
		Find(&list).Error
	if err != nil {
		return nil, err
	}
	return list, nil
}

// UpdateStatus 更新摄入任务状态，按状态机规则校验来源状态，可选附带错误信息。
func (d *_KBIngestJob) UpdateStatus(id uint64, status KBIngestJobStatus, errorMsg string) error {
	_, err := d.updateStatusWithGuard(id, status, errorMsg, nil)
	return err
}

// SaveCleaningReport 保存清洗报告到指定任务。
func (d *_KBIngestJob) SaveCleaningReport(id uint64, reportJSON string, qualityGrade string) {
	if getDB == nil {
		return
	}
	updates := map[string]interface{}{
		"cleaning_report": reportJSON,
	}
	if qualityGrade != "" {
		updates["quality_grade"] = qualityGrade
	}
	_ = getDB().Model(&KBIngestJob{}).Where("id = ?", id).Updates(updates).Error
}

// GetCompletedSimHashesByKB 获取指定 KB 中已完成任务的 SimHash 和 ExactHash。
// 用于 Stage 2 去重比对。
func (d *_KBIngestJob) GetCompletedSimHashesByKB(kbID uint64, excludeJobID uint64, limit int) ([]uint64, map[string]uint64, error) {
	if getDB == nil {
		return nil, nil, nil
	}
	if limit <= 0 {
		limit = 500
	}

	var jobs []KBIngestJob
	err := getDB().Model(&KBIngestJob{}).
		Where("kb_id = ? AND status = ? AND id != ?", kbID, KBIngestJobStatusCompleted, excludeJobID).
		Order("id DESC").
		Limit(limit).
		Find(&jobs).Error
	if err != nil {
		return nil, nil, err
	}

	var simhashes []uint64
	exactHashes := make(map[string]uint64)

	for _, job := range jobs {
		if job.CleaningReport == nil || *job.CleaningReport == "" {
			continue
		}

		// 从 cleaning_report JSON 中提取 simhash 和 exact_hash
		var report struct {
			SimHash   uint64 `json:"simhash"`
			ExactHash string `json:"exact_hash"`
		}
		if json.Unmarshal([]byte(*job.CleaningReport), &report) == nil {
			if report.SimHash != 0 {
				simhashes = append(simhashes, report.SimHash)
			}
			if report.ExactHash != "" {
				exactHashes[report.ExactHash] = job.DocumentID
			}
		}
	}

	return simhashes, exactHashes, nil
}

// UpdateStatusFrom 在指定来源状态下更新任务状态，仅当当前状态属于 fromStatuses 时才更新，返回是否实际更新。
func (d *_KBIngestJob) UpdateStatusFrom(id uint64, status KBIngestJobStatus, errorMsg string, fromStatuses ...KBIngestJobStatus) (bool, error) {
	return d.updateStatusWithGuard(id, status, errorMsg, fromStatuses)
}

// MarkRetrying 将处于 failed/dead 状态的任务标记为 retrying，清空错误信息并记录操作者与原因。
func (d *_KBIngestJob) MarkRetrying(id uint64, operatorID uint, reason string) (bool, error) {
	now := time.Now()
	updates := map[string]interface{}{
		"status":            KBIngestJobStatusRetrying,
		"next_retry_at":     nil,
		"error_msg":         "",
		"last_error_code":   "",
		"last_error_detail": "",
		"started_at":        nil,
		"finished_at":       nil,
		"operator_id":       operatorID,
		"operation":         "retry",
		"operation_reason":  reason,
		"operated_at":       now,
	}
	return d.updateWithCustomFields(
		id,
		[]KBIngestJobStatus{KBIngestJobStatusFailed, KBIngestJobStatusDead},
		KBIngestJobStatusRetrying,
		updates,
	)
}

// MarkCanceled 将任务标记为已取消，默认允许从 pending/retrying/processing/failed 转入，可自定义来源状态。
func (d *_KBIngestJob) MarkCanceled(id uint64, operatorID uint, reason string, fromStatuses ...KBIngestJobStatus) (bool, error) {
	now := time.Now()
	updates := map[string]interface{}{
		"status":            KBIngestJobStatusCanceled,
		"next_retry_at":     nil,
		"error_msg":         firstNonEmpty(reason, "canceled by operator"),
		"last_error_code":   "canceled_by_operator",
		"last_error_detail": firstNonEmpty(reason, "canceled by operator"),
		"operator_id":       operatorID,
		"operation":         "cancel",
		"operation_reason":  reason,
		"operated_at":       now,
		"finished_at":       now,
	}
	if len(fromStatuses) == 0 {
		fromStatuses = []KBIngestJobStatus{
			KBIngestJobStatusPending,
			KBIngestJobStatusRetrying,
			KBIngestJobStatusProcessing,
			KBIngestJobStatusFailed,
		}
	}
	return d.updateWithCustomFields(id, fromStatuses, KBIngestJobStatusCanceled, updates)
}

// ClaimForProcessing 将任务从 pending/retrying 抢占为 processing，返回是否抢占成功。
func (d *_KBIngestJob) ClaimForProcessing(id uint64) (bool, error) {
	return d.UpdateStatusFrom(id, KBIngestJobStatusProcessing, "", KBIngestJobStatusPending, KBIngestJobStatusRetrying)
}

func (d *_KBIngestJob) updateStatusWithGuard(id uint64, status KBIngestJobStatus, errorMsg string, fromStatuses []KBIngestJobStatus) (bool, error) {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}

	if !isKnownKBIngestJobStatus(status) {
		return false, fmt.Errorf("unsupported kb ingest job status: %s", status)
	}

	if len(fromStatuses) == 0 {
		fromStatuses = transitionSourcesTo(status)
	}
	if len(fromStatuses) == 0 {
		return false, ErrInvalidKBIngestJobTransition
	}

	updates := map[string]interface{}{
		"status":    status,
		"error_msg": errorMsg,
	}
	now := time.Now()
	switch status {
	case KBIngestJobStatusProcessing:
		updates["started_at"] = now
		updates["finished_at"] = nil
	case KBIngestJobStatusCompleted, KBIngestJobStatusFailed, KBIngestJobStatusDead, KBIngestJobStatusCanceled:
		updates["finished_at"] = now
	case KBIngestJobStatusRetrying:
		updates["started_at"] = nil
		updates["finished_at"] = nil
		updates["next_retry_at"] = nil
	}
	return d.updateWithCustomFields(id, fromStatuses, status, updates)
}

// IncrementRetry 将指定任务的重试次数自增 1。
func (d *_KBIngestJob) IncrementRetry(id uint64) error {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	return getDB().Model(&KBIngestJob{}).Where("id = ?", id).
		Update("retry_count", gorm.Expr("retry_count + 1")).Error
}

// UpdateFailureState 更新任务的失败状态（failed/dead/retrying）及错误信息，可选自增重试次数。
func (d *_KBIngestJob) UpdateFailureState(id uint64, status KBIngestJobStatus, errorMsg, errorCode, errorDetail string, nextRetryAt *time.Time, incrementRetry bool) error {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}

	if status != KBIngestJobStatusFailed && status != KBIngestJobStatusDead && status != KBIngestJobStatusRetrying {
		return fmt.Errorf("failure state must be failed/dead/retrying, got: %s", status)
	}

	updates := map[string]interface{}{
		"status":            status,
		"error_msg":         errorMsg,
		"last_error_code":   errorCode,
		"last_error_detail": errorDetail,
		"next_retry_at":     nextRetryAt,
		"finished_at":       time.Now(),
	}
	if incrementRetry {
		updates["retry_count"] = gorm.Expr("retry_count + 1")
	}
	_, err := d.updateWithCustomFields(
		id,
		[]KBIngestJobStatus{KBIngestJobStatusPending, KBIngestJobStatusProcessing, KBIngestJobStatusRetrying},
		status,
		updates,
	)
	return err
}

// ListRetryDueJobs 查询已到重试时间（next_retry_at <= now）的 retrying 任务，按重试时间正序返回。
func (d *_KBIngestJob) ListRetryDueJobs(limit int, now time.Time) ([]*KBIngestJob, error) {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	if limit <= 0 {
		limit = 50
	}

	var list []*KBIngestJob
	err := getDB().
		Where("status = ? AND next_retry_at IS NOT NULL AND next_retry_at <= ?", KBIngestJobStatusRetrying, now).
		Order("next_retry_at ASC, id ASC").
		Limit(limit).
		Find(&list).Error
	if err != nil {
		return nil, err
	}
	return list, nil
}

// MarkPendingForRetry 将到期的 retrying 任务重置为可重新消费（仍保持 retrying 状态但清空 next_retry_at），返回是否实际更新。
func (d *_KBIngestJob) MarkPendingForRetry(id uint64, now time.Time) (bool, error) {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	tx := getDB().Model(&KBIngestJob{}).
		Where("id = ? AND status = ? AND next_retry_at IS NOT NULL AND next_retry_at <= ?", id, KBIngestJobStatusRetrying, now).
		Updates(map[string]interface{}{
			"status":        KBIngestJobStatusRetrying,
			"next_retry_at": nil,
			"error_msg":     "",
			"started_at":    nil,
			"finished_at":   nil,
		})
	if tx.Error != nil {
		return false, tx.Error
	}
	return tx.RowsAffected > 0, nil
}

func (d *_KBIngestJob) updateWithCustomFields(id uint64, fromStatuses []KBIngestJobStatus, toStatus KBIngestJobStatus, updates map[string]interface{}) (bool, error) {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	if len(fromStatuses) == 0 {
		return false, ErrInvalidKBIngestJobTransition
	}
	allowedFromStatuses := make([]KBIngestJobStatus, 0, len(fromStatuses))
	for _, from := range fromStatuses {
		if !canKBIngestJobTransition(from, toStatus) {
			continue
		}
		allowedFromStatuses = append(allowedFromStatuses, from)
	}
	if len(allowedFromStatuses) == 0 {
		return false, ErrInvalidKBIngestJobTransition
	}

	tx := getDB().Model(&KBIngestJob{}).
		Where("id = ? AND status IN ?", id, allowedFromStatuses).
		Updates(updates)
	if tx.Error != nil {
		return false, tx.Error
	}
	if tx.RowsAffected > 0 {
		return true, nil
	}
	job, err := d.GetByID(id)
	if err != nil {
		return false, err
	}
	return false, fmt.Errorf("%w: current=%s target=%s", ErrInvalidKBIngestJobTransition, job.Status, toStatus)
}

func transitionSourcesTo(toStatus KBIngestJobStatus) []KBIngestJobStatus {
	allowed := make([]KBIngestJobStatus, 0)
	for from, targets := range kbIngestJobTransitions {
		if _, ok := targets[toStatus]; ok {
			allowed = append(allowed, from)
		}
	}
	return allowed
}

func canKBIngestJobTransition(from, to KBIngestJobStatus) bool {
	targets, ok := kbIngestJobTransitions[from]
	if !ok {
		return false
	}
	_, ok = targets[to]
	return ok
}

func isKnownKBIngestJobStatus(status KBIngestJobStatus) bool {
	switch status {
	case KBIngestJobStatusPending,
		KBIngestJobStatusProcessing,
		KBIngestJobStatusCompleted,
		KBIngestJobStatusFailed,
		KBIngestJobStatusRetrying,
		KBIngestJobStatusDead,
		KBIngestJobStatusCanceled:
		return true
	default:
		return false
	}
}

// ParseKBIngestJobStatus 解析原始字符串为摄入任务状态，非法取值返回 ok=false。
func ParseKBIngestJobStatus(raw string) (KBIngestJobStatus, bool) {
	status := KBIngestJobStatus(raw)
	return status, isKnownKBIngestJobStatus(status)
}

// CountByStatuses 按状态列表统计摄入任务总数。
func (d *_KBIngestJob) CountByStatuses(statuses []KBIngestJobStatus) (int64, error) {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	var count int64
	err := getDB().Model(&KBIngestJob{}).Where("status IN ?", statuses).Count(&count).Error
	return count, err
}

func applyKBIngestJobFilters(query *gorm.DB, filter KBIngestJobListFilter) *gorm.DB {
	if filter.UserID != nil {
		query = query.Where("user_id = ?", *filter.UserID)
	}
	if filter.KBID != nil {
		query = query.Where("kb_id = ?", *filter.KBID)
	}
	if filter.Status != nil {
		query = query.Where("status = ?", *filter.Status)
	}
	if filter.ErrorCode != nil {
		errorCode := strings.TrimSpace(*filter.ErrorCode)
		if errorCode != "" {
			query = query.Where("last_error_code = ?", errorCode)
		}
	}
	if filter.StartTime != nil {
		query = query.Where("created_at >= ?", *filter.StartTime)
	}
	if filter.EndTime != nil {
		query = query.Where("created_at <= ?", *filter.EndTime)
	}
	return query
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// 租约使用毫秒精度的截止时间作为抢占凭据，旧任务的空租约可直接接管。
func (d *_KBIngestJob) ClaimForProcessingWithLease(id uint64, duration time.Duration) (*time.Time, error) {
	if duration <= 0 {
		return nil, fmt.Errorf("租约必须大于零")
	}
	now := time.Now().Truncate(time.Millisecond)
	until := now.Add(duration).Truncate(time.Millisecond)
	r := getDB().Model(&KBIngestJob{}).Where("id = ?", id).Where("(status IN ? AND (next_retry_at IS NULL OR next_retry_at <= ?)) OR (status = ? AND (lease_until IS NULL OR lease_until <= ?))", []KBIngestJobStatus{KBIngestJobStatusPending, KBIngestJobStatusRetrying}, now, KBIngestJobStatusProcessing, now).Updates(map[string]any{
		"status":        KBIngestJobStatusProcessing,
		"started_at":    now,
		"finished_at":   nil,
		"next_retry_at": nil,
		"lease_until":   until,
	})
	if r.Error != nil || r.RowsAffected == 0 {
		return nil, r.Error
	}
	return &until, nil
}

// 用本次抢占的 started_at 作凭据，避免旧 Worker 续租或覆盖接管者的终态。
func (d *_KBIngestJob) RenewLease(id uint64, started time.Time, duration time.Duration) error {
	r := getDB().Model(&KBIngestJob{}).Where("id=? AND status=? AND started_at=?", id, KBIngestJobStatusProcessing, started).Update("lease_until", time.Now().Add(duration).Truncate(time.Millisecond))
	if r.Error != nil {
		return r.Error
	}
	if r.RowsAffected != 1 {
		return fmt.Errorf("任务租约已转移: %d", id)
	}
	return nil
}
func (d *_KBIngestJob) FinishLease(job *KBIngestJob, started time.Time, status KBIngestJobStatus, code, detail string, retry *time.Time, count int) error {
	return getDB().Transaction(func(tx *gorm.DB) error {
		fields := map[string]any{
			"status":            status,
			"lease_until":       nil,
			"next_retry_at":     retry,
			"error_msg":         detail,
			"last_error_code":   code,
			"last_error_detail": detail,
			"finished_at":       time.Now(),
		}
		if retry != nil {
			fields["retry_count"] = gorm.Expr("retry_count + 1")
		}
		r := tx.Model(&KBIngestJob{}).Where("id=? AND status=? AND started_at=?", job.ID, KBIngestJobStatusProcessing, started).Updates(fields)
		if r.Error != nil {
			return r.Error
		}
		if r.RowsAffected != 1 {
			return fmt.Errorf("任务已取消或被接管: %d", job.ID)
		}
		if status == KBIngestJobStatusCompleted {
			if job.SnapshotVersion != 0 {
				return nil
			}
			return tx.Model(&KBDocument{}).Where("id=? AND active_version=0 AND deleted=0", job.DocumentID).Updates(map[string]any{
				"status":      KBDocumentStatusCompleted,
				"chunk_count": count,
				"error_msg":   "",
			}).Error
		}
		if job.SnapshotVersion != 0 {
			state := "failed"
			if retry != nil {
				state = "staging"
			}
			if err := tx.Model(&KBDocumentVersion{}).Where("document_id=? AND version=? AND status IN ?", job.DocumentID, job.SnapshotVersion, []string{"staging", "failed"}).Updates(map[string]any{
				"status":    state,
				"error_msg": detail,
			}).Error; err != nil {
				return err
			}
		}
		return KBDocumentDao.UpdateStagingStatus(tx, job.DocumentID, job.SnapshotVersion, KBDocumentStatusFailed, detail)
	})
}
