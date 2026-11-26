package application

import (
	"context"
	"fmt"
	"interview-agents/internal/ragplatform/domain"
)

type RetrieveRequest = domain.RetrieveRequest
type RetrieveResponse = domain.RetrieveResponse
type RetrieveItem = domain.RetrieveItem

// RetrieveService 检索服务
type RetrieveService struct {
	// 依赖注入：后续可替换为 repository 接口
}

// NewRetrieveService 创建检索服务
func NewRetrieveService() *RetrieveService {
	return &RetrieveService{}
}

// Retrieve 执行检索
func (s *RetrieveService) Retrieve(ctx context.Context, req *RetrieveRequest) (*RetrieveResponse, error) {
	// 第一版：委托给现有的检索逻辑
	// 后续 L4 阶段会从 handler 中提取核心逻辑到这里
	return nil, fmt.Errorf("not implemented: use kb.Retrieve handler for now")
}
