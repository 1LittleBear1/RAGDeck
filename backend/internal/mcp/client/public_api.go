package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"interview-agents/internal/contexts/kb/domain"
)

type ListKnowledgeBasesRequest struct {
	Query string `json:"query,omitempty"`
}
type KnowledgeBaseItem struct {
	KBID          uint64 `json:"kb_id"`
	Name          string `json:"name"`
	Description   string `json:"description"`
	DocumentCount int64  `json:"document_count"`
}
type ListKnowledgeBasesResponse struct {
	Items []KnowledgeBaseItem `json:"items"`
	Total int                 `json:"total"`
}
type GetDocumentOutlineRequest struct {
	DocumentID uint64  `json:"document_id"`
	Version    *uint32 `json:"version,omitempty"`
	MaxNodes   *int    `json:"max_nodes,omitempty"`
}
type DocumentVersionInfo struct {
	DocumentID    uint64 `json:"document_id"`
	KBID          uint64 `json:"kb_id"`
	FileName      string `json:"file_name"`
	Version       uint32 `json:"version"`
	ActiveVersion uint32 `json:"active_version"`
	TotalChunks   int    `json:"total_chunks"`
}
type GetDocumentOutlineResponse struct {
	DocumentVersionInfo
	OutlineMode       string                    `json:"outline_mode"`
	Nodes             []*domain.OutlineTreeNode `json:"nodes"`
	NodeCount         int                       `json:"node_count"`
	ReturnedNodeCount int                       `json:"returned_node_count"`
	Truncated         bool                      `json:"truncated"`
}
type ReadChunkContextRequest struct {
	DocumentID uint64  `json:"document_id"`
	ChunkIndex int     `json:"chunk_index"`
	Version    *uint32 `json:"version,omitempty"`
	Before     *int    `json:"before,omitempty"`
	After      *int    `json:"after,omitempty"`
	MaxChars   *int    `json:"max_chars,omitempty"`
}
type ReadChunkContextResponse struct {
	DocumentVersionInfo
	domain.ChunkWindowBounds
	TotalChars       int                  `json:"total_chars"`
	Chunks           []domain.WindowChunk `json:"chunks"`
	CenterChunkIndex *int                 `json:"center_chunk_index,omitempty"`
}
type IngestNoteOrURLRequest struct {
	KBID uint64 `json:"kb_id"`
	domain.PublicIngestInput
}
type IngestNoteOrURLResponse struct {
	TaskID         string `json:"task_id"`
	TaskStatus     string `json:"task_status"`
	PollIntervalMs int    `json:"poll_interval_ms"`
	TaskURI        string `json:"task_uri,omitempty"`
	KBID           uint64 `json:"kb_id"`
	DocumentID     uint64 `json:"document_id"`
	JobID          uint64 `json:"job_id"`
	SourceType     string `json:"source_type"`
	Status         string `json:"status"`
	Reused         bool   `json:"reused"`
	Title          string `json:"title"`
}

func (c *Client) ListKnowledgeBases(ctx context.Context, in ListKnowledgeBasesRequest) (*ListKnowledgeBasesResponse, error) {
	q := url.Values{}
	if in.Query != "" {
		q.Set("q", in.Query)
	}
	return getPublic[ListKnowledgeBasesResponse](ctx, c, "/v1/knowledge-bases", q)
}

func setNumber[T int | uint32](q url.Values, name string, value *T) {
	if value != nil {
		q.Set(name, strconv.FormatInt(int64(*value), 10))
	}
}
func getPublic[T any](ctx context.Context, c *Client, path string, q url.Values) (*T, error) {
	if len(q) > 0 {
		path += "?" + q.Encode()
	}
	var result T
	if err := c.doJSON(ctx, http.MethodGet, path, nil, &result); err != nil {
		return nil, err
	}
	return &result, nil
}
func (c *Client) GetDocumentOutline(ctx context.Context, in GetDocumentOutlineRequest) (*GetDocumentOutlineResponse, error) {
	q := url.Values{}
	setNumber(q, "version", in.Version)
	setNumber(q, "max_nodes", in.MaxNodes)
	return getPublic[GetDocumentOutlineResponse](ctx, c, fmt.Sprintf("/v1/docs/%d/outline", in.DocumentID), q)
}
func (c *Client) ReadChunkContext(ctx context.Context, in ReadChunkContextRequest) (*ReadChunkContextResponse, error) {
	q := url.Values{}
	q.Set("chunk_index", strconv.Itoa(in.ChunkIndex))
	setNumber(q, "before", in.Before)
	setNumber(q, "after", in.After)
	setNumber(q, "version", in.Version)
	setNumber(q, "max_chars", in.MaxChars)
	return getPublic[ReadChunkContextResponse](ctx, c, fmt.Sprintf("/v1/docs/%d/chunks/window", in.DocumentID), q)
}
func (c *Client) IngestNoteOrURL(ctx context.Context, in IngestNoteOrURLRequest) (*IngestNoteOrURLResponse, error) {
	var result IngestNoteOrURLResponse
	if err := c.doJSON(ctx, http.MethodPost, fmt.Sprintf("/v1/knowledge-bases/%d/ingest", in.KBID), in.PublicIngestInput, &result); err != nil {
		return nil, err
	}
	// 滚动升级期间，旧版写入接口只有 reused 和 job_id。
	if result.TaskID == "" {
		result.TaskID = strconv.FormatUint(result.JobID, 10)
	}
	if result.TaskStatus == "" {
		status := domain.JobStatusPending
		if result.Reused {
			status = domain.JobStatusCompleted
		}
		result.TaskStatus, result.PollIntervalMs = domain.MapJobStatusToPublicTask(status)
	}
	return &result, nil
}

// IngestTaskResponse 是对外任务接口的脱敏快照。
type IngestTaskResponse struct {
	JobID           uint64     `json:"job_id"`
	TaskID          string     `json:"task_id"`
	KBID            uint64     `json:"kb_id"`
	DocumentID      uint64     `json:"document_id"`
	SnapshotVersion uint32     `json:"snapshot_version"`
	Status          string     `json:"status"`
	RawStatus       string     `json:"raw_status"`
	PollIntervalMs  int        `json:"poll_interval_ms"`
	RetryCount      int        `json:"retry_count"`
	ErrorCode       string     `json:"error_code"`
	ErrorMessage    string     `json:"error_message"`
	CreatedAt       time.Time  `json:"created_at"`
	StartedAt       *time.Time `json:"started_at"`
	FinishedAt      *time.Time `json:"finished_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

func (c *Client) GetIngestTask(ctx context.Context, id uint64) (*IngestTaskResponse, error) {
	return getPublic[IngestTaskResponse](ctx, c, fmt.Sprintf("/v1/ingest-jobs/%d", id), nil)
}
func (c *Client) CancelIngestTask(ctx context.Context, id uint64, reason string) (*IngestTaskResponse, error) {
	var result IngestTaskResponse
	if err := c.doJSON(ctx, http.MethodPost, fmt.Sprintf("/v1/ingest-jobs/%d/cancel", id), map[string]string{"reason": reason}, &result); err != nil {
		return nil, err
	}
	return &result, nil
}
