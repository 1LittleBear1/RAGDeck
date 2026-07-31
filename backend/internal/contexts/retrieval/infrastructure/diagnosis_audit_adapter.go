package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"interview-agents/internal/contexts/retrieval/domain"
	"interview-agents/internal/model"

	"gorm.io/gorm"
)

const (
	// diagnosisAuditAction 诊断读取的审计动作名。
	diagnosisAuditAction = "retrieval_diagnosis_read"
	// diagnosisAuditResourceType 诊断读取的审计资源类型。
	diagnosisAuditResourceType = "retrieve_trace"
	// diagnosisAuditTracePrefix 审计链路 ID 前缀，复用现有审计表不新增表。
	diagnosisAuditTracePrefix = "diagnosis-"
)

// DiagnosisAuditAdapter 诊断读取审计适配器，实现 domain.DiagnosisAuditPort。
// 复用现有 kb_audit_event 表，不新增表结构。
type DiagnosisAuditAdapter struct {
	db *gorm.DB
}

// NewDiagnosisAuditAdapter 创建诊断读取审计适配器。
func NewDiagnosisAuditAdapter(db *gorm.DB) *DiagnosisAuditAdapter {
	return &DiagnosisAuditAdapter{db: db}
}

// RecordDiagnosisRead 记录一次诊断读取事件，只保存问题码等元数据，不保存候选正文与 API Key。
func (a *DiagnosisAuditAdapter) RecordDiagnosisRead(
	ctx context.Context,
	event domain.DiagnosisAuditEvent,
) error {
	if a == nil || a.db == nil {
		return errors.New("diagnosis audit adapter is unavailable")
	}

	payload, err := json.Marshal(map[string]interface{}{
		"status":             event.Status,
		"finding_codes":      event.FindingCodes,
		"api_key_id":         event.APIKeyID,
		"kb_ids":             event.KBIDs,
		"diagnostic_version": domain.DiagnosticVersion,
	})
	if err != nil {
		return err
	}

	requestID := strings.TrimSpace(event.RequestID)
	record := &model.KBAuditEvent{
		AuditTraceID: diagnosisAuditTracePrefix + requestID,
		RequestID:    requestID,
		TenantID:     event.TenantID,
		UserID:       event.UserID,
		Action:       diagnosisAuditAction,
		ResourceType: diagnosisAuditResourceType,
		ResourceID:   requestID,
		AfterData:    string(payload),
		Result:       event.Result,
	}
	if len(event.KBIDs) > 0 {
		record.KBID = event.KBIDs[0]
	}

	return a.db.WithContext(ctx).Create(record).Error
}
