package persistence

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"interview-agents/internal/contexts/evaluation/domain"
)

// 以下自定义类型实现 GORM 的 Value/Scan 接口，使用 JSON 序列化，仅依赖 domain 类型。

type strategyProfileList []domain.StrategyProfile

func (p strategyProfileList) Value() (driver.Value, error) {
	return marshalJSONValue([]domain.StrategyProfile(p))
}

func (p *strategyProfileList) Scan(value interface{}) error {
	var items []domain.StrategyProfile
	if err := scanJSONValue(value, &items); err != nil {
		return err
	}
	*p = strategyProfileList(items)
	return nil
}

type gateThresholdsValue domain.GateThresholds

func (g gateThresholdsValue) Value() (driver.Value, error) {
	return marshalJSONValue(domain.GateThresholds(g))
}

func (g *gateThresholdsValue) Scan(value interface{}) error {
	var thresholds domain.GateThresholds
	switch v := value.(type) {
	case nil:
		*g = gateThresholdsValue(domain.GateThresholds{})
		return nil
	case []byte:
		if len(v) == 0 {
			*g = gateThresholdsValue(domain.GateThresholds{})
			return nil
		}
		if err := json.Unmarshal(v, &thresholds); err != nil {
			return err
		}
	case string:
		if strings.TrimSpace(v) == "" {
			*g = gateThresholdsValue(domain.GateThresholds{})
			return nil
		}
		if err := json.Unmarshal([]byte(v), &thresholds); err != nil {
			return err
		}
	default:
		return fmt.Errorf("unsupported gate thresholds storage type %T", value)
	}
	*g = gateThresholdsValue(thresholds)
	return nil
}

type citationTargetList []domain.CitationTarget

func (c citationTargetList) Value() (driver.Value, error) {
	return marshalJSONValue([]domain.CitationTarget(c))
}

func (c *citationTargetList) Scan(value interface{}) error {
	var items []domain.CitationTarget
	if err := scanJSONValue(value, &items); err != nil {
		return err
	}
	*c = citationTargetList(items)
	return nil
}

type jsonStringList []string

func (s jsonStringList) Value() (driver.Value, error) {
	return marshalJSONValue([]string(s))
}

func (s *jsonStringList) Scan(value interface{}) error {
	var items []string
	if err := scanJSONValue(value, &items); err != nil {
		return err
	}
	*s = jsonStringList(items)
	return nil
}

func (s jsonStringList) Contains(target string) bool {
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

type jsonUint64List []uint64

func (u jsonUint64List) Value() (driver.Value, error) {
	return marshalJSONValue([]uint64(u))
}

func (u *jsonUint64List) Scan(value interface{}) error {
	var items []uint64
	if err := scanJSONValue(value, &items); err != nil {
		return err
	}
	*u = jsonUint64List(items)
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

// EvalRunPO 评估运行的 GORM 持久化对象。
type EvalRunPO struct {
	ID               uint64              `json:"id" gorm:"primaryKey;autoIncrement"`
	TenantID         uint64              `json:"tenant_id" gorm:"index;not null"`
	RunID            string              `json:"run_id" gorm:"size:64;uniqueIndex;not null"`
	DatasetID        uint64              `json:"dataset_id" gorm:"index;not null"`
	DatasetVersion   int                 `json:"dataset_version" gorm:"not null;default:1"`
	ScheduleID       *uint64             `json:"schedule_id" gorm:"index"`
	BaselineProfile  string              `json:"baseline_profile" gorm:"size:128;not null"`
	CandidateProfile string              `json:"candidate_profile" gorm:"size:128;not null"`
	Profiles         strategyProfileList `json:"profiles,omitempty" gorm:"type:text"`
	GateThresholds   gateThresholdsValue `json:"gate_thresholds" gorm:"type:text"`
	Status           string              `json:"status" gorm:"size:20;not null;default:'pending';index"`
	Progress         int                 `json:"progress" gorm:"default:0"`
	CaseTotal        int                 `json:"case_total" gorm:"default:0"`
	CaseFinished     int                 `json:"case_finished" gorm:"default:0"`
	ReportPath       string              `json:"report_path" gorm:"size:1000"`
	ErrorMsg         string              `json:"error_msg" gorm:"size:2000"`
	CreatedBy        uint                `json:"created_by" gorm:"index;not null"`
	StartedAt        *time.Time          `json:"started_at"`
	FinishedAt       *time.Time          `json:"finished_at"`
	CreatedAt        time.Time           `json:"created_at" gorm:"autoCreateTime:milli"`
	UpdatedAt        time.Time           `json:"updated_at" gorm:"autoUpdateTime:milli"`
}

func (EvalRunPO) TableName() string {
	return "kb_eval_run"
}

// EvalDatasetPO 评估数据集的 GORM 持久化对象。
type EvalDatasetPO struct {
	ID                  uint64     `json:"id" gorm:"primaryKey;autoIncrement"`
	TenantID            uint64     `json:"tenant_id" gorm:"index;not null"`
	Version             int        `json:"version" gorm:"not null;default:1"`
	ParentID            *uint64    `json:"parent_dataset_id" gorm:"index"`
	Name                string     `json:"name" gorm:"size:255;not null;index"`
	Description         string     `json:"description" gorm:"size:1000"`
	CoverageDescription string     `json:"coverage_description" gorm:"size:2000"`
	Purpose             string     `json:"purpose" gorm:"size:32;not null;default:'regression';index"`
	KbID                *uint64    `json:"kb_id" gorm:"index"`
	CaseCount           int        `json:"case_count" gorm:"default:0"`
	Status              string     `json:"status" gorm:"size:20;not null;default:'draft';index"`
	CreatedBy           uint       `json:"created_by" gorm:"index;not null"`
	LastValidatedAt     *time.Time `json:"last_validated_at"`
	CreatedAt           time.Time  `json:"created_at" gorm:"autoCreateTime:milli"`
	UpdatedAt           time.Time  `json:"updated_at" gorm:"autoUpdateTime:milli"`
}

type EvalSchedulePO struct {
	ID              uint64     `gorm:"primaryKey;autoIncrement"`
	TenantID        uint64     `gorm:"index;not null"`
	DatasetID       uint64     `gorm:"index;not null"`
	Status          string     `gorm:"size:20;index;not null"`
	IntervalSeconds int        `gorm:"not null"`
	MaxRetries      int        `gorm:"not null;default:3"`
	RetryCount      int        `gorm:"not null;default:0"`
	NextRunAt       time.Time  `gorm:"index;not null"`
	LeaseOwner      string     `gorm:"size:128"`
	LeaseUntil      *time.Time `gorm:"index"`
	LastRunID       string     `gorm:"size:64"`
	LastError       string     `gorm:"size:2000"`
	CreatedAt       time.Time  `gorm:"autoCreateTime:milli"`
	UpdatedAt       time.Time  `gorm:"autoUpdateTime:milli"`
}

func (EvalSchedulePO) TableName() string { return "kb_eval_schedule" }

type QualityAlertPO struct {
	ID        uint64    `gorm:"primaryKey;autoIncrement"`
	TenantID  uint64    `gorm:"index;not null"`
	DedupeKey string    `gorm:"size:255;uniqueIndex;not null"`
	RunID     string    `gorm:"size:64;index;not null"`
	Severity  string    `gorm:"size:20;not null"`
	Status    string    `gorm:"size:20;index;not null"`
	Summary   string    `gorm:"size:2000"`
	CreatedAt time.Time `gorm:"autoCreateTime:milli"`
	UpdatedAt time.Time `gorm:"autoUpdateTime:milli"`
}

func (QualityAlertPO) TableName() string { return "kb_eval_quality_alert" }

func (EvalDatasetPO) TableName() string {
	return "kb_eval_dataset"
}

// JudgeResultPO 保存绑定 Judge 与黄金集版本的影子校准事实。
type JudgeResultPO struct {
	ID                   uint64    `gorm:"primaryKey;autoIncrement"`
	TenantID             uint64    `gorm:"not null;uniqueIndex:uk_judge_result_scope,priority:1"`
	RunID                string    `gorm:"size:64;not null;uniqueIndex:uk_judge_result_scope,priority:2"`
	CaseID               string    `gorm:"size:128;not null;uniqueIndex:uk_judge_result_scope,priority:3"`
	JudgeVersion         string    `gorm:"size:128;not null;uniqueIndex:uk_judge_result_scope,priority:4"`
	GoldenDatasetID      uint64    `gorm:"not null;index"`
	GoldenDatasetVersion int       `gorm:"not null"`
	Score                float64   `gorm:"not null"`
	Reason               string    `gorm:"size:2000"`
	Status               string    `gorm:"size:24;not null;index"`
	FallbackMetrics      string    `gorm:"type:text"`
	ManualReviewRequired bool      `gorm:"not null"`
	ErrorMessage         string    `gorm:"size:1000"`
	CreatedAt            time.Time `gorm:"autoCreateTime:milli"`
}

func (JudgeResultPO) TableName() string { return "kb_eval_judge_result" }

// EvalCasePO 评估用例的 GORM 持久化对象。
type EvalCasePO struct {
	ID               uint64             `json:"id" gorm:"primaryKey;autoIncrement"`
	DatasetID        uint64             `json:"dataset_id" gorm:"uniqueIndex:idx_kb_eval_case_dataset_key;index;not null"`
	CaseKey          string             `json:"case_key" gorm:"size:128;uniqueIndex:idx_kb_eval_case_dataset_key;not null"`
	Query            string             `json:"query" gorm:"size:4000;not null"`
	TopK             int                `json:"top_k" gorm:"not null"`
	RelevantIDs      jsonStringList     `json:"relevant_ids" gorm:"type:text"`
	CitationTargets  citationTargetList `json:"citation_targets" gorm:"type:text"`
	QueryType        string             `json:"query_type" gorm:"size:64;index"`
	Tags             jsonStringList     `json:"tags" gorm:"type:text"`
	KBIDs            jsonUint64List     `json:"kb_ids" gorm:"type:text"`
	Collection       string             `json:"collection" gorm:"size:255"`
	Notes            string             `json:"notes" gorm:"size:2000"`
	ValidationStatus string             `json:"validation_status" gorm:"size:20;not null;default:'unchecked';index"`
	ValidationErrors jsonStringList     `json:"validation_errors" gorm:"type:text"`
	CreatedAt        time.Time          `json:"created_at" gorm:"autoCreateTime:milli"`
	UpdatedAt        time.Time          `json:"updated_at" gorm:"autoUpdateTime:milli"`
}

func (EvalCasePO) TableName() string {
	return "kb_eval_case"
}

func normalizeEvalCasePO(evalCase *EvalCasePO) {
	if evalCase == nil {
		return
	}
	if evalCase.RelevantIDs == nil {
		evalCase.RelevantIDs = jsonStringList{}
	}
	if evalCase.CitationTargets == nil {
		evalCase.CitationTargets = citationTargetList{}
	}
	if evalCase.Tags == nil {
		evalCase.Tags = jsonStringList{}
	}
	if evalCase.KBIDs == nil {
		evalCase.KBIDs = jsonUint64List{}
	}
	if evalCase.ValidationErrors == nil {
		evalCase.ValidationErrors = jsonStringList{}
	}
}
