package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	c "interview-agents/internal/mcp/client"
	"interview-agents/internal/mcp/metrics"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	catalogResource = "authorized_knowledge_bases"
	outlineResource = "document_outline"
	chunkResource   = "document_chunk_context"
	taskResource    = "ingest_task_status"
	resourceMIME    = "application/json"
)

// RegisterResources 只注册可按固定坐标读取的资源，每次读取独立传递请求凭据。
func RegisterResources(server *mcp.Server, f RetrieverFactory) {
	server.AddResource(&mcp.Resource{URI: "rag://knowledge-bases", Name: catalogResource, MIMEType: resourceMIME}, readResource(f, catalogResource))
	for _, t := range []mcp.ResourceTemplate{
		{Name: outlineResource, URITemplate: "rag://docs/{doc_id}/outline"},
		{Name: chunkResource, URITemplate: "rag://docs/{doc_id}/chunks/{chunk_index}"},
		{Name: taskResource, URITemplate: "rag://tasks/{job_id}"},
	} {
		t.MIMEType = resourceMIME
		server.AddResourceTemplate(&t, readResource(f, t.Name))
	}
}

func readResource(f RetrieverFactory, name string) mcp.ResourceHandler {
	return func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		started := time.Now()
		status, code := "error", "backend_error"
		defer func() { metrics.ObserveResourceRead(name, status, code, durationMs(started)) }()
		uri := req.Params.URI
		factory, ok := f.(HeaderBackendFactory)
		if !ok {
			return nil, errors.New("resource backend unavailable")
		}
		var hdr http.Header
		if req.Extra != nil {
			hdr = req.Extra.Header
		}
		backend, err := factory.BackendForHeader(hdr)
		if err != nil {
			code = "unauthorized"
			return nil, errors.New("unauthorized: Authorization header is required")
		}
		data, err := loadResource(ctx, backend, name, uri)
		if err != nil {
			var upstream *c.UpstreamError
			switch {
			case errors.Is(err, errResourceCoordinate):
				code = "not_found"
			case errors.As(err, &upstream):
				code = upstream.Code
			}
			switch code {
			case "not_found":
				return nil, mcp.ResourceNotFoundError(uri)
			case "forbidden":
				return nil, errors.New("forbidden: resource access denied")
			case "unauthorized":
				return nil, errors.New("unauthorized: resource credential rejected")
			default:
				return nil, errors.New("resource read failed")
			}
		}
		raw, err := json.Marshal(data)
		if err != nil {
			return nil, errors.New("resource encoding failed")
		}
		status, code = "success", "none"
		return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: uri, MIMEType: resourceMIME, Text: string(raw)}}}, nil
	}
}

var errResourceCoordinate = errors.New("invalid resource coordinate")

// loadResource 只解析原始十进制坐标，避免解码路径或浮点转换改变资源标识。
func loadResource(ctx context.Context, b Backend, name, uri string) (any, error) {
	if name == catalogResource {
		return b.ListKnowledgeBases(ctx, c.ListKnowledgeBasesRequest{})
	}
	parts := strings.Split(strings.TrimPrefix(uri, "rag://"), "/")
	if len(parts) < 2 {
		return nil, errResourceCoordinate
	}
	id, err := strconv.ParseUint(parts[1], 10, 64)
	if err != nil || id == 0 {
		return nil, errResourceCoordinate
	}
	switch {
	case name == taskResource && len(parts) == 2 && parts[0] == "tasks":
		return b.GetIngestTask(ctx, id)
	case name == outlineResource && len(parts) == 3 && parts[0] == "docs" && parts[2] == "outline":
		nodes := 300
		return b.GetDocumentOutline(ctx, c.GetDocumentOutlineRequest{DocumentID: id, MaxNodes: &nodes})
	case name == chunkResource && len(parts) == 4 && parts[0] == "docs" && parts[2] == "chunks":
		index, err := strconv.ParseUint(parts[3], 10, strconv.IntSize-1)
		if err != nil {
			return nil, errResourceCoordinate
		}
		width, chars := 1, 8000
		return b.ReadChunkContext(ctx, c.ReadChunkContextRequest{DocumentID: id, ChunkIndex: int(index), Before: &width, After: &width, MaxChars: &chars})
	default:
		return nil, errResourceCoordinate
	}
}
