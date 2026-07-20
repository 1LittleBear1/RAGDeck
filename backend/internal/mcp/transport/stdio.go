package transport

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// RunStdio 通过标准输入/输出运行 MCP Server，适用于 CLI 集成场景。
// 入参：ctx 为生命周期上下文，server 为 MCP Server 实例。
// 返回值：传输层错误或 context 取消时返回 error。
func RunStdio(ctx context.Context, server *mcp.Server) error {
	return server.Run(ctx, &mcp.StdioTransport{})
}
