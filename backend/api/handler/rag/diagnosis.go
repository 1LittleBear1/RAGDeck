package rag

import (
	"context"
	"errors"
	"log"
	"strings"

	"interview-agents/api/response"
	auth "interview-agents/internal/auth"
	retrievalapp "interview-agents/internal/contexts/retrieval/application"
	retrievaldomain "interview-agents/internal/contexts/retrieval/domain"
	retrievalinterfaces "interview-agents/internal/contexts/retrieval/interfaces"
	"interview-agents/internal/service"

	"github.com/cloudwego/hertz/pkg/app"
)

// 诊断接口错误码，与 retrieval-diagnosis-v1 契约保持一致。
const (
	errCodeInvalidRequest     = "INVALID_REQUEST"
	errCodeTraceNotFound      = "RETRIEVE_TRACE_NOT_FOUND"
	errCodeTraceNotReady      = "TRACE_NOT_READY"
	errCodeDiagnosisFailed    = "DIAGNOSIS_FAILED"
	errCodeServiceUnavailable = "SERVICE_UNAVAILABLE"
)

// diagnosisSuccessCode 契约要求成功响应的业务码为 0。
const diagnosisSuccessCode = 0

// diagnosisSuccessMessage 契约要求成功响应的 message 为 success。
const diagnosisSuccessMessage = "success"

// diagnosisAuthenticator 解析 Bearer API Key 的认证服务抽象。
type diagnosisAuthenticator interface {
	AuthenticateBearer(authorizationHeader string) (*service.APIKeyIdentity, error)
}

// retrievalDiagnoser 检索诊断应用服务抽象。
type retrievalDiagnoser interface {
	Diagnose(ctx context.Context, query retrievalapp.DiagnosisQuery) (retrievaldomain.RetrievalDiagnosis, error)
}

var (
	diagnosisAuthService diagnosisAuthenticator
	diagnosisAppService  retrievalDiagnoser
)

// InitDiagnosisHandler 注入诊断接口依赖。
// Trace Repository、审计适配器和应用服务由组合根（api/ragrouter）组装，
// Handler 既不创建基础设施，也不读取全局数据库连接。
func InitDiagnosisHandler(authService diagnosisAuthenticator, diagnoser retrievalDiagnoser) {
	diagnosisAuthService = authService
	diagnosisAppService = diagnoser
}

// GetRetrieveDiagnosis 处理 GET /v1/retrieve/:request_id/diagnosis。
// 只做 HTTP 适配：解析 Bearer API Key、request_id 和 detail，
// 调用注入的诊断应用服务，并用统一响应封装输出 compact 结果。
func GetRetrieveDiagnosis(ctx context.Context, c *app.RequestContext) {
	if diagnosisAuthService == nil || diagnosisAppService == nil {
		writeRAGError(ctx, c, 503, errCodeServiceUnavailable, "Diagnosis service is unavailable")
		return
	}

	identity, ok := authenticatePublicRequest(ctx, c, diagnosisAuthService)
	if !ok {
		return
	}

	if !identity.HasPermission(service.APIKeyPermissionDiagnosisRead) {
		writeRAGError(ctx, c, 403, auth.ErrCodePermissionDenied, "API key does not allow diagnosis:read")
		return
	}

	if err := consumeDailyAPICallQuota(identity.TenantID); err != nil {
		writeRAGError(ctx, c, 429, auth.ErrCodeQuotaExceeded, "API call quota exceeded")
		return
	}

	diagnosis, err := diagnosisAppService.Diagnose(ctx, retrievalapp.DiagnosisQuery{
		RequestID:    strings.TrimSpace(c.Param("request_id")),
		Detail:       strings.TrimSpace(string(c.Query("detail"))),
		TenantID:     identity.TenantID,
		APIKeyID:     identity.APIKeyID,
		UserID:       identity.UserID,
		AllowedKBIDs: identity.KBIDs,
	})
	if err != nil {
		writeDiagnosisError(ctx, c, err)
		return
	}

	response.SuccessWithCode(
		ctx, c,
		diagnosisSuccessCode,
		diagnosisSuccessMessage,
		retrievalinterfaces.ToRetrievalDiagnosisDTO(diagnosis),
	)
}

// authenticatePublicRequest 解析 Bearer API Key 或短期 Agent 凭证，失败时直接写出错误响应。
// 鉴权依赖不可用返回 503，不把数据库故障伪装成无效 API Key。
func authenticatePublicRequest(ctx context.Context, c *app.RequestContext, authenticator diagnosisAuthenticator) (*service.APIKeyIdentity, bool) {
	authorization := strings.TrimSpace(string(c.GetHeader("Authorization")))
	if strings.HasPrefix(authorization, "Bearer ") {
		if agentIdentity, valid := internalAgentIdentity(strings.TrimSpace(strings.TrimPrefix(authorization, "Bearer "))); valid {
			return &service.APIKeyIdentity{
				TenantID: agentIdentity.TenantID, UserID: agentIdentity.UserID, APIKeyID: agentIdentity.APIKeyID,
				AppID: agentIdentity.AppID, Permissions: agentIdentity.Permissions, KBIDs: agentIdentity.KBIDs,
			}, true
		}
	}
	identity, err := authenticator.AuthenticateBearer(authorization)
	if err == nil {
		return identity, true
	}

	switch {
	case errors.Is(err, service.ErrAPIKeyRevoked):
		writeRAGError(ctx, c, 401, auth.ErrCodeAPIKeyRevoked, "API key is revoked")
	case errors.Is(err, service.ErrAPIKeyExpired):
		writeRAGError(ctx, c, 401, auth.ErrCodeAPIKeyExpired, "API key is expired")
	case errors.Is(err, service.ErrAPIKeyInactive):
		writeRAGError(ctx, c, 401, auth.ErrCodeAPIKeyInactive, "API key is inactive")
	case errors.Is(err, service.ErrAPIKeyServiceUnavailable):
		log.Print("API Key 鉴权依赖不可用")
		writeRAGError(ctx, c, 503, errCodeServiceUnavailable, "API key service is unavailable")
	default:
		writeRAGError(ctx, c, 401, auth.ErrCodeInvalidAPIKey, "Invalid API key")
	}
	return nil, false
}

// writeDiagnosisError 把 application 层业务错误映射为契约错误码。
func writeDiagnosisError(ctx context.Context, c *app.RequestContext, err error) {
	switch {
	case errors.Is(err, retrievalapp.ErrDiagnosisInvalidRequest):
		writeRAGError(ctx, c, 400, errCodeInvalidRequest, "Invalid diagnosis request")
	case errors.Is(err, retrievalapp.ErrDiagnosisPermissionDenied):
		writeRAGError(ctx, c, 403, auth.ErrCodePermissionDenied, "API key does not allow this retrieve request")
	case errors.Is(err, retrievalapp.ErrDiagnosisTraceNotFound):
		writeRAGError(ctx, c, 404, errCodeTraceNotFound, "Retrieve trace not found")
	case errors.Is(err, retrievalapp.ErrDiagnosisTraceNotReady):
		writeRAGError(ctx, c, 409, errCodeTraceNotReady, "Retrieve trace is not ready")
	case errors.Is(err, retrievalapp.ErrDiagnosisFailed):
		log.Printf("[RAG Diagnosis] 诊断执行失败: %v", err)
		writeRAGError(ctx, c, 500, errCodeDiagnosisFailed, "Diagnosis failed")
	default:
		log.Printf("[RAG Diagnosis] 诊断依赖异常: %v", err)
		writeRAGError(ctx, c, 503, errCodeServiceUnavailable, "Diagnosis service is unavailable")
	}
}
