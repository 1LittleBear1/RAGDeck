package mcp

import (
	"fmt"
	"strings"

	ragclient "interview-agents/internal/mcp/client"
	"interview-agents/internal/mcp/handler"
	"interview-agents/internal/mcp/tools"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

const serverVersion = "0.2.0"

// NewServer 使用给定的 RetrieverFactory 创建 MCP Server 实例。
// 注册 retrieve_knowledge 工具及其处理器。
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
			Capabilities: &mcpsdk.ServerCapabilities{},
		},
	)
	retrieveHandler := handler.NewRetrieveHandler(retrieverFactory)
	mcpsdk.AddTool[handler.RetrieveKnowledgeInput, handler.RetrieveKnowledgeOutput](
		server,
		tools.RetrieveKnowledge(),
		retrieveHandler.Handle,
	)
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
	return handler.RetrieverFactoryFunc(func(req *mcpsdk.CallToolRequest) (handler.Retriever, error) {
		authorization := strings.TrimSpace(cfg.StdioAuthorizationHeader())
		if req != nil && req.Extra != nil && req.Extra.Header != nil {
			if header := strings.TrimSpace(req.Extra.Header.Get("Authorization")); header != "" {
				authorization = header
			}
		}
		if authorization == "" {
			return nil, fmt.Errorf("unauthorized: Authorization header is required")
		}
		return ragclient.NewWithAuthorization(cfg.RAGBaseURL, authorization, cfg.Timeout)
	})
}

// StdioAuthorizationHeader 返回 stdio 传输模式下的 Authorization 头值。
// RAGAccessToken 为空时返回空字符串。
func (c Config) StdioAuthorizationHeader() string {
	if strings.TrimSpace(c.RAGAccessToken) == "" {
		return ""
	}
	return "Bearer " + strings.TrimSpace(c.RAGAccessToken)
}
