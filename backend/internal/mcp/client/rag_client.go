// Package client 提供 RAG 检索服务的 HTTP 客户端，封装请求构建、响应解析和错误映射。
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// maxResponseBodyBytes 上游响应体最大字节数（8MB），超出视为异常。
const maxResponseBodyBytes = 8 << 20

// RetrieveRequest RAG 检索请求参数，包含查询文本、知识库 ID 列表、TopK 和策略配置。
type RetrieveRequest struct {
	Query           string                 `json:"query"`
	KBIDs           []uint64               `json:"kb_ids"`
	TopK            int                    `json:"top_k"`
	StrategyProfile string                 `json:"strategy_profile,omitempty"`
	MetadataFilter  map[string]interface{} `json:"metadata_filter,omitempty"`
}

// RetrieveResponse RAG 检索响应，包含请求 ID、检索结果列表、策略版本和附加元数据。
type RetrieveResponse struct {
	RequestID          string         `json:"request_id"`
	Items              []RetrieveItem `json:"items"`
	StrategyVersion    string         `json:"strategy_version,omitempty"`
	RequestCost        interface{}    `json:"request_cost,omitempty"`
	CitationCheck      interface{}    `json:"citation_check,omitempty"`
	Refusal            interface{}    `json:"refusal,omitempty"`
	EvidenceGateResult string         `json:"evidence_gate_result,omitempty"`
}

// RetrieveItem 单条检索结果，包含内容文本、相关性分数、引用信息和来源路由。
type RetrieveItem struct {
	Content  string   `json:"content"`
	Score    float64  `json:"score"`
	Citation Citation `json:"citation"`
	Source   Source   `json:"source"`
}

// Citation 检索结果的引用信息，标识知识库、文档、切片位置和文件名。
type Citation struct {
	KBID       uint64 `json:"kb_id"`
	DocumentID uint64 `json:"document_id"`
	ChunkID    string `json:"chunk_id"`
	FileName   string `json:"file_name"`
	ChunkIndex int    `json:"chunk_index"`
}

// Source 检索结果的来源路由信息，记录检索使用的集合和版本。
type Source struct {
	Route            string `json:"route"`
	Collection       string `json:"collection"`
	RetrieverVersion string `json:"retriever_version"`
}

// UpstreamError 上游 RAG 服务返回的错误，包含状态码、错误码、是否可重试等信息。
type UpstreamError struct {
	StatusCode int
	Code       string
	Message    string
	RequestID  string
	Retryable  bool
}

// Error 返回格式化的错误信息，包含错误码、消息和请求 ID。
func (e *UpstreamError) Error() string {
	if e.RequestID != "" {
		return fmt.Sprintf("%s: %s (request_id=%s)", e.Code, e.Message, e.RequestID)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// Client RAG 检索服务的 HTTP 客户端，封装检索请求的构建、发送和响应解析。
type Client struct {
	endpoint      string
	authorization string
	httpClient    *http.Client
}

// New 使用 Access Token 创建 RAG 检索客户端。
// baseURL 为 RAG 服务地址，token 为访问令牌，timeout 为请求超时时间。
func New(baseURL, token string, timeout time.Duration) (*Client, error) {
	return NewWithAuthorization(baseURL, "Bearer "+strings.TrimSpace(token), timeout)
}

// NewWithAuthorization 使用自定义 Authorization 头创建 RAG 检索客户端。
// 适用于非 Bearer Token 的鉴权场景（如 MCP stdio 模式下由外部注入完整 Authorization 值）。
func NewWithAuthorization(baseURL, authorization string, timeout time.Duration) (*Client, error) {
	baseURL = strings.TrimSpace(baseURL)
	parsed, err := url.Parse(baseURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return nil, fmt.Errorf("invalid RAG base URL")
	}
	if timeout <= 0 {
		return nil, fmt.Errorf("timeout must be positive")
	}
	return &Client{
		endpoint:      strings.TrimRight(baseURL, "/") + "/v1/retrieve",
		authorization: strings.TrimSpace(authorization),
		httpClient:    &http.Client{Timeout: timeout},
	}, nil
}

// Retrieve 向 RAG 服务发送检索请求并解析响应。
// 入参：ctx 为上下文（支持超时取消），req 为检索请求参数。
// 返回值：检索响应；网络错误、超时、上游错误或响应体过大时返回 *UpstreamError。
func (c *Client) Retrieve(ctx context.Context, req RetrieveRequest) (*RetrieveResponse, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal retrieve request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create retrieve request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	if c.authorization != "" {
		httpReq.Header.Set("Authorization", c.authorization)
	}

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			return nil, &UpstreamError{
				Code:      "backend_timeout",
				Message:   "RAG retrieval timed out",
				Retryable: true,
			}
		}
		return nil, &UpstreamError{
			Code:      "backend_unavailable",
			Message:   "RAG service is unavailable",
			Retryable: true,
		}
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBodyBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read retrieve response: %w", err)
	}
	if len(respBody) > maxResponseBodyBytes {
		return nil, &UpstreamError{
			StatusCode: resp.StatusCode,
			Code:       "backend_error",
			Message:    "RAG response exceeded the size limit",
			Retryable:  true,
		}
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, decodeUpstreamError(resp.StatusCode, respBody)
	}

	result, err := decodeRetrieveResponse(respBody)
	if err != nil {
		return nil, &UpstreamError{
			StatusCode: resp.StatusCode,
			Code:       "backend_error",
			Message:    "RAG service returned an invalid response",
			Retryable:  true,
		}
	}
	return result, nil
}

type responseEnvelope struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

// decodeRetrieveResponse 解析 RAG 服务的 JSON 响应，支持信封格式（code/message/data）和裸格式。
func decodeRetrieveResponse(body []byte) (*RetrieveResponse, error) {
	var envelope responseEnvelope
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, err
	}

	payload := body
	if envelope.Data != nil {
		if envelope.Code != 0 && envelope.Code != http.StatusOK {
			return nil, fmt.Errorf("RAG API returned code %d", envelope.Code)
		}
		payload = envelope.Data
	}

	var result RetrieveResponse
	if err := json.Unmarshal(payload, &result); err != nil {
		return nil, err
	}
	if result.Items == nil {
		result.Items = []RetrieveItem{}
	}
	return &result, nil
}

// decodeUpstreamError 从 HTTP 错误响应体中解析 UpstreamError，提取错误消息和请求 ID。
func decodeUpstreamError(statusCode int, body []byte) *UpstreamError {
	var envelope struct {
		Message   string `json:"message"`
		RequestID string `json:"request_id"`
		Data      struct {
			RequestID string `json:"request_id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(body, &envelope)

	message := strings.TrimSpace(envelope.Message)
	if message == "" {
		message = http.StatusText(statusCode)
	}
	requestID := envelope.RequestID
	if requestID == "" {
		requestID = envelope.Data.RequestID
	}

	code, retryable := mapStatus(statusCode)
	return &UpstreamError{
		StatusCode: statusCode,
		Code:       code,
		Message:    message,
		RequestID:  requestID,
		Retryable:  retryable,
	}
}

func mapStatus(statusCode int) (string, bool) {
	switch statusCode {
	case http.StatusBadRequest:
		return "invalid_request", false
	case http.StatusUnauthorized:
		return "unauthorized", false
	case http.StatusForbidden:
		return "forbidden", false
	case http.StatusNotFound:
		return "not_found", false
	case http.StatusTooManyRequests:
		return "rate_limited", true
	case http.StatusServiceUnavailable:
		return "backend_unavailable", true
	case http.StatusGatewayTimeout:
		return "backend_timeout", true
	default:
		return "backend_error", statusCode >= http.StatusInternalServerError
	}
}
