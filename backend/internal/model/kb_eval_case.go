package model

// 保留说明（第三轮 Wave 1 归属处置）：
// KBEvalCase 及其 DAO 仍被 api/handler/kb 多个 handler 与 internal/repository/database.go
// 直接引用，作为 GORM 持久化模型承担 kb_eval_case 表的读写。
// evaluation 上下文已在其 infrastructure/persistence 中定义 EvalCasePO 映射同一张表，
// 后续若将 handler 切换到 evaluation 上下文的 PO 类型，可再删除本文件。
// 第三轮 Wave 1 范围为"休眠代码删除"，本文件仍被活跃引用，故明确保留。

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
)

// CitationTarget 表示评估用例期望命中的引用目标，与 evaluation.CitationTarget 保持序列化兼容。
type CitationTarget struct {
	DocumentID uint64 `json:"document_id,omitempty"`
	ChunkID    string `json:"chunk_id,omitempty"`
	FileName   string `json:"file_name,omitempty"`
}

// KBEvalCaseValidationStatus 评估用例校验状态类型。
type KBEvalCaseValidationStatus string

// 评估用例校验状态常量：valid（有效）、invalid（无效）、unchecked（未校验）。
const (
	KBEvalCaseValidationStatusValid     KBEvalCaseValidationStatus = "valid"
	KBEvalCaseValidationStatusInvalid   KBEvalCaseValidationStatus = "invalid"
	KBEvalCaseValidationStatusUnchecked KBEvalCaseValidationStatus = "unchecked"
)

// KBEvalCaseDao 评估用例的全局 DAO 实例。
var KBEvalCaseDao _KBEvalCase

type StringList []string
type Uint64List []uint64
type CitationTargetList []CitationTarget

// KBEvalCaseListFilter 评估用例列表过滤条件，支持按查询类型、标签、校验状态与关键词筛选并分页。
type KBEvalCaseListFilter struct {
	DatasetID        uint64
	QueryType        *string
	Tag              *string
	ValidationStatus *KBEvalCaseValidationStatus
	Keyword          *string
	Page             int
	PageSize         int
}

type (
	// _KBEvalCase 评估用例的 DAO 类型，封装 kb_eval_case 表的读写。
	_KBEvalCase struct{}
	// KBEvalCase 评估用例模型，记录查询、相关 ID、引用目标、标签与校验状态。
	KBEvalCase  struct {
		ID               uint64                     `json:"id" gorm:"primaryKey;autoIncrement"`
		DatasetID        uint64                     `json:"dataset_id" gorm:"uniqueIndex:idx_kb_eval_case_dataset_key;index;not null"`
		CaseKey          string                     `json:"case_key" gorm:"size:128;uniqueIndex:idx_kb_eval_case_dataset_key;not null"`
		Query            string                     `json:"query" gorm:"size:4000;not null"`
		TopK             int                        `json:"top_k" gorm:"not null"`
		RelevantIDs      StringList                 `json:"relevant_ids" gorm:"type:text"`
		CitationTargets  CitationTargetList         `json:"citation_targets" gorm:"type:text"`
		QueryType        string                     `json:"query_type" gorm:"size:64;index"`
		Tags             StringList                 `json:"tags" gorm:"type:text"`
		KBIDs            Uint64List                 `json:"kb_ids" gorm:"type:text"`
		Collection       string                     `json:"collection" gorm:"size:255"`
		Notes            string                     `json:"notes" gorm:"size:2000"`
		ValidationStatus KBEvalCaseValidationStatus `json:"validation_status" gorm:"size:20;not null;default:'unchecked';index"`
		ValidationErrors StringList                 `json:"validation_errors" gorm:"type:text"`
		CreatedAt        time.Time                  `json:"created_at" gorm:"autoCreateTime:milli"`
		UpdatedAt        time.Time                  `json:"updated_at" gorm:"autoUpdateTime:milli"`
	}
)

// TableName 指定 KBEvalCase 对应的数据库表名。
func (KBEvalCase) TableName() string {
	return "kb_eval_case"
}

// ParseKBEvalCaseValidationStatus 解析原始字符串为评估用例校验状态，非法取值返回 ok=false。
func ParseKBEvalCaseValidationStatus(raw string) (KBEvalCaseValidationStatus, bool) {
	status := KBEvalCaseValidationStatus(strings.TrimSpace(raw))
	switch status {
	case KBEvalCaseValidationStatusValid,
		KBEvalCaseValidationStatusInvalid,
		KBEvalCaseValidationStatusUnchecked:
		return status, true
	default:
		return "", false
	}
}

// Create 写入一条评估用例记录，写入前规范化 nil 切片字段。
func (d *_KBEvalCase) Create(evalCase *KBEvalCase) error {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	normalizeEvalCase(evalCase)
	return getDB().Create(evalCase).Error
}

// GetByID 按主键 ID 查询评估用例，查询后规范化 nil 切片字段。
func (d *_KBEvalCase) GetByID(id uint64) (*KBEvalCase, error) {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	var evalCase KBEvalCase
	if err := getDB().Where("id = ?", id).First(&evalCase).Error; err != nil {
		return nil, err
	}
	normalizeEvalCase(&evalCase)
	return &evalCase, nil
}

// ExistsByDatasetIDAndCaseKey 判断指定数据集下是否已存在相同 caseKey 的用例。
func (d *_KBEvalCase) ExistsByDatasetIDAndCaseKey(datasetID uint64, caseKey string) (bool, error) {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	var count int64
	if err := getDB().Model(&KBEvalCase{}).
		Where("dataset_id = ? AND case_key = ?", datasetID, caseKey).
		Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// CountByDatasetID 统计指定数据集下的用例数量。
func (d *_KBEvalCase) CountByDatasetID(datasetID uint64) (int64, error) {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	var count int64
	if err := getDB().Model(&KBEvalCase{}).Where("dataset_id = ?", datasetID).Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

// ListAllByDatasetID 查询指定数据集下的全部用例，按创建时间正序返回。
func (d *_KBEvalCase) ListAllByDatasetID(datasetID uint64) ([]*KBEvalCase, error) {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	var list []*KBEvalCase
	if err := getDB().Where("dataset_id = ?", datasetID).
		Order("created_at ASC").
		Find(&list).Error; err != nil {
		return nil, err
	}
	for _, item := range list {
		normalizeEvalCase(item)
	}
	return list, nil
}

// ListWithFilter 按过滤条件分页查询评估用例，标签过滤在内存中执行，返回列表与总数。
func (d *_KBEvalCase) ListWithFilter(filter KBEvalCaseListFilter) ([]*KBEvalCase, int64, error) {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	if filter.Page <= 0 {
		filter.Page = 1
	}
	if filter.PageSize <= 0 {
		filter.PageSize = 20
	}

	query := getDB().Model(&KBEvalCase{}).Where("dataset_id = ?", filter.DatasetID)
	if filter.QueryType != nil {
		query = query.Where("query_type = ?", strings.TrimSpace(*filter.QueryType))
	}
	if filter.ValidationStatus != nil {
		query = query.Where("validation_status = ?", *filter.ValidationStatus)
	}
	if filter.Keyword != nil {
		keyword := strings.TrimSpace(*filter.Keyword)
		if keyword != "" {
			query = query.Where(
				"case_key LIKE ? OR query LIKE ? OR notes LIKE ?",
				"%"+keyword+"%",
				"%"+keyword+"%",
				"%"+keyword+"%",
			)
		}
	}

	var list []*KBEvalCase
	if err := query.Order("created_at DESC").Find(&list).Error; err != nil {
		return nil, 0, err
	}

	for _, item := range list {
		normalizeEvalCase(item)
	}

	if filter.Tag != nil {
		tag := strings.TrimSpace(*filter.Tag)
		if tag != "" {
			filtered := make([]*KBEvalCase, 0, len(list))
			for _, item := range list {
				if item.Tags.Contains(tag) {
					filtered = append(filtered, item)
				}
			}
			list = filtered
		}
	}

	total := int64(len(list))
	start := (filter.Page - 1) * filter.PageSize
	if start >= len(list) {
		return []*KBEvalCase{}, total, nil
	}
	end := start + filter.PageSize
	if end > len(list) {
		end = len(list)
	}
	return list[start:end], total, nil
}

// UpdateValidation 更新指定用例的校验状态与错误信息。
func (d *_KBEvalCase) UpdateValidation(datasetID uint64, caseID uint64, status KBEvalCaseValidationStatus, errors StringList) error {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	if errors == nil {
		errors = StringList{}
	}
	return getDB().Model(&KBEvalCase{}).
		Where("dataset_id = ? AND id = ?", datasetID, caseID).
		Updates(map[string]interface{}{
			"validation_status": status,
			"validation_errors": errors,
		}).Error
}

// Value 实现 driver.Valuer 接口，将字符串列表序列化为 JSON 写入数据库。
func (s StringList) Value() (driver.Value, error) {
	return marshalJSONValue([]string(s))
}

// Scan 实现 sql.Scanner 接口，从数据库读取 JSON 反序列化为字符串列表。
func (s *StringList) Scan(value interface{}) error {
	var items []string
	if err := scanJSONValue(value, &items); err != nil {
		return err
	}
	*s = StringList(items)
	return nil
}

// Contains 判断字符串列表中是否包含目标值（大小写不敏感）。
func (s StringList) Contains(target string) bool {
	target = strings.TrimSpace(target)
	if target == "" {
		return false
	}
	for _, item := range s {
		if strings.EqualFold(strings.TrimSpace(item), target) {
			return true
		}
	}
	return false
}

// Value 实现 driver.Valuer 接口，将无符号整数列表序列化为 JSON 写入数据库。
func (u Uint64List) Value() (driver.Value, error) {
	return marshalJSONValue([]uint64(u))
}

// Scan 实现 sql.Scanner 接口，从数据库读取 JSON 反序列化为无符号整数列表。
func (u *Uint64List) Scan(value interface{}) error {
	var items []uint64
	if err := scanJSONValue(value, &items); err != nil {
		return err
	}
	*u = Uint64List(items)
	return nil
}

// Contains 判断无符号整数列表中是否包含目标值。
func (u Uint64List) Contains(target uint64) bool {
	for _, item := range u {
		if item == target {
			return true
		}
	}
	return false
}

// Value 实现 driver.Valuer 接口，将引用目标列表序列化为 JSON 写入数据库。
func (c CitationTargetList) Value() (driver.Value, error) {
	return marshalJSONValue([]CitationTarget(c))
}

// Scan 实现 sql.Scanner 接口，从数据库读取 JSON 反序列化为引用目标列表。
func (c *CitationTargetList) Scan(value interface{}) error {
	var items []CitationTarget
	if err := scanJSONValue(value, &items); err != nil {
		return err
	}
	*c = CitationTargetList(items)
	return nil
}

func marshalJSONValue(value interface{}) (driver.Value, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	return string(data), nil
}

func scanJSONValue(value interface{}, target interface{}) error {
	switch v := value.(type) {
	case nil:
		return json.Unmarshal([]byte("[]"), target)
	case []byte:
		if len(v) == 0 {
			return json.Unmarshal([]byte("[]"), target)
		}
		return json.Unmarshal(v, target)
	case string:
		if strings.TrimSpace(v) == "" {
			return json.Unmarshal([]byte("[]"), target)
		}
		return json.Unmarshal([]byte(v), target)
	default:
		return fmt.Errorf("unsupported JSON storage type %T", value)
	}
}

func normalizeEvalCase(evalCase *KBEvalCase) {
	if evalCase == nil {
		return
	}
	if evalCase.RelevantIDs == nil {
		evalCase.RelevantIDs = StringList{}
	}
	if evalCase.CitationTargets == nil {
		evalCase.CitationTargets = CitationTargetList{}
	}
	if evalCase.Tags == nil {
		evalCase.Tags = StringList{}
	}
	if evalCase.KBIDs == nil {
		evalCase.KBIDs = Uint64List{}
	}
	if evalCase.ValidationErrors == nil {
		evalCase.ValidationErrors = StringList{}
	}
}

func applyEvalCasePagination(list []*KBEvalCase, page, pageSize int) ([]*KBEvalCase, int64) {
	total := int64(len(list))
	start := (page - 1) * pageSize
	if start >= len(list) {
		return []*KBEvalCase{}, total
	}
	end := start + pageSize
	if end > len(list) {
		end = len(list)
	}
	return list[start:end], total
}

func listEvalCasesByDataset(tx *gorm.DB, datasetID uint64) ([]*KBEvalCase, error) {
	var list []*KBEvalCase
	if err := tx.Where("dataset_id = ?", datasetID).Order("created_at ASC").Find(&list).Error; err != nil {
		return nil, err
	}
	for _, item := range list {
		normalizeEvalCase(item)
	}
	return list, nil
}
