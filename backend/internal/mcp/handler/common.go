package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	c "interview-agents/internal/mcp/client"
	internalmetrics "interview-agents/internal/mcp/metrics"
	"interview-agents/internal/mcp/tools"
)

// HeaderBackendFactory 为资源读取使用和工具调用相同的凭据来源。
type HeaderBackendFactory interface {
	BackendForHeader(http.Header) (Backend, error)
}

type Backend interface {
	GetIngestTask(context.Context, uint64) (*c.IngestTaskResponse, error)
	CancelIngestTask(context.Context, uint64, string) (*c.IngestTaskResponse, error)
	Retriever
	ListKnowledgeBases(context.Context, c.ListKnowledgeBasesRequest) (*c.ListKnowledgeBasesResponse, error)
	GetDocumentOutline(context.Context, c.GetDocumentOutlineRequest) (*c.GetDocumentOutlineResponse, error)
	ReadChunkContext(context.Context, c.ReadChunkContextRequest) (*c.ReadChunkContextResponse, error)
	IngestNoteOrURL(context.Context, c.IngestNoteOrURLRequest) (*c.IngestNoteOrURLResponse, error)
}

// BackendFactory 根据每次调用的凭证创建完整后端；旧检索工厂可继续使用。
type BackendFactory func(*mcp.CallToolRequest) (Backend, error)

func (f BackendFactory) RetrieverFor(r *mcp.CallToolRequest) (Retriever, error) { return f(r) }

func invalidCall(name string, started time.Time, err error) *mcp.CallToolResult {
	internalmetrics.ObserveToolCall(name, "invalid_request", "invalid_request", durationMs(started), 0)
	return toolErrorResult(fmt.Errorf("invalid_request: %w", err))
}

// NormalizeSchemaErrors 将 SDK 在进入工具前发现的参数错误转为稳定的业务错误，避免回显正文。
func NormalizeSchemaErrors(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, request mcp.Request) (mcp.Result, error) {
		started := time.Now()
		res, err := next(ctx, method, request)
		params, ok := request.GetParams().(*mcp.CallToolParamsRaw)
		result, isTool := res.(*mcp.CallToolResult)
		if method == "tools/call" && ok && isTool && result.IsError && result.StructuredContent == nil {
			return invalidCall(params.Name, started, errors.New("arguments do not match the tool schema")), nil
		}
		return res, err
	}
}

// publicHandler 让 SDK 按公布的 Schema 验证参数，再从原始 JSON 读取 ID。
// 直接设置结构化响应，避免 SDK 在校验输出时将大整数转换为浮点数。
func publicHandler[I, O any](name string, factory RetrieverFactory, call func(Backend, context.Context, I) (*O, error), summary func(*O) (string, int), validate func(I) error, links ...func(*O) []mcp.Content) mcp.ToolHandlerFor[any, any] {
	return func(ctx context.Context, req *mcp.CallToolRequest, _ any) (*mcp.CallToolResult, any, error) {
		started := time.Now()
		var in I
		if len(req.Params.Arguments) > 0 {
			if err := json.Unmarshal(req.Params.Arguments, &in); err != nil {
				return invalidCall(name, started, errors.New("invalid argument type or range")), nil, nil
			}
		}
		if validate != nil {
			if err := validate(in); err != nil {
				return invalidCall(name, started, err), nil, nil
			}
		}
		retriever, err := factory.RetrieverFor(req)
		if err != nil {
			internalmetrics.IncAuthMissing()
			internalmetrics.ObserveToolCall(name, "error", "unauthorized", durationMs(started), 0)
			return toolErrorResult(errors.New("unauthorized: Authorization header is required")), nil, nil
		}
		backend, ok := retriever.(Backend)
		if !ok {
			return mapToolError(name, &c.UpstreamError{Code: "backend_unavailable", Message: "Tool backend unavailable", Retryable: true}, started), nil, nil
		}
		out, err := call(backend, ctx, in)
		if err != nil {
			return mapToolError(name, err, started), nil, nil
		}
		if out == nil {
			return mapToolError(name, errors.New("empty backend response"), started), nil, nil
		}
		text, count := summary(out)
		internalmetrics.ObserveToolCall(name, "success", "none", durationMs(started), count)
		content := []mcp.Content{&mcp.TextContent{Text: text}}
		for _, add := range links {
			content = append(content, add(out)...)
		}
		return &mcp.CallToolResult{Content: content, StructuredContent: out}, nil, nil
	}
}

func mapToolError(name string, err error, startedAt time.Time) *mcp.CallToolResult {
	var upstream *c.UpstreamError
	if !errors.As(err, &upstream) {
		upstream = &c.UpstreamError{Code: "backend_error", Message: "Tool backend failed"}
	}
	switch upstream.Code {
	case "unauthorized":
		internalmetrics.IncAuthMissing()
	case "forbidden":
		internalmetrics.IncForbidden()
	case "backend_timeout":
		internalmetrics.IncBackendTimeout()
	}
	internalmetrics.IncUpstreamError(upstream.Code)
	internalmetrics.ObserveToolCall(name, "error", upstream.Code, durationMs(startedAt), 0)
	message := upstream.Message
	if name == tools.IngestNoteOrURLName {
		message = "Ingest request failed"
		if upstream.Code == "forbidden" {
			message = "Ingest permission or knowledge base access denied"
		}
	}
	payload := map[string]any{"code": upstream.Code, "message": message, "retryable": upstream.Retryable}
	if upstream.Code == "conflict" && upstream.BusinessCode == "JOB_CANCEL_NOT_ALLOWED" {
		payload["error_code"] = upstream.BusinessCode
	}
	if upstream.RequestID != "" {
		payload["request_id"] = upstream.RequestID
	}
	return errorPayload(payload)
}
func errorPayload(payload map[string]any) *mcp.CallToolResult {
	body, err := json.Marshal(payload)
	if err != nil {
		body = []byte(`{"code":"backend_error","retryable":false}`)
	}
	return &mcp.CallToolResult{IsError: true, StructuredContent: payload, Content: []mcp.Content{&mcp.TextContent{Text: string(body)}}}
}
