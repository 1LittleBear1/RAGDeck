// Package response 封装 HTTP 统一响应结构。
// 提供 Success/Error 系列函数，统一业务码、HTTP 状态码与 JSON 响应体格式，
// 并支持根据 AppError 自动映射 HTTP 状态码（ErrorFromErr）。
//
// 统一响应体格式：
//
//	{
//	  "code": 200,          // 业务状态码（200 成功，4xx/5xx 错误）
//	  "message": "Success", // 提示信息
//	  "data": {}            // 业务数据，失败时为 nil
//	}
package response

import (
	"context"
	"errors"

	myerrors "interview-agents/internal/errors"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
)

// Response 统一响应结构体，所有 handler 的 JSON 响应均使用该结构包装。
type Response struct {
	Code    int         `json:"code"`    // 业务状态码（200 成功，4xx/5xx 错误）
	Message string      `json:"message"` // 提示信息
	Data    interface{} `json:"data"`    // 业务数据，失败时为 nil
}

// NewResponse 创建新的统一响应对象。
// 参数：code 业务状态码、message 提示信息、data 业务数据。
func NewResponse(code int, message string, data interface{}) *Response {
	return &Response{
		Code:    code,
		Message: message,
		Data:    data,
	}
}

// Success 输出成功响应（HTTP 200，业务码 200，message 固定 "Success"）。
// 参数：data 业务数据，会被放入响应体 data 字段。
func Success(ctx context.Context, c *app.RequestContext, data interface{}) {
	resp := NewResponse(200, "Success", data)
	c.JSON(consts.StatusOK, resp)
}

// SuccessWithMessage 输出带自定义提示的成功响应（HTTP 200，业务码 200）。
// 参数：message 自定义提示信息、data 业务数据。
func SuccessWithMessage(ctx context.Context, c *app.RequestContext, message string, data interface{}) {
	resp := NewResponse(200, message, data)
	c.JSON(consts.StatusOK, resp)
}

// Error 输出错误响应，HTTP 状态码由 getHTTPStatusCode 根据业务码映射。
// 参数：code 业务状态码（如 400/401/404/500）、message 错误提示，data 为 nil。
func Error(ctx context.Context, c *app.RequestContext, code int, message string) {
	resp := NewResponse(code, message, nil)
	httpCode := getHTTPStatusCode(code)
	c.JSON(httpCode, resp)
}

// ErrorWithData 输出带附加数据的错误响应，HTTP 状态码由 getHTTPStatusCode 映射。
// 参数：code 业务状态码、message 错误提示、data 附加数据（如错误详情、校验字段）。
func ErrorWithData(ctx context.Context, c *app.RequestContext, code int, message string, data interface{}) {
	resp := NewResponse(code, message, data)
	httpCode := getHTTPStatusCode(code)
	c.JSON(httpCode, resp)
}

// BadRequest 输出 400 错误响应（参数错误等）。
// 参数：message 错误提示。
func BadRequest(ctx context.Context, c *app.RequestContext, message string) {
	Error(ctx, c, 400, message)
}

// Unauthorized 输出 401 未授权响应（未登录或 token 失效）。
// 参数：message 错误提示。
func Unauthorized(ctx context.Context, c *app.RequestContext, message string) {
	Error(ctx, c, 401, message)
}

// Forbidden 输出 403 禁止访问响应（已登录但无权限）。
// 参数：message 错误提示。
func Forbidden(ctx context.Context, c *app.RequestContext, message string) {
	Error(ctx, c, 403, message)
}

// NotFound 输出 404 未找到响应（资源不存在）。
// 参数：message 错误提示。
func NotFound(ctx context.Context, c *app.RequestContext, message string) {
	Error(ctx, c, 404, message)
}

// InternalServerError 输出 500 服务器错误响应（未知系统异常）。
// 参数：message 错误提示。
func InternalServerError(ctx context.Context, c *app.RequestContext, message string) {
	Error(ctx, c, 500, message)
}

// ErrorFromErr 根据 error 类型自动处理响应。
// 若 err 为 *myerrors.AppError，使用其 HTTPStatus 与 Message 输出错误响应；
// 否则统一输出 500 内部服务器错误，message 为 err.Error()。
// 参数：err 业务/系统错误。
func ErrorFromErr(ctx context.Context, c *app.RequestContext, err error) {
	var appErr *myerrors.AppError
	if errors.As(err, &appErr) {
		Error(ctx, c, appErr.HTTPStatus, appErr.Message)
		return
	}
	InternalServerError(ctx, c, err.Error())
}

// getHTTPStatusCode 根据业务码获取对应的 HTTP 状态码。
// 未匹配的业务码默认返回 500。
func getHTTPStatusCode(code int) int {
	switch code {
	case 200:
		return consts.StatusOK
	case 400:
		return consts.StatusBadRequest
	case 401:
		return consts.StatusUnauthorized
	case 403:
		return consts.StatusForbidden
	case 402:
		return consts.StatusPaymentRequired
	case 404:
		return consts.StatusNotFound
	case 413:
		return consts.StatusRequestEntityTooLarge
	case 429:
		return consts.StatusTooManyRequests
	case 500:
		return consts.StatusInternalServerError
	case 502:
		return consts.StatusBadGateway
	case 503:
		return consts.StatusServiceUnavailable
	case 504:
		return consts.StatusGatewayTimeout
	default:
		return consts.StatusInternalServerError
	}
}
