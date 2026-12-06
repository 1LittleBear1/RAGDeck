package application

import (
	"context"
	"errors"
	"log"

	"interview-agents/internal/cache/semantic"
	"interview-agents/internal/contexts/kb/domain"
)

// DocumentCommandService 文档命令应用服务，负责文档的上传、列表和删除编排。
// 不直接依赖 GORM、Hertz、Milvus、Redis，通过 domain 端口访问数据。
//
// 保留行为：
//   - Upload：文件去重（返回 reused=true）、事务创建 doc/job、publish、发布失败补偿（标记 failed）。
//   - List：按 KB 分页列出文档。
//   - Delete：软删文档、删除向量、审计。
type DocumentCommandService struct {
	docRepo          domain.DocumentRepository
	kbRepo           domain.KnowledgeBaseRepository
	collectionBinder *CollectionBindingService
	publisher        domain.IngestPublisher
	storage          domain.StoragePort
	auditRecorder    domain.AuditEventRecorder
	milvusPort       domain.MilvusPort
	txManager        domain.TransactionManager
	fileRemover      domain.SourceFileRemover
}

// NewDocumentCommandService 创建文档命令应用服务。
func NewDocumentCommandService(
	docRepo domain.DocumentRepository,
	_ domain.IngestJobRepository, // 兼容旧构造参数，任务与版本已在同一事务中创建。
	kbRepo domain.KnowledgeBaseRepository,
	collectionBinder *CollectionBindingService,
	publisher domain.IngestPublisher,
	storage domain.StoragePort,
	auditRecorder domain.AuditEventRecorder,
	milvusPort domain.MilvusPort,
	txManager domain.TransactionManager,
	fileRemover domain.SourceFileRemover,
) *DocumentCommandService {
	return &DocumentCommandService{
		docRepo:          docRepo,
		kbRepo:           kbRepo,
		collectionBinder: collectionBinder,
		publisher:        publisher,
		storage:          storage,
		auditRecorder:    auditRecorder,
		milvusPort:       milvusPort,
		txManager:        txManager,
		fileRemover:      fileRemover,
	}
}

// Upload 上传文档。
// 与 handler.UploadDocument 保持一致：
//  1. 获取 KB 并检查 actor 访问权限。
//  2. 确保 collection assigned。
//  3. 检查文件去重，已存在返回 reused=true。
//  4. 上传文件到存储。
//  5. 事务内创建 doc 和 job。
//  6. 发布入库消息，失败时标记 job/doc 为 failed（补偿）。
//  7. 记录审计事件。
func (s *DocumentCommandService) Upload(ctx context.Context, cmd UploadDocumentCommand) (UploadDocumentResult, error) {
	kb, err := s.kbRepo.GetByID(ctx, cmd.KBID)
	if err != nil {
		return UploadDocumentResult{}, ErrKBNotFound
	}
	if !domain.IsKnowledgeBaseAccessibleToActor(kb, cmd.Scope) {
		return UploadDocumentResult{}, ErrKBNotFound
	}
	collection, err := s.collectionBinder.Assign(ctx, kb)
	if err != nil {
		return UploadDocumentResult{}, err
	}

	// 文件去重检查
	if cmd.SourceType == "" {
		cmd.SourceType = domain.DocumentSourceTypeUpload
	}
	if cmd.SourceType == domain.DocumentSourceTypeUpload {
		existingDoc, err := s.docRepo.GetByFileHash(ctx, cmd.KBID, cmd.Hash)
		if err != nil {
			return UploadDocumentResult{}, err
		}
		if existingDoc != nil && (existingDoc.Status == domain.DocumentStatusPending || existingDoc.Status == domain.DocumentStatusProcessing || existingDoc.Status == domain.DocumentStatusCompleted) {
			r := UploadDocumentResult{DocumentID: existingDoc.ID, Status: string(existingDoc.Status), Reused: true, Version: existingDoc.ActiveVersion}
			if existingDoc.LastIngestJobID != nil {
				r.JobID = *existingDoc.LastIngestJobID
			}
			return r, nil
		}
	}
	// 上传文件到存储
	stored, err := s.storage.PutObject(ctx, buildObjectKey(cmd.KBID, cmd.FileName), cmd.Content, cmd.ContentType)
	if err != nil {
		return UploadDocumentResult{}, err
	}

	// 资源 tenantID 回退：kb.TenantID 为 0 时使用 scope.TenantID
	resourceTenantID := kb.TenantID
	if resourceTenantID == 0 {
		resourceTenantID = cmd.Scope.TenantID
	}

	doc := &domain.Document{
		SourceType:    cmd.SourceType,
		SourceURL:     cmd.SourceURL,
		SourceURLHash: cmd.SourceURLHash,
		TenantID:      resourceTenantID,
		KbID:          cmd.KBID,
		UserID:        cmd.Scope.UserID,
		FileName:      cmd.FileName,
		FileType:      cmd.FileType,
		FileSize:      int64(len(cmd.Content)),
		FileHash:      cmd.Hash,
		StoragePath:   stored.StoragePath,
		Status:        domain.DocumentStatusPending,
	}
	job := &domain.IngestJob{
		TenantID:   resourceTenantID,
		KbID:       cmd.KBID,
		DocumentID: 0,
		UserID:     cmd.Scope.UserID,
		Status:     domain.JobStatusPending,
	}

	var reservation domain.UploadReservation
	err = s.txManager.ExecuteInTx(ctx, func(ctx context.Context) error {
		var stageErr error
		reservation, stageErr = s.docRepo.StageUpload(ctx, cmd.DocumentID, doc, job)
		return stageErr
	})
	if err != nil || reservation.Reused {
		// 提交结果不确定时保留已分配任务的源文件，供恢复核对。
		if err == nil || reservation.JobID == 0 {
			if removeErr := s.fileRemover.Remove(stored.StoragePath); removeErr != nil {
				log.Printf("清理未使用的上传文件失败: %v", removeErr)
			}
		}
		if err != nil {
			return UploadDocumentResult{}, err
		}
		return UploadDocumentResult{
			DocumentID: reservation.DocumentID,
			JobID:      reservation.JobID,
			Version:    reservation.Version,
			Reused:     true,
			Status:     reservation.Status,
		}, nil
	}
	// 发布入库消息
	publishErr := s.publisher.Publish(ctx, domain.IngestPayload{
		SnapshotVersion: job.SnapshotVersion,
		UserID:          cmd.Scope.UserID,
		OperatorAdminID: cmd.Scope.UserID,
		KBID:            cmd.KBID,
		DocumentID:      doc.ID,
		JobID:           job.ID,
		FilePath:        stored.StoragePath,
		FileType:        cmd.FileType,
		Collection:      collection,
	})
	if publishErr != nil {
		log.Printf("[KB Upload] failed to publish ingest message: job_id=%d document_id=%d kb_id=%d user_id=%d err=%v",
			job.ID, doc.ID, cmd.KBID, cmd.Scope.UserID, publishErr)
		errMsg := "failed to enqueue ingest task: " + publishErr.Error()
		// 发布失败补偿：标记 job/doc 为 failed
		if e := s.docRepo.FailEnqueue(ctx, job, domain.JobStatusPending, errMsg); e != nil {
			return UploadDocumentResult{}, errors.Join(ErrPublishIngestFailed, e)
		}
		return UploadDocumentResult{}, ErrPublishIngestFailed
	}

	// 记录审计事件
	if err := s.auditRecorder.Record(ctx, &domain.AuditEvent{
		AuditTraceID: formatUploadAuditTraceID(job.ID, doc.ID),
		OperatorID:   cmd.Scope.UserID,
		UserID:       cmd.Scope.UserID,
		KBID:         cmd.KBID,
		DocumentID:   doc.ID,
		Action:       "document_upload",
		ResourceType: "document",
		ResourceID:   formatUint64(doc.ID),
		AfterData:    formatUploadAfterData(doc.FileName, job.ID),
		Result:       "accepted",
	}); err != nil {
		log.Printf("记录上传审计失败: %v", err)
	}

	return UploadDocumentResult{Version: job.SnapshotVersion, Updated: reservation.Updated,
		DocumentID: doc.ID,
		JobID:      job.ID,
		Status:     string(job.Status),
	}, nil
}

// List 列出知识库下的文档。
// 与 handler.ListDocuments 保持一致：
//   - 获取 KB 并检查 actor 访问权限。
//   - 分页列出文档。
func (s *DocumentCommandService) List(ctx context.Context, query ListDocumentsQuery) ([]*domain.Document, int64, error) {
	kb, err := s.kbRepo.GetByID(ctx, query.KBID)
	if err != nil {
		return nil, 0, ErrKBNotFound
	}
	if !domain.IsKnowledgeBaseAccessibleToActor(kb, query.Scope) {
		return nil, 0, ErrKBNotFound
	}
	return s.docRepo.ListByKbID(ctx, query.KBID, query.Page, query.PageSize)
}

// Delete 删除文档。
// 与 handler.DeleteDocument 保持一致：
//   - 获取文档并检查 actor 访问权限。
//   - 软删文档。
//   - 记录审计事件。
//   - 删除向量（若 RAG 启用）。
func (s *DocumentCommandService) Delete(ctx context.Context, documentID uint64, scope domain.ActorScope, reason string) error {
	doc, err := s.docRepo.GetByID(ctx, documentID)
	if err != nil {
		return ErrDocumentNotFound
	}
	kb, err := s.kbRepo.GetByID(ctx, doc.KbID)
	if err != nil || !domain.IsKnowledgeBaseAccessibleToActor(kb, scope) {
		return ErrDocumentNotFound
	}

	if err := s.docRepo.SoftDelete(ctx, documentID); err != nil {
		return err
	}

	_ = s.auditRecorder.Record(ctx, &domain.AuditEvent{
		AuditTraceID: "audit-delete-" + formatUint64(documentID),
		OperatorID:   scope.UserID,
		UserID:       scope.UserID,
		KBID:         doc.KbID,
		DocumentID:   documentID,
		Action:       "document_delete",
		ResourceType: "document",
		ResourceID:   formatUint64(documentID),
		Result:       "deleted",
		Reason:       reason,
	})

	if s.milvusPort.IsEnabled() {
		collection := s.collectionBinder.ResolveForRetrieve(ctx, doc.KbID)
		if err := s.milvusPort.DeleteDocumentVectors(ctx, collection, documentID); err != nil {
			log.Printf("[KB Delete] failed to delete vectors from Milvus: document_id=%d collection=%s err=%v", documentID, collection, err)
		}
	}

	return semantic.InvalidateKnowledgeBase(ctx, kb.TenantID, kb.ID)
}
