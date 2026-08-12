package auth

import (
	"context"

	"interview-agents/api/response"
	authpkg "interview-agents/internal/auth"
	apperrors "interview-agents/internal/errors"
	"interview-agents/internal/quota"
	"interview-agents/internal/repository"

	"github.com/cloudwego/hertz/pkg/app"
	"gorm.io/gorm"
)

var tenantUsageRepo *repository.RAGTenantUsageRepository

// InitTenantHandler 初始化租户用量 handler 的 repository 依赖（注入 *gorm.DB）。
func InitTenantHandler(db *gorm.DB) {
	tenantUsageRepo = repository.NewRAGTenantUsageRepository(db)
}

// GetTenant 处理获取当前租户信息的请求。
// 请求：需登录，从鉴权上下文取 tenantID；调用 tenantRepo.GetByID 加载租户，
// 返回 authpkg.TenantResponse（含套餐、配额上限等）。
func GetTenant(ctx context.Context, c *app.RequestContext) {
	identity := authpkg.GetIdentity(ctx)
	if identity.TenantID == 0 {
		response.Error(ctx, c, 401, "Not authenticated")
		return
	}

	tenant, err := tenantRepo.GetByID(identity.TenantID)
	if err != nil {
		response.Error(ctx, c, 404, "Tenant not found")
		return
	}

	response.Success(ctx, c, authpkg.TenantResponse{
		TenantID:          tenant.ID,
		Name:              tenant.Name,
		Slug:              tenant.Slug,
		Plan:              tenant.Plan,
		Status:            tenant.Status,
		CreatedAt:         tenant.CreatedAt,
		UpdatedAt:         tenant.UpdatedAt,
		MaxKBCount:        tenant.MaxKBCount,
		MaxDocCount:       tenant.MaxDocCount,
		MaxStorageMB:      tenant.MaxStorageMB,
		MaxAPICallsPerDay: tenant.MaxAPICallsPerDay,
	})
}

// GetTenantUsage 处理获取当前租户用量统计的请求。
// 请求：需登录，从鉴权上下文取 tenantID；调用 tenantUsageRepo 分别聚合统计 KB 数、文档数、存储字节数，
// 叠加当日 API 调用次数，返回 authpkg.TenantUsageResponse（含用量与配额上限）。
//
// PERF-01：使用 3 次独立聚合查询（CountKnowledgeBases/CountDocuments/SumStorageBytes，固定次数，非 N+1），
// 未按 KB 维度循环查询统计。
func GetTenantUsage(ctx context.Context, c *app.RequestContext) {
	identity := authpkg.GetIdentity(ctx)
	if identity.TenantID == 0 {
		response.Error(ctx, c, 401, "Not authenticated")
		return
	}

	tenant, err := tenantRepo.GetByID(identity.TenantID)
	if err != nil {
		response.Error(ctx, c, 404, "Tenant not found")
		return
	}
	if tenantUsageRepo == nil {
		response.Error(ctx, c, 500, "Tenant usage repository not initialized")
		return
	}

	kbCount, err := tenantUsageRepo.CountKnowledgeBases(identity.TenantID)
	if err != nil {
		response.ErrorFromErr(ctx, c, apperrors.NewDBError("failed to count tenant knowledge bases", err))
		return
	}

	docCount, err := tenantUsageRepo.CountDocuments(identity.TenantID)
	if err != nil {
		response.ErrorFromErr(ctx, c, apperrors.NewDBError("failed to count tenant documents", err))
		return
	}

	totalBytes, err := tenantUsageRepo.SumStorageBytes(identity.TenantID)
	if err != nil {
		response.ErrorFromErr(ctx, c, apperrors.NewDBError("failed to sum tenant storage usage", err))
		return
	}

	response.Success(ctx, c, authpkg.TenantUsageResponse{
		APICallsToday: quota.GetAPICallCount(identity.TenantID),
		KBCount:       int(kbCount),
		DocCount:      int(docCount),
		StorageMB:     storageBytesToMB(totalBytes),
		Limits: authpkg.TenantUsageLimits{
			MaxKBCount:        tenant.MaxKBCount,
			MaxDocCount:       tenant.MaxDocCount,
			MaxStorageMB:      tenant.MaxStorageMB,
			MaxAPICallsPerDay: tenant.MaxAPICallsPerDay,
		},
	})
}

func storageBytesToMB(totalBytes int64) int64 {
	if totalBytes <= 0 {
		return 0
	}

	const bytesPerMB int64 = 1024 * 1024
	return (totalBytes + bytesPerMB - 1) / bytesPerMB
}
