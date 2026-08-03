// kb_eval_dataset.go 定义评估数据集的 GORM 模型、状态枚举与 DAO，
// 是检索评测的数据集管理核心数据结构，承载用例集合与状态流转。
package model

import (
	"strings"
	"time"

	"gorm.io/gorm"
)

// KBEvalDatasetStatus 评估数据集状态类型。
type KBEvalDatasetStatus string

// 评估数据集状态常量：draft（草稿）、ready（就绪）、invalid（无效）、archived（已归档）。
const (
	KBEvalDatasetStatusDraft    KBEvalDatasetStatus = "draft"
	KBEvalDatasetStatusReady    KBEvalDatasetStatus = "ready"
	KBEvalDatasetStatusInvalid  KBEvalDatasetStatus = "invalid"
	KBEvalDatasetStatusArchived KBEvalDatasetStatus = "archived"
)

// KBEvalDatasetDao 评估数据集的全局 DAO 实例。
var KBEvalDatasetDao _KBEvalDataset

// KBEvalDatasetListFilter 评估数据集列表过滤条件，支持按知识库、状态与关键词筛选并分页。
type KBEvalDatasetListFilter struct {
	KBID     *uint64
	Status   *KBEvalDatasetStatus
	Keyword  *string
	Page     int
	PageSize int
}

type (
	// _KBEvalDataset 评估数据集的 DAO 类型，封装 kb_eval_dataset 表的读写。
	_KBEvalDataset struct{}
	// KBEvalDataset 评估数据集模型，记录名称、关联知识库、用例数量与状态。
	KBEvalDataset  struct {
		ID                  uint64              `json:"id" gorm:"primaryKey;autoIncrement"`
		TenantID            uint64              `json:"tenant_id" gorm:"index;not null"`
		Version             int                 `json:"version" gorm:"not null;default:1"`
		ParentID            *uint64             `json:"parent_dataset_id" gorm:"index"`
		Name                string              `json:"name" gorm:"size:255;not null;index"`
		Description         string              `json:"description" gorm:"size:1000"`
		CoverageDescription string              `json:"coverage_description" gorm:"size:2000"`
		KbID                *uint64             `json:"kb_id" gorm:"index"`
		CaseCount           int                 `json:"case_count" gorm:"default:0"`
		Status              KBEvalDatasetStatus `json:"status" gorm:"size:20;not null;default:'draft';index"`
		CreatedBy           uint                `json:"created_by" gorm:"index;not null"`
		LastValidatedAt     *time.Time          `json:"last_validated_at"`
		CreatedAt           time.Time           `json:"created_at" gorm:"autoCreateTime:milli"`
		UpdatedAt           time.Time           `json:"updated_at" gorm:"autoUpdateTime:milli"`
	}
)

// TableName 指定 KBEvalDataset 对应的数据库表名。
func (KBEvalDataset) TableName() string {
	return "kb_eval_dataset"
}

// ParseKBEvalDatasetStatus 解析原始字符串为评估数据集状态，非法取值返回 ok=false。
func ParseKBEvalDatasetStatus(raw string) (KBEvalDatasetStatus, bool) {
	status := KBEvalDatasetStatus(strings.TrimSpace(raw))
	switch status {
	case KBEvalDatasetStatusDraft,
		KBEvalDatasetStatusReady,
		KBEvalDatasetStatusInvalid,
		KBEvalDatasetStatusArchived:
		return status, true
	default:
		return "", false
	}
}

// Create 写入一条评估数据集记录。
func (d *_KBEvalDataset) Create(dataset *KBEvalDataset) error {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	return getDB().Create(dataset).Error
}

// GetByID 按主键 ID 查询评估数据集。
func (d *_KBEvalDataset) GetByID(id uint64) (*KBEvalDataset, error) {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	var dataset KBEvalDataset
	if err := getDB().Where("id = ?", id).First(&dataset).Error; err != nil {
		return nil, err
	}
	return &dataset, nil
}

// ListWithFilter 按过滤条件分页查询评估数据集，返回列表与总数。
func (d *_KBEvalDataset) ListWithFilter(filter KBEvalDatasetListFilter) ([]*KBEvalDataset, int64, error) {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	if filter.Page <= 0 {
		filter.Page = 1
	}
	if filter.PageSize <= 0 {
		filter.PageSize = 10
	}

	var list []*KBEvalDataset
	var total int64

	query := applyKBEvalDatasetFilters(getDB().Model(&KBEvalDataset{}), filter)
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	if err := query.Offset((filter.Page - 1) * filter.PageSize).
		Limit(filter.PageSize).
		Order("updated_at DESC").
		Find(&list).Error; err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

// UpdateByID 按主键 ID 更新评估数据集的指定字段，updates 为空时不执行更新。
func (d *_KBEvalDataset) UpdateByID(id uint64, updates map[string]interface{}) error {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	if len(updates) == 0 {
		return nil
	}
	return getDB().Model(&KBEvalDataset{}).Where("id = ?", id).Updates(updates).Error
}

// UpdateCaseCount 更新指定评估数据集的用例数量。
func (d *_KBEvalDataset) UpdateCaseCount(id uint64, caseCount int) error {
	return d.UpdateByID(id, map[string]interface{}{"case_count": caseCount})
}

// UpdateStatus 更新评估数据集的状态。
func (d *_KBEvalDataset) UpdateStatus(id uint64, status KBEvalDatasetStatus) error {
	return d.UpdateByID(id, map[string]interface{}{"status": status})
}

func applyKBEvalDatasetFilters(query *gorm.DB, filter KBEvalDatasetListFilter) *gorm.DB {
	if filter.KBID != nil {
		query = query.Where("kb_id = ?", *filter.KBID)
	}
	if filter.Status != nil {
		query = query.Where("status = ?", *filter.Status)
	}
	if filter.Keyword != nil {
		keyword := strings.TrimSpace(*filter.Keyword)
		if keyword != "" {
			query = query.Where("name LIKE ? OR description LIKE ?", "%"+keyword+"%", "%"+keyword+"%")
		}
	}
	return query
}
