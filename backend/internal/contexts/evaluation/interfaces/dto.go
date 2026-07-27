package interfaces

import (
	"interview-agents/internal/contexts/evaluation/application"
	"interview-agents/internal/contexts/evaluation/domain"
)

// EvalRunListResponse 评估运行列表响应 DTO。
type EvalRunListResponse struct {
	Items    []*domain.EvalRun `json:"items"`
	Total    int64             `json:"total"`
	Page     int               `json:"page"`
	PageSize int               `json:"page_size"`
}

// EvalDatasetListResponse 评估数据集列表响应 DTO。
type EvalDatasetListResponse struct {
	Items    []*domain.EvalDataset `json:"items"`
	Total    int64                 `json:"total"`
	Page     int                   `json:"page"`
	PageSize int                   `json:"page_size"`
}

// EvalCaseListResponse 评估用例列表响应 DTO。
type EvalCaseListResponse struct {
	Items    []*domain.EvalCase `json:"items"`
	Total    int64              `json:"total"`
	Page     int                `json:"page"`
	PageSize int                `json:"page_size"`
}

// CreateRunRequestDTO 创建评估运行请求 DTO。
type CreateRunRequestDTO struct {
	DatasetID        uint64                   `json:"dataset_id"`
	BaselineProfile  string                   `json:"baseline_profile"`
	CandidateProfile string                   `json:"candidate_profile"`
	Profiles         []domain.StrategyProfile `json:"profiles"`
	GateThresholds   domain.GateThresholds    `json:"gate_thresholds"`
}

// ToApplicationRequest 将 DTO 转换为 application 层请求。
func (d *CreateRunRequestDTO) ToApplicationRequest(createdBy uint) application.CreateRunRequest {
	return application.CreateRunRequest{
		DatasetID:        d.DatasetID,
		BaselineProfile:  d.BaselineProfile,
		CandidateProfile: d.CandidateProfile,
		Profiles:         d.Profiles,
		GateThresholds:   d.GateThresholds,
		CreatedBy:        createdBy,
	}
}
