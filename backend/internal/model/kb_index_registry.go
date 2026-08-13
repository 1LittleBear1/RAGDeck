package model

import (
	"time"
)

// KBIndexRegistryDao 索引注册表的全局 DAO 实例。
var KBIndexRegistryDao _KBIndexRegistry

// CollectionRole 集合角色类型，标识索引在切换状态机中的角色。
type CollectionRole string

// 集合角色常量：active（活跃）、candidate（候选）、standby（待命）、rollback（回滚候选）、deprecated（已废弃）。
const (
	CollectionRoleActive     CollectionRole = "active"
	CollectionRoleCandidate  CollectionRole = "candidate"
	CollectionRoleStandby    CollectionRole = "standby"
	CollectionRoleRollback   CollectionRole = "rollback"
	CollectionRoleDeprecated CollectionRole = "deprecated"
)

// IndexBuildStatus 索引构建状态类型。
type IndexBuildStatus string

// 索引构建状态常量：pending（待构建）、building（构建中）、ready（就绪）、failed（失败）、switched（已切换）、rolled_back（已回滚）。
const (
	IndexBuildStatusPending    IndexBuildStatus = "pending"
	IndexBuildStatusBuilding   IndexBuildStatus = "building"
	IndexBuildStatusReady      IndexBuildStatus = "ready"
	IndexBuildStatusFailed     IndexBuildStatus = "failed"
	IndexBuildStatusSwitched   IndexBuildStatus = "switched"
	IndexBuildStatusRolledBack IndexBuildStatus = "rolled_back"
)

type (
	// _KBIndexRegistry 索引注册表的 DAO 类型，封装 kb_index_registry 表的读写。
	_KBIndexRegistry struct{}
	// KBIndexRegistry 索引注册表模型，记录索引版本、集合名、角色、Embedding 与度量配置、构建状态与时间。
	KBIndexRegistry  struct {
		ID                 uint64           `json:"id" gorm:"primaryKey;autoIncrement"`
		IndexVersion       string           `json:"index_version" gorm:"uniqueIndex;size:128;not null"`
		CollectionName     string           `json:"collection_name" gorm:"size:255;index;not null"`
		CollectionRole     CollectionRole   `json:"collection_role" gorm:"size:32;index;not null"`
		EmbeddingModel     string           `json:"embedding_model" gorm:"size:255"`
		EmbeddingDimension int              `json:"embedding_dimension"`
		MetricType         string           `json:"metric_type" gorm:"size:64"`
		IndexType          string           `json:"index_type" gorm:"size:64"`
		IndexParams        string           `json:"index_params" gorm:"type:text"`
		BuildStatus        IndexBuildStatus `json:"build_status" gorm:"size:32;index;not null"`
		BuildStartedAt     *time.Time       `json:"build_started_at"`
		BuildFinishedAt    *time.Time       `json:"build_finished_at"`
		CreatedBy          string           `json:"created_by" gorm:"size:128"`
		CreatedAt          time.Time        `json:"created_at" gorm:"autoCreateTime:milli;index"`
		UpdatedAt          time.Time        `json:"updated_at" gorm:"autoUpdateTime:milli"`
	}
)

// TableName 指定 KBIndexRegistry 对应的数据库表名。
func (KBIndexRegistry) TableName() string {
	return "kb_index_registry"
}

// Create 写入一条索引注册记录。
func (d *_KBIndexRegistry) Create(record *KBIndexRegistry) error {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	return getDB().Create(record).Error
}

// Save 保存索引注册记录（存在则更新，不存在则插入）。
func (d *_KBIndexRegistry) Save(record *KBIndexRegistry) error {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	return getDB().Save(record).Error
}

// List 查询全部索引注册记录，按更新时间倒序返回。
func (d *_KBIndexRegistry) List() ([]*KBIndexRegistry, error) {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	var records []*KBIndexRegistry
	err := getDB().Model(&KBIndexRegistry{}).Order("updated_at DESC").Find(&records).Error
	return records, err
}

// GetByVersion 按索引版本号查询单条索引注册记录。
func (d *_KBIndexRegistry) GetByVersion(indexVersion string) (*KBIndexRegistry, error) {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	var record KBIndexRegistry
	if err := getDB().Where("index_version = ?", indexVersion).First(&record).Error; err != nil {
		return nil, err
	}
	return &record, nil
}

// GetByRole 按集合角色查询最近更新的单条索引注册记录（按 updated_at 倒序取首条）。
func (d *_KBIndexRegistry) GetByRole(role CollectionRole) (*KBIndexRegistry, error) {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	var record KBIndexRegistry
	if err := getDB().Where("collection_role = ?", role).Order("updated_at DESC").First(&record).Error; err != nil {
		return nil, err
	}
	return &record, nil
}
