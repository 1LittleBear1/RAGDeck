package metrics

import (
	"sync"

	"github.com/prometheus/client_golang/prometheus"
)

var (
	registerOnce sync.Once

	resourceReadDuration *prometheus.HistogramVec
	toolCallTotal        *prometheus.CounterVec
	toolCallDuration     *prometheus.HistogramVec
	toolCallItems        prometheus.Histogram

	upstreamErrorTotal  *prometheus.CounterVec
	authMissingTotal    prometheus.Counter
	forbiddenTotal      prometheus.Counter
	backendTimeoutTotal prometheus.Counter
)

// register 使用 sync.Once 注册所有 Prometheus 指标，避免重复注册。
func register() {
	registerOnce.Do(func() {
		toolCallTotal = prometheus.NewCounterVec(
			prometheus.CounterOpts{
				Name: "mcp_tool_call_total",
				Help: "Total number of MCP tool calls by tool, status, and error code.",
			},
			[]string{"tool", "status", "error_code"},
		)
		toolCallDuration = prometheus.NewHistogramVec(
			prometheus.HistogramOpts{
				Name:    "mcp_tool_call_duration_ms",
				Help:    "Latency distribution of MCP tool calls in milliseconds.",
				Buckets: []float64{5, 10, 25, 50, 100, 200, 350, 500, 1000, 2000, 5000, 10000},
			},
			[]string{"tool", "status"},
		)
		toolCallItems = prometheus.NewHistogram(
			prometheus.HistogramOpts{
				Name:    "mcp_tool_call_result_count",
				Help:    "Result item count returned by MCP tool calls.",
				Buckets: []float64{0, 1, 2, 3, 5, 8, 10, 20, 50},
			},
		)
		upstreamErrorTotal = prometheus.NewCounterVec(
			prometheus.CounterOpts{
				Name: "mcp_upstream_error_total",
				Help: "Total number of upstream RAG errors observed by the MCP server.",
			},
			[]string{"error_code"},
		)
		authMissingTotal = prometheus.NewCounter(
			prometheus.CounterOpts{
				Name: "mcp_auth_missing_total",
				Help: "Total number of MCP requests rejected for missing authentication.",
			},
		)
		forbiddenTotal = prometheus.NewCounter(
			prometheus.CounterOpts{
				Name: "mcp_forbidden_total",
				Help: "Total number of forbidden responses returned via MCP.",
			},
		)
		backendTimeoutTotal = prometheus.NewCounter(
			prometheus.CounterOpts{
				Name: "mcp_backend_timeout_total",
				Help: "Total number of upstream backend timeouts returned via MCP.",
			},
		)
		resourceReadDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "mcp_resource_read_duration_ms", Help: "MCP resource reads and latency in milliseconds.", Buckets: []float64{5, 25, 100, 500, 1000, 5000, 10000}}, []string{"resource", "status", "error_code"})
		prometheus.MustRegister(
			resourceReadDuration,
			toolCallTotal,
			toolCallDuration,
			toolCallItems,
			upstreamErrorTotal,
			authMissingTotal,
			forbiddenTotal,
			backendTimeoutTotal,
		)
	})
}

// ObserveToolCall 记录一次工具调用的指标：计数器 +1、延迟直方图采样、结果数量直方图采样。
// 入参：tool 为工具名称，status 为调用状态（success/error），errorCode 为错误码，
// durationMs 为调用耗时毫秒，resultCount 为返回结果条数（负值不采样）。
func ObserveToolCall(tool, status, errorCode string, durationMs float64, resultCount int) {
	register()
	toolLabel := sanitize(tool, "unknown")
	statusLabel := sanitize(status, "unknown")
	toolCallTotal.WithLabelValues(
		toolLabel,
		statusLabel,
		sanitize(errorCode, "none"),
	).Inc()
	if durationMs >= 0 {
		toolCallDuration.WithLabelValues(toolLabel, statusLabel).Observe(durationMs)
	}
	if resultCount >= 0 {
		toolCallItems.Observe(float64(resultCount))
	}
}

// ObserveResourceRead 按资源类型记录耗时与次数，标签不包含 URI 或任务标识。
func ObserveResourceRead(name, status, code string, ms float64) {
	register()
	resourceReadDuration.WithLabelValues(name, status, code).Observe(ms)
}

// IncUpstreamError 按错误码递增上游错误计数器。
func IncUpstreamError(errorCode string) {
	register()
	upstreamErrorTotal.WithLabelValues(sanitize(errorCode, "unknown")).Inc()
}

// IncAuthMissing 递增认证缺失计数器。
func IncAuthMissing() {
	register()
	authMissingTotal.Inc()
}

// IncForbidden 递增禁止访问计数器。
func IncForbidden() {
	register()
	forbiddenTotal.Inc()
}

func IncBackendTimeout() {
	register()
	backendTimeoutTotal.Inc()
}

// sanitize 清理指标标签值，为空时返回 fallback。
func sanitize(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
