package kb

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"interview-agents/api/response"
	obs "interview-agents/internal/contexts/governance/application/observability"
	govdomain "interview-agents/internal/contexts/governance/domain"
	governanceinfra "interview-agents/internal/contexts/governance/infrastructure"
	govinterfaces "interview-agents/internal/contexts/governance/interfaces"
	"interview-agents/internal/model"

	"github.com/cloudwego/hertz/pkg/app"
)

// governanceAlertResponse 治理告警响应体，描述单条告警的完整信息
type governanceAlertResponse struct {
	ID             string     `json:"id"`                        // 告警唯一标识
	Title          string     `json:"title"`                     // 告警标题
	Category       string     `json:"category"`                  // 告警类别（如 cost/audit/capacity）
	Severity       string     `json:"severity"`                  // 严重级别（如 high/medium/low）
	Status         string     `json:"status"`                    // 告警状态（如 open/acknowledged/resolved）
	KBID           *uint64    `json:"kb_id,omitempty"`           // 关联的知识库 ID，可为空
	TargetType     string     `json:"target_type,omitempty"`     // 告警目标类型（如 governance_gate）
	TargetID       string     `json:"target_id,omitempty"`       // 告警目标标识
	Summary        string     `json:"summary,omitempty"`         // 告警摘要说明
	MetricKey      string     `json:"metric_key,omitempty"`      // 触发告警的指标键名
	MetricValue    *float64   `json:"metric_value,omitempty"`    // 指标当前值
	Threshold      *float64   `json:"threshold,omitempty"`       // 指标阈值
	RequestID      string     `json:"request_id,omitempty"`      // 关联的请求 ID
	TraceID        string     `json:"trace_id,omitempty"`        // 关联的链路追踪 ID
	CreatedAt      time.Time  `json:"created_at"`                // 告警创建时间
	AcknowledgedAt *time.Time `json:"acknowledged_at,omitempty"` // 告警确认时间
	ResolvedAt     *time.Time `json:"resolved_at,omitempty"`     // 告警解决时间
	ContractGaps   []string   `json:"contract_gaps,omitempty"`   // 契约缺失字段列表
}

// governanceAlertListResponse 治理告警列表响应体（含分页信息）
type governanceAlertListResponse struct {
	Items    []governanceAlertResponse `json:"items"`     // 告警列表
	Total    int                       `json:"total"`     // 总记录数
	Page     int                       `json:"page"`      // 当前页码
	PageSize int                       `json:"page_size"` // 每页条数
}

// alertMutationRequest 告警状态变更请求参数
type alertMutationRequest struct {
	Reason string `json:"reason"` // 状态变更原因说明
}

// alertStateRecord 告警状态记录（内存态，用于追踪告警的确认/解决状态）
type alertStateRecord struct {
	Status         string     // 告警状态（open/acknowledged/resolved）
	AcknowledgedAt *time.Time // 确认时间
	ResolvedAt     *time.Time // 解决时间
}

var (
	alertStateMu sync.Mutex                      // 告警状态读写互斥锁，保护 alertStates 并发访问
	alertStates  = map[string]alertStateRecord{} // 告警状态映射表，key 为告警 ID
)

// ListAlerts 列出治理告警，支持按状态、严重级别、类别过滤并分页。
// 处理 GET 请求，通过 deriveGovernanceAlerts 派生告警列表，
// 按 status/severity/category 查询参数过滤后分页返回 governanceAlertListResponse。
func ListAlerts(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}

	statusFilter := strings.TrimSpace(string(c.Query("status")))
	severityFilter := strings.TrimSpace(string(c.Query("severity")))
	categoryFilter := strings.TrimSpace(string(c.Query("category")))
	page, pageSize := getPagination(c)

	alerts, err := deriveGovernanceAlerts(ctx)
	if err != nil {
		response.InternalServerError(ctx, c, "无法读取治理告警数据")
		return
	}
	filtered := make([]governanceAlertResponse, 0, len(alerts))
	for _, item := range alerts {
		if statusFilter != "" && !strings.EqualFold(item.Status, statusFilter) {
			continue
		}
		if severityFilter != "" && !strings.EqualFold(item.Severity, severityFilter) {
			continue
		}
		if categoryFilter != "" && !strings.EqualFold(item.Category, categoryFilter) {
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

	response.Success(ctx, c, governanceAlertListResponse{
		Items:    filtered[start:end],
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	})
}

// AckAlert 确认指定告警，将状态置为 acknowledged。
// 处理 POST 请求，委托 mutateAlertState 完成状态变更与审计记录。
func AckAlert(ctx context.Context, c *app.RequestContext) {
	mutateAlertState(ctx, c, "acknowledged", govdomain.ActionAlertAck)
}

// ResolveAlert 解决指定告警，将状态置为 resolved。
// 处理 POST 请求，委托 mutateAlertState 完成状态变更与审计记录。
func ResolveAlert(ctx context.Context, c *app.RequestContext) {
	mutateAlertState(ctx, c, "resolved", govdomain.ActionAlertResolve)
}

// mutateAlertState 变更告警状态的内部通用实现。
// 从路径参数 alert_id 获取告警 ID，绑定 alertMutationRequest 请求体，
// 更新内存中的告警状态（acknowledged/resolved），并通过 persistAuditEvent 记录审计事件。
func mutateAlertState(ctx context.Context, c *app.RequestContext, nextStatus string, action string) {
	if !requireAdmin(ctx, c) {
		return
	}

	alertID := strings.TrimSpace(c.Param("alert_id"))
	if alertID == "" {
		response.BadRequest(ctx, c, "alert_id is required")
		return
	}
	var req alertMutationRequest
	if len(c.Request.Body()) > 0 {
		if err := c.BindAndValidate(&req); err != nil {
			response.BadRequest(ctx, c, "无效的请求参数")
			return
		}
	}

	now := time.Now().UTC()
	alertStateMu.Lock()
	current := alertStates[alertID]
	current.Status = nextStatus
	if nextStatus == "acknowledged" {
		current.AcknowledgedAt = &now
	} else if nextStatus == "resolved" {
		current.ResolvedAt = &now
		if current.AcknowledgedAt == nil {
			current.AcknowledgedAt = &now
		}
	}
	alertStates[alertID] = current
	alertStateMu.Unlock()

	persistAuditEvent(&model.KBAuditEvent{
		AuditTraceID: fmt.Sprintf("audit-alert-%s-%d", alertID, now.Unix()),
		Action:       action,
		ResourceType: "alert",
		ResourceID:   alertID,
		Reason:       strings.TrimSpace(req.Reason),
		Result:       nextStatus,
		CreatedAt:    now,
	})

	response.Success(ctx, c, map[string]interface{}{
		"alert_id": alertID,
		"status":   nextStatus,
	})
}

// deriveGovernanceAlerts 派生当前治理告警列表。
// 当数据库可用时评估阶段4验收门禁，生成成本/审计/容量类告警；
// 并从治理补偿任务队列快照生成待处理任务告警，最后合并应用内存中的状态。
func deriveGovernanceAlerts(ctx context.Context) ([]governanceAlertResponse, error) {
	now := time.Now().UTC()
	alerts := make([]governanceAlertResponse, 0, 8)

	if safeToComputeGovernanceGate() {
		since := now.Add(-24 * time.Hour)
		gateSvc := governanceinfra.NewGateService()
		gateResult, err := gateSvc.EvaluatePhase4Acceptance(ctx, since, now)
		if err != nil {
			return nil, fmt.Errorf("评估治理告警: %w", err)
		}
		gate := govinterfaces.ToGateResponse(gateResult)
		if !gate.CostGuardPassed {
			alerts = append(alerts, newDerivedAlert("cost-budget", "成本预算超阈值", "cost", "high", now, "cost_per_1k_queries", gate.CostPer1KQueries, 25, "governance_gate", "cost"))
		}
		if !gate.AuditGuardPassed {
			alerts = append(alerts, newDerivedAlert("audit-coverage", "审计覆盖率不足", "audit", "high", now, "audit_coverage_rate", gate.AuditCoverageRate, 0.6, "governance_gate", "audit"))
		}
		if !gate.IndexGuardPassed {
			alerts = append(alerts, newDerivedAlert("capacity-index-health", "Collection 健康分过低", "capacity", "medium", now, "collection_health_score", gate.CollectionHealthScore, 0.5, "governance_gate", "collection"))
		}
	}

	for _, task := range governanceinfra.DefaultCompensationQueue().Snapshot() {
		createdAt := task.CreatedAt
		alerts = append(alerts, governanceAlertResponse{
			ID:           task.ID,
			Title:        "治理补偿任务待处理",
			Category:     "audit",
			Severity:     "medium",
			Status:       resolveAlertStatus(task.ID),
			TargetType:   task.Scope,
			TargetID:     task.TraceID,
			Summary:      task.Reason,
			RequestID:    task.RequestID,
			TraceID:      task.TraceID,
			CreatedAt:    createdAt,
			ContractGaps: []string{"kb_id"},
		})
	}

	for i := range alerts {
		applyAlertState(&alerts[i])
	}
	return alerts, nil
}

// safeToComputeGovernanceGate 判断当前是否可安全计算治理门禁（依赖数据库已初始化）
func safeToComputeGovernanceGate() bool {
	return obs.Available()
}

// newDerivedAlert 构造一条派生告警响应体。
// 根据传入的指标键值与阈值生成告警，状态由 resolveAlertStatus 根据内存态决定。
func newDerivedAlert(id, title, category, severity string, createdAt time.Time, metricKey string, metricValue float64, threshold float64, targetType string, targetID string) governanceAlertResponse {
	return governanceAlertResponse{
		ID:          id,
		Title:       title,
		Category:    category,
		Severity:    severity,
		Status:      resolveAlertStatus(id),
		TargetType:  targetType,
		TargetID:    targetID,
		MetricKey:   metricKey,
		MetricValue: float64Ptr(metricValue),
		Threshold:   float64Ptr(threshold),
		CreatedAt:   createdAt,
	}
}

// resolveAlertStatus 解析指定告警的当前状态，未记录则返回 "open"
func resolveAlertStatus(id string) string {
	alertStateMu.Lock()
	defer alertStateMu.Unlock()

	if state, ok := alertStates[id]; ok && strings.TrimSpace(state.Status) != "" {
		return state.Status
	}
	return "open"
}

// applyAlertState 将内存中保存的告警状态应用到响应对象上
func applyAlertState(item *governanceAlertResponse) {
	if item == nil {
		return
	}
	alertStateMu.Lock()
	defer alertStateMu.Unlock()

	state, ok := alertStates[item.ID]
	if !ok {
		return
	}
	if strings.TrimSpace(state.Status) != "" {
		item.Status = state.Status
	}
	item.AcknowledgedAt = state.AcknowledgedAt
	item.ResolvedAt = state.ResolvedAt
}
