// Package transport 提供 MCP 服务端的传输层实现，支持 HTTP 和 stdio 两种模式。
package transport

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"time"

	internalmcp "interview-agents/internal/mcp"
	"interview-agents/internal/mcp/security"

	mcpauth "github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// RunHTTP 启动 MCP HTTP 传输服务，监听配置的地址并处理请求。
// 支持 context 取消时优雅关闭。
// 入参：ctx 为生命周期上下文，cfg 为 MCP 配置，server 为 MCP Server 实例，logger 为日志记录器。
// 返回值：监听或启动失败时返回 error；context 取消时等待关闭后返回。
func RunHTTP(ctx context.Context, cfg internalmcp.Config, server *mcp.Server, logger *log.Logger) error {
	if server == nil {
		return errors.New("server is required")
	}

	httpServer := &http.Server{
		Addr:              cfg.ListenAddress(),
		Handler:           NewHTTPHandler(cfg, server, logger),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	errCh := make(chan error, 1)
	go func() {
		if logger != nil {
			logger.Printf("starting http transport addr=%s endpoint=%s", cfg.ListenAddress(), cfg.Endpoint)
		}
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(shutdownCtx)
		return <-errCh
	case err := <-errCh:
		return err
	}
}

// NewHTTPHandler 创建 MCP HTTP 传输层的完整 HTTP Handler。
// 内部注册 MCP 协议端点、健康检查（/healthz）、就绪检查（/readyz）和 Prometheus 指标（/metrics），
// 并根据配置叠加 Origin 保护、Bearer Token 鉴权和请求日志中间件。
func NewHTTPHandler(cfg internalmcp.Config, server *mcp.Server, logger *log.Logger) http.Handler {
	mux := http.NewServeMux()
	mcpHandler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return server
	}, &mcp.StreamableHTTPOptions{
		SessionTimeout: cfg.SessionTimeout,
		Stateless:      true,
		JSONResponse:   cfg.HTTPJSONResponse,
	})

	maxBytes := cfg.HTTPMaxBodyBytes
	if maxBytes == 0 {
		maxBytes = internalmcp.DefaultHTTPMaxBodyBytes
	}
	endpointHandler := limitRequestBody(mcpHandler, maxBytes)
	if !cfg.DisableHTTPAuth {
		endpointHandler = mcpauth.RequireBearerToken(passThroughTokenVerifier(), nil)(endpointHandler)
	}
	endpointHandler = security.WrapOriginProtection(endpointHandler, cfg.AllowedOrigins, cfg.RequireOriginHeader, logger)
	endpointHandler = withRequestLogging(endpointHandler, logger)

	mux.Handle(cfg.Endpoint, endpointHandler)
	mux.HandleFunc("/healthz", healthzHandler)
	mux.Handle("/readyz", newReadyzHandler(cfg))
	if !cfg.DisableMetrics {
		mux.Handle("/metrics", promhttp.Handler())
	}
	return mux
}

// limitRequestBody 在 SDK 读包前限制流式请求，统一返回 JSON 413。
func limitRequestBody(next http.Handler, maxBytes int64) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tooLarge := func() {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "payload_too_large"})
		}
		if r.ContentLength > maxBytes {
			tooLarge()
			return
		}
		// 已知长度由 net/http 限定读取范围；分块请求必须先读到边界才能判断是否超限。
		if r.Body != nil && r.ContentLength >= 0 {
			r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
		} else if r.Body != nil {
			body := http.MaxBytesReader(w, r.Body, maxBytes)
			data, err := io.ReadAll(body)
			if err != nil {
				var limitErr *http.MaxBytesError
				if errors.As(err, &limitErr) {
					tooLarge()
				} else {
					writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_request"})
				}
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(data))
		}
		next.ServeHTTP(w, r)
	})
}

func healthzHandler(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// newReadyzHandler 创建 /readyz 就绪检查处理器，通过探测上游 RAG 服务的 /readyz 判断服务就绪状态。
func newReadyzHandler(cfg internalmcp.Config) http.Handler {
	client := &http.Client{Timeout: minDuration(cfg.Timeout, 3*time.Second)}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, cfg.UpstreamReadyURL(), nil)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"status": "error", "message": err.Error()})
			return
		}
		resp, err := client.Do(req)
		if err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "degraded", "message": err.Error()})
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
			writeJSON(w, http.StatusServiceUnavailable, map[string]interface{}{
				"status":          "degraded",
				"upstream_status": resp.StatusCode,
			})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})
}

// passThroughTokenVerifier 创建透传 Token 验证器，接受任何非空 Token 并生成 TokenInfo。
// 实际鉴权由下游 RAG 服务完成，此处仅做格式校验。
func passThroughTokenVerifier() mcpauth.TokenVerifier {
	return func(ctx context.Context, token string, req *http.Request) (*mcpauth.TokenInfo, error) {
		if token == "" {
			return nil, mcpauth.ErrInvalidToken
		}
		return &mcpauth.TokenInfo{
			Expiration: time.Now().Add(24 * time.Hour),
			UserID:     security.AuthorizationFingerprint(req.Header.Get("Authorization")),
		}, nil
	}
}

func withRequestLogging(next http.Handler, logger *log.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		startedAt := time.Now()
		recorder := &statusRecorder{ResponseWriter: w, statusCode: http.StatusOK}
		recorder.secureHeaders()
		next.ServeHTTP(recorder, r)
		if logger == nil {
			return
		}
		logger.Printf(
			"http request method=%s path=%s status=%d duration_ms=%d origin=%q auth=%s",
			r.Method,
			r.URL.Path,
			recorder.statusCode,
			time.Since(startedAt).Milliseconds(),
			r.Header.Get("Origin"),
			security.AuthorizationFingerprint(r.Header.Get("Authorization")),
		)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	statusCode int
	committed  bool
}

func (r *statusRecorder) WriteHeader(statusCode int) {
	if r.committed {
		return
	}
	r.committed = true
	r.secureHeaders()
	r.statusCode = statusCode
	r.ResponseWriter.WriteHeader(statusCode)
}

// SDK 会设置自身缓存策略，提交响应头时统一补齐敏感响应的缓存限制。
func (r *statusRecorder) secureHeaders() {
	r.Header().Set("X-Content-Type-Options", "nosniff")
	r.Header().Set("Cache-Control", "no-store, no-transform")
}
func (r *statusRecorder) Write(data []byte) (int, error) {
	if !r.committed {
		r.WriteHeader(http.StatusOK)
	}
	return r.ResponseWriter.Write(data)
}
func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }
func writeJSON(w http.ResponseWriter, statusCode int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(payload)
}

// minDuration 返回两个 Duration 中的较小者，a 非正时返回 b。
func minDuration(a, b time.Duration) time.Duration {
	if a <= 0 {
		return b
	}
	if a < b {
		return a
	}
	return b
}
