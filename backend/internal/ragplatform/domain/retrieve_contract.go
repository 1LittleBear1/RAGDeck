package domain

import (
	"context"
)

// RetrieveContract 定义检索服务的接口
// 后续可被不同实现替换（本地、远程、mock）
type RetrieveContract interface {
	// Retrieve 执行检索
	Retrieve(ctx context.Context, req *RetrieveRequest) (*RetrieveResponse, error)
}

// RetrieveRequest 检索请求
type RetrieveRequest struct {
	Query           string                 `json:"query"`
	KBIDs           []uint64               `json:"kb_ids"`
	UserID          uint64                 `json:"user_id"`
	AppID           string                 `json:"app_id"`
	SourceAPI       string                 `json:"source_api"`
	TopK            int                    `json:"top_k"`
	StrategyProfile string                 `json:"strategy_profile"`
	MetadataFilter  map[string]interface{} `json:"metadata_filter"`
}

// RetrieveResponse 检索响应
type RetrieveResponse struct {
	RequestID       string         `json:"request_id"`
	Items           []RetrieveItem `json:"items"`
	StrategyVersion string         `json:"strategy_version"`
}

// RetrieveItem 检索结果项
type RetrieveItem struct {
	Content  string      `json:"content"`
	Score    float64     `json:"score"`
	Citation interface{} `json:"citation"`
	Source   interface{} `json:"source"`
}
