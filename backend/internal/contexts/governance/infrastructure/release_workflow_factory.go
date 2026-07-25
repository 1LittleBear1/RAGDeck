package infrastructure

import (
	"interview-agents/internal/contexts/governance/application"
	"interview-agents/internal/repository"
)

// NewReleaseWorkflowService 使用平台数据库装配发布工作流。
func NewReleaseWorkflowService() *application.ReleaseWorkflowService {
	return application.NewReleaseWorkflowService(NewReleaseWorkflowRepository(repository.GetDB()))
}
