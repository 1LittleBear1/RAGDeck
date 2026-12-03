// Package mcp 提供 MCP Server 的配置加载、校验和传输模式管理。
package mcp

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultHTTPMaxBodyBytes int64 = 1 << 20
	defaultTransport              = "http"
	defaultHost                   = "127.0.0.1"
	defaultPort                   = 8898
	defaultEndpoint               = "/mcp"
	defaultUpstreamTimeout        = 5 * time.Second
)

// Config MCP Server 运行配置，涵盖传输模式、监听地址、上游 RAG 连接、安全策略和超时控制等。
type Config struct {
	Enabled             bool
	AppEnv              string
	Transport           string
	Host                string
	Port                int
	Endpoint            string
	AllowedOrigins      []string
	RAGBaseURL          string
	RAGAccessToken      string
	Timeout             time.Duration
	EnableLegacyAppID   bool
	DisableMetrics      bool
	DisableHTTPAuth     bool
	SessionTimeout      time.Duration
	RequireOriginHeader bool
	HTTPJSONResponse    bool
	HTTPMaxBodyBytes    int64
}

// LoadConfigFromEnv 从环境变量加载 MCP Server 配置，解析完成后自动执行校验。
// 环境变量缺失或格式非法时返回描述性 error。
func LoadConfigFromEnv() (Config, error) {
	timeout := defaultUpstreamTimeout
	if raw := strings.TrimSpace(os.Getenv("MCP_UPSTREAM_TIMEOUT_MS")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed <= 0 {
			return Config{}, fmt.Errorf("MCP_UPSTREAM_TIMEOUT_MS must be a positive integer")
		}
		timeout = time.Duration(parsed) * time.Millisecond
	}

	port := defaultPort
	if raw := strings.TrimSpace(os.Getenv("MCP_PORT")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed <= 0 || parsed > 65535 {
			return Config{}, fmt.Errorf("MCP_PORT must be between 1 and 65535")
		}
		port = parsed
	}

	sessionTimeout := 5 * time.Minute
	if raw := strings.TrimSpace(os.Getenv("MCP_SESSION_TIMEOUT_MS")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed <= 0 {
			return Config{}, fmt.Errorf("MCP_SESSION_TIMEOUT_MS must be a positive integer")
		}
		sessionTimeout = time.Duration(parsed) * time.Millisecond
	}

	maxBody, err := strconv.ParseInt(defaultStringEnv("MCP_HTTP_MAX_BODY_BYTES", strconv.FormatInt(DefaultHTTPMaxBodyBytes, 10)), 10, 64)
	if err != nil || maxBody == 0 {
		return Config{}, fmt.Errorf("MCP_HTTP_MAX_BODY_BYTES must be between 1024 and 16777216")
	}
	jsonResponse, err := strconv.ParseBool(defaultStringEnv("MCP_HTTP_JSON_RESPONSE", "true"))
	if err != nil {
		return Config{}, fmt.Errorf("MCP_HTTP_JSON_RESPONSE must be a boolean")
	}
	cfg := Config{
		HTTPJSONResponse: jsonResponse, HTTPMaxBodyBytes: maxBody,
		Enabled:             readBoolEnv("MCP_ENABLED", true),
		AppEnv:              strings.ToLower(strings.TrimSpace(defaultStringEnv("APP_ENV", "dev"))),
		Transport:           strings.ToLower(strings.TrimSpace(defaultStringEnv("MCP_TRANSPORT", defaultTransport))),
		Host:                strings.TrimSpace(defaultStringEnv("MCP_HOST", defaultHost)),
		Port:                port,
		Endpoint:            normalizeEndpoint(defaultStringEnv("MCP_ENDPOINT", defaultEndpoint)),
		AllowedOrigins:      parseCSVEnv("MCP_ALLOWED_ORIGINS"),
		RAGBaseURL:          strings.TrimSpace(os.Getenv("RAG_BASE_URL")),
		RAGAccessToken:      strings.TrimSpace(os.Getenv("RAG_ACCESS_TOKEN")),
		Timeout:             timeout,
		EnableLegacyAppID:   readBoolEnv("MCP_ENABLE_LEGACY_APP_ID", false),
		DisableMetrics:      readBoolEnv("MCP_DISABLE_METRICS", false),
		DisableHTTPAuth:     readBoolEnv("MCP_DISABLE_HTTP_AUTH", false),
		SessionTimeout:      sessionTimeout,
		RequireOriginHeader: readBoolEnv("MCP_REQUIRE_ORIGIN_HEADER", false),
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validate 校验配置合法性，包括传输模式、生产环境安全约束、上游 URL 格式和端口范围等。
// 校验失败时返回描述性 error。
func (c Config) Validate() error {
	if c.HTTPMaxBodyBytes != 0 && (c.HTTPMaxBodyBytes < 1024 || c.HTTPMaxBodyBytes > 16<<20) {
		return fmt.Errorf("MCP_HTTP_MAX_BODY_BYTES must be between 1024 and 16777216")
	}
	if !c.Enabled {
		return fmt.Errorf("MCP_ENABLED is false")
	}
	if c.Transport != "stdio" && c.Transport != "http" {
		return fmt.Errorf("MCP_TRANSPORT must be either \"stdio\" or \"http\"")
	}
	if c.isProd() {
		if c.Transport == "stdio" {
			return fmt.Errorf("MCP_TRANSPORT=stdio is not allowed when APP_ENV=prod; use MCP_TRANSPORT=http for production")
		}
		if c.Transport == "http" && len(c.AllowedOrigins) == 0 {
			return fmt.Errorf("MCP_ALLOWED_ORIGINS is required when APP_ENV=prod and MCP_TRANSPORT=http")
		}
	}
	if c.RAGBaseURL == "" {
		return fmt.Errorf("RAG_BASE_URL is required")
	}
	parsed, err := url.Parse(c.RAGBaseURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return fmt.Errorf("RAG_BASE_URL must be an absolute HTTP(S) URL")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return fmt.Errorf("RAG_BASE_URL must use http or https")
	}
	if c.Timeout <= 0 {
		return fmt.Errorf("upstream timeout must be positive")
	}
	if c.Endpoint == "" || !strings.HasPrefix(c.Endpoint, "/") {
		return fmt.Errorf("MCP_ENDPOINT must start with /")
	}
	if c.Transport == "stdio" && c.RAGAccessToken == "" {
		return fmt.Errorf("RAG_ACCESS_TOKEN is required for stdio transport")
	}
	if c.EnableLegacyAppID {
		return fmt.Errorf("MCP_ENABLE_LEGACY_APP_ID is not supported in MCP Server V1")
	}
	if c.Port <= 0 || c.Port > 65535 {
		return fmt.Errorf("MCP_PORT must be between 1 and 65535")
	}
	if c.SessionTimeout <= 0 {
		return fmt.Errorf("MCP_SESSION_TIMEOUT_MS must be positive")
	}
	return nil
}

// ListenAddress 返回 HTTP 传输模式下的监听地址，格式为 "host:port"。
func (c Config) ListenAddress() string {
	return fmt.Sprintf("%s:%d", c.Host, c.Port)
}

// UpstreamReadyURL 返回上游 RAG 服务的就绪检查 URL。
func (c Config) UpstreamReadyURL() string {
	return joinURLPath(c.RAGBaseURL, "/readyz")
}

// UpstreamHealthURL 返回上游 RAG 服务的健康检查 URL。
func (c Config) UpstreamHealthURL() string {
	return joinURLPath(c.RAGBaseURL, "/healthz")
}

// isProd 判断当前是否为生产环境（APP_ENV=prod，忽略大小写）。
func (c Config) isProd() bool {
	return strings.EqualFold(strings.TrimSpace(c.AppEnv), "prod")
}

// defaultStringEnv 读取环境变量，为空时返回 fallback 默认值。
func defaultStringEnv(name, fallback string) string {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback
	}
	return value
}

// readBoolEnv 读取布尔类型环境变量，解析失败或为空时返回 fallback 默认值。
func readBoolEnv(name string, fallback bool) bool {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}
	return parsed
}

// parseCSVEnv 读取逗号分隔的环境变量，去重并去空后返回字符串切片。
func parseCSVEnv(name string) []string {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, part := range parts {
		item := strings.TrimSpace(part)
		if item == "" {
			continue
		}
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		result = append(result, item)
	}
	return result
}

// normalizeEndpoint 标准化 endpoint 路径，确保以 "/" 开头，为空时返回默认值。
func normalizeEndpoint(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return defaultEndpoint
	}
	if !strings.HasPrefix(value, "/") {
		value = "/" + value
	}
	return value
}

// joinURLPath 拼接 base URL 和 path，去除重复的 "/" 分隔符。
func joinURLPath(base, path string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	path = "/" + strings.TrimLeft(strings.TrimSpace(path), "/")
	return base + path
}
