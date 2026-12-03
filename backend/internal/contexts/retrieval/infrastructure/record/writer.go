package record

import (
	"log"
	"strings"
	"time"

	governanceinfra "interview-agents/internal/contexts/governance/infrastructure"
	"interview-agents/internal/model"
	"interview-agents/internal/observability/metrics"
	"interview-agents/internal/repository"
)

const DefaultLogTimeout = 800 * time.Millisecond

// persistRetrieveLog 同步持久化检索日志（含 Debug Trace），并带明确超时。
// 必须在 /v1/retrieve 返回 request_id 之前完成写入：否则外部 Agent 紧接着调用
// GET /v1/retrieve/{request_id}/diagnosis 会因为记录尚未落库而收到 404，
// 而契约规定该窗口只能是 200 或 409 TRACE_NOT_READY。
// 写入失败或超时都不影响检索响应，但 error 必须被检查并进入补偿队列。
func PersistRetrieveLog(entry *model.KBRetrieveLog, retrieveLogPersistTimeout time.Duration) {
	if repository.GetDB() == nil {
		log.Printf("[KB Retrieve Audit] skip persist because db is not initialized request_id=%s", entry.RequestID)
		return
	}
	done := make(chan error, 1)
	row := *entry
	go func() {
		done <- model.KBRetrieveLogDao.Create(&row)
	}()
	timer := time.NewTimer(retrieveLogPersistTimeout)
	defer timer.Stop()
	select {
	case err := <-done:
		if err != nil {
			log.Printf("[KB Retrieve Audit] failed to persist retrieve log request_id=%s err=%v", entry.RequestID, err)
			enqueueRetrieveLogCompensation(entry, "persist_retrieve_log_failed")
		}
	case <-timer.C:
		log.Printf(
			"[KB Retrieve Audit] persist retrieve log timeout request_id=%s timeout=%s",
			entry.RequestID,
			retrieveLogPersistTimeout,
		)
		enqueueRetrieveLogCompensation(entry, "persist_retrieve_log_timeout")
	}
}

// enqueueRetrieveLogCompensation 记录检索日志写入异常并进入补偿队列。
func enqueueRetrieveLogCompensation(entry *model.KBRetrieveLog, reason string) {
	metrics.IncError("retrieve_audit", reason)
	traceID := firstNonEmptyString(entry.AuditTraceID, entry.RequestID)
	governanceinfra.DefaultCompensationQueue().Enqueue(
		"retrieve_audit",
		traceID,
		entry.RequestID,
		reason,
		map[string]interface{}{
			"request_id":       entry.RequestID,
			"audit_trace_id":   entry.AuditTraceID,
			"strategy_version": entry.StrategyVersion,
		},
	)
}

func PersistCostTrace(entry *model.KBCostTrace) {
	if entry == nil {
		return
	}
	if repository.GetDB() == nil {
		log.Printf("[KB Cost] skip persist because db is not initialized cost_trace_id=%s", entry.CostTraceID)
		return
	}
	row := *entry
	go func() {
		if err := model.KBCostTraceDao.Create(&row); err != nil {
			log.Printf("[KB Cost] failed to persist cost trace cost_trace_id=%s err=%v", entry.CostTraceID, err)
			metrics.IncError("cost_trace", "persist_failed")
		}
	}()
}

func PersistAuditEvent(entry *model.KBAuditEvent) {
	if entry == nil {
		return
	}
	if repository.GetDB() == nil {
		log.Printf("[KB Audit] skip persist because db is not initialized audit_trace_id=%s action=%s", entry.AuditTraceID, entry.Action)
		return
	}
	go func() {
		if err := model.KBAuditEventDao.Create(entry); err != nil {
			log.Printf("[KB Audit] failed to persist audit event audit_trace_id=%s action=%s err=%v", entry.AuditTraceID, entry.Action, err)
			metrics.IncError("audit_event", "persist_failed")
			governanceinfra.DefaultCompensationQueue().Enqueue(
				"audit_event",
				firstNonEmptyString(entry.AuditTraceID, entry.RequestID),
				entry.RequestID,
				"persist_audit_event_failed",
				map[string]interface{}{
					"action":        entry.Action,
					"resource_type": entry.ResourceType,
					"resource_id":   entry.ResourceID,
				},
			)
		}
	}()
}

func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func Document(id uint64) (*model.KBDocument, error) { return model.KBDocumentDao.GetByID(id) }
