package indexops

import (
	"context"
	"time"

	"interview-agents/internal/config"
	govdomain "interview-agents/internal/contexts/governance/domain"
	"interview-agents/internal/contexts/governance/infrastructure/indexprofile"
	record "interview-agents/internal/contexts/retrieval/infrastructure/record"
	"interview-agents/internal/model"
	"interview-agents/internal/rag/indexlifecycle"
)

// 索引管理应用服务复用已有的构建、切换与回滚实现。
func ListRegistry() ([]*model.KBIndexRegistry, error) { return indexlifecycle.ListRegistry() }
func Register() (*model.KBIndexRegistry, error) {
	row, err := indexlifecycle.RegisterFromConfig(&config.Global, "admin")
	if err != nil {
		return nil, err
	}

	record.PersistAuditEvent(&model.KBAuditEvent{
		AuditTraceID: "audit-index-register-" + row.IndexVersion,
		Action:       govdomain.ActionCollectionRebuild,
		ResourceType: "index_registry",
		ResourceID:   row.IndexVersion,
		AfterData:    row.CollectionName,
		Result:       string(row.BuildStatus),
		Reason:       "register_from_config",
	})
	return row, nil
}
func Build(ctx context.Context, indexVersion string, profile indexprofile.Profile, operatorID uint, reason string) (*model.KBIndexRegistry, error) {
	if indexVersion == "" {
		indexVersion = "idx-" + time.Now().UTC().Format("20060102-150405")
	}
	row, err := indexlifecycle.BuildCandidate(ctx, &config.Global, indexVersion, profile, operatorID, reason)
	if err != nil {
		return nil, err
	}

	record.PersistAuditEvent(&model.KBAuditEvent{
		AuditTraceID: "audit-index-build-" + row.IndexVersion,
		Action:       govdomain.ActionCollectionRebuild,
		ResourceType: "index_registry",
		ResourceID:   row.IndexVersion,
		AfterData:    row.CollectionName,
		Result:       string(row.BuildStatus),
		Reason:       reason,
	})
	return row, nil
}
func Health(ctx context.Context, version string) (indexlifecycle.HealthReport, error) {
	return indexlifecycle.HealthCheck(ctx, &config.Global, version)
}
func Switch(ctx context.Context, indexVersion string, operatorID uint, reason string) (indexlifecycle.SwitchResult, error) {
	result, err := indexlifecycle.SwitchActive(ctx, &config.Global, indexVersion, operatorID, reason)
	if err != nil {
		return result, err
	}

	record.PersistAuditEvent(&model.KBAuditEvent{
		AuditTraceID: "audit-index-switch-" + result.ActiveIndexVersion,
		Action:       govdomain.ActionCollectionSwitch,
		ResourceType: "index_registry",
		ResourceID:   result.ActiveIndexVersion,
		AfterData:    result.PreviousIndexVersion,
		Result:       "switched",
		Reason:       reason,
	})
	return result, nil
}
func Rollback(ctx context.Context, operatorID uint, reason string) (indexlifecycle.SwitchResult, error) {
	result, err := indexlifecycle.RollbackActive(ctx, &config.Global, operatorID, reason)
	if err != nil {
		return result, err
	}

	record.PersistAuditEvent(&model.KBAuditEvent{
		AuditTraceID: "audit-index-rollback-" + result.ActiveIndexVersion,
		Action:       govdomain.ActionCollectionRollback,
		ResourceType: "index_registry",
		ResourceID:   result.ActiveIndexVersion,
		AfterData:    result.PreviousIndexVersion,
		Result:       "rolled_back",
		Reason:       reason,
	})
	return result, nil
}
func Operations(limit int) ([]*model.KBIndexOperationLog, error) {
	return indexlifecycle.ListOperations(limit)
}

var ProfileByName = indexprofile.ByName
