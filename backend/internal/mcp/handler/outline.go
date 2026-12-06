package handler

import (
	"fmt"
	"interview-agents/internal/contexts/kb/domain"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	c "interview-agents/internal/mcp/client"
	"interview-agents/internal/mcp/tools"
)

func GetDocumentOutline(f RetrieverFactory) mcp.ToolHandlerFor[any, any] {
	return publicHandler(tools.GetDocumentOutlineName, f, Backend.GetDocumentOutline, func(out *c.GetDocumentOutlineResponse) (string, int) {
		rows := []string{fmt.Sprintf("%s，版本 %d，显示 %d/%d 个目录节点。", out.FileName, out.Version, out.ReturnedNodeCount, out.NodeCount)}
		var walk func([]*domain.OutlineTreeNode)
		walk = func(nodes []*domain.OutlineTreeNode) {
			for _, n := range nodes {
				if n != nil {
					rows = append(rows, fmt.Sprintf("%s [%d..%d]", n.Title, n.ChunkStart, n.ChunkEnd))
					walk(n.Children)
				}
			}
		}
		walk(out.Nodes)
		return strings.Join(rows, "\n"), out.ReturnedNodeCount
	}, nil)
}
