package handler

import (
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	c "interview-agents/internal/mcp/client"
	"interview-agents/internal/mcp/tools"
)

func IngestNoteOrURL(f RetrieverFactory) mcp.ToolHandlerFor[any, any] {
	return publicHandler(tools.IngestNoteOrURLName, f, Backend.IngestNoteOrURL, func(out *c.IngestNoteOrURLResponse) (string, int) {
		return fmt.Sprintf("知识库 %d，文档 %d，入库任务 %d，状态 %s。", out.KBID, out.DocumentID, out.JobID, out.Status), 1
	}, func(in c.IngestNoteOrURLRequest) error { return in.Validate() }, func(out *c.IngestNoteOrURLResponse) []mcp.Content {
		if out.JobID == 0 {
			return nil
		}
		link := taskLink(out.JobID)
		out.TaskURI = link.URI
		return []mcp.Content{link}
	})
}
