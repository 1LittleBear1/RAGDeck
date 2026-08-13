package auth

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"

	"interview-agents/api/response"
	authpkg "interview-agents/internal/auth"
	"interview-agents/internal/service"

	"github.com/cloudwego/hertz/pkg/app"
	"gorm.io/gorm"
)

var agentDiagnosisSnapshotService *service.AgentDiagnosisSnapshotService

// InitAgentDiagnosisSnapshotHandler 初始化 Agent 诊断快照依赖。
func InitAgentDiagnosisSnapshotHandler(db *gorm.DB) {
	agentDiagnosisSnapshotService = service.NewAgentDiagnosisSnapshotService(db)
}

type createAgentDiagnosisSnapshotRequest struct {
	KBID        uint64          `json:"kb_id"`
	RequestID   string          `json:"request_id"`
	Question    string          `json:"question"`
	Reliability string          `json:"reliability"`
	Snapshot    json.RawMessage `json:"snapshot"`
}

func requireSnapshotIdentity(ctx context.Context, c *app.RequestContext) (uint64, uint64, bool) {
	if agentDiagnosisSnapshotService == nil {
		response.Error(ctx, c, 503, "Agent 诊断快照服务不可用")
		return 0, 0, false
	}
	identity, ok := authpkg.GetIdentityOk(ctx)
	if !ok || identity.TenantID == 0 || identity.UserID == 0 {
		response.Unauthorized(ctx, c, "请先登录")
		return 0, 0, false
	}
	return identity.TenantID, uint64(identity.UserID), true
}

func parseSnapshotID(c *app.RequestContext) (uint64, error) {
	return strconv.ParseUint(c.Param("id"), 10, 64)
}

// CreateAgentDiagnosisSnapshot 保存一次成功诊断的完整页面结果。
func CreateAgentDiagnosisSnapshot(ctx context.Context, c *app.RequestContext) {
	tenantID, userID, ok := requireSnapshotIdentity(ctx, c)
	if !ok {
		return
	}
	var req createAgentDiagnosisSnapshotRequest
	if err := c.BindAndValidate(&req); err != nil || !json.Valid(req.Snapshot) {
		response.BadRequest(ctx, c, "诊断快照参数无效")
		return
	}
	item, err := agentDiagnosisSnapshotService.Create(tenantID, userID, service.CreateAgentDiagnosisSnapshotInput{KBID: req.KBID, RequestID: req.RequestID, Question: req.Question, Reliability: req.Reliability, SnapshotJSON: string(req.Snapshot)})
	if err != nil {
		response.InternalServerError(ctx, c, "保存诊断快照失败")
		return
	}
	response.Success(ctx, c, item)
}

// ListAgentDiagnosisSnapshots 返回当前用户的诊断历史摘要。
func ListAgentDiagnosisSnapshots(ctx context.Context, c *app.RequestContext) {
	tenantID, userID, ok := requireSnapshotIdentity(ctx, c)
	if !ok {
		return
	}
	items, err := agentDiagnosisSnapshotService.List(tenantID, userID, 50)
	if err != nil {
		response.InternalServerError(ctx, c, "读取诊断历史失败")
		return
	}
	response.Success(ctx, c, map[string]any{"items": items})
}

// GetAgentDiagnosisSnapshot 返回一份完整诊断快照。
func GetAgentDiagnosisSnapshot(ctx context.Context, c *app.RequestContext) {
	tenantID, userID, ok := requireSnapshotIdentity(ctx, c)
	if !ok {
		return
	}
	id, err := parseSnapshotID(c)
	if err != nil {
		response.BadRequest(ctx, c, "快照 ID 无效")
		return
	}
	item, err := agentDiagnosisSnapshotService.Get(tenantID, userID, id)
	if errors.Is(err, service.ErrAgentDiagnosisSnapshotNotFound) {
		response.NotFound(ctx, c, err.Error())
		return
	}
	if err != nil {
		response.InternalServerError(ctx, c, "读取诊断快照失败")
		return
	}
	var snapshot json.RawMessage
	if err := json.Unmarshal([]byte(item.SnapshotJSON), &snapshot); err != nil {
		response.InternalServerError(ctx, c, "诊断快照数据损坏")
		return
	}
	response.Success(ctx, c, map[string]any{"id": item.ID, "snapshot_version": item.SnapshotVersion, "created_at": item.CreatedAt, "snapshot": snapshot})
}

// DeleteAgentDiagnosisSnapshot 删除当前用户的一份诊断快照。
func DeleteAgentDiagnosisSnapshot(ctx context.Context, c *app.RequestContext) {
	tenantID, userID, ok := requireSnapshotIdentity(ctx, c)
	if !ok {
		return
	}
	id, err := parseSnapshotID(c)
	if err != nil {
		response.BadRequest(ctx, c, "快照 ID 无效")
		return
	}
	err = agentDiagnosisSnapshotService.Delete(tenantID, userID, id)
	if errors.Is(err, service.ErrAgentDiagnosisSnapshotNotFound) {
		response.NotFound(ctx, c, err.Error())
		return
	}
	if err != nil {
		response.InternalServerError(ctx, c, "删除诊断快照失败")
		return
	}
	response.Success(ctx, c, map[string]any{"id": id})
}
