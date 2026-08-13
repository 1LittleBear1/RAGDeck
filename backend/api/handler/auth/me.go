// 技术债（ARCH-02）：本文件通过包级全局变量 userRepo/tenantRepo 间接依赖 internal/repository，
// 违反 .trae/rules/handler.md（Handler 层禁止直接操作数据访问层，须通过 Service 间接调用）。
// 属存量违规，后续迭代应迁移至 Service 层；新代码不得延续此违规模式。
package auth

import (
	"context"

	"interview-agents/api/response"
	authpkg "interview-agents/internal/auth"

	"github.com/cloudwego/hertz/pkg/app"
)

// Me 处理获取当前登录用户信息的请求。
// 请求：需登录，从鉴权上下文取 identity；调用 userRepo/tenantRepo 加载用户与租户名称，
// 返回包含 user_id、email、name、role、tenant_id、tenant_name、created_at 的 map 响应。
func Me(ctx context.Context, c *app.RequestContext) {
	identity := authpkg.GetIdentity(ctx)

	if identity.UserID == 0 {
		response.Error(ctx, c, 401, "Not authenticated")
		return
	}

	user, err := userRepo.GetByID(uint64(identity.UserID))
	if err != nil {
		response.Error(ctx, c, 404, "User not found")
		return
	}

	tenant, _ := tenantRepo.GetByID(user.TenantID)

	tenantName := ""
	if tenant != nil {
		tenantName = tenant.Name
	}

	response.Success(ctx, c, map[string]interface{}{
		"user_id":     user.ID,
		"email":       user.Email,
		"name":        user.Name,
		"role":        user.Role,
		"tenant_id":   user.TenantID,
		"tenant_name": tenantName,
		"created_at":  user.CreatedAt,
	})
}
