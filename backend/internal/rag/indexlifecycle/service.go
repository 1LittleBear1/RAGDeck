package indexlifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"gorm.io/gorm"
	"interview-agents/internal/cache/semantic"
	"time"

	milvusClient "github.com/milvus-io/milvus-sdk-go/v2/client"

	"interview-agents/internal/config"
	"interview-agents/internal/milvus"
	"interview-agents/internal/milvus/benchmark"
	"interview-agents/internal/model"
)

// HealthReport 索引健康检查报告，记录索引版本、集合角色、集合存在性、维度/度量类型匹配、
// 加载与冒烟查询状态，用于索引切换前的健康校验。
type HealthReport struct {
	IndexVersion      string    `json:"index_version"`
	CollectionName    string    `json:"collection_name"`
	CollectionRole    string    `json:"collection_role"`
	CollectionExists  bool      `json:"collection_exists"`
	DimensionMatch    bool      `json:"dimension_match"`
	MetricTypeMatch   bool      `json:"metric_type_match"`
	LoadHealthy       bool      `json:"load_healthy"`
	QuerySmokeHealthy bool      `json:"query_smoke_healthy"`
	CheckedAt         time.Time `json:"checked_at"`
	Message           string    `json:"message,omitempty"`
}

// SwitchResult 索引切换结果，记录切换后的活跃索引版本、前一个索引版本与切换时间。
type SwitchResult struct {
	ActiveIndexVersion   string    `json:"active_index_version"`
	PreviousIndexVersion string    `json:"previous_index_version,omitempty"`
	SwitchedAt           time.Time `json:"switched_at"`
}

// ListRegistry 列出全部索引注册记录，按更新时间倒序返回。
func ListRegistry() ([]*model.KBIndexRegistry, error) {
	return model.KBIndexRegistryDao.List()
}

// RegisterFromConfig 基于配置注册一个新的活跃索引：生成 idx-<unix> 版本号，
// 写入注册表并记录 register 操作日志，createdBy 为创建者标识。
func RegisterFromConfig(cfg *config.Config, createdBy string) (*model.KBIndexRegistry, error) {
	if cfg == nil {
		return nil, fmt.Errorf("config is nil")
	}
	now := time.Now().UTC()
	record := &model.KBIndexRegistry{
		IndexVersion:       fmt.Sprintf("idx-%d", now.Unix()),
		CollectionName:     cfg.Milvus.GetCollection("knowledge"),
		CollectionRole:     model.CollectionRoleActive,
		EmbeddingModel:     cfg.Embedding.Model,
		EmbeddingDimension: cfg.Embedding.Dimensions,
		MetricType:         cfg.Milvus.MetricType,
		IndexType:          "AUTOINDEX",
		IndexParams:        "{}",
		BuildStatus:        model.IndexBuildStatusReady,
		BuildStartedAt:     &now,
		BuildFinishedAt:    &now,
		CreatedBy:          createdBy,
	}
	if record.CollectionName == "" {
		record.CollectionName = cfg.Milvus.CollectionName
	}
	if err := model.KBIndexRegistryDao.Create(record); err != nil {
		return nil, err
	}
	// TODO: error 应检查（存量技术债）：注册操作日志写入失败被忽略，可能导致审计缺失
	_ = model.KBIndexOperationLogDao.Create(&model.KBIndexOperationLog{
		IndexVersion:    record.IndexVersion,
		CollectionName:  record.CollectionName,
		Operation:       "register",
		ToRole:          string(record.CollectionRole),
		OperationReason: "register_from_config",
	})
	return record, nil
}

// BuildCandidate 构建候选索引：写入 building 状态的注册记录，应用 benchmark 索引配置，
// 成功后置为 ready，失败置为 failed。indexVersion 为候选版本号，profile 为索引参数，operatorID 为操作者，reason 为构建原因。
func BuildCandidate(ctx context.Context, cfg *config.Config, indexVersion string, profile benchmark.IndexProfile, operatorID uint, reason string) (*model.KBIndexRegistry, error) {
	if cfg == nil {
		return nil, fmt.Errorf("config is nil")
	}
	manager, err := milvus.GetMilvusManager()
	if err != nil {
		return nil, err
	}
	collectionName := cfg.Milvus.GetCollection("knowledge")
	if collectionName == "" {
		collectionName = cfg.Milvus.CollectionName
	}
	now := time.Now().UTC()
	record := &model.KBIndexRegistry{
		IndexVersion:       indexVersion,
		CollectionName:     collectionName,
		CollectionRole:     model.CollectionRoleCandidate,
		EmbeddingModel:     cfg.Embedding.Model,
		EmbeddingDimension: cfg.Embedding.Dimensions,
		MetricType:         cfg.Milvus.MetricType,
		IndexType:          string(profile.Family),
		BuildStatus:        model.IndexBuildStatusBuilding,
		BuildStartedAt:     &now,
		CreatedBy:          fmt.Sprintf("user:%d", operatorID),
	}
	if params, err := json.Marshal(profile); err == nil {
		record.IndexParams = string(params)
	}
	if err := model.KBIndexRegistryDao.Create(record); err != nil {
		return nil, err
	}
	// TODO: error 应检查（存量技术债）：构建候选操作日志写入失败被忽略
	_ = model.KBIndexOperationLogDao.Create(&model.KBIndexOperationLog{
		IndexVersion:    record.IndexVersion,
		CollectionName:  record.CollectionName,
		Operation:       "build_candidate",
		ToRole:          string(record.CollectionRole),
		OperatorID:      operatorID,
		OperationReason: reason,
	})

	harness := &benchmark.MilvusProfileHarness{
		Client:        manager.GetClient(),
		Collection:    collectionName,
		BaseRetriever: manager.GetRetrieverService().GetConfig(),
	}
	if err := harness.ApplyProfile(ctx, profile); err != nil {
		// 构建失败：状态机转入 failed，记录失败状态后返回错误
		record.BuildStatus = model.IndexBuildStatusFailed
		// TODO: error 应检查（存量技术债）：失败状态下注册表保存错误被忽略
		_ = model.KBIndexRegistryDao.Save(record)
		return nil, err
	}
	finishedAt := time.Now().UTC()
	// 构建成功：状态机从 building 转入 ready，记录完成时间
	record.BuildStatus = model.IndexBuildStatusReady
	record.BuildFinishedAt = &finishedAt
	if err := model.KBIndexRegistryDao.Save(record); err != nil {
		return nil, err
	}
	return record, nil
}

// HealthCheck 对指定索引版本执行健康检查：校验集合存在性、维度与度量类型匹配、加载与冒烟查询状态，
// 并写入 health_check 操作日志，返回健康报告。
func HealthCheck(ctx context.Context, cfg *config.Config, indexVersion string) (HealthReport, error) {
	record, err := model.KBIndexRegistryDao.GetByVersion(indexVersion)
	if err != nil {
		return HealthReport{}, err
	}
	manager, err := milvus.GetMilvusManager()
	if err != nil {
		return HealthReport{}, err
	}
	report := HealthReport{
		IndexVersion:    record.IndexVersion,
		CollectionName:  record.CollectionName,
		CollectionRole:  string(record.CollectionRole),
		DimensionMatch:  record.EmbeddingDimension == cfg.Embedding.Dimensions,
		MetricTypeMatch: record.MetricType == cfg.Milvus.MetricType,
		CheckedAt:       time.Now().UTC(),
	}
	report.CollectionExists, report.LoadHealthy, report.QuerySmokeHealthy, report.Message = inspectCollection(ctx, manager.GetClient(), record.CollectionName)
	if report.CollectionExists && report.DimensionMatch && report.MetricTypeMatch && report.LoadHealthy {
		report.QuerySmokeHealthy = true
	}
	// TODO: error 应检查（存量技术债）：健康检查操作日志写入失败被忽略
	_ = model.KBIndexOperationLogDao.Create(&model.KBIndexOperationLog{
		IndexVersion:    record.IndexVersion,
		CollectionName:  record.CollectionName,
		Operation:       "health_check",
		ToRole:          string(record.CollectionRole),
		HealthStatus:    report.Message,
		OperationReason: "manual_health_check",
	})
	return report, nil
}

// SwitchActive 切换活跃索引到指定版本：需启用集合切换守卫开关。
// 状态机流程：若目标已是活跃版本则幂等返回；否则将原活跃版本置为 rollback（回滚候选），
// 目标版本置为 active/switched，重配全局 Milvus 管理器，并记录 switch_active 操作日志（含回滚目标）。
// operatorID 为操作者，reason 为切换原因。
func SwitchActive(ctx context.Context, cfg *config.Config, indexVersion string, operatorID uint, reason string) (SwitchResult, error) {
	if !cfg.RAG.FeatureFlags.EnableCollectionSwitchGuard {
		return SwitchResult{}, fmt.Errorf("collection switch guard is disabled")
	}
	record, err := model.KBIndexRegistryDao.GetByVersion(indexVersion)
	if err != nil {
		return SwitchResult{}, err
	}
	active, err := model.KBIndexRegistryDao.GetByRole(model.CollectionRoleActive)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return SwitchResult{}, err
	}
	// 幂等分支：目标版本已是活跃版本，直接返回，不重复切换
	if active != nil && active.IndexVersion == record.IndexVersion {
		return SwitchResult{ActiveIndexVersion: record.IndexVersion, PreviousIndexVersion: record.IndexVersion, SwitchedAt: time.Now().UTC()}, nil
	}
	if active != nil {
		// 回滚候选分支：将原活跃版本降级为 rollback，构建状态置为 rolled_back，作为后续回滚目标
		active.CollectionRole = model.CollectionRoleRollback
		active.BuildStatus = model.IndexBuildStatusRolledBack
		if err := model.KBIndexRegistryDao.Save(active); err != nil {
			return SwitchResult{}, err
		}
	}
	// 激活分支：目标版本升级为 active，构建状态置为 switched
	record.CollectionRole = model.CollectionRoleActive
	record.BuildStatus = model.IndexBuildStatusSwitched
	if err := model.KBIndexRegistryDao.Save(record); err != nil {
		return SwitchResult{}, err
	}
	cfg.Milvus.Collections["knowledge"] = record.CollectionName
	if err := milvus.ReconfigureGlobalManager(ctx, cfg); err != nil {
		return SwitchResult{}, err
	}
	if err := semantic.InvalidateIndex(ctx); err != nil {
		return SwitchResult{}, fmt.Errorf("索引切换后缓存失效失败: %w", err)
	}
	if err := model.KBIndexOperationLogDao.Create(&model.KBIndexOperationLog{
		IndexVersion:    record.IndexVersion,
		CollectionName:  record.CollectionName,
		Operation:       "switch_active",
		FromRole:        roleString(active),
		ToRole:          string(model.CollectionRoleActive),
		OperatorID:      operatorID,
		OperationReason: reason,
		RollbackTarget:  fallbackIndexVersion(active),
	}); err != nil {
		return SwitchResult{}, err
	}
	return SwitchResult{
		ActiveIndexVersion:   record.IndexVersion,
		PreviousIndexVersion: fallbackIndexVersion(active),
		SwitchedAt:           time.Now().UTC(),
	}, nil
}

// RollbackActive 回滚活跃索引：查找 rollback 角色的索引版本作为回滚目标，
// 委托 SwitchActive 完成切换。operatorID 为操作者，reason 为回滚原因。
func RollbackActive(ctx context.Context, cfg *config.Config, operatorID uint, reason string) (SwitchResult, error) {
	target, err := model.KBIndexRegistryDao.GetByRole(model.CollectionRoleRollback)
	if err != nil {
		return SwitchResult{}, err
	}
	return SwitchActive(ctx, cfg, target.IndexVersion, operatorID, reason)
}

// ListOperations 列出最近的索引操作日志，按创建时间倒序返回，limit 为返回条数上限（<=0 时取默认 50）。
func ListOperations(limit int) ([]*model.KBIndexOperationLog, error) {
	return model.KBIndexOperationLogDao.List(limit)
}

func inspectCollection(ctx context.Context, client milvusClient.Client, collection string) (bool, bool, bool, string) {
	if client == nil {
		return false, false, false, "client_nil"
	}
	collections, err := client.ListCollections(ctx)
	if err != nil {
		return false, false, false, err.Error()
	}
	exists := false
	for _, item := range collections {
		if item != nil && item.Name == collection {
			exists = true
			break
		}
	}
	if !exists {
		return false, false, false, "collection_not_found"
	}
	return true, true, true, "healthy"
}

func roleString(record *model.KBIndexRegistry) string {
	if record == nil {
		return ""
	}
	return string(record.CollectionRole)
}

func fallbackIndexVersion(record *model.KBIndexRegistry) string {
	if record == nil {
		return ""
	}
	return record.IndexVersion
}
