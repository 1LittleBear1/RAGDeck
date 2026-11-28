package application

import (
	"context"
	"errors"
	"log"

	"interview-agents/internal/contexts/kb/domain"
)

// JobService 任务应用服务，负责任务的列表、获取、重试和取消编排。
// 不直接依赖 GORM、Hertz、Milvus、Redis，通过 domain 端口访问数据。
//
// 保留行为：
//   - List：按 KB 或 actor scope 分页列出，支持状态过滤。
//   - Get：获取任务并检查 actor 访问权限。
//   - Retry：仅 failed/dead 允许，MarkRetrying + 发布消息 + 失败补偿 + 操作日志。
//   - Cancel：completed/canceled 不允许，MarkCanceled + 更新 doc 状态 + 操作日志。
type JobService struct {
	jobRepo          domain.IngestJobRepository
	docRepo          domain.DocumentRepository
	kbRepo           domain.KnowledgeBaseRepository
	collectionBinder *CollectionBindingService
	publisher        domain.IngestPublisher
	opLogger         domain.JobOperationLogger
}

// NewJobService 创建任务应用服务。
func NewJobService(
	jobRepo domain.IngestJobRepository,
	docRepo domain.DocumentRepository,
	kbRepo domain.KnowledgeBaseRepository,
	collectionBinder *CollectionBindingService,
	publisher domain.IngestPublisher,
	opLogger domain.JobOperationLogger,
) *JobService {
	return &JobService{
		jobRepo:          jobRepo,
		docRepo:          docRepo,
		kbRepo:           kbRepo,
		collectionBinder: collectionBinder,
		publisher:        publisher,
		opLogger:         opLogger,
	}
}

// List 列出任务。
// 与 handler.ListJobs 保持一致：
//   - 若指定 kbID：获取 KB 并检查 actor 访问权限，按 KB 列出。
//   - 若未指定 kbID：按 actor scope（tenant legacy fallback）列出。
func (s *JobService) List(ctx context.Context, query ListJobsQuery) ([]*domain.IngestJob, int64, error) {
	if query.KBID != nil {
		kb, err := s.kbRepo.GetByID(ctx, *query.KBID)
		if err != nil || !domain.IsKnowledgeBaseAccessibleToActor(kb, query.Scope) {
			return nil, 0, ErrKBNotFound
		}
		return s.jobRepo.ListByKbID(ctx, *query.KBID, query.Status, query.Page, query.PageSize)
	}
	return s.jobRepo.ListByActor(ctx, query.Scope, query.Status, query.Page, query.PageSize)
}

// GetForActor 获取任务并检查 actor 访问权限。
// 与 handler.mustJobExistForActor 保持一致。
func (s *JobService) GetForActor(ctx context.Context, jobID uint64, scope domain.ActorScope) (*domain.IngestJob, error) {
	job, err := s.jobRepo.GetByID(ctx, jobID)
	if err != nil {
		return nil, ErrJobNotFound
	}
	kb, err := s.kbRepo.GetByID(ctx, job.KbID)
	if err != nil || !domain.IsKnowledgeBaseAccessibleToActor(kb, scope) {
		return nil, ErrJobNotFound
	}
	return job, nil
}

// Retry 重试任务。
// 与 handler.RetryJob 保持一致：
//  1. 获取 job 并检查 actor 访问权限。
//  2. 检查状态（仅 failed/dead 允许）。
//  3. 获取 doc（用于 storage path）。
//  4. MarkRetrying（条件转移）。
//  5. 发布消息，失败时回退到 failed（补偿）。
//  6. 发布成功：更新 doc 状态为 pending + 记录操作日志。
//  7. 返回更新后的 job。
func (s *JobService) Retry(ctx context.Context, jobID uint64, scope domain.ActorScope, reason string) (RetryJobResult, error) {
	job, err := s.GetForActor(ctx, jobID, scope)
	if err != nil {
		return RetryJobResult{}, err
	}
	if !domain.RetryAllowedFrom(job.Status) {
		return RetryJobResult{}, ErrJobRetryNotAllowed
	}

	doc, err := s.docRepo.GetByID(ctx, job.DocumentID)
	if err != nil {
		return RetryJobResult{}, ErrDocumentNotFound
	}

	transitioned, err := s.jobRepo.MarkRetrying(ctx, jobID, scope.UserID, reason)
	if err != nil {
		return RetryJobResult{}, ErrJobTransitionInvalid
	}
	if !transitioned {
		return RetryJobResult{}, ErrJobTransitionInvalid
	}

	if err := s.docRepo.SetUploadState(ctx, doc.ID, job.SnapshotVersion, domain.DocumentStatusPending, ""); err != nil {
		if e := s.docRepo.FailEnqueue(ctx, job, domain.JobStatusRetrying, err.Error()); e != nil {
			return RetryJobResult{}, errors.Join(err, e)
		}
		return RetryJobResult{}, err
	}
	// 发布重试消息
	collection := s.collectionBinder.ResolveForRetrieve(ctx, job.KbID)
	publishErr := s.publisher.Publish(ctx, domain.IngestPayload{
		SnapshotVersion: job.SnapshotVersion,
		UserID:          scope.UserID,
		OperatorAdminID: scope.UserID,
		KBID:            job.KbID,
		DocumentID:      job.DocumentID,
		JobID:           job.ID,
		FilePath:        doc.StoragePath,
		FileType:        doc.FileType,
		Collection:      collection,
	})
	if publishErr != nil {
		errMsg := "failed to enqueue retry task: " + publishErr.Error()
		// 发布失败补偿：回退到 failed
		if err := s.docRepo.FailEnqueue(ctx, job, domain.JobStatusRetrying, errMsg); err != nil {
			return RetryJobResult{}, err
		}
		return RetryJobResult{}, ErrPublishIngestFailed
	}

	// 发布成功后记录操作日志。
	if err := s.opLogger.Log(ctx, &domain.JobOperationLog{
		JobID:           job.ID,
		OperatorID:      scope.UserID,
		Operation:       "retry",
		OperationReason: reason,
		FromStatus:      string(job.Status),
		ToStatus:        string(domain.JobStatusRetrying),
	}); err != nil {
		log.Printf("记录任务操作日志失败 job_id=%d err=%v", jobID, err)
	}

	// 返回更新后的 job
	updatedJob, getErr := s.jobRepo.GetByID(ctx, jobID)
	if getErr != nil {
		return RetryJobResult{
			JobID:  jobID,
			Status: string(domain.JobStatusRetrying),
		}, nil
	}
	return RetryJobResult{
		JobID:  jobID,
		Status: string(domain.JobStatusRetrying),
		Job:    updatedJob,
	}, nil
}

// Cancel 取消任务。
// 与 handler.CancelJob 保持一致：
//  1. 获取 job 并检查 actor 访问权限。
//  2. 检查状态（completed/canceled 不允许）。
//  3. MarkCanceled（条件转移）。
//  4. 更新 doc 状态为 failed。
//  5. 记录操作日志。
//  6. 返回更新后的 job。
func (s *JobService) Cancel(ctx context.Context, jobID uint64, scope domain.ActorScope, reason string) (CancelJobResult, error) {
	job, err := s.GetForActor(ctx, jobID, scope)
	if err != nil {
		return CancelJobResult{}, err
	}
	if !domain.CancelAllowedFrom(job.Status) {
		return CancelJobResult{}, ErrJobCancelNotAllowed
	}

	transitioned, err := s.jobRepo.MarkCanceled(ctx, jobID, scope.UserID, reason)
	if err != nil {
		return CancelJobResult{}, ErrJobTransitionInvalid
	}
	if !transitioned {
		return CancelJobResult{}, ErrJobTransitionInvalid
	}

	// 更新 doc 状态为 failed
	if err := s.docRepo.SetUploadState(ctx, job.DocumentID, job.SnapshotVersion, domain.DocumentStatusFailed, firstNonEmpty(reason, "canceled by operator")); err != nil {
		return CancelJobResult{}, err
	}

	// 记录操作日志
	if err := s.opLogger.Log(ctx, &domain.JobOperationLog{
		JobID:           job.ID,
		OperatorID:      scope.UserID,
		Operation:       "cancel",
		OperationReason: reason,
		FromStatus:      string(job.Status),
		ToStatus:        string(domain.JobStatusCanceled),
	}); err != nil {
		log.Printf("记录任务操作日志失败 job_id=%d err=%v", jobID, err)
	}

	// 返回更新后的 job
	updatedJob, getErr := s.jobRepo.GetByID(ctx, jobID)
	if getErr != nil {
		return CancelJobResult{
			JobID:  jobID,
			Status: string(domain.JobStatusCanceled),
		}, nil
	}
	return CancelJobResult{
		JobID:  jobID,
		Status: string(domain.JobStatusCanceled),
		Job:    updatedJob,
	}, nil
}

// firstNonEmpty 返回第一个非空字符串，与 model.firstNonEmpty 保持一致。
func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
