// 技术债（ARCH-02）：本文件通过包级全局变量 userRepo 间接依赖 internal/repository，
// 违反 .trae/rules/handler.md（Handler 层禁止直接操作数据访问层，须通过 Service 间接调用）。
// 属存量违规，后续迭代应迁移至 Service 层；新代码不得延续此违规模式。
package auth

import (
	"context"
	"log"

	"interview-agents/api/response"
	authpkg "interview-agents/internal/auth"

	"github.com/cloudwego/hertz/pkg/app"
)

// RefreshRequest 刷新 Token 请求体。
type RefreshRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required"` // refresh token（必填）
}

// Refresh 处理刷新登录令牌的请求。
// 请求：请求体为 RefreshRequest；解析并校验 refresh token 类型与用户活跃状态后，
// 调用 jwtManager 重新签发 access/refresh token，
// 返回 authpkg.LoginResponse（含新双 token、过期秒数、用户与租户信息）。
func Refresh(ctx context.Context, c *app.RequestContext) {
	var req RefreshRequest
	if err := c.BindAndValidate(&req); err != nil {
		response.BadRequest(ctx, c, "Invalid request: "+err.Error())
		return
	}

	// 解析 refresh token
	// SEC-02：使用 ValidateToken 完整校验 exp 等标准字段，确保过期 refresh token 无法换新 token；
	// 不得使用 ParseTokenClaims（其跳过 claims 校验，存在安全隐患）。
	claims, err := jwtManager.ValidateToken(req.RefreshToken)
	if err != nil {
		response.Error(ctx, c, 401, "Invalid refresh token")
		return
	}

	// 验证 token 类型
	if claims.TokenType != "refresh" {
		response.Error(ctx, c, 401, "Invalid token type")
		return
	}

	// 验证用户存在且活跃
	user, err := userRepo.GetByID(claims.UserID)
	if err != nil || user.Status != "active" {
		response.Error(ctx, c, 401, "User not found or disabled")
		return
	}

	// 生成新 Token
	accessToken, err := jwtManager.GenerateAccessToken(user.ID, user.TenantID, user.Role)
	if err != nil {
		log.Printf("[Auth] Generate access token failed: %v", err)
		response.InternalServerError(ctx, c, "Failed to generate token")
		return
	}

	refreshToken, err := jwtManager.GenerateRefreshToken(user.ID, user.TenantID, user.Role)
	if err != nil {
		log.Printf("[Auth] Generate refresh token failed: %v", err)
		response.InternalServerError(ctx, c, "Failed to generate token")
		return
	}

	log.Printf("[Auth] Token refreshed: user_id=%d", user.ID)

	response.Success(ctx, c, authpkg.LoginResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		ExpiresIn:    7200,
		UserID:       uint(user.ID),
		Role:         user.Role,
		TenantID:     user.TenantID,
	})
}
