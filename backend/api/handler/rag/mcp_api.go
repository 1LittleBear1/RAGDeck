package rag

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/cloudwego/hertz/pkg/app"
	"interview-agents/api/response"
	"interview-agents/internal/auth"
	kb "interview-agents/internal/contexts/kb/application"
	"interview-agents/internal/contexts/kb/domain"
	apperrors "interview-agents/internal/errors"
	"interview-agents/internal/service"
)

type publicCatalog interface {
	ListAuthorized(context.Context, uint64, []uint64, string) ([]kb.AuthorizedKB, error)
}
type publicReader interface {
	GetOutline(context.Context, kb.QueryDocumentOutlineCommand) (kb.DocumentOutlineResult, error)
	ReadChunkWindow(context.Context, kb.ReadChunkWindowCommand) (kb.ChunkWindowResult, error)
}
type publicImporter interface {
	ImportURL(context.Context, kb.ImportURLCommand) (kb.ImportURLResult, error)
}
type publicUploader interface {
	Upload(context.Context, kb.UploadDocumentCommand) (kb.UploadDocumentResult, error)
}

type publicAPIServices struct {
	auth     diagnosisAuthenticator
	catalog  publicCatalog
	reader   publicReader
	importer publicImporter
	jobs     publicJobManager
	uploader publicUploader
}

var publicAPI publicAPIServices

// InitMCPPublicAPIHandler 在启动时注入四个接口共用的认证和应用服务。
func InitMCPPublicAPIHandler(authenticator diagnosisAuthenticator, catalog publicCatalog, reader publicReader, importer publicImporter, uploader publicUploader) {
	publicAPI = publicAPIServices{auth: authenticator, catalog: catalog, reader: reader, importer: importer, uploader: uploader}
}

func authorizePublic(ctx context.Context, c *app.RequestContext, permission string, ready bool) *service.APIKeyIdentity {
	if publicAPI.auth == nil {
		writeRAGError(ctx, c, 503, errCodeServiceUnavailable, "Service is unavailable")
		return nil
	}
	identity, ok := authenticatePublicRequest(ctx, c, publicAPI.auth)
	if !ok {
		return nil
	}
	if identity == nil || identity.TenantID == 0 || identity.UserID == 0 {
		writeRAGError(ctx, c, 403, auth.ErrCodePermissionDenied, "Missing tenant or user scope")
		return nil
	}
	if !identity.HasPermission(permission) {
		writeRAGError(ctx, c, 403, auth.ErrCodePermissionDenied, "API key does not allow "+permission)
		return nil
	}
	if !ready {
		writeRAGError(ctx, c, 503, errCodeServiceUnavailable, "Service is unavailable")
		return nil
	}
	if err := consumeDailyAPICallQuota(identity.TenantID); err != nil {
		var quotaErr *apperrors.AppError
		if errors.As(err, &quotaErr) && quotaErr.Code == apperrors.ErrCodeRateLimitExceeded {
			writeRAGError(ctx, c, 429, auth.ErrCodeQuotaExceeded, "API call quota exceeded")
		} else {
			writeRAGError(ctx, c, 503, errCodeServiceUnavailable, "Quota service is unavailable")
		}
		return nil
	}
	return identity
}

func publicScope(i *service.APIKeyIdentity) domain.ActorScope {
	return domain.ActorScope{TenantID: i.TenantID, UserID: i.UserID, APIKey: true}
}
func allowPublicKB(ctx context.Context, c *app.RequestContext, i *service.APIKeyIdentity, id uint64) bool {
	if id != 0 && slices.Contains(i.KBIDs, id) {
		return true
	}
	writePublicError(ctx, c, kb.ErrKBAccessDenied)
	return false
}
func publicSuccess(ctx context.Context, c *app.RequestContext, data any) {
	response.SuccessWithCode(ctx, c, 0, "success", data)
}

// ListKnowledgeBases 通过授权目录服务列出可检索的知识库及文档数。
func ListKnowledgeBases(ctx context.Context, c *app.RequestContext) {
	i := authorizePublic(ctx, c, service.APIKeyPermissionRetrieve, publicAPI.catalog != nil)
	if i == nil {
		return
	}
	q := c.Query("q")
	if utf8.RuneCountInString(q) > 200 {
		writeRAGError(ctx, c, 400, errCodeInvalidRequest, "q exceeds 200 characters")
		return
	}
	items, err := publicAPI.catalog.ListAuthorized(ctx, i.TenantID, i.KBIDs, q)
	if err != nil {
		writePublicError(ctx, c, err)
		return
	}
	publicSuccess(ctx, c, map[string]any{"items": items, "total": len(items)})
}

func pathID(ctx context.Context, c *app.RequestContext, name string) (uint64, bool) {
	id, err := strconv.ParseUint(c.Param(name), 10, 64)
	if err != nil || id == 0 {
		writeRAGError(ctx, c, 400, errCodeInvalidRequest, name+" must be a positive integer")
		return 0, false
	}
	return id, true
}

type publicQuery struct {
	c   *app.RequestContext
	err error
}

func (q *publicQuery) integer(name string, fallback, lower, upper int64) int64 {
	if q.err != nil {
		return 0
	}
	value := fallback
	if raw, ok := q.c.GetQuery(name); ok {
		parsed, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			q.err = fmt.Errorf("%s must be an integer", name)
			return 0
		}
		value = parsed
	}
	if value < lower || value > upper {
		q.err = fmt.Errorf("%s must be between %d and %d", name, lower, upper)
	}
	return value
}
func documentQuery(id uint64, i *service.APIKeyIdentity, version int64) kb.QueryDocumentOutlineCommand {
	return kb.QueryDocumentOutlineCommand{DocumentID: id, Version: uint32(version), Scope: publicScope(i), AllowedKBIDs: i.KBIDs}
}

// GetDocumentOutline 在授权文档内按前序返回限定数量的目录节点。
func GetDocumentOutline(ctx context.Context, c *app.RequestContext) {
	i := authorizePublic(ctx, c, service.APIKeyPermissionRetrieve, publicAPI.reader != nil)
	if i == nil {
		return
	}
	id, ok := pathID(ctx, c, "doc_id")
	if !ok {
		return
	}
	q := publicQuery{c: c}
	version := q.integer("version", 0, 0, math.MaxUint32)
	limit := int(q.integer("max_nodes", 300, 1, 300))
	if q.err != nil {
		writeRAGError(ctx, c, 400, errCodeInvalidRequest, q.err.Error())
		return
	}
	result, err := publicAPI.reader.GetOutline(ctx, documentQuery(id, i, version))
	if err != nil {
		writePublicError(ctx, c, err)
		return
	}
	if !allowPublicKB(ctx, c, i, result.KBID) {
		return
	}
	remaining := limit
	result.Nodes = limitOutline(result.Nodes, &remaining)
	count := limit - remaining
	publicSuccess(ctx, c, struct {
		kb.DocumentOutlineResult
		Returned  int  `json:"returned_node_count"`
		Truncated bool `json:"truncated"`
	}{result, count, count < result.NodeCount})
}
func limitOutline(nodes []*domain.OutlineTreeNode, remaining *int) []*domain.OutlineTreeNode {
	result := make([]*domain.OutlineTreeNode, 0, min(len(nodes), *remaining))
	for _, node := range nodes {
		if *remaining == 0 {
			break
		}
		*remaining--
		copyNode := *node
		copyNode.Children = limitOutline(node.Children, remaining)
		result = append(result, &copyNode)
	}
	return result
}

// GetDocumentChunkWindow 以命中切片为中心读取受字符预算约束的原文窗口。
func GetDocumentChunkWindow(ctx context.Context, c *app.RequestContext) {
	i := authorizePublic(ctx, c, service.APIKeyPermissionRetrieve, publicAPI.reader != nil)
	if i == nil {
		return
	}
	id, ok := pathID(ctx, c, "doc_id")
	if !ok {
		return
	}
	q := publicQuery{c: c}
	version := q.integer("version", 0, 0, math.MaxUint32)
	index := int(q.integer("chunk_index", -1, 0, math.MaxInt))
	before := int(q.integer("before", 1, 0, 3))
	after := int(q.integer("after", 1, 0, 3))
	chars := int(q.integer("max_chars", 8000, 200, 16000))
	if q.err != nil {
		writeRAGError(ctx, c, 400, errCodeInvalidRequest, q.err.Error())
		return
	}
	result, err := publicAPI.reader.ReadChunkWindow(ctx, kb.ReadChunkWindowCommand{
		QueryDocumentOutlineCommand: documentQuery(id, i, version),
		ChunkWindowParams:           domain.ChunkWindowParams{ChunkIndex: &index, Before: &before, After: &after, MaxChars: &chars},
	})
	if err != nil {
		writePublicError(ctx, c, err)
		return
	}
	if allowPublicKB(ctx, c, i, result.KBID) {
		publicSuccess(ctx, c, result)
	}
}

// IngestDocument 检查独立写权限后，通过网页导入或文档上传服务返回入库任务句柄。
func IngestDocument(ctx context.Context, c *app.RequestContext) {
	i := authorizePublic(ctx, c, service.APIKeyPermissionIngest, publicAPI.importer != nil && publicAPI.uploader != nil)
	if i == nil {
		return
	}
	id, ok := pathID(ctx, c, "kb_id")
	if !ok || !allowPublicKB(ctx, c, i, id) {
		return
	}
	var body domain.PublicIngestInput
	if err := json.Unmarshal(c.Request.Body(), &body); err != nil {
		writeRAGError(ctx, c, 400, errCodeInvalidRequest, "Invalid JSON request")
		return
	}
	if err := body.Validate(); err != nil {
		if errors.Is(err, domain.ErrNoteTooLarge) {
			writePublicError(ctx, c, err)
		} else {
			writeRAGError(ctx, c, 400, errCodeInvalidRequest, err.Error())
		}
		return
	}
	var docID, jobID uint64
	var reused bool
	title := strings.TrimSpace(body.Title)
	source := "note"
	if strings.TrimSpace(body.URL) != "" {
		source = "url"
		result, err := publicAPI.importer.ImportURL(ctx, kb.ImportURLCommand{Scope: publicScope(i), KBID: id, URL: strings.TrimSpace(body.URL), Title: title})
		if err != nil {
			writePublicError(ctx, c, err)
			return
		}
		docID, jobID, reused, title = result.DocumentID, result.JobID, result.Reused, result.Title
	} else {
		result, err := publicAPI.uploader.Upload(ctx, kb.NewNoteUpload(publicScope(i), id, body))
		if err != nil {
			writePublicError(ctx, c, err)
			return
		}
		docID, jobID, reused = result.DocumentID, result.JobID, result.Reused
	}
	status := "queued"
	jobStatus := domain.JobStatusPending
	if reused {
		status = "reused"
		jobStatus = domain.JobStatusCompleted
	}
	taskStatus, poll := domain.MapJobStatusToPublicTask(jobStatus)
	publicSuccess(ctx, c, map[string]any{"task_id": strconv.FormatUint(jobID, 10), "task_status": taskStatus, "poll_interval_ms": poll, "kb_id": id, "document_id": docID, "job_id": jobID, "source_type": source, "status": status, "reused": reused, "title": title})
}

func writePublicError(ctx context.Context, c *app.RequestContext, err error) {
	for _, entry := range []struct {
		cause  error
		status int
		code   string
	}{
		{kb.ErrKBAccessDenied, 403, auth.ErrCodePermissionDenied},
		{kb.ErrJobNotFound, 404, "NOT_FOUND"},
		{kb.ErrJobCancelNotAllowed, 409, "JOB_CANCEL_NOT_ALLOWED"},
		{kb.ErrJobTransitionInvalid, 409, "JOB_CANCEL_NOT_ALLOWED"},
		{kb.ErrKBNotFound, 404, "NOT_FOUND"},
		{domain.ErrDocumentNotFound, 404, "NOT_FOUND"},
		{domain.ErrSnapshotNotReady, 409, "SNAPSHOT_NOT_READY"},
		{domain.ErrInvalidWindowRange, 400, errCodeInvalidRequest},
		{domain.ErrInvalidImportURL, 400, errCodeInvalidRequest},
		{domain.ErrSSRFBlocked, 400, errCodeInvalidRequest},
		{domain.ErrURLContentTypeUnsupported, 400, errCodeInvalidRequest},
		{domain.ErrNoteTooLarge, 413, "PAYLOAD_TOO_LARGE"},
		{domain.ErrURLBodyTooLarge, 413, "PAYLOAD_TOO_LARGE"},
		{domain.ErrURLContentInsufficient, 422, "UNPROCESSABLE_ENTITY"},
		{domain.ErrURLFetchRateLimited, 429, "RATE_LIMITED"},
		{domain.ErrURLFetchFailed, 502, "BAD_GATEWAY"},
	} {
		if errors.Is(err, entry.cause) {
			writeRAGError(ctx, c, entry.status, entry.code, entry.cause.Error())
			return
		}
	}
	writeRAGError(ctx, c, 503, errCodeServiceUnavailable, "Service is unavailable")
}
