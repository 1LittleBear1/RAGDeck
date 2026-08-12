package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"time"

	"interview-agents/internal/contexts/kb/domain"
	"interview-agents/internal/model"
	"interview-agents/internal/repository"

	"gorm.io/gorm"
)

// === KnowledgeBaseRepository 适配器 ===

// KBRepositoryAdapter 知识库仓储适配器，包装现有 model.KBKnowledgeBaseDao。
type KBRepositoryAdapter struct{}

// NewKBRepositoryAdapter 创建知识库仓储适配器。
func NewKBRepositoryAdapter() *KBRepositoryAdapter {
	return &KBRepositoryAdapter{}
}

// GetByID 根据 ID 获取知识库。
func (a *KBRepositoryAdapter) GetByID(ctx context.Context, id uint64) (*domain.KnowledgeBase, error) {
	kb, err := model.KBKnowledgeBaseDao.GetByID(id)
	if err != nil {
		return nil, err
	}
	return ToDomainKnowledgeBase(kb), nil
}

// GetByNameAndActor 在操作者作用域内按名称查找知识库。
// 保留 tenant legacy fallback：当 tenantID > 0 时匹配 tenant_id 或 (tenant_id=0 AND user_id=?)。
func (a *KBRepositoryAdapter) GetByNameAndActor(ctx context.Context, name string, scope domain.ActorScope) (*domain.KnowledgeBase, error) {
	var existing model.KBKnowledgeBase
	err := applyActorIsolationScope(
		repository.GetDB().Model(&model.KBKnowledgeBase{}),
		scope.TenantID,
		scope.UserID,
		"tenant_id",
		"user_id",
	).Where("name = ?", name).First(&existing).Error
	if err != nil {
		return nil, err
	}
	return ToDomainKnowledgeBase(&existing), nil
}

// Create 创建知识库记录。
func (a *KBRepositoryAdapter) Create(ctx context.Context, kb *domain.KnowledgeBase) error {
	record := FromDomainKnowledgeBase(kb)
	if err := model.KBKnowledgeBaseDao.Create(record); err != nil {
		return err
	}

	// GORM 在创建后回填 ID 与时间；同步回 domain，确保创建响应可立即用于后续页面跳转。
	*kb = *ToDomainKnowledgeBase(record)
	return nil
}

// ListByActor 按操作者作用域分页列出知识库。
func (a *KBRepositoryAdapter) ListByActor(ctx context.Context, scope domain.ActorScope, page, pageSize int) ([]*domain.KnowledgeBase, int64, error) {
	var items []*model.KBKnowledgeBase
	var total int64
	query := applyActorIsolationScope(
		repository.GetDB().Model(&model.KBKnowledgeBase{}),
		scope.TenantID,
		scope.UserID,
		"tenant_id",
		"user_id",
	)
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	err := query.Offset((page - 1) * pageSize).
		Limit(pageSize).
		Order("created_at DESC").
		Find(&items).Error
	if err != nil {
		return nil, 0, err
	}
	result := make([]*domain.KnowledgeBase, 0, len(items))
	for _, item := range items {
		result = append(result, ToDomainKnowledgeBase(item))
	}
	return result, total, nil
}

// ListByIDs 根据 ID 列表批量获取知识库。
func (a *KBRepositoryAdapter) ListByIDs(ctx context.Context, ids []uint64) ([]*domain.KnowledgeBase, error) {
	items, err := model.KBKnowledgeBaseDao.ListByIDs(ids)
	if err != nil {
		return nil, err
	}
	result := make([]*domain.KnowledgeBase, 0, len(items))
	for _, item := range items {
		result = append(result, ToDomainKnowledgeBase(item))
	}
	return result, nil
}

// UpdateCollection 更新知识库的向量 collection 名称。
func (a *KBRepositoryAdapter) UpdateCollection(ctx context.Context, id uint64, collection string) error {
	return model.KBKnowledgeBaseDao.UpdateByID(id, map[string]interface{}{
		"vector_collection": collection,
	})
}

// DeleteByID 根据 ID 删除知识库。
func (a *KBRepositoryAdapter) DeleteByID(ctx context.Context, id uint64) error {
	return model.KBKnowledgeBaseDao.DeleteByID(id)
}

// CountActiveJobsByKB 统计知识库下的活跃任务数。
// 与 handler.DeleteKnowledgeBase 中的 activeStatuses 检查保持一致。
func (a *KBRepositoryAdapter) CountActiveJobsByKB(ctx context.Context, kbID uint64) (int64, error) {
	activeStatuses := []model.KBIngestJobStatus{
		model.KBIngestJobStatusPending,
		model.KBIngestJobStatusProcessing,
		model.KBIngestJobStatusRetrying,
	}
	var count int64
	err := repository.GetDB().
		Model(&model.KBIngestJob{}).
		Where("kb_id = ? AND status IN ?", kbID, activeStatuses).
		Count(&count).Error
	return count, err
}

// === DocumentRepository 适配器 ===

// DocumentRepositoryAdapter 文档仓储适配器，包装现有 model.KBDocumentDao。
type DocumentRepositoryAdapter struct{}

// NewDocumentRepositoryAdapter 创建文档仓储适配器。
func NewDocumentRepositoryAdapter() *DocumentRepositoryAdapter {
	return &DocumentRepositoryAdapter{}
}

// GetByID 根据 ID 获取文档。
func (a *DocumentRepositoryAdapter) GetByID(ctx context.Context, id uint64) (*domain.Document, error) {
	doc, err := model.KBDocumentDao.GetByID(id)
	if err != nil {
		return nil, err
	}
	return ToDomainDocument(doc), nil
}

// GetByFileHash 根据文件哈希查找文档，用于去重判断。
func (a *DocumentRepositoryAdapter) GetByFileHash(ctx context.Context, kbID uint64, fileHash string) (*domain.Document, error) {
	doc, err := model.KBDocumentDao.GetByFileHash(kbID, fileHash)
	if err != nil {
		return nil, err
	}
	return ToDomainDocument(doc), nil
}

// ListByKbID 按知识库 ID 分页列出文档。
func (a *DocumentRepositoryAdapter) ListByKbID(ctx context.Context, kbID uint64, page, pageSize int) ([]*domain.Document, int64, error) {
	items, total, err := model.KBDocumentDao.ListByKbID(kbID, page, pageSize)
	if err != nil {
		return nil, 0, err
	}
	result := make([]*domain.Document, 0, len(items))
	for _, item := range items {
		result = append(result, ToDomainDocument(item))
	}
	return result, total, nil
}

// CreateInTx 在事务内创建文档。
// 通过 context 提取事务句柄，若无事务则使用默认 DB。
func (a *DocumentRepositoryAdapter) CreateInTx(ctx context.Context, doc *domain.Document) error {
	db := dbFromContext(ctx)
	return db.Create(FromDomainDocument(doc)).Error
}

// UpdateStatus 更新文档状态和错误信息。
func (a *DocumentRepositoryAdapter) UpdateStatus(ctx context.Context, id uint64, status domain.DocumentStatus, errorMsg string) error {
	return model.KBDocumentDao.UpdateStatus(id, model.KBDocumentStatus(status), errorMsg)
}

// UpdateChunkCount 更新文档的切片数量。
func (a *DocumentRepositoryAdapter) UpdateChunkCount(ctx context.Context, id uint64, chunkCount int) error {
	return model.KBDocumentDao.UpdateChunkCount(id, chunkCount)
}

// SoftDelete 软删文档。
func (a *DocumentRepositoryAdapter) SoftDelete(ctx context.Context, id uint64) error {
	return model.KBDocumentDao.SoftDelete(id)
}

// SoftDeleteByKBID 按 KB 批量软删文档。
// 与 handler.DeleteKnowledgeBase 事务体内的 doc 软删逻辑保持一致：
// deleted=1, status=failed, error_msg="knowledge base deleted"。
func (a *DocumentRepositoryAdapter) SoftDeleteByKBID(ctx context.Context, kbID uint64) error {
	db := dbFromContext(ctx)
	return db.Model(&model.KBDocument{}).
		Where("kb_id = ?", kbID).
		Updates(map[string]interface{}{
			"deleted":   1,
			"status":    model.KBDocumentStatusFailed,
			"error_msg": "knowledge base deleted",
		}).Error
}

// ListByKbIDForDelete 列出知识库下所有文档（含已软删）。
// 与 handler.DeleteKnowledgeBase 中的 docs 加载逻辑保持一致。
func (a *DocumentRepositoryAdapter) ListByKbIDForDelete(ctx context.Context, kbID uint64) ([]*domain.Document, error) {
	var docs []*model.KBDocument
	if err := repository.GetDB().Where("kb_id = ?", kbID).Find(&docs).Error; err != nil {
		return nil, err
	}
	result := make([]*domain.Document, 0, len(docs))
	for _, doc := range docs {
		result = append(result, ToDomainDocument(doc))
	}
	return result, nil
}

// === IngestJobRepository 适配器 ===

// IngestJobRepositoryAdapter 任务仓储适配器，包装现有 model.KBIngestJobDao。
type IngestJobRepositoryAdapter struct{}

// NewIngestJobRepositoryAdapter 创建任务仓储适配器。
func NewIngestJobRepositoryAdapter() *IngestJobRepositoryAdapter {
	return &IngestJobRepositoryAdapter{}
}

// GetByID 根据 ID 获取任务。
func (a *IngestJobRepositoryAdapter) GetByID(ctx context.Context, id uint64) (*domain.IngestJob, error) {
	job, err := model.KBIngestJobDao.GetByID(id)
	if err != nil {
		return nil, err
	}
	return ToDomainIngestJob(job), nil
}

// GetLatestByDocumentID 获取文档的最新任务。
func (a *IngestJobRepositoryAdapter) GetLatestByDocumentID(ctx context.Context, documentID uint64) (*domain.IngestJob, error) {
	job, err := model.KBIngestJobDao.GetLatestByDocumentID(documentID)
	if err != nil {
		return nil, err
	}
	return ToDomainIngestJob(job), nil
}

// ListByKbID 按知识库 ID 分页列出任务，可按状态过滤。
func (a *IngestJobRepositoryAdapter) ListByKbID(ctx context.Context, kbID uint64, status *domain.JobStatus, page, pageSize int) ([]*domain.IngestJob, int64, error) {
	var modelStatus *model.KBIngestJobStatus
	if status != nil {
		s := model.KBIngestJobStatus(*status)
		modelStatus = &s
	}
	items, total, err := model.KBIngestJobDao.ListByKbID(kbID, modelStatus, page, pageSize)
	if err != nil {
		return nil, 0, err
	}
	result := make([]*domain.IngestJob, 0, len(items))
	for _, item := range items {
		result = append(result, ToDomainIngestJob(item))
	}
	return result, total, nil
}

// ListByActor 按操作者作用域分页列出任务。
// 保留 tenant legacy fallback，与 handler.ListJobs 中的 actor scope 查询保持一致。
func (a *IngestJobRepositoryAdapter) ListByActor(ctx context.Context, scope domain.ActorScope, status *domain.JobStatus, page, pageSize int) ([]*domain.IngestJob, int64, error) {
	query := applyActorIsolationScope(
		repository.GetDB().Model(&model.KBIngestJob{}),
		scope.TenantID,
		scope.UserID,
		"tenant_id",
		"user_id",
	)
	if status != nil {
		query = query.Where("status = ?", *status)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var items []*model.KBIngestJob
	err := query.Offset((page - 1) * pageSize).
		Limit(pageSize).
		Order("created_at DESC").
		Find(&items).Error
	if err != nil {
		return nil, 0, err
	}
	result := make([]*domain.IngestJob, 0, len(items))
	for _, item := range items {
		result = append(result, ToDomainIngestJob(item))
	}
	return result, total, nil
}

// CreateInTx 在事务内创建任务。
func (a *IngestJobRepositoryAdapter) CreateInTx(ctx context.Context, job *domain.IngestJob) error {
	db := dbFromContext(ctx)
	return db.Create(FromDomainIngestJob(job)).Error
}

// MarkRetrying 标记任务为 retrying，仅 failed/dead 允许。
// 与 model.KBIngestJobDao.MarkRetrying 保持一致。
func (a *IngestJobRepositoryAdapter) MarkRetrying(ctx context.Context, id uint64, operatorID uint, reason string) (bool, error) {
	transitioned, err := model.KBIngestJobDao.MarkRetrying(id, operatorID, reason)
	if err != nil && !errors.Is(err, model.ErrInvalidKBIngestJobTransition) {
		return false, err
	}
	return transitioned, err
}

// MarkCanceled 标记任务为 canceled。
// 与 model.KBIngestJobDao.MarkCanceled 保持一致。
func (a *IngestJobRepositoryAdapter) MarkCanceled(ctx context.Context, id uint64, operatorID uint, reason string) (bool, error) {
	transitioned, err := model.KBIngestJobDao.MarkCanceled(id, operatorID, reason)
	if err != nil && !errors.Is(err, model.ErrInvalidKBIngestJobTransition) {
		return false, err
	}
	return transitioned, err
}

// UpdateStatusFrom 从指定状态更新任务状态。
// 与 model.KBIngestJobDao.UpdateStatusFrom 保持一致。
func (a *IngestJobRepositoryAdapter) UpdateStatusFrom(ctx context.Context, id uint64, status domain.JobStatus, errorMsg string, fromStatuses ...domain.JobStatus) (bool, error) {
	modelFromStatuses := make([]model.KBIngestJobStatus, 0, len(fromStatuses))
	for _, s := range fromStatuses {
		modelFromStatuses = append(modelFromStatuses, model.KBIngestJobStatus(s))
	}
	return model.KBIngestJobDao.UpdateStatusFrom(id, model.KBIngestJobStatus(status), errorMsg, modelFromStatuses...)
}

// UpdateFailureState 更新任务失败状态。
// 与 model.KBIngestJobDao.UpdateFailureState 保持一致。
func (a *IngestJobRepositoryAdapter) UpdateFailureState(ctx context.Context, id uint64, status domain.JobStatus, errorMsg, errorCode, errorDetail string, nextRetryAt *time.Time, incrementRetry bool) error {
	return model.KBIngestJobDao.UpdateFailureState(id, model.KBIngestJobStatus(status), errorMsg, errorCode, errorDetail, nextRetryAt, incrementRetry)
}

// ListJobIDsByKb 列出知识库下所有任务 ID。
// 与 handler.DeleteKnowledgeBase 中的 jobIDs 加载逻辑保持一致。
func (a *IngestJobRepositoryAdapter) ListJobIDsByKb(ctx context.Context, kbID uint64) ([]uint64, error) {
	var jobIDs []uint64
	err := repository.GetDB().Model(&model.KBIngestJob{}).Where("kb_id = ?", kbID).Pluck("id", &jobIDs).Error
	return jobIDs, err
}

// DeleteByKBID 按 KB 删除所有任务。
// 与 handler.DeleteKnowledgeBase 事务体内的 job 删除逻辑保持一致。
func (a *IngestJobRepositoryAdapter) DeleteByKBID(ctx context.Context, kbID uint64) error {
	db := dbFromContext(ctx)
	return db.Where("kb_id = ?", kbID).Delete(&model.KBIngestJob{}).Error
}

// DeleteOperationLogsByJobIDs 按 job ID 列表删除任务操作日志。
// 与 handler.DeleteKnowledgeBase 事务体内的 operation log 删除逻辑保持一致。
func (a *IngestJobRepositoryAdapter) DeleteOperationLogsByJobIDs(ctx context.Context, jobIDs []uint64) error {
	db := dbFromContext(ctx)
	if len(jobIDs) == 0 {
		return nil
	}
	return db.Where("job_id IN ?", jobIDs).Delete(&model.KBJobOperationLog{}).Error
}

// applyActorIsolationScope 应用操作者隔离作用域到查询。
// 与 handler.applyActorIsolationScope 保持完全一致：
//   - tenantID > 0：匹配 tenant_id = ? OR (tenant_id = 0 AND user_id = ?)。
//   - tenantID == 0 且 userID > 0：仅匹配 user_id = ?。
//   - 两者都为 0：返回 1 = 0（不匹配任何记录）。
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
