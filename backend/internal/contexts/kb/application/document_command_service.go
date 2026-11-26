package application

import (
	"context"
	"interview-agents/internal/cache/semantic"
	"log"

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
	jobRepo          domain.IngestJobRepository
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
	jobRepo domain.IngestJobRepository,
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
		jobRepo:          jobRepo,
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
	existingDoc, err := s.docRepo.GetByFileHash(ctx, cmd.KBID, cmd.Hash)
	if err == nil && existingDoc != nil {
		jobID := uint64(0)
		if job, jobErr := s.jobRepo.GetLatestByDocumentID(ctx, existingDoc.ID); jobErr == nil && job != nil {
			jobID = job.ID
		}
		return UploadDocumentResult{
			DocumentID: existingDoc.ID,
			JobID:      jobID,
			Status:     string(existingDoc.Status),
			Reused:     true,
		}, nil
	}

	// 上传文件到存储
	stored, err := s.storage.PutObject(ctx, buildObjectKey(cmd.KBID, cmd.FileName), cmd.Content, "")
	if err != nil {
		return UploadDocumentResult{}, err
	}

	// 资源 tenantID 回退：kb.TenantID 为 0 时使用 scope.TenantID
	resourceTenantID := kb.TenantID
	if resourceTenantID == 0 {
		resourceTenantID = cmd.Scope.TenantID
	}

	doc := &domain.Document{
		TenantID:    resourceTenantID,
		KbID:        cmd.KBID,
		UserID:      cmd.Scope.UserID,
		FileName:    cmd.FileName,
		FileType:    cmd.FileType,
		FileSize:    int64(len(cmd.Content)),
		FileHash:    cmd.Hash,
		StoragePath: stored.StoragePath,
		Status:      domain.DocumentStatusPending,
	}
	job := &domain.IngestJob{
		TenantID:   resourceTenantID,
		KbID:       cmd.KBID,
		DocumentID: 0,
		UserID:     cmd.Scope.UserID,
		Status:     domain.JobStatusPending,
	}

	// 事务内创建 doc 和 job
	if err := s.txManager.ExecuteInTx(ctx, func(ctx context.Context) error {
		if err := s.docRepo.CreateInTx(ctx, doc); err != nil {
			return err
		}
		job.DocumentID = doc.ID
		if err := s.jobRepo.CreateInTx(ctx, job); err != nil {
			return err
		}
		return nil
	}); err != nil {
		// 事务失败时清理已上传文件
		_ = s.fileRemover.Remove(stored.StoragePath)
		return UploadDocumentResult{}, err
	}

	// 发布入库消息
	publishErr := s.publisher.Publish(ctx, domain.IngestPayload{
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
		_ = s.jobRepo.UpdateFailureState(
			ctx,
			job.ID,
			domain.JobStatusFailed,
			errMsg,
			"enqueue_error",
			errMsg,
			nil,
			false,
		)
		_ = s.docRepo.UpdateStatus(ctx, doc.ID, domain.DocumentStatusFailed, errMsg)
		return UploadDocumentResult{}, ErrPublishIngestFailed
	}

	// 记录审计事件
	_ = s.auditRecorder.Record(ctx, &domain.AuditEvent{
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
	})

	return UploadDocumentResult{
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
