package handler

import (
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	c "interview-agents/internal/mcp/client"
	"interview-agents/internal/mcp/tools"
)

func ListKnowledgeBases(f RetrieverFactory) mcp.ToolHandlerFor[any, any] {
	return publicHandler(tools.ListKnowledgeBasesName, f, Backend.ListKnowledgeBases, func(out *c.ListKnowledgeBasesResponse) (string, int) {
		rows := []string{fmt.Sprintf("可访问 %d 个知识库。", out.Total)}
		for _, kb := range out.Items {
			rows = append(rows, fmt.Sprintf("%s (kb_id=%d，%d 篇文档) %s", kb.Name, kb.KBID, kb.DocumentCount, kb.Description))
		}
		return strings.Join(rows, "\n"), len(out.Items)
	}, nil)
}
