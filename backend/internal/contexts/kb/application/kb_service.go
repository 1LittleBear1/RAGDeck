package application

import (
	"context"
	"fmt"
	"interview-agents/internal/cache/semantic"
	"log"

	"interview-agents/internal/contexts/kb/domain"
)

// KBService 知识库应用服务，负责知识库的创建、列表、获取和删除编排。
// 不直接依赖 GORM、Hertz、Milvus、Redis，通过 domain 端口访问数据。
//
// 保留行为：
//   - Create：重名检查、创建 KB、lazy assign collection、授予创建者 admin 权限。
//   - List：按 actor scope 分页列出，对每个 KB 确保 collection assigned。
//   - Delete：检查 active jobs、事务删除 KB/docs/jobs/operation logs、清理源文件、drop collection、审计。
type KBService struct {
	kbRepo           domain.KnowledgeBaseRepository
	docRepo          domain.DocumentRepository
	jobRepo          domain.IngestJobRepository
	collectionBinder *CollectionBindingService
	permGrant        domain.TenantPermissionGrant
	auditRecorder    domain.AuditEventRecorder
	milvusPort       domain.MilvusPort
	fileRemover      domain.SourceFileRemover
	txManager        domain.TransactionManager
}

// NewKBService 创建知识库应用服务。
func NewKBService(
	kbRepo domain.KnowledgeBaseRepository,
	docRepo domain.DocumentRepository,
	jobRepo domain.IngestJobRepository,
	collectionBinder *CollectionBindingService,
	permGrant domain.TenantPermissionGrant,
	auditRecorder domain.AuditEventRecorder,
	milvusPort domain.MilvusPort,
	fileRemover domain.SourceFileRemover,
	txManager domain.TransactionManager,
) *KBService {
	return &KBService{
		kbRepo:           kbRepo,
		docRepo:          docRepo,
		jobRepo:          jobRepo,
		collectionBinder: collectionBinder,
		permGrant:        permGrant,
		auditRecorder:    auditRecorder,
		milvusPort:       milvusPort,
		fileRemover:      fileRemover,
		txManager:        txManager,
	}
}

// Create 创建知识库。
// 与 handler.CreateKnowledgeBase 保持一致：
//   - 在 actor scope 内检查重名（tenant legacy fallback）。
//   - 创建 KB（状态 active）。
//   - lazy assign collection。
//   - 若 tenantID > 0，自动授予创建者 admin 权限。
func (s *KBService) Create(ctx context.Context, cmd CreateKBCommand) (*domain.KnowledgeBase, error) {
	existing, err := s.kbRepo.GetByNameAndActor(ctx, cmd.Name, cmd.Scope)
	if err == nil && existing != nil {
		return nil, ErrKBNameAlreadyExists
	}

	kb := &domain.KnowledgeBase{
		TenantID:    cmd.Scope.TenantID,
		UserID:      cmd.Scope.UserID,
		Name:        cmd.Name,
		Description: cmd.Description,
		Status:      domain.KnowledgeBaseStatusActive,
	}
	if err := s.kbRepo.Create(ctx, kb); err != nil {
		return nil, err
	}
	if _, err := s.collectionBinder.Assign(ctx, kb); err != nil {
		return nil, err
	}

	// 自动授予创建者 admin 权限
	if cmd.Scope.TenantID > 0 {
		if err := s.permGrant.GrantAdmin(ctx, cmd.Scope.TenantID, kb.ID); err != nil {
			log.Printf("[KB Create] Warning: failed to grant admin permission: kb_id=%d tenant_id=%d err=%v", kb.ID, cmd.Scope.TenantID, err)
		}
	}

	return kb, nil
}

// List 按操作者作用域分页列出知识库。
// 与 handler.ListKnowledgeBases 保持一致：
//   - 按 actor scope（tenant legacy fallback）查询。
//   - 对每个 KB 确保 collection assigned。
func (s *KBService) List(ctx context.Context, scope domain.ActorScope, page, pageSize int) ([]*domain.KnowledgeBase, int64, error) {
	items, total, err := s.kbRepo.ListByActor(ctx, scope, page, pageSize)
	if err != nil {
		return nil, 0, err
	}
	for _, item := range items {
		if _, err := s.collectionBinder.Assign(ctx, item); err != nil {
			return nil, 0, err
		}
	}
	return items, total, nil
}

// GetForActor 获取知识库并检查操作者访问权限。
// 与 handler.mustKnowledgeBaseExistForActor 保持一致：
//   - 获取 KB，不存在返回 ErrKBNotFound。
//   - 检查 actor 访问权限（tenant legacy fallback），不可访问返回 ErrKBNotFound。
func (s *KBService) GetForActor(ctx context.Context, kbID uint64, scope domain.ActorScope) (*domain.KnowledgeBase, error) {
	kb, err := s.kbRepo.GetByID(ctx, kbID)
	if err != nil {
		return nil, ErrKBNotFound
	}
	if !domain.IsKnowledgeBaseAccessibleToActor(kb, scope) {
		return nil, ErrKBNotFound
	}
	return kb, nil
}

// Delete 删除知识库。
// 与 handler.DeleteKnowledgeBase 保持一致的副作用顺序：
//  1. 获取 KB 并检查 actor 访问权限。
//  2. 确保 collection assigned（用于后续 drop collection）。
//  3. 检查 active jobs，有活跃任务时拒绝删除。
//  4. 加载所有 docs（用于清理源文件）。
//  5. 加载所有 job IDs（用于清理 operation logs）。
//  6. 事务内：删除 operation logs、删除 jobs、软删 docs、删除 KB。
//  7. 清理源文件（非事务，失败仅记录日志）。
//  8. drop collection（若 RAG 启用，失败仅记录日志）。
//  9. 记录审计事件。
func (s *KBService) Delete(ctx context.Context, kbID uint64, scope domain.ActorScope, reason string) (DeleteKBResult, error) {
	kb, err := s.GetForActor(ctx, kbID, scope)
	if err != nil {
		return DeleteKBResult{}, err
	}

	collection, err := s.collectionBinder.Assign(ctx, kb)
	if err != nil {
		return DeleteKBResult{}, err
	}

	// 检查 active jobs
	activeJobs, err := s.kbRepo.CountActiveJobsByKB(ctx, kbID)
	if err != nil {
		return DeleteKBResult{}, err
	}
	if activeJobs > 0 {
		return DeleteKBResult{}, ErrKBHasActiveJobs
	}

	// 加载 docs 和 job IDs（用于事务外清理）
	docs, err := s.docRepo.ListByKbIDForDelete(ctx, kbID)
	if err != nil {
		return DeleteKBResult{}, err
	}
	jobIDs, err := s.jobRepo.ListJobIDsByKb(ctx, kbID)
	if err != nil {
		return DeleteKBResult{}, err
	}

	// 事务内删除
	if err := s.txManager.ExecuteInTx(ctx, func(ctx context.Context) error {
		return s.deleteKBInTx(ctx, kbID, jobIDs)
	}); err != nil {
		return DeleteKBResult{}, err
	}

	// 清理源文件（失败仅记录日志）
	s.removeSourceFiles(kbID, docs)

	// drop collection（若 RAG 启用）
	if s.milvusPort.IsEnabled() && collection != "" {
		if err := s.milvusPort.DropCollectionIfExists(ctx, collection); err != nil {
			log.Printf("[KB Delete] failed to drop collection: kb_id=%d collection=%s err=%v", kbID, collection, err)
		}
	}

	// 记录审计事件
	_ = s.auditRecorder.Record(ctx, &domain.AuditEvent{
		AuditTraceID: fmt.Sprintf("audit-kb-delete-%d", kbID),
		OperatorID:   scope.UserID,
		UserID:       scope.UserID,
		KBID:         kbID,
		Action:       "knowledge_base_delete",
		ResourceType: "knowledge_base",
		ResourceID:   fmt.Sprintf("%d", kbID),
		Result:       "deleted",
		Reason:       reason,
		AfterData:    fmt.Sprintf(`{"vector_collection":"%s"}`, collection),
	})

	if err := semantic.InvalidateKnowledgeBase(ctx, kb.TenantID, kb.ID); err != nil {
		return DeleteKBResult{}, fmt.Errorf("知识库已删除，缓存失效失败: %w", err)
	}
	return DeleteKBResult{
		KBID:             kbID,
		VectorCollection: collection,
	}, nil
}

// deleteKBInTx 在事务内执行删除操作。
// 与 handler.DeleteKnowledgeBase 事务体保持一致：
//   - 删除 job operation logs（按 job_id IN ?）。
//   - 删除 jobs（按 kb_id = ?）。
//   - 软删 docs（deleted=1, status=failed, error_msg="knowledge base deleted"）。
//   - 删除 KB。
func (s *KBService) deleteKBInTx(ctx context.Context, kbID uint64, jobIDs []uint64) error {
	// 委托给事务内的仓储操作；具体实现由 infrastructure 适配器处理。
	// 这里通过 txManager 提供的事务上下文执行。
	return s.executeKBDeletion(ctx, kbID, jobIDs)
}

// executeKBDeletion 执行 KB 删除的数据库操作。
// 由 infrastructure 层通过 TransactionManager 的事务上下文执行。
func (s *KBService) executeKBDeletion(ctx context.Context, kbID uint64, jobIDs []uint64) error {
	// 删除 operation logs
	if err := s.jobRepo.DeleteOperationLogsByJobIDs(ctx, jobIDs); err != nil {
		return err
	}
	// 删除 jobs
	if err := s.jobRepo.DeleteByKBID(ctx, kbID); err != nil {
		return err
	}
	// 软删 docs
	if err := s.docRepo.SoftDeleteByKBID(ctx, kbID); err != nil {
		return err
	}
	// 删除 KB
	if err := s.kbRepo.DeleteByID(ctx, kbID); err != nil {
		return err
	}
	return nil
}

// removeSourceFiles 清理源文件，失败仅记录日志（与现有行为一致）。
func (s *KBService) removeSourceFiles(kbID uint64, docs []*domain.Document) {
	for _, doc := range docs {
		if doc == nil || doc.StoragePath == "" {
			continue
		}
		if err := s.fileRemover.Remove(doc.StoragePath); err != nil {
			log.Printf("[KB Delete] failed to remove source file: kb_id=%d document_id=%d path=%s err=%v", kbID, doc.ID, doc.StoragePath, err)
		}
	}
}
