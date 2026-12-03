package model

// 保留说明（第三轮 Wave 1 归属处置）：
// KBEvalRun 及其 DAO 仍被 api/handler/kb 多个 handler 与 internal/repository/database.go
// 直接引用，作为 GORM 持久化模型承担 kb_eval_run 表的读写。
// evaluation 上下文已在其 infrastructure/persistence 中定义 EvalRunPO 映射同一张表，
// 后续若将 handler 切换到 evaluation 上下文的 PO 类型，可再删除本文件。
// 第三轮 Wave 1 范围为"休眠代码删除"，本文件仍被活跃引用，故明确保留。

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// StrategyProfile 描述一次评估运行中检索策略的完整配置，
// 与 evaluation.StrategyProfile / domain.StrategyProfile 保持序列化兼容。
type StrategyProfile struct {
	RetrievalMode               string  `json:"retrieval_mode,omitempty"`
	EnableTreeNavigation        *bool   `json:"enable_tree_navigation,omitempty"`
	DomainProfile               string  `json:"strategy_profile,omitempty"`
	SkipRerank                  bool    `json:"skip_rerank,omitempty"`
	Name                        string  `json:"name"`
	Label                       string  `json:"label,omitempty"`
	Family                      string  `json:"family,omitempty"`
	SplitStrategy               string  `json:"split_strategy,omitempty"`
	SplitVersion                string  `json:"split_version,omitempty"`
	EmbeddingBuildStrategy      string  `json:"embedding_build_strategy,omitempty"`
	ContextVersion              string  `json:"context_version,omitempty"`
	ContextualEmbeddingEnabled  bool    `json:"contextual_embedding_enabled,omitempty"`
	ContextualEmbeddingStrategy string  `json:"contextual_embedding_strategy,omitempty"`
	SemanticSecondarySplit      bool    `json:"semantic_secondary_split_enabled,omitempty"`
	SemanticBreakpointMethod    string  `json:"semantic_breakpoint_method,omitempty"`
	AgenticChunkingEnabled      bool    `json:"agentic_chunking_enabled,omitempty"`
	AgenticChunkingMode         string  `json:"agentic_chunking_mode,omitempty"`
	FusionStrategy              string  `json:"fusion_strategy,omitempty"`
	RRFK                        int     `json:"rrf_k,omitempty"`
	RRFDenseWeight              float64 `json:"rrf_dense_weight,omitempty"`
	RRFSparseWeight             float64 `json:"rrf_sparse_weight,omitempty"`
	Notes                       string  `json:"notes,omitempty"`
	Baseline                    bool    `json:"baseline,omitempty"`
	Candidate                   bool    `json:"candidate,omitempty"`
	Mode                        string  `json:"mode"`
	EnableQueryRewrite          bool    `json:"enable_query_rewrite,omitempty"`
	EnableDynamicTopK           bool    `json:"enable_dynamic_topk,omitempty"`
	EnableAdvancedRerank        bool    `json:"enable_advanced_rerank,omitempty"`
	EnableParentChildRetrieval  bool    `json:"enable_parent_child_retrieval,omitempty"`
	EnableStrategicTopK         bool    `json:"enable_strategic_topk,omitempty"`
	EnableEvidenceRefusal       bool    `json:"enable_evidence_refusal,omitempty"`
	EnableCitationConsistency   bool    `json:"enable_citation_consistency,omitempty"`
	EnableDomainTerms           bool    `json:"enable_domain_terms,omitempty"`
	EnableRouteSpecificRewrite  bool    `json:"enable_route_specific_rewrite,omitempty"`
	EnableModelAssistedRewrite  bool    `json:"enable_model_assisted_rewrite,omitempty"`
	CandidateTopK               int     `json:"candidate_top_k,omitempty"`
	DenseWeight                 float64 `json:"dense_weight,omitempty"`
	SparseWeight                float64 `json:"sparse_weight,omitempty"`
	MinTopK                     int     `json:"min_top_k,omitempty"`
	MaxTopK                     int     `json:"max_top_k,omitempty"`
	TokenBudget                 int     `json:"token_budget,omitempty"`
	MinAnswerChunks             int     `json:"min_answer_chunks,omitempty"`
	RewriteMaxExpansions        int     `json:"rewrite_max_expansions,omitempty"`
	RerankTimeoutMS             int     `json:"rerank_timeout_ms,omitempty"`
	RerankModel                 string  `json:"rerank_model,omitempty"`
	ParentChildFillStrategy     string  `json:"parent_child_fill_strategy,omitempty"`
	ParentChildWindowSize       int     `json:"parent_child_window_size,omitempty"`
	ParentChildMaxTokens        int     `json:"parent_child_max_tokens,omitempty"`
	StrategicTopKMinK           int     `json:"strategic_topk_min_k,omitempty"`
	StrategicTopKMaxK           int     `json:"strategic_topk_max_k,omitempty"`
	StrategicTopKBudgetRatio    float64 `json:"strategic_topk_budget_ratio,omitempty"`
	EvidenceMinRerankScore      float64 `json:"evidence_min_rerank_score,omitempty"`
	EvidenceMinDensity          float64 `json:"evidence_min_density,omitempty"`
	EvidenceMinCitationCoverage float64 `json:"evidence_min_citation_coverage,omitempty"`
	CitationCheckThreshold      float64 `json:"citation_check_threshold,omitempty"`
	CitationCheckVersion        string  `json:"citation_check_version,omitempty"`
	DomainTermTimeoutMS         int     `json:"domain_term_timeout_ms,omitempty"`
	ModelRewriteTimeoutMS       int     `json:"model_rewrite_timeout_ms,omitempty"`
	ModelRewriteShadowRatio     float64 `json:"model_rewrite_shadow_ratio,omitempty"`
}

// GateThresholds 定义质量门各项阈值，
// 与 evaluation.GateThresholds / domain.GateThresholds 保持序列化兼容。
type GateThresholds struct {
	MinRecallDelta               float64 `json:"min_recall_delta"`
	MinMRRDelta                  float64 `json:"min_mrr_delta"`
	MinNDCGDelta                 float64 `json:"min_ndcg_delta"`
	MinCitationAccuracyDelta     float64 `json:"min_citation_accuracy_delta"`
	MinCitationPrecisionDelta    float64 `json:"min_citation_precision_delta"`
	MinCitationRecallDelta       float64 `json:"min_citation_recall_delta"`
	MinContextualRecallGainDelta float64 `json:"min_contextual_recall_gain_delta"`
	MinChunkPurityDelta          float64 `json:"min_chunk_purity_delta"`
	MinChunkSelfContainedDelta   float64 `json:"min_chunk_self_contained_rate_delta"`
	MinParentFillGainDelta       float64 `json:"min_parent_fill_gain_delta"`
	MaxP95LatencyRegressionMS    float64 `json:"max_p95_latency_regression_ms"`
	MaxP95LatencyRegressionRatio float64 `json:"max_p95_latency_regression_ratio"`
	MaxIngestP95RegressionMS     float64 `json:"max_ingest_p95_regression_ms"`
	MaxIngestP95RegressionRatio  float64 `json:"max_ingest_p95_regression_ratio"`
	MaxAvgEmbeddingLengthDelta   float64 `json:"max_avg_embedding_text_length_delta"`
	MaxP95EmbeddingLengthDelta   float64 `json:"max_p95_embedding_text_length_delta"`
	MaxAvgChunksPerDocDelta      float64 `json:"max_avg_chunks_per_document_delta"`
	MaxP95ChunksPerDocDelta      float64 `json:"max_p95_chunks_per_document_delta"`
	MaxRefusalFalsePositiveRate  float64 `json:"max_refusal_false_positive_rate"`
	MinRewriteGainDelta          float64 `json:"min_rewrite_gain_delta"`
}

type KBEvalRunStatus string

const (
	KBEvalRunStatusPending   KBEvalRunStatus = "pending"
	KBEvalRunStatusRunning   KBEvalRunStatus = "running"
	KBEvalRunStatusSucceeded KBEvalRunStatus = "succeeded"
	KBEvalRunStatusFailed    KBEvalRunStatus = "failed"
	KBEvalRunStatusCanceled  KBEvalRunStatus = "canceled"
)

// KBEvalRunDao 评估运行的全局 DAO 实例。
var KBEvalRunDao _KBEvalRun

// EvalStrategyProfileList 评估运行的策略配置列表，自定义 GORM 序列化类型。
type EvalStrategyProfileList []StrategyProfile

// EvalGateThresholds 评估运行的质量门阈值，自定义 GORM 序列化类型。
type EvalGateThresholds GateThresholds

// KBEvalRunListFilter 评估运行列表过滤条件，支持按数据集与状态筛选并分页。
type KBEvalRunListFilter struct {
	DatasetID *uint64
	Status    *KBEvalRunStatus
	Page      int
	PageSize  int
}

type (
	_KBEvalRun struct{}
	KBEvalRun  struct {
		ID               uint64                  `json:"id" gorm:"primaryKey;autoIncrement"`
		TenantID         uint64                  `json:"tenant_id" gorm:"index;not null"`
		RunID            string                  `json:"run_id" gorm:"size:64;uniqueIndex;not null"`
		DatasetID        uint64                  `json:"dataset_id" gorm:"index;not null"`
		DatasetVersion   int                     `json:"dataset_version" gorm:"not null;default:1"`
		ScheduleID       *uint64                 `json:"schedule_id" gorm:"index"`
		BaselineProfile  string                  `json:"baseline_profile" gorm:"size:128;not null"`
		CandidateProfile string                  `json:"candidate_profile" gorm:"size:128;not null"`
		Profiles         EvalStrategyProfileList `json:"profiles,omitempty" gorm:"type:text"`
		GateThresholds   EvalGateThresholds      `json:"gate_thresholds" gorm:"type:text"`
		Status           KBEvalRunStatus         `json:"status" gorm:"size:20;not null;default:'pending';index"`
		Progress         int                     `json:"progress" gorm:"default:0"`
		CaseTotal        int                     `json:"case_total" gorm:"default:0"`
		CaseFinished     int                     `json:"case_finished" gorm:"default:0"`
		ReportPath       string                  `json:"report_path" gorm:"size:1000"`
		ErrorMsg         string                  `json:"error_msg" gorm:"size:2000"`
		CreatedBy        uint                    `json:"created_by" gorm:"index;not null"`
		StartedAt        *time.Time              `json:"started_at"`
		FinishedAt       *time.Time              `json:"finished_at"`
		CreatedAt        time.Time               `json:"created_at" gorm:"autoCreateTime:milli"`
		UpdatedAt        time.Time               `json:"updated_at" gorm:"autoUpdateTime:milli"`
	}
)

// TableName 指定 KBEvalRun 对应的数据库表名。
func (KBEvalRun) TableName() string {
	return "kb_eval_run"
}

// ParseKBEvalRunStatus 解析原始字符串为评估运行状态，非法取值返回 ok=false。
func ParseKBEvalRunStatus(raw string) (KBEvalRunStatus, bool) {
	status := KBEvalRunStatus(strings.TrimSpace(raw))
	switch status {
	case KBEvalRunStatusPending,
		KBEvalRunStatusRunning,
		KBEvalRunStatusSucceeded,
		KBEvalRunStatusFailed,
		KBEvalRunStatusCanceled:
		return status, true
	default:
		return "", false
	}
}

// Create 写入一条评估运行记录。
func (d *_KBEvalRun) Create(run *KBEvalRun) error {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	return getDB().Create(run).Error
}

// GetByRunID 按运行 ID 查询单条评估运行记录。
func (d *_KBEvalRun) GetByRunID(runID string) (*KBEvalRun, error) {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	var run KBEvalRun
	if err := getDB().Where("run_id = ?", strings.TrimSpace(runID)).First(&run).Error; err != nil {
		return nil, err
	}
	return &run, nil
}

// ListWithFilter 按过滤条件分页查询评估运行，返回列表与总数。
func (d *_KBEvalRun) ListWithFilter(filter KBEvalRunListFilter) ([]*KBEvalRun, int64, error) {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	if filter.Page <= 0 {
		filter.Page = 1
	}
	if filter.PageSize <= 0 {
		filter.PageSize = 20
	}

	var list []*KBEvalRun
	var total int64

	query := getDB().Model(&KBEvalRun{})
	if filter.DatasetID != nil {
		query = query.Where("dataset_id = ?", *filter.DatasetID)
	}
	if filter.Status != nil {
		query = query.Where("status = ?", *filter.Status)
	}
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if err := query.Offset((filter.Page - 1) * filter.PageSize).
		Limit(filter.PageSize).
		Order("created_at DESC").
		Find(&list).Error; err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

// UpdateByRunID 按运行 ID 更新评估运行的指定字段，字段为空时不执行更新。
func (d *_KBEvalRun) UpdateByRunID(runID string, updates map[string]interface{}) error {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	if len(updates) == 0 {
		return nil
	}
	return getDB().Model(&KBEvalRun{}).Where("run_id = ?", strings.TrimSpace(runID)).Updates(updates).Error
}

// Value 实现 driver.Valuer 接口，将策略配置列表序列化为 JSON 字符串写入数据库。
func (p EvalStrategyProfileList) Value() (driver.Value, error) {
	data, err := json.Marshal([]StrategyProfile(p))
	if err != nil {
		return nil, err
	}
	return string(data), nil
}

// Scan 实现 sql.Scanner 接口，从数据库读取 JSON 字符串反序列化为策略配置列表。
func (p *EvalStrategyProfileList) Scan(value interface{}) error {
	var items []StrategyProfile
	if err := scanJSONValue(value, &items); err != nil {
		return err
	}
	*p = EvalStrategyProfileList(items)
	return nil
}

// Value 实现 driver.Valuer 接口，将质量门阈值序列化为 JSON 字符串写入数据库。
func (g EvalGateThresholds) Value() (driver.Value, error) {
	data, err := json.Marshal(GateThresholds(g))
	if err != nil {
		return nil, err
	}
	return string(data), nil
}

// Scan 实现 sql.Scanner 接口，从数据库读取 JSON 字符串反序列化为质量门阈值。
func (g *EvalGateThresholds) Scan(value interface{}) error {
	var thresholds GateThresholds
	switch v := value.(type) {
	case nil:
		*g = EvalGateThresholds(GateThresholds{})
		return nil
	case []byte:
		if len(v) == 0 {
			*g = EvalGateThresholds(GateThresholds{})
			return nil
		}
		if err := json.Unmarshal(v, &thresholds); err != nil {
			return err
		}
	case string:
		if strings.TrimSpace(v) == "" {
			*g = EvalGateThresholds(GateThresholds{})
			return nil
		}
		if err := json.Unmarshal([]byte(v), &thresholds); err != nil {
			return err
		}
	default:
		return fmt.Errorf("unsupported gate thresholds storage type %T", value)
	}
	*g = EvalGateThresholds(thresholds)
	return nil
}
