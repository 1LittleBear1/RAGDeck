package model

import (
	"context"
	"time"
)

// KBKnowledgeBaseStatus 知识库状态类型。
type KBKnowledgeBaseStatus string

// 知识库状态常量：active（启用）、disabled（禁用）。
const (
	KBKnowledgeBaseStatusActive   KBKnowledgeBaseStatus = "active"
	KBKnowledgeBaseStatusDisabled KBKnowledgeBaseStatus = "disabled"
)

// KBKnowledgeBaseDao 知识库的全局 DAO 实例。
var KBKnowledgeBaseDao _KBKnowledgeBase

type (
	// _KBKnowledgeBase 知识库的 DAO 类型，封装 kb_knowledge_base 表的读写。
	_KBKnowledgeBase struct{}
	// KBKnowledgeBase 知识库模型，记录租户/用户归属、名称、描述、向量集合与状态。
	KBKnowledgeBase struct {
		ID               uint64                `json:"id" gorm:"primaryKey;autoIncrement"`
		TenantID         uint64                `json:"tenant_id" gorm:"index"`
		UserID           uint                  `json:"user_id" gorm:"index;not null"`
		Name             string                `json:"name" gorm:"size:255;not null"`
		Description      string                `json:"description" gorm:"size:1000"`
		VectorCollection string                `json:"vector_collection" gorm:"size:255;index"`
		Status           KBKnowledgeBaseStatus `json:"status" gorm:"size:20;not null;default:'active';index"`
		CreatedAt        time.Time             `json:"created_at" gorm:"autoCreateTime:milli"`
		UpdatedAt        time.Time             `json:"updated_at" gorm:"autoUpdateTime:milli"`
	}
)

// TableName 指定 KBKnowledgeBase 对应的数据库表名。
func (KBKnowledgeBase) TableName() string {
	return "kb_knowledge_base"
}

// Create 写入一条知识库记录。
func (d *_KBKnowledgeBase) Create(kb *KBKnowledgeBase) error {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	return getDB().Create(kb).Error
}

// GetByID 按主键 ID 查询单条知识库记录。
func (d *_KBKnowledgeBase) GetByID(id uint64) (*KBKnowledgeBase, error) {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	var kb KBKnowledgeBase
	err := getDB().Where("id = ?", id).First(&kb).Error
	if err != nil {
		return nil, err
	}
	return &kb, nil
}

// GetByUserIDAndName 按用户 ID 与名称查询单条知识库记录（用于同一用户下的重名校验）。
func (d *_KBKnowledgeBase) GetByUserIDAndName(userID uint, name string) (*KBKnowledgeBase, error) {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	var kb KBKnowledgeBase
	err := getDB().Where("user_id = ? AND name = ?", userID, name).First(&kb).Error
	if err != nil {
		return nil, err
	}
	return &kb, nil
}

// GetByName 按名称查询单条知识库记录。
func (d *_KBKnowledgeBase) GetByName(name string) (*KBKnowledgeBase, error) {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	var kb KBKnowledgeBase
	err := getDB().Where("name = ?", name).First(&kb).Error
	if err != nil {
		return nil, err
	}
	return &kb, nil
}

// GetByVectorCollection 按向量集合名查询单条知识库记录。
func (d *_KBKnowledgeBase) GetByVectorCollection(collection string) (*KBKnowledgeBase, error) {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	var kb KBKnowledgeBase
	err := getDB().Where("vector_collection = ?", collection).First(&kb).Error
	if err != nil {
		return nil, err
	}
	return &kb, nil
}

// List 分页查询全部知识库，按创建时间倒序返回，返回列表与总数。
func (d *_KBKnowledgeBase) List(page, pageSize int) ([]*KBKnowledgeBase, int64, error) {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	var list []*KBKnowledgeBase
	var total int64

	query := getDB().Model(&KBKnowledgeBase{})
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	err := query.Offset((page - 1) * pageSize).
		Limit(pageSize).
		Order("created_at DESC").
		Find(&list).Error
	if err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

// ListByUserID 按用户 ID 分页查询知识库，按创建时间倒序返回，返回列表与总数。
func (d *_KBKnowledgeBase) ListByUserID(userID uint, page, pageSize int) ([]*KBKnowledgeBase, int64, error) {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	var list []*KBKnowledgeBase
	var total int64

	query := getDB().Model(&KBKnowledgeBase{}).Where("user_id = ?", userID)
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	err := query.Offset((page - 1) * pageSize).
		Limit(pageSize).
		Order("created_at DESC").
		Find(&list).Error
	if err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

// ListByIDs 按 ID 列表批量查询知识库，空列表返回空切片。
func (d *_KBKnowledgeBase) ListByIDs(ids []uint64) ([]*KBKnowledgeBase, error) {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	if len(ids) == 0 {
		return []*KBKnowledgeBase{}, nil
	}

	var list []*KBKnowledgeBase
	if err := getDB().Where("id IN ?", ids).Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

// ListIDsByStatus 按状态查询知识库 ID 列表，status 为空时查询全部。
func (d *_KBKnowledgeBase) ListIDsByStatus(status KBKnowledgeBaseStatus) ([]uint64, error) {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}

	ids := make([]uint64, 0)
	query := getDB().Model(&KBKnowledgeBase{})
	if status != "" {
		query = query.Where("status = ?", status)
	}
	if err := query.Pluck("id", &ids).Error; err != nil {
		return nil, err
	}
	return ids, nil
}

// SetKnowledgeBaseInvalidator 在启动时注入知识库绑定及启停状态变更通知。
func SetKnowledgeBaseInvalidator(fn func(context.Context, uint64, uint64) error) { notifyKBChange = fn }

var notifyKBChange func(context.Context, uint64, uint64) error

// UpdateByID 按主键 ID 更新知识库的指定字段，updates 为空时不执行更新。
func (d *_KBKnowledgeBase) UpdateByID(id uint64, updates map[string]interface{}) error {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	if len(updates) == 0 {
		return nil
	}
	_, statusChanged := updates["status"]
	_, bindingChanged := updates["vector_collection"]
	if notifyKBChange == nil || !(statusChanged || bindingChanged) {
		return getDB().Model(&KBKnowledgeBase{}).Where("id = ?", id).Updates(updates).Error
	}
	kb, err := d.GetByID(id)
	if err != nil {
		return err
	}
	if err := getDB().Model(&KBKnowledgeBase{}).Where("id = ?", id).Updates(updates).Error; err != nil {
		return err
	}
	return notifyKBChange(context.Background(), kb.TenantID, id)
}

// DeleteByID 按主键 ID 物理删除知识库记录。
func (d *_KBKnowledgeBase) DeleteByID(id uint64) error {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	return getDB().Where("id = ?", id).Delete(&KBKnowledgeBase{}).Error
}

// Count 统计知识库总记录数。
func (d *_KBKnowledgeBase) Count() (int64, error) {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	var count int64
	err := getDB().Model(&KBKnowledgeBase{}).Count(&count).Error
	return count, err
}
