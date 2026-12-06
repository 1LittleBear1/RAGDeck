// Package handler 提供 MCP 工具调用的请求处理逻辑，负责输入校验、上游调用和结果格式化。
package handler

import (
	"context"
	"encoding/json"
	"fmt"
	retrievaldomain "interview-agents/internal/contexts/retrieval/domain"
	"strings"
	"time"
	"unicode/utf8"

	ragclient "interview-agents/internal/mcp/client"
	internalmetrics "interview-agents/internal/mcp/metrics"
	"interview-agents/internal/mcp/tools"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	maxTopK                = 20
	maxQueryRunes          = 2000
	maxKBIDs               = 100
	maxMetadataFilterBytes = 16 << 10
	maxMetadataFilterDepth = 8
)

// Retriever 检索执行器接口，封装 RAG 服务的 retrieve 调用能力。
type Retriever interface {
	Retrieve(context.Context, ragclient.RetrieveRequest) (*ragclient.RetrieveResponse, error)
}

// RetrieverFactory 检索器工厂接口，根据 MCP 请求上下文创建对应的 Retriever 实例（如携带不同鉴权信息）。
type RetrieverFactory interface {
	RetrieverFor(*mcp.CallToolRequest) (Retriever, error)
}

// RetrieverFactoryFunc 将普通函数适配为 RetrieverFactory 接口的函数适配器。
type RetrieverFactoryFunc func(*mcp.CallToolRequest) (Retriever, error)

func (f RetrieverFactoryFunc) RetrieverFor(req *mcp.CallToolRequest) (Retriever, error) {
	return f(req)
}

// RetrieveKnowledgeInput retrieve_knowledge 工具的入参，包含查询文本、知识库 ID、TopK、策略档案和元数据过滤器。
type RetrieveKnowledgeInput struct {
	Query           string                              `json:"query"`
	KBIDs           []uint64                            `json:"kb_ids,omitempty"`
	KBID            uint64                              `json:"kb_id,omitempty"`
	TopK            int                                 `json:"top_k,omitempty"`
	StrategyProfile string                              `json:"strategy_profile,omitempty"`
	MetadataFilter  retrievaldomain.MetadataFilterInput `json:"metadata_filter,omitempty"`
}

// RetrieveKnowledgeOutput retrieve_knowledge 工具的结构化输出，包含检索结果和策略元数据。
type RetrieveKnowledgeOutput struct {
	RequestID          string                   `json:"request_id"`
	Items              []ragclient.RetrieveItem `json:"items"`
	AccessibleKBIDs    []uint64                 `json:"accessible_kb_ids"`
	StrategyVersion    string                   `json:"strategy_version,omitempty"`
	RequestCost        interface{}              `json:"request_cost,omitempty"`
	CitationCheck      interface{}              `json:"citation_check,omitempty"`
	Refusal            interface{}              `json:"refusal,omitempty"`
	EvidenceGateResult string                   `json:"evidence_gate_result,omitempty"`
}

// RetrieveHandler MCP retrieve_knowledge 工具的请求处理器。
type RetrieveHandler struct {
	retrieverFactory RetrieverFactory
}

// NewRetrieveHandler 创建 RetrieveHandler 实例，注入检索器工厂依赖。
func NewRetrieveHandler(retrieverFactory RetrieverFactory) *RetrieveHandler {
	return &RetrieveHandler{retrieverFactory: retrieverFactory}
}

// Handle 处理 retrieve_knowledge 工具调用：校验输入 → 获取检索器 → 调用 RAG 服务 → 格式化输出。
// 入参：ctx 为上下文，request 为 MCP 原始请求，input 为工具输入参数。
// 返回值：MCP 工具调用结果、结构化输出；输入校验失败或上游错误时通过 IsError 标记返回。
func (h *RetrieveHandler) Handle(
	ctx context.Context,
	request *mcp.CallToolRequest,
	input RetrieveKnowledgeInput,
) (*mcp.CallToolResult, RetrieveKnowledgeOutput, error) {
	startedAt := time.Now()
	// SDK 会先将参数解为浮点数再编码。从原始报文读取整数，保留 KB 与文档 ID 精度。
	if request != nil && request.Params != nil && len(request.Params.Arguments) > 0 {
		var exact RetrieveKnowledgeInput
		if err := json.Unmarshal(request.Params.Arguments, &exact); err != nil {
			return invalidCall(tools.RetrieveKnowledgeName, startedAt, err), RetrieveKnowledgeOutput{}, nil
		}
		input = exact
	}
	normalized, err := normalizeInput(input)
	if err != nil {
		internalmetrics.ObserveToolCall("retrieve_knowledge", "invalid_request", "invalid_request", durationMs(startedAt), 0)
		return toolErrorResult(err), RetrieveKnowledgeOutput{}, nil
	}

	retriever, err := h.retrieverFactory.RetrieverFor(request)
	if err != nil {
		internalmetrics.IncAuthMissing()
		internalmetrics.ObserveToolCall("retrieve_knowledge", "error", "unauthorized", durationMs(startedAt), 0)
		return toolErrorResult(err), RetrieveKnowledgeOutput{}, nil
	}

	response, err := retriever.Retrieve(ctx, normalized)
	if err != nil {
		return mapToolError(tools.RetrieveKnowledgeName, err, startedAt), RetrieveKnowledgeOutput{}, nil
	}

	output := RetrieveKnowledgeOutput{
		RequestID:          response.RequestID,
		Items:              response.Items,
		AccessibleKBIDs:    append([]uint64(nil), normalized.KBIDs...),
		StrategyVersion:    response.StrategyVersion,
		RequestCost:        response.RequestCost,
		CitationCheck:      response.CitationCheck,
		Refusal:            response.Refusal,
		EvidenceGateResult: response.EvidenceGateResult,
	}
	internalmetrics.ObserveToolCall("retrieve_knowledge", "success", "none", durationMs(startedAt), len(output.Items))
	result := &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: formatReadableResult(response)},
		},
	}
	seen := make(map[uint64]bool)
	for _, item := range response.Items {
		id := item.Citation.DocumentID
		if id == 0 || seen[id] {
			continue
		}
		seen[id] = true
		result.Content = append(result.Content, &mcp.ResourceLink{URI: fmt.Sprintf("rag://docs/%d/outline", id), Name: outlineResource, MIMEType: resourceMIME})
		if len(seen) == 5 {
			break
		}
	}
	return result, output, nil
}

// NormalizeRetrieveProfile 在 SDK 的枚举校验前归一化档位，并保留其余参数的原始 JSON。
func NormalizeRetrieveProfile(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, request mcp.Request) (mcp.Result, error) {
		params, ok := request.GetParams().(*mcp.CallToolParamsRaw)
		if method != "tools/call" || !ok || params.Name != tools.RetrieveKnowledgeName || len(params.Arguments) == 0 {
			return next(ctx, method, request)
		}
		started := time.Now()
		var args map[string]json.RawMessage
		if err := json.Unmarshal(params.Arguments, &args); err != nil {
			return invalidCall(tools.RetrieveKnowledgeName, started, err), nil
		}
		if raw, exists := args["strategy_profile"]; exists {
			var requested string
			if err := json.Unmarshal(raw, &requested); err != nil {
				return invalidCall(tools.RetrieveKnowledgeName, started, err), nil
			}
			profile, err := retrievaldomain.ResolveStrategyProfile(requested)
			if err != nil {
				return invalidCall(tools.RetrieveKnowledgeName, started, err), nil
			}
			if profile.Source != "request" {
				delete(args, "strategy_profile")
			} else if requested != profile.Name {
				args["strategy_profile"], err = json.Marshal(profile.Name)
				if err != nil {
					return nil, err
				}
			} else {
				return next(ctx, method, request)
			}
			params.Arguments, err = json.Marshal(args)
			if err != nil {
				return nil, err
			}
		}
		return next(ctx, method, request)
	}
}

// normalizeInput 校验并标准化工具输入，包括查询非空、长度限制、KB ID 去重、TopK 范围和元数据过滤器校验。
func normalizeInput(input RetrieveKnowledgeInput) (ragclient.RetrieveRequest, error) {
	query := strings.TrimSpace(input.Query)
	if query == "" {
		return ragclient.RetrieveRequest{}, fmt.Errorf("invalid_request: query is required")
	}
	if utf8.RuneCountInString(query) > maxQueryRunes {
		return ragclient.RetrieveRequest{}, fmt.Errorf("invalid_request: query must not exceed %d characters", maxQueryRunes)
	}

	kbIDs := make([]uint64, 0, len(input.KBIDs)+1)
	seen := make(map[uint64]struct{}, len(input.KBIDs)+1)
	for _, kbID := range input.KBIDs {
		if kbID == 0 {
			return ragclient.RetrieveRequest{}, fmt.Errorf("invalid_request: kb_ids must contain positive integers")
		}
		if _, exists := seen[kbID]; exists {
			continue
		}
		seen[kbID] = struct{}{}
		kbIDs = append(kbIDs, kbID)
	}
	if input.KBID > 0 {
		if _, exists := seen[input.KBID]; !exists {
			kbIDs = append(kbIDs, input.KBID)
		}
	}
	if len(kbIDs) == 0 {
		return ragclient.RetrieveRequest{}, fmt.Errorf("invalid_request: kb_id or kb_ids is required")
	}
	if len(kbIDs) > maxKBIDs {
		return ragclient.RetrieveRequest{}, fmt.Errorf("invalid_request: at most %d knowledge bases are allowed", maxKBIDs)
	}

	topK := input.TopK

	if topK < 0 || topK > maxTopK {
		return ragclient.RetrieveRequest{}, fmt.Errorf("invalid_request: top_k must be between 1 and %d", maxTopK)
	}
	if err := validateMetadataFilter(input.MetadataFilter); err != nil {
		return ragclient.RetrieveRequest{}, err
	}

	if _, _, err := retrievaldomain.ResolveSearchPolicy(input.StrategyProfile, input.MetadataFilter); err != nil {
		return ragclient.RetrieveRequest{}, fmt.Errorf("invalid_request: %w", err)
	}
	return ragclient.RetrieveRequest{
		Query:           query,
		KBIDs:           kbIDs,
		TopK:            topK,
		StrategyProfile: strings.TrimSpace(input.StrategyProfile),
		MetadataFilter:  input.MetadataFilter,
	}, nil
}

func validateMetadataFilter(filter map[string]interface{}) error {
	if filter == nil {
		return nil
	}
	data, err := json.Marshal(filter)
	if err != nil {
		return fmt.Errorf("invalid_request: metadata_filter must be valid JSON")
	}
	if len(data) > maxMetadataFilterBytes {
		return fmt.Errorf("invalid_request: metadata_filter exceeds %d bytes", maxMetadataFilterBytes)
	}
	if valueDepth(filter) > maxMetadataFilterDepth {
		return fmt.Errorf("invalid_request: metadata_filter nesting exceeds %d levels", maxMetadataFilterDepth)
	}
	return nil
}

// valueDepth 递归计算 JSON 值的嵌套深度。
func valueDepth(value interface{}) int {
	switch typed := value.(type) {
	case map[string]interface{}:
		maxChild := 0
		for _, child := range typed {
			if depth := valueDepth(child); depth > maxChild {
				maxChild = depth
			}
		}
		return maxChild + 1
	case []interface{}:
		maxChild := 0
		for _, child := range typed {
			if depth := valueDepth(child); depth > maxChild {
				maxChild = depth
			}
		}
		return maxChild + 1
	default:
		return 0
	}
}

// formatReadableResult 将检索响应格式化为人类可读的文本，包含分数、来源和内容摘要。
func formatReadableResult(response *ragclient.RetrieveResponse) string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "Retrieved %d item(s).", len(response.Items))
	if response.RequestID != "" {
		fmt.Fprintf(&builder, "\nrequest_id: %s", response.RequestID)
	}
	for index, item := range response.Items {
		fmt.Fprintf(
			&builder,
			"\n\n[%d] score=%.4f source=%s kb_id=%d document_id=%d chunk_index=%d\n%s",
			index+1,
			item.Score,
			fallback(item.Citation.FileName, "unknown"),
			item.Citation.KBID,
			item.Citation.DocumentID,
			item.Citation.ChunkIndex,
			item.Content,
		)
	}
	if response.Refusal != nil {
		builder.WriteString("\n\nResponse contains refusal metadata; inspect the structured payload before answering.")
	}
	return builder.String()
}

// toolErrorResult 将输入校验错误转换为 MCP 工具调用错误结果。
func toolErrorResult(err error) *mcp.CallToolResult {
	message := strings.TrimSpace(err.Error())
	code, detail := splitErrorCode(message)
	payload := map[string]interface{}{
		"code":      code,
		"message":   detail,
		"retryable": false,
	}
	return errorPayload(payload)
}

func splitErrorCode(message string) (string, string) {
	code := "invalid_request"
	detail := message
	if head, tail, ok := strings.Cut(message, ":"); ok {
		code = strings.TrimSpace(head)
		if strings.TrimSpace(tail) != "" {
			detail = strings.TrimSpace(tail)
		}
	}
	return code, detail
}

// fallback 返回非空值或默认值。
func fallback(value, defaultValue string) string {
	if strings.TrimSpace(value) == "" {
		return defaultValue
	}
	return value
}

func durationMs(startedAt time.Time) float64 {
	return float64(time.Since(startedAt).Milliseconds())
}
