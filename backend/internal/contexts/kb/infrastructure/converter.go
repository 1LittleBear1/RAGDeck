package infrastructure

import (
	"interview-agents/internal/contexts/kb/domain"
	"interview-agents/internal/model"
)

// === model -> domain 转换函数 ===
// 这些函数将 model 包的 GORM 模型转换为 domain 层的纯领域类型。
// infrastructure 适配器在读取数据后调用这些函数返回给 application 层。

// ToDomainKnowledgeBase 将 model.KBKnowledgeBase 转换为 domain.KnowledgeBase。
func ToDomainKnowledgeBase(kb *model.KBKnowledgeBase) *domain.KnowledgeBase {
	if kb == nil {
		return nil
	}
	return &domain.KnowledgeBase{
		ID:               kb.ID,
		TenantID:         kb.TenantID,
		UserID:           kb.UserID,
		Name:             kb.Name,
		Description:      kb.Description,
		VectorCollection: kb.VectorCollection,
		Status:           domain.KnowledgeBaseStatus(kb.Status),
		CreatedAt:        kb.CreatedAt,
		UpdatedAt:        kb.UpdatedAt,
	}
}

// ToDomainDocument 将 model.KBDocument 转换为 domain.Document。
func ToDomainDocument(doc *model.KBDocument) *domain.Document {
	if doc == nil {
		return nil
	}
	return &domain.Document{
		SourceType:    doc.SourceType,
		SourceURL:     doc.SourceURL,
		SourceURLHash: doc.SourceURLHash,
		ActiveVersion: doc.ActiveVersion, LatestVersion: doc.LatestVersion,
		ID:               doc.ID,
		TenantID:         doc.TenantID,
		KbID:             doc.KbID,
		UserID:           doc.UserID,
		FileName:         doc.FileName,
		FileType:         doc.FileType,
		FileSize:         doc.FileSize,
		FileHash:         doc.FileHash,
		StoragePath:      doc.StoragePath,
		Status:           domain.DocumentStatus(doc.Status),
		ChunkCount:       doc.ChunkCount,
		ErrorMsg:         doc.ErrorMsg,
		Deleted:          doc.Deleted,
		CreatedAt:        doc.CreatedAt,
		UpdatedAt:        doc.UpdatedAt,
		LastIngestJobID:  doc.LastIngestJobID,
		IngestDurationMs: doc.IngestDurationMs,
	}
}

// ToDomainIngestJob 将 model.KBIngestJob 转换为 domain.IngestJob。
func ToDomainIngestJob(job *model.KBIngestJob) *domain.IngestJob {
	if job == nil {
		return nil
	}
	return &domain.IngestJob{
		SnapshotVersion: job.SnapshotVersion,
		ID:              job.ID,
		TenantID:        job.TenantID,
		KbID:            job.KbID,
		DocumentID:      job.DocumentID,
		UserID:          job.UserID,
		Status:          domain.JobStatus(job.Status),
		RetryCount:      job.RetryCount,
		ErrorMsg:        job.ErrorMsg,
		NextRetryAt:     job.NextRetryAt,
		LastErrorCode:   job.LastErrorCode,
		LastErrorDetail: job.LastErrorDetail,
		OperatorID:      job.OperatorID,
		Operation:       job.Operation,
		OperationReason: job.OperationReason,
		OperatedAt:      job.OperatedAt,
		StartedAt:       job.StartedAt,
		FinishedAt:      job.FinishedAt,
		CleaningReport:  job.CleaningReport,
		QualityGrade:    job.QualityGrade,
		CreatedAt:       job.CreatedAt,
		UpdatedAt:       job.UpdatedAt,
	}
}

// === domain -> model 转换函数 ===
// 这些函数将 domain 层的纯领域类型转换为 model 包的 GORM 模型。
// infrastructure 适配器在写入数据前调用这些函数。

// FromDomainKnowledgeBase 将 domain.KnowledgeBase 转换为 model.KBKnowledgeBase。
func FromDomainKnowledgeBase(kb *domain.KnowledgeBase) *model.KBKnowledgeBase {
	if kb == nil {
		return nil
	}
	return &model.KBKnowledgeBase{
		ID:               kb.ID,
		TenantID:         kb.TenantID,
		UserID:           kb.UserID,
		Name:             kb.Name,
		Description:      kb.Description,
		VectorCollection: kb.VectorCollection,
		Status:           model.KBKnowledgeBaseStatus(kb.Status),
	}
}

// FromDomainDocument 将 domain.Document 转换为 model.KBDocument。
func FromDomainDocument(doc *domain.Document) *model.KBDocument {
	if doc == nil {
		return nil
	}
	return &model.KBDocument{
		SourceType:    doc.SourceType,
		SourceURL:     doc.SourceURL,
		SourceURLHash: doc.SourceURLHash,
		ActiveVersion: doc.ActiveVersion, LatestVersion: doc.LatestVersion,
		ID:          doc.ID,
		TenantID:    doc.TenantID,
		KbID:        doc.KbID,
		UserID:      doc.UserID,
		FileName:    doc.FileName,
		FileType:    doc.FileType,
		FileSize:    doc.FileSize,
		FileHash:    doc.FileHash,
		StoragePath: doc.StoragePath,
		Status:      model.KBDocumentStatus(doc.Status),
		ChunkCount:  doc.ChunkCount,
		ErrorMsg:    doc.ErrorMsg,
		Deleted:     doc.Deleted,
	}
}

// FromDomainIngestJob 将 domain.IngestJob 转换为 model.KBIngestJob。
func FromDomainIngestJob(job *domain.IngestJob) *model.KBIngestJob {
	if job == nil {
		return nil
	}
	return &model.KBIngestJob{
		SnapshotVersion: job.SnapshotVersion,
		ID:              job.ID,
		TenantID:        job.TenantID,
		KbID:            job.KbID,
		DocumentID:      job.DocumentID,
		UserID:          job.UserID,
		Status:          model.KBIngestJobStatus(job.Status),
		RetryCount:      job.RetryCount,
		ErrorMsg:        job.ErrorMsg,
		NextRetryAt:     job.NextRetryAt,
		LastErrorCode:   job.LastErrorCode,
		LastErrorDetail: job.LastErrorDetail,
		OperatorID:      job.OperatorID,
		Operation:       job.Operation,
		OperationReason: job.OperationReason,
		OperatedAt:      job.OperatedAt,
		StartedAt:       job.StartedAt,
		FinishedAt:      job.FinishedAt,
		CleaningReport:  job.CleaningReport,
		QualityGrade:    job.QualityGrade,
	}
}

// FromDomainAuditEvent 将 domain.AuditEvent 转换为 model.KBAuditEvent。
func FromDomainAuditEvent(event *domain.AuditEvent) *model.KBAuditEvent {
	if event == nil {
		return nil
	}
	return &model.KBAuditEvent{
		ID:           event.ID,
		AuditTraceID: event.AuditTraceID,
		RequestID:    event.RequestID,
		TenantID:     event.TenantID,
		OperatorID:   event.OperatorID,
		UserID:       event.UserID,
		KBID:         event.KBID,
		DocumentID:   event.DocumentID,
		Action:       event.Action,
		ResourceType: event.ResourceType,
		ResourceID:   event.ResourceID,
		BeforeData:   event.BeforeData,
		AfterData:    event.AfterData,
		Result:       event.Result,
		Reason:       event.Reason,
		ActorName:    event.ActorName,
		IP:           event.IP,
		UserAgent:    event.UserAgent,
	}
}

// FromDomainJobOperationLog 将 domain.JobOperationLog 转换为 model.KBJobOperationLog。
func FromDomainJobOperationLog(log *domain.JobOperationLog) *model.KBJobOperationLog {
	if log == nil {
		return nil
	}
	return &model.KBJobOperationLog{
		ID:              log.ID,
		TenantID:        log.TenantID,
		JobID:           log.JobID,
		OperatorID:      log.OperatorID,
		Operation:       log.Operation,
		OperationReason: log.OperationReason,
		FromStatus:      log.FromStatus,
		ToStatus:        log.ToStatus,
	}
}
