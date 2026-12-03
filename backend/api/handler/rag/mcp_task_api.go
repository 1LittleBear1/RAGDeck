package rag

import (
	"context"
	"encoding/json"
	"strconv"
	"unicode/utf8"

	kb "interview-agents/internal/contexts/kb/application"
	"interview-agents/internal/contexts/kb/domain"
	"interview-agents/internal/service"

	"github.com/cloudwego/hertz/pkg/app"
)

type publicJobManager interface {
	GetForActor(context.Context, uint64, domain.ActorScope) (*domain.IngestJob, error)
	Cancel(context.Context, uint64, domain.ActorScope, string) (kb.CancelJobResult, error)
}

// InitMCPPublicTaskHandler 注入任务服务，与已有接口共用当前请求的身份与配额。
func InitMCPPublicTaskHandler(jobs publicJobManager) { publicAPI.jobs = jobs }

func authorizedJob(ctx context.Context, c *app.RequestContext, id uint64, identity *service.APIKeyIdentity) *domain.IngestJob {
	job, err := publicAPI.jobs.GetForActor(ctx, id, publicScope(identity))
	if err != nil {
		writePublicError(ctx, c, err)
		return nil
	}
	if job == nil {
		writePublicError(ctx, c, kb.ErrJobNotFound)
		return nil
	}
	if !allowPublicKB(ctx, c, identity, job.KbID) {
		return nil
	}
	return job
}

func writeTaskSnapshot(ctx context.Context, c *app.RequestContext, job *domain.IngestJob) {
	status, poll := domain.MapJobStatusToPublicTask(job.Status)
	publicSuccess(ctx, c, map[string]any{
		"job_id": job.ID, "task_id": strconv.FormatUint(job.ID, 10), "kb_id": job.KbID,
		"document_id": job.DocumentID, "snapshot_version": job.SnapshotVersion,
		"status": status, "raw_status": job.Status, "poll_interval_ms": poll, "retry_count": job.RetryCount,
		"error_code": domain.PublicTaskErrorCode(job.LastErrorCode), "error_message": domain.SanitizePublicTaskError(job.LastErrorCode, job.ErrorMsg),
		"created_at": job.CreatedAt, "started_at": job.StartedAt, "finished_at": job.FinishedAt, "updated_at": job.UpdatedAt,
	})
}

// GetIngestJob 在租户和知识库授权范围内返回任务快照。
func GetIngestJob(ctx context.Context, c *app.RequestContext) {
	i := authorizePublic(ctx, c, service.APIKeyPermissionRetrieve, publicAPI.jobs != nil)
	if i == nil {
		return
	}
	id, ok := pathID(ctx, c, "job_id")
	if !ok {
		return
	}
	if job := authorizedJob(ctx, c, id, i); job != nil {
		writeTaskSnapshot(ctx, c, job)
	}
}

// CancelIngestJob 在校验写权限和任务归属后取消任务，返回最新快照。
func CancelIngestJob(ctx context.Context, c *app.RequestContext) {
	i := authorizePublic(ctx, c, service.APIKeyPermissionIngest, publicAPI.jobs != nil)
	if i == nil {
		return
	}
	id, ok := pathID(ctx, c, "job_id")
	if !ok {
		return
	}
	body := &struct {
		Reason string `json:"reason"`
	}{}
	if raw := c.Request.Body(); len(raw) > 0 {
		if err := json.Unmarshal(raw, &body); err != nil || body == nil || utf8.RuneCountInString(body.Reason) > 200 {
			writeRAGError(ctx, c, 400, errCodeInvalidRequest, "Expected a JSON object with an optional reason of at most 200 characters")
			return
		}
	}
	if authorizedJob(ctx, c, id, i) == nil {
		return
	}
	result, err := publicAPI.jobs.Cancel(ctx, id, publicScope(i), body.Reason)
	if err != nil {
		writePublicError(ctx, c, err)
		return
	}
	job := result.Job
	if job == nil {
		// 取消已生效但服务未能回读快照时，重新做带授权的读取。
		job = authorizedJob(ctx, c, id, i)
		if job == nil {
			return
		}
	}
	writeTaskSnapshot(ctx, c, job)
}
