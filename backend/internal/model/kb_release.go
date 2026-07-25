package model

import "time"

// KBReleaseRequest 保存一次可审计的策略发布申请及其离线证据。
type KBReleaseRequest struct {
	ID                uint64    `json:"id" gorm:"primaryKey;autoIncrement"`
	TenantID          uint64    `json:"tenant_id" gorm:"not null;index;uniqueIndex:uk_release_tenant_key,priority:1"`
	ReleaseKey        string    `json:"release_key" gorm:"size:64;not null;uniqueIndex:uk_release_tenant_key,priority:2"`
	DatasetID         uint64    `json:"dataset_id" gorm:"not null;index"`
	DatasetVersion    string    `json:"dataset_version" gorm:"size:64;not null"`
	EvalRunID         string    `json:"eval_run_id" gorm:"size:64;not null;index"`
	BaselineVersion   string    `json:"baseline_version" gorm:"size:128;not null"`
	CandidateVersion  string    `json:"candidate_version" gorm:"size:128;not null"`
	RiskLevel         string    `json:"risk_level" gorm:"size:16;not null"`
	OfflineGatePassed bool      `json:"offline_gate_passed" gorm:"not null"`
	Status            string    `json:"status" gorm:"size:24;not null;index"`
	CreatedBy         uint      `json:"created_by" gorm:"not null;index"`
	CreatedAt         time.Time `json:"created_at" gorm:"autoCreateTime:milli"`
	UpdatedAt         time.Time `json:"updated_at" gorm:"autoUpdateTime:milli"`
}

func (KBReleaseRequest) TableName() string { return "kb_release_request" }

// KBReleaseOperation 保存放量、暂停和回滚的状态迁移审计。
type KBReleaseOperation struct {
	ID            uint64    `json:"id" gorm:"primaryKey;autoIncrement"`
	TenantID      uint64    `json:"tenant_id" gorm:"not null;index"`
	ReleaseID     uint64    `json:"release_id" gorm:"not null;index"`
	FromStatus    string    `json:"from_status" gorm:"size:24"`
	ToStatus      string    `json:"to_status" gorm:"size:24;not null"`
	Reason        string    `json:"reason" gorm:"size:1000;not null"`
	OperatorID    uint      `json:"operator_id" gorm:"not null;index"`
	TargetVersion string    `json:"target_version" gorm:"size:128"`
	CreatedAt     time.Time `json:"created_at" gorm:"autoCreateTime:milli;index"`
}

func (KBReleaseOperation) TableName() string { return "kb_release_operation" }

// KBReleaseObservation 保存灰度观察窗内质量、错误和延迟信号。
type KBReleaseObservation struct {
	ID              uint64    `json:"id" gorm:"primaryKey;autoIncrement"`
	TenantID        uint64    `json:"tenant_id" gorm:"not null;index"`
	ReleaseID       uint64    `json:"release_id" gorm:"not null;index"`
	SampleSize      int       `json:"sample_size" gorm:"not null"`
	QualityDelta    float64   `json:"quality_delta"`
	ErrorRateDelta  float64   `json:"error_rate_delta"`
	P95LatencyDelta float64   `json:"p95_latency_delta"`
	FeedbackCount   int       `json:"feedback_count"`
	Healthy         bool      `json:"healthy" gorm:"not null"`
	ObservedAt      time.Time `json:"observed_at" gorm:"not null;index"`
}

func (KBReleaseObservation) TableName() string { return "kb_release_observation" }
