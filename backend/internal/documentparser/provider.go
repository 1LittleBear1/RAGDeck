package documentparser

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Provider 解析服务提供方接口，将原始文件解析为归一化文档。
type Provider interface {
	Parse(ctx context.Context, req ProviderRequest) (*NormalizedDocument, error)
}

// ProviderConfig 解析服务提供方配置，记录提供方名称、端点、超时与自定义 HTTP 客户端。
type ProviderConfig struct {
	Provider string
	Endpoint string
	Timeout  time.Duration
	Client   *http.Client
}

// NewProvider 根据配置创建解析服务提供方实例，目前支持 http/docling-http 类型，默认为 http。
func NewProvider(cfg ProviderConfig) (Provider, error) {
	name := strings.ToLower(strings.TrimSpace(cfg.Provider))
	if name == "" {
		name = "http"
	}

	switch name {
	case "http", "http-parser", "docling-http":
		if isUnsetEndpoint(cfg.Endpoint) {
			return nil, fmt.Errorf("parser provider endpoint is empty")
		}
		return NewHTTPProvider(HTTPProviderConfig{
			Endpoint: strings.TrimSpace(cfg.Endpoint),
			Timeout:  cfg.Timeout,
			Client:   cfg.Client,
		}), nil
	default:
		return nil, fmt.Errorf("unsupported parser provider: %s", cfg.Provider)
	}
}

func isUnsetEndpoint(endpoint string) bool {
	trimmed := strings.TrimSpace(endpoint)
	return trimmed == "" || strings.Contains(trimmed, "$")
}
