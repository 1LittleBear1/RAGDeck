package kb

import (
	"context"
	"fmt"
	"strings"
	"time"

	"interview-agents/api/response"
	"interview-agents/internal/config"
	govdomain "interview-agents/internal/contexts/governance/domain"
	governanceinfra "interview-agents/internal/contexts/governance/infrastructure"
	govinterfaces "interview-agents/internal/contexts/governance/interfaces"
	myerrors "interview-agents/internal/errors"
	"interview-agents/internal/middleware"
	"interview-agents/internal/model"
	"interview-agents/internal/rag/indexlifecycle"

	"github.com/cloudwego/hertz/pkg/app"
)

// vectorCollectionListItemResponse 向量 collection 列表条目。
type vectorCollectionListItemResponse struct {
	CollectionName     string     `json:"collection_name"`               // collection 名称
	KBID               *uint64    `json:"kb_id,omitempty"`               // 关联知识库 ID
	Active             bool       `json:"active"`                        // 是否为活跃 collection
	Status             string     `json:"status"`                        // 构建状态
	HealthStatus       string     `json:"health_status"`                 // 健康状态
	EntityCount        *int64     `json:"entity_count,omitempty"`        // 实体数量
	CapacityBytes      *int64     `json:"capacity_bytes,omitempty"`      // 存储容量（字节）
	IndexStatus        string     `json:"index_status"`                  // 索引状态
	IndexVersion       string     `json:"index_version"`                 // 索引版本
	SchemaVersion      string     `json:"schema_version,omitempty"`      // Schema 版本
	LastRebuildAt      *time.Time `json:"last_rebuild_at,omitempty"`     // 最后重建时间
	LastSwitchAt       *time.Time `json:"last_switch_at,omitempty"`      // 最后切换时间
	RollbackCollection string     `json:"rollback_collection,omitempty"` // 回滚 collection 名称
	ContractGaps       []string   `json:"contract_gaps,omitempty"`       // 契约缺口标记
}

// vectorCollectionListResponse 向量 collection 列表响应体。
type vectorCollectionListResponse struct {
	Items []vectorCollectionListItemResponse `json:"items"` // collection 列表
}

// vectorCollectionHealthResponse 向量 collection 健康检查响应体。
type vectorCollectionHealthResponse struct {
	CollectionName      string    `json:"collection_name"`          // collection 名称
	IndexVersion        string    `json:"index_version"`            // 索引版本
	LoadState           string    `json:"load_state"`               // 加载状态
	IndexBuildProgress  int       `json:"index_build_progress"`     // 索引构建进度（0~100）
	QueryLatencyP95Ms   *int64    `json:"query_latency_p95_ms,omitempty"`  // 查询 P95 延迟
	InsertLatencyP95Ms  *int64    `json:"insert_latency_p95_ms,omitempty"` // 写入 P95 延迟
	SegmentCount        *int      `json:"segment_count,omitempty"`        // Segment 总数
	SealedSegmentCount  *int      `json:"sealed_segment_count,omitempty"` // Sealed Segment 数
	GrowingSegmentCount *int      `json:"growing_segment_count,omitempty"` // Growing Segment 数
	LastError           string    `json:"last_error,omitempty"`           // 最近错误信息
	CollectionExists    bool      `json:"collection_exists"`              // collection 是否存在
	DimensionMatch      bool      `json:"dimension_match"`                // 维度是否匹配
	MetricTypeMatch     bool      `json:"metric_type_match"`              // 度量类型是否匹配
	QuerySmokeHealthy   bool      `json:"query_smoke_healthy"`            // 冒烟查询是否正常
	CheckedAt           time.Time `json:"checked_at"`                     // 检查时间
	ContractGaps        []string  `json:"contract_gaps,omitempty"`        // 契约缺口标记
}

// vectorCollectionCapacityResponse 向量 collection 容量查询响应体。
type vectorCollectionCapacityResponse struct {
	CollectionName string   `json:"collection_name"`        // collection 名称
	CapacityBytes  *int64   `json:"capacity_bytes,omitempty"` // 存储容量（字节）
	EntityCount    *int64   `json:"entity_count,omitempty"`  // 实体数量
	ContractGaps   []string `json:"contract_gaps,omitempty"` // 契约缺口标记
}

// rebuildVectorCollectionRequest 重建向量 collection 请求体。
type rebuildVectorCollectionRequest struct {
	TargetIndexVersion string `json:"target_index_version"` // 目标索引版本（为空时自动生成）
	Reason             string `json:"reason"`               // 重建原因（必填）
	DryRun             bool   `json:"dry_run"`              // 是否为试运行
}

// switchVectorCollectionRequest 切换向量 collection 请求体。
type switchVectorCollectionRequest struct {
	Reason string `json:"reason"` // 切换原因
}

// rollbackVectorCollectionRequest 回滚向量 collection 请求体。
type rollbackVectorCollectionRequest struct {
	Reason string `json:"reason"` // 回滚原因
}

// vectorOperationListResponse 向量操作日志分页列表响应体。
type vectorOperationListResponse struct {
	Items    []*model.KBIndexOperationLog `json:"items"`     // 操作日志列表
	Total    int                          `json:"total"`     // 总条数
	Page     int                          `json:"page"`      // 当前页码
	PageSize int                          `json:"page_size"` // 每页条数
}

// ListVectorCollections 处理列出向量 collection 列表的请求。
// 请求：需管理员权限，支持 status/collection_name 过滤；
// 调用 indexlifecycle.ListRegistry 和 ListOperations 聚合信息，返回 vectorCollectionListResponse。
func ListVectorCollections(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}

	statusFilter := strings.TrimSpace(string(c.Query("status")))
	collectionNameFilter := strings.TrimSpace(string(c.Query("collection_name")))

	registry, err := indexlifecycle.ListRegistry()
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to list vector collections", err))
		return
	}

	operations, err := indexlifecycle.ListOperations(500)
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to list vector operations", err))
		return
	}
	rollbackByCollection := buildRollbackCollectionMap(registry)
	lastSwitchAt, lastRebuildAt := buildVectorOperationTimestamps(operations)

	items := make([]vectorCollectionListItemResponse, 0, len(registry))
	for _, item := range registry {
		if item == nil {
			continue
		}
		if collectionNameFilter != "" && !strings.EqualFold(strings.TrimSpace(item.CollectionName), collectionNameFilter) {
			continue
		}
		status := string(item.BuildStatus)
		if statusFilter != "" && !strings.EqualFold(status, statusFilter) {
			continue
		}
		healthStatus := deriveVectorHealthStatus(item.BuildStatus)
		respItem := vectorCollectionListItemResponse{
			CollectionName:     item.CollectionName,
			Active:             item.CollectionRole == model.CollectionRoleActive,
			Status:             status,
			HealthStatus:       healthStatus,
			IndexStatus:        status,
			IndexVersion:       item.IndexVersion,
			SchemaVersion:      item.MetricType,
			LastRebuildAt:      lastRebuildAt[item.IndexVersion],
			LastSwitchAt:       lastSwitchAt[item.IndexVersion],
			RollbackCollection: rollbackByCollection[item.CollectionName],
			ContractGaps:       buildVectorListContractGaps(item, registry),
		}
		items = append(items, respItem)
	}

	response.Success(ctx, c, vectorCollectionListResponse{Items: items})
}

// GetVectorCollectionHealth 处理查询向量 collection 健康状态的请求。
// 请求：需管理员权限，路径参数 name；调用 indexlifecycle.HealthCheck，
// 返回 vectorCollectionHealthResponse。
func GetVectorCollectionHealth(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}

	record, err := findVectorRegistryByCollectionName(strings.TrimSpace(c.Param("name")))
	if err != nil {
		response.ErrorFromErr(ctx, c, err)
		return
	}

	report, err := indexlifecycle.HealthCheck(ctx, &config.Global, record.IndexVersion)
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewValidationError(err.Error()))
		return
	}

	loadState := "not_loaded"
	if report.LoadHealthy {
		loadState = "loaded"
	}
	progress := 0
	if report.CollectionExists && report.DimensionMatch && report.MetricTypeMatch {
		progress = 100
	} else if report.CollectionExists {
		progress = 50
	}

	resp := vectorCollectionHealthResponse{
		CollectionName:     record.CollectionName,
		IndexVersion:       record.IndexVersion,
		LoadState:          loadState,
		IndexBuildProgress: progress,
		CollectionExists:   report.CollectionExists,
		DimensionMatch:     report.DimensionMatch,
		MetricTypeMatch:    report.MetricTypeMatch,
		QuerySmokeHealthy:  report.QuerySmokeHealthy,
		CheckedAt:          report.CheckedAt,
		LastError:          report.Message,
		ContractGaps:       []string{"query_latency_p95_ms", "insert_latency_p95_ms", "segment_count", "sealed_segment_count", "growing_segment_count"},
	}
	response.Success(ctx, c, resp)
}

func GetVectorCollectionCapacity(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}

	record, err := findVectorRegistryByCollectionName(strings.TrimSpace(c.Param("name")))
	if err != nil {
		response.ErrorFromErr(ctx, c, err)
		return
	}
	resp := vectorCollectionCapacityResponse{
		CollectionName: record.CollectionName,
		ContractGaps:   []string{"capacity_bytes", "entity_count"},
	}
	response.Success(ctx, c, resp)
}

func RebuildVectorCollection(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}

	collectionName := strings.TrimSpace(c.Param("name"))
	record, err := findVectorRegistryByCollectionName(collectionName)
	if err != nil {
		response.ErrorFromErr(ctx, c, err)
		return
	}

	var req rebuildVectorCollectionRequest
	if err := c.BindAndValidate(&req); err != nil {
		response.BadRequest(ctx, c, "invalid request: "+err.Error())
		return
	}
	if strings.TrimSpace(req.Reason) == "" {
		response.BadRequest(ctx, c, "reason is required")
		return
	}

	targetVersion := strings.TrimSpace(req.TargetIndexVersion)
	if targetVersion == "" {
		targetVersion = fmt.Sprintf("%s-%d", record.IndexVersion, time.Now().UTC().Unix())
	}
	if req.DryRun {
		response.Success(ctx, c, map[string]interface{}{
			"collection_name":      record.CollectionName,
			"target_index_version": targetVersion,
			"reason":               strings.TrimSpace(req.Reason),
			"dry_run":              true,
			"contract_gaps":        []string{"data_source_validation", "document_count_validation"},
		})
		return
	}

	buildReq := buildCandidateIndexRequest{
		IndexVersion: targetVersion,
		ProfileName:  "phase2-hnsw-balanced",
		Reason:       strings.TrimSpace(req.Reason),
	}
	result, err := buildCandidateIndex(ctx, c, buildReq)
	if err != nil {
		response.ErrorFromErr(ctx, c, err)
		return
	}
	persistAuditEvent(&model.KBAuditEvent{
		AuditTraceID: "audit-vector-rebuild-" + targetVersion,
		OperatorID:   middleware.GetUserID(c),
		UserID:       middleware.GetUserID(c),
		Action:       govdomain.ActionCollectionRebuild,
		ResourceType: "collection",
		ResourceID:   collectionName,
		AfterData:    targetVersion,
		Result:       string(result.BuildStatus),
		Reason:       strings.TrimSpace(req.Reason),
	})
	response.Success(ctx, c, result)
}

func SwitchVectorCollection(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}

	record, err := findVectorRegistryByCollectionName(strings.TrimSpace(c.Param("name")))
	if err != nil {
		response.ErrorFromErr(ctx, c, err)
		return
	}

	var req switchVectorCollectionRequest
	if len(c.Request.Body()) > 0 {
		if err := c.BindAndValidate(&req); err != nil {
			response.BadRequest(ctx, c, "无效的请求参数")
			return
		}
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		reason = getOperationReason(c)
	}
	if reason == "" {
		response.BadRequest(ctx, c, "reason is required")
		return
	}

	health, err := indexlifecycle.HealthCheck(ctx, &config.Global, record.IndexVersion)
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewValidationError(err.Error()))
		return
	}
	if !health.CollectionExists || !health.DimensionMatch || !health.MetricTypeMatch || !health.QuerySmokeHealthy {
		response.ErrorFromErr(ctx, c, myerrors.NewValidationError("target collection health check did not pass"))
		return
	}

	switchSvc := governanceinfra.NewIndexSwitchGovernanceService(&config.Global)
	switchResult, err := switchSvc.SwitchActive(ctx, record.IndexVersion, middleware.GetUserID(c), reason)
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewValidationError(err.Error()))
		return
	}
	persistAuditEvent(&model.KBAuditEvent{
		AuditTraceID: "audit-vector-switch-" + record.IndexVersion,
		OperatorID:   middleware.GetUserID(c),
		UserID:       middleware.GetUserID(c),
		Action:       govdomain.ActionCollectionSwitch,
		ResourceType: "collection",
		ResourceID:   record.CollectionName,
		BeforeData:   switchResult.PreviousIndexVersion,
		AfterData:    switchResult.ActiveIndexVersion,
		Result:       "switched",
		Reason:       reason,
	})
	response.Success(ctx, c, govinterfaces.ToIndexSwitchResultDTO(switchResult))
}

// RollbackVectorCollection 处理回滚向量 collection 活跃索引的请求。
// 请求：需管理员权限，路径参数 name；调用 IndexSwitchGovernanceService.RollbackActive 回滚，
// 记录审计日志，返回回滚结果 DTO。
func RollbackVectorCollection(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}

	record, err := findVectorRegistryByCollectionName(strings.TrimSpace(c.Param("name")))
	if err != nil {
		response.ErrorFromErr(ctx, c, err)
		return
	}

	var req rollbackVectorCollectionRequest
	if len(c.Request.Body()) > 0 {
		if err := c.BindAndValidate(&req); err != nil {
			response.BadRequest(ctx, c, "无效的请求参数")
			return
		}
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		reason = getOperationReason(c)
	}
	if reason == "" {
		response.BadRequest(ctx, c, "reason is required")
		return
	}

	switchSvc := governanceinfra.NewIndexSwitchGovernanceService(&config.Global)
	rollbackResult, err := switchSvc.RollbackActive(ctx, middleware.GetUserID(c), reason)
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewValidationError(err.Error()))
		return
	}
	persistAuditEvent(&model.KBAuditEvent{
		AuditTraceID: "audit-vector-rollback-" + record.IndexVersion,
		OperatorID:   middleware.GetUserID(c),
		UserID:       middleware.GetUserID(c),
		Action:       govdomain.ActionCollectionRollback,
		ResourceType: "collection",
		ResourceID:   record.CollectionName,
		BeforeData:   rollbackResult.PreviousIndexVersion,
		AfterData:    rollbackResult.ActiveIndexVersion,
		Result:       "rolled_back",
		Reason:       reason,
	})
	response.Success(ctx, c, govinterfaces.ToIndexSwitchResultDTO(rollbackResult))
}

// ListVectorOperations 处理分页列出向量操作日志的请求。
// 请求：需管理员权限，支持 collection_name 过滤和分页；从 indexlifecycle.ListOperations 获取后过滤分页，
// 返回 vectorOperationListResponse。
func ListVectorOperations(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}

	page, pageSize := getPagination(c)
	collectionName := strings.TrimSpace(string(c.Query("collection_name")))

	items, err := indexlifecycle.ListOperations(500)
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to list vector operations", err))
		return
	}

	filtered := make([]*model.KBIndexOperationLog, 0, len(items))
	for _, item := range items {
		if item == nil {
			continue
		}
		if collectionName != "" && !strings.EqualFold(strings.TrimSpace(item.CollectionName), collectionName) {
			continue
		}
		filtered = append(filtered, item)
	}

	total := len(filtered)
	start := (page - 1) * pageSize
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}

	response.Success(ctx, c, vectorOperationListResponse{
		Items:    filtered[start:end],
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	})
}

func buildCandidateIndex(ctx context.Context, c *app.RequestContext, req buildCandidateIndexRequest) (*model.KBIndexRegistry, error) {
	profile, ok := benchmarkProfileByName(strings.TrimSpace(req.ProfileName))
	if !ok {
		if fallback, found := benchmarkProfileByName("balanced"); found {
			profile = fallback
		} else {
			return nil, myerrors.NewValidationError("unknown profile_name")
		}
	}
	indexVersion := strings.TrimSpace(req.IndexVersion)
	if indexVersion == "" {
		indexVersion = "idx-" + time.Now().UTC().Format("20060102-150405")
	}
	record, err := indexlifecycle.BuildCandidate(ctx, &config.Global, indexVersion, profile, middleware.GetUserID(c), strings.TrimSpace(req.Reason))
	if err != nil {
		return nil, myerrors.NewValidationError(err.Error())
	}
	return record, nil
}

func findVectorRegistryByCollectionName(name string) (*model.KBIndexRegistry, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, myerrors.NewValidationError("collection name is required")
	}
	items, err := indexlifecycle.ListRegistry()
	if err != nil {
		return nil, myerrors.NewDBError("failed to list vector collections", err)
	}
	var match *model.KBIndexRegistry
	for _, item := range items {
		if item == nil {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(item.IndexVersion), name) {
			return item, nil
		}
		if strings.EqualFold(strings.TrimSpace(item.CollectionName), name) {
			if match != nil {
				return nil, myerrors.NewValidationError("collection name is not unique, use index_version instead")
			}
			match = item
		}
	}
	if match != nil {
		return match, nil
	}
	return nil, myerrors.NewValidationError("collection not found")
}

func buildRollbackCollectionMap(items []*model.KBIndexRegistry) map[string]string {
	result := make(map[string]string)
	for _, item := range items {
		if item == nil {
			continue
		}
		if item.CollectionRole == model.CollectionRoleRollback {
			result[item.CollectionName] = item.IndexVersion
		}
	}
	return result
}

func buildVectorOperationTimestamps(items []*model.KBIndexOperationLog) (map[string]*time.Time, map[string]*time.Time) {
	lastSwitch := make(map[string]*time.Time)
	lastRebuild := make(map[string]*time.Time)
	for _, item := range items {
		if item == nil {
			continue
		}
		ts := item.CreatedAt
		switch strings.TrimSpace(item.Operation) {
		case "switch_active":
			if lastSwitch[item.IndexVersion] == nil || lastSwitch[item.IndexVersion].Before(ts) {
				copy := ts
				lastSwitch[item.IndexVersion] = &copy
			}
		case "build_candidate", "register":
			if lastRebuild[item.IndexVersion] == nil || lastRebuild[item.IndexVersion].Before(ts) {
				copy := ts
				lastRebuild[item.IndexVersion] = &copy
			}
		}
	}
	return lastSwitch, lastRebuild
}

func deriveVectorHealthStatus(status model.IndexBuildStatus) string {
	switch status {
	case model.IndexBuildStatusReady, model.IndexBuildStatusSwitched:
		return "healthy"
	case model.IndexBuildStatusBuilding, model.IndexBuildStatusPending:
		return "degraded"
	case model.IndexBuildStatusFailed:
		return "unhealthy"
	default:
		return "unknown"
	}
}

func buildVectorListContractGaps(item *model.KBIndexRegistry, registry []*model.KBIndexRegistry) []string {
	gaps := []string{"kb_id", "entity_count", "capacity_bytes"}
	if item == nil {
		return gaps
	}
	duplicateCollections := 0
	for _, candidate := range registry {
		if candidate != nil && strings.EqualFold(strings.TrimSpace(candidate.CollectionName), strings.TrimSpace(item.CollectionName)) {
			duplicateCollections++
		}
	}
	if duplicateCollections > 1 {
		gaps = append(gaps, "collection_name_not_unique_use_index_version")
	}
	return gaps
}
