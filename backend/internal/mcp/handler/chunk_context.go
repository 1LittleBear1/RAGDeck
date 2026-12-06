package handler

import (
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	c "interview-agents/internal/mcp/client"
	"interview-agents/internal/mcp/tools"
)

func ReadChunkContext(f RetrieverFactory) mcp.ToolHandlerFor[any, any] {
	return publicHandler(tools.ReadChunkContextName, f, Backend.ReadChunkContext, func(out *c.ReadChunkContextResponse) (string, int) {
		rows := []string{fmt.Sprintf("%s，版本 %d，切片 %d..%d。", out.FileName, out.Version, out.RangeStart, out.RangeEnd)}
		for _, chunk := range out.Chunks {
			rows = append(rows, fmt.Sprintf("[%d] %s", chunk.ChunkIndex, chunk.Content))
		}
		return strings.Join(rows, "\n"), len(out.Chunks)
	}, nil)
}
