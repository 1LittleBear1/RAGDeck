package model

import "time"

// RAGModelProvider 保存用户自己的模型供应商连接，凭据只保存密文。
type RAGModelProvider struct {
	ID                   uint64    `json:"id" gorm:"primaryKey;autoIncrement"`
	TenantID             uint64    `json:"tenant_id" gorm:"index;not null"`
	UserID               uint64    `json:"user_id" gorm:"index;not null"`
	Name                 string    `json:"name" gorm:"size:128;not null"`
	Provider             string    `json:"provider" gorm:"size:64;not null"`
	BaseURL              string    `json:"base_url" gorm:"size:512;not null"`
	CredentialCiphertext string    `json:"-" gorm:"type:text;not null"`
	KeyMask              string    `json:"key_mask" gorm:"size:32"`
	Status               string    `json:"status" gorm:"size:16;index;not null"`
	CreatedAt            time.Time `json:"created_at" gorm:"autoCreateTime:milli"`
	UpdatedAt            time.Time `json:"updated_at" gorm:"autoUpdateTime:milli"`
}

func (RAGModelProvider) TableName() string { return "rag_model_provider" }

// RAGUserModel 是用户模型库中的一条模型能力记录。
type RAGUserModel struct {
	ID             uint64            `json:"id" gorm:"primaryKey;autoIncrement"`
	TenantID       uint64            `json:"tenant_id" gorm:"index;not null"`
	UserID         uint64            `json:"user_id" gorm:"index;not null"`
	ProviderID     uint64            `json:"provider_id" gorm:"index;not null"`
	Type           string            `json:"type" gorm:"size:24;index;not null"`
	DisplayName    string            `json:"display_name" gorm:"size:128;not null"`
	ModelID        string            `json:"model_id" gorm:"size:255;not null"`
	ParametersJSON string            `json:"-" gorm:"type:text;not null"`
	Status         string            `json:"status" gorm:"size:16;index;not null"`
	TestStatus     string            `json:"test_status" gorm:"size:24;not null"`
	LastTestedAt   *time.Time        `json:"last_tested_at"`
	CreatedAt      time.Time         `json:"created_at" gorm:"autoCreateTime:milli"`
	UpdatedAt      time.Time         `json:"updated_at" gorm:"autoUpdateTime:milli"`
	Provider       *RAGModelProvider `json:"provider_detail,omitempty" gorm:"foreignKey:ProviderID"`
}

func (RAGUserModel) TableName() string { return "rag_user_model" }

// RAGModelBinding 把模型库中的 LLM 显式绑定到一个业务场景。
type RAGModelBinding struct {
	ID              uint64    `json:"id" gorm:"primaryKey;autoIncrement"`
	TenantID        uint64    `json:"tenant_id" gorm:"index;not null"`
	UserID          uint64    `json:"user_id" gorm:"index;not null"`
	Scene           string    `json:"scene" gorm:"size:64;not null"`
	PrimaryModelID  uint64    `json:"primary_model_id" gorm:"index;not null"`
	FallbackModelID *uint64   `json:"fallback_model_id" gorm:"index"`
	SettingsJSON    string    `json:"-" gorm:"type:text;not null"`
	CreatedAt       time.Time `json:"created_at" gorm:"autoCreateTime:milli"`
	UpdatedAt       time.Time `json:"updated_at" gorm:"autoUpdateTime:milli"`
}

func (RAGModelBinding) TableName() string { return "rag_model_binding" }
