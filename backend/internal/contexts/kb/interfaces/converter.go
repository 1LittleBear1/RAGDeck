package interfaces

import (
	"interview-agents/internal/contexts/kb/domain"
)

// === domain -> DTO 转换函数 ===
// 这些函数将 domain 层的纯领域类型转换为 interfaces 层的 DTO。
// handler 通过这些函数将 application 服务返回的 domain 类型转换为响应 DTO。
// DTO 的 JSON tag 与 model 包对应类型的 JSON 结构保持一致，确保 HTTP API 响应不变。

// ToKnowledgeBaseDTO 将 domain.KnowledgeBase 转换为 KnowledgeBaseDTO。
func ToKnowledgeBaseDTO(kb *domain.KnowledgeBase) *KnowledgeBaseDTO {
	if kb == nil {
		return nil
	}
	return &KnowledgeBaseDTO{
		ID:               kb.ID,
		TenantID:         kb.TenantID,
		UserID:           kb.UserID,
		Name:             kb.Name,
		Description:      kb.Description,
		VectorCollection: kb.VectorCollection,
		Status:           string(kb.Status),
		CreatedAt:        kb.CreatedAt,
		UpdatedAt:        kb.UpdatedAt,
	}
}

// ToKnowledgeBaseDTOList 将 domain.KnowledgeBase 列表转换为 DTO 列表。
func ToKnowledgeBaseDTOList(items []*domain.KnowledgeBase) []*KnowledgeBaseDTO {
	result := make([]*KnowledgeBaseDTO, 0, len(items))
	for _, item := range items {
		result = append(result, ToKnowledgeBaseDTO(item))
	}
	return result
}

// ToDocumentDTO 将 domain.Document 转换为 DocumentDTO。
func ToDocumentDTO(doc *domain.Document) *DocumentDTO {
	if doc == nil {
		return nil
	}
	return &DocumentDTO{
		SourceType:       doc.SourceType,
		SourceURL:        doc.SourceURL,
		ID:               doc.ID,
		TenantID:         doc.TenantID,
		KbID:             doc.KbID,
		UserID:           doc.UserID,
		FileName:         doc.FileName,
		FileType:         doc.FileType,
		FileSize:         doc.FileSize,
		FileHash:         doc.FileHash,
		StoragePath:      doc.StoragePath,
		Status:           string(doc.Status),
		ChunkCount:       doc.ChunkCount,
		ErrorMsg:         doc.ErrorMsg,
		Deleted:          doc.Deleted,
		CreatedAt:        doc.CreatedAt,
		UpdatedAt:        doc.UpdatedAt,
		LastIngestJobID:  doc.LastIngestJobID,
		IngestDurationMs: doc.IngestDurationMs,
	}
}

// ToDocumentDTOList 将 domain.Document 列表转换为 DTO 列表。
func ToDocumentDTOList(items []*domain.Document) []*DocumentDTO {
	result := make([]*DocumentDTO, 0, len(items))
	for _, item := range items {
		result = append(result, ToDocumentDTO(item))
	}
	return result
}

// ToIngestJobDTO 将 domain.IngestJob 转换为 IngestJobDTO。
func ToIngestJobDTO(job *domain.IngestJob) *IngestJobDTO {
	if job == nil {
		return nil
	}
	return &IngestJobDTO{
		ID:              job.ID,
		TenantID:        job.TenantID,
		KbID:            job.KbID,
		DocumentID:      job.DocumentID,
		UserID:          job.UserID,
		Status:          string(job.Status),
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

// ToIngestJobDTOList 将 domain.IngestJob 列表转换为 DTO 列表。
func ToIngestJobDTOList(items []*domain.IngestJob) []*IngestJobDTO {
	result := make([]*IngestJobDTO, 0, len(items))
	for _, item := range items {
		result = append(result, ToIngestJobDTO(item))
	}
	return result
}
