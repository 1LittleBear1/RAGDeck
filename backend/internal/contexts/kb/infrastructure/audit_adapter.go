package infrastructure

import (
	"context"

	"interview-agents/internal/contexts/kb/domain"
	"interview-agents/internal/model"
	"interview-agents/internal/repository"
)

// AuditEventRecorderAdapter 审计事件记录适配器，实现 domain.AuditEventRecorder 接口。
// 封装现有 handler.persistAuditEvent。
type AuditEventRecorderAdapter struct{}

// NewAuditEventRecorderAdapter 创建审计事件记录适配器。
func NewAuditEventRecorderAdapter() *AuditEventRecorderAdapter {
	return &AuditEventRecorderAdapter{}
}

// Record 记录审计事件。
// 与 handler.persistAuditEvent 保持一致：通过 model.KBAuditEventDao.Create 持久化。
func (a *AuditEventRecorderAdapter) Record(ctx context.Context, event *domain.AuditEvent) error {
	return model.KBAuditEventDao.Create(FromDomainAuditEvent(event))
}

// JobOperationLoggerAdapter 任务操作日志适配器，实现 domain.JobOperationLogger 接口。
// 封装现有 model.KBJobOperationLogDao.Create。
type JobOperationLoggerAdapter struct{}

// NewJobOperationLoggerAdapter 创建任务操作日志适配器。
func NewJobOperationLoggerAdapter() *JobOperationLoggerAdapter {
	return &JobOperationLoggerAdapter{}
}

// Log 记录任务操作日志。
// 与 handler.RetryJob 和 CancelJob 中的 KBJobOperationLogDao.Create 调用保持一致。
func (a *JobOperationLoggerAdapter) Log(ctx context.Context, log *domain.JobOperationLog) error {
	return model.KBJobOperationLogDao.Create(FromDomainJobOperationLog(log))
}

// TenantPermissionGrantAdapter 租户权限授予适配器，实现 domain.TenantPermissionGrant 接口。
// 封装现有 handler.CreateKnowledgeBase 中的权限授予逻辑。
type TenantPermissionGrantAdapter struct{}

// NewTenantPermissionGrantAdapter 创建租户权限授予适配器。
func NewTenantPermissionGrantAdapter() *TenantPermissionGrantAdapter {
	return &TenantPermissionGrantAdapter{}
}

// GrantAdmin 为租户授予知识库 admin 权限。
// 与 handler.CreateKnowledgeBase 中的 permRepo.Create 调用保持一致。
func (a *TenantPermissionGrantAdapter) GrantAdmin(ctx context.Context, tenantID, kbID uint64) error {
	permRepo := repository.NewRAGTenantKBPermissionRepository(repository.GetDB())
	perm := &model.RAGTenantKBPermission{
		TenantID:   tenantID,
		KBID:       kbID,
		Permission: model.RAGTenantKBPermissionAdmin,
	}
	return permRepo.Create(perm)
}
