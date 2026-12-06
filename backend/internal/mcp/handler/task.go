package handler

import (
	"context"
	"errors"
	"fmt"
	"unicode/utf8"

	c "interview-agents/internal/mcp/client"
	"interview-agents/internal/mcp/tools"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type taskInput struct {
	JobID  uint64  `json:"job_id"`
	Action string  `json:"action"`
	Reason *string `json:"reason,omitempty"`
}

func (in taskInput) validate() error {
	if in.JobID == 0 || (in.Action != "get" && in.Action != "cancel") {
		return errors.New("expected positive job_id and action get or cancel")
	}
	if in.Reason != nil && (in.Action != "cancel" || utf8.RuneCountInString(*in.Reason) > 200) {
		return errors.New("reason is only allowed for cancel and must be at most 200 characters")
	}
	return nil
}
func ManageIngestTask(f RetrieverFactory) mcp.ToolHandlerFor[any, any] {
	return publicHandler(tools.ManageIngestTaskName, f, func(b Backend, ctx context.Context, in taskInput) (*c.IngestTaskResponse, error) {
		if in.Action == "get" {
			return b.GetIngestTask(ctx, in.JobID)
		}
		reason := ""
		if in.Reason != nil {
			reason = *in.Reason
		}
		return b.CancelIngestTask(ctx, in.JobID, reason)
	}, func(out *c.IngestTaskResponse) (string, int) {
		return fmt.Sprintf("入库任务 %d，状态 %s，建议轮询间隔 %d 毫秒。", out.JobID, out.Status, out.PollIntervalMs), 1
	}, taskInput.validate, func(out *c.IngestTaskResponse) []mcp.Content { return []mcp.Content{taskLink(out.JobID)} })
}
func taskLink(id uint64) *mcp.ResourceLink {
	return &mcp.ResourceLink{URI: fmt.Sprintf("rag://tasks/%d", id), Name: taskResource, MIMEType: resourceMIME}
}
