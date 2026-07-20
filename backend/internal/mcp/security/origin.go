// Package security 提供 MCP 服务端的安全中间件，包括 CORS 来源校验和认证信息脱敏。
package security

import (
	"log"
	"net/http"
	"strings"
)

var corsAllowHeaders = []string{
	"Authorization",
	"Content-Type",
	"Accept",
	"MCP-Protocol-Version",
	"Mcp-Session-Id",
	"Last-Event-ID",
}

// WrapOriginProtection 创建 CORS 来源保护中间件，校验请求 Origin 是否在白名单中。
// 入参：next 为下游处理器，allowedOrigins 为允许的来源列表，
// requireOriginHeader 为 true 时拒绝无 Origin 的请求，logger 用于记录拒绝日志。
// 返回值：包装后的 http.Handler；Origin 不在白名单中返回 403。
func WrapOriginProtection(next http.Handler, allowedOrigins []string, requireOriginHeader bool, logger *log.Logger) http.Handler {
	allowed := make(map[string]struct{}, len(allowedOrigins))
	for _, origin := range allowedOrigins {
		value := strings.TrimSpace(origin)
		if value == "" {
			continue
		}
		allowed[value] = struct{}{}
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := strings.TrimSpace(r.Header.Get("Origin"))
		if origin == "" {
			if requireOriginHeader {
				http.Error(w, "Origin header is required", http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
			return
		}

		if _, ok := allowed[origin]; !ok {
			if logger != nil {
				logger.Printf("reject origin=%q path=%s", origin, r.URL.Path)
			}
			http.Error(w, "Origin is not allowed", http.StatusForbidden)
			return
		}

		setCORSHeaders(w, origin)
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// setCORSHeaders 设置标准的 CORS 响应头，包括 Allow-Origin、Allow-Methods 和 Allow-Headers。
func setCORSHeaders(w http.ResponseWriter, origin string) {
	headers := w.Header()
	headers.Set("Access-Control-Allow-Origin", origin)
	headers.Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
	headers.Set("Access-Control-Allow-Headers", strings.Join(corsAllowHeaders, ", "))
	headers.Add("Vary", "Origin")
	headers.Add("Vary", "Access-Control-Request-Method")
	headers.Add("Vary", "Access-Control-Request-Headers")
}
