package mcp

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	ragclient "interview-agents/internal/mcp/client"
	"interview-agents/internal/mcp/handler"
	"interview-agents/internal/mcp/tools"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

const serverVersion = "0.4.0"

// NewServer 使用给定的 RetrieverFactory 创建 MCP Server 实例。
// 六种工具和四类资源固定注册，每次调用使用当前请求的认证信息。
// 入参：retrieverFactory 为检索器工厂，必填。
// 返回值：配置好的 MCP Server 实例；retrieverFactory 为 nil 时返回 error。
func NewServer(retrieverFactory handler.RetrieverFactory) (*mcpsdk.Server, error) {
	if retrieverFactory == nil {
		return nil, fmt.Errorf("retrieverFactory is required")
	}

	server := mcpsdk.NewServer(
		&mcpsdk.Implementation{
			Name:    "rag-mcp-server",
			Title:   "RAG Retrieval MCP Server",
			Version: serverVersion,
		},
		&mcpsdk.ServerOptions{
			GetSessionID: func() string { return "" },
			Capabilities: &mcpsdk.ServerCapabilities{Resources: &mcpsdk.ResourceCapabilities{}},
		},
	)
	server.AddReceivingMiddleware(handler.NormalizeSchemaErrors, handler.NormalizeRetrieveProfile)
	retrieveHandler := handler.NewRetrieveHandler(retrieverFactory)
	// 保留 SDK 的输入 Schema 校验，结构化输出使用原始精度。
	mcpsdk.AddTool(server, tools.RetrieveKnowledge(), func(ctx context.Context, req *mcpsdk.CallToolRequest, _ any) (*mcpsdk.CallToolResult, any, error) {
		res, out, err := retrieveHandler.Handle(ctx, req, handler.RetrieveKnowledgeInput{})
		if err == nil && !res.IsError {
			res.StructuredContent = out
		}
		return res, nil, err
	})
	mcpsdk.AddTool(server, tools.ListKnowledgeBases(), handler.ListKnowledgeBases(retrieverFactory))
	mcpsdk.AddTool(server, tools.GetDocumentOutline(), handler.GetDocumentOutline(retrieverFactory))
	mcpsdk.AddTool(server, tools.ReadChunkContext(), handler.ReadChunkContext(retrieverFactory))
	mcpsdk.AddTool(server, tools.IngestNoteOrURL(), handler.IngestNoteOrURL(retrieverFactory))
	mcpsdk.AddTool(server, tools.ManageIngestTask(), handler.ManageIngestTask(retrieverFactory))
	handler.RegisterResources(server, retrieverFactory)
	return server, nil
}

// NewServerFromConfig 从配置创建 MCP Server，内部构建基于配置的 RetrieverFactory。
func NewServerFromConfig(cfg Config) (*mcpsdk.Server, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return NewServer(NewRetrieverFactoryFromConfig(cfg))
}

// NewRetrieverFactoryFromConfig 根据配置创建 RetrieverFactory。
// 工厂函数从请求头提取 Authorization，stdio 模式使用配置中的 RAGAccessToken 作为后备。
func NewRetrieverFactoryFromConfig(cfg Config) handler.RetrieverFactory {
	return requestBackendFactory{cfg}
}

type requestBackendFactory struct{ cfg Config }

func (f requestBackendFactory) RetrieverFor(req *mcpsdk.CallToolRequest) (handler.Retriever, error) {
	if req != nil && req.Extra != nil {
		return f.BackendForHeader(req.Extra.Header)
	}
	return f.BackendForHeader(nil)
}
func (f requestBackendFactory) BackendForHeader(header http.Header) (handler.Backend, error) {
	authorization := strings.TrimSpace(header.Get("Authorization"))
	if authorization == "" && f.cfg.Transport == "stdio" {
		authorization = f.cfg.StdioAuthorizationHeader()
	}
	if authorization == "" {
		return nil, fmt.Errorf("unauthorized: Authorization header is required")
	}
	return ragclient.NewWithAuthorization(f.cfg.RAGBaseURL, authorization, f.cfg.Timeout)
}

// StdioAuthorizationHeader 返回 stdio 传输模式下的 Authorization 头值。
// RAGAccessToken 为空时返回空字符串。
func (c Config) StdioAuthorizationHeader() string {
	if strings.TrimSpace(c.RAGAccessToken) == "" {
		return ""
	}
	return "Bearer " + strings.TrimSpace(c.RAGAccessToken)
}
