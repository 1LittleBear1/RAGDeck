// Package tools 定义 MCP 工具的元数据（名称、描述、输入 Schema），供 Server 注册使用。
package tools

import (
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"interview-agents/internal/contexts/retrieval/domain"
)

// 对外工具名是稳定的 MCP 契约。
const (
	ManageIngestTaskName   = "manage_ingest_task"
	RetrieveKnowledgeName  = "retrieve_knowledge"
	ListKnowledgeBasesName = "list_knowledge_bases"
	GetDocumentOutlineName = "get_document_outline"
	ReadChunkContextName   = "read_chunk_context"
	IngestNoteOrURLName    = "ingest_note_or_url"
)

type schema = map[string]any

func publicTool(name, desc string, props schema, required ...string) *mcp.Tool {
	input := schema{"type": "object", "additionalProperties": false, "properties": props}
	if len(required) > 0 {
		input["required"] = required
	}
	return &mcp.Tool{Name: name, Description: desc, InputSchema: input}
}
func integer(min int) schema { return schema{"type": "integer", "minimum": min} }
func bounded(min, max, defaultValue int) schema {
	return schema{"type": "integer", "minimum": min, "maximum": max, "default": defaultValue}
}
func textField(limit int) schema { return schema{"type": "string", "maxLength": limit} }

func ListKnowledgeBases() *mcp.Tool {
	return publicTool(ListKnowledgeBasesName,
		"检索前发现当前凭证获准访问的知识库，可按名称或简介筛选。用返回的 kb_id 调用 retrieve_knowledge。",
		schema{
			"query": textField(200),
		},
	)
}
func GetDocumentOutline() *mcp.Tool {
	return publicTool(GetDocumentOutlineName,
		"用检索引用中的 document_id 查看章节层级及切片范围，根据目录再用 read_chunk_context 读原文。",
		schema{
			"document_id": integer(1),
			"version":     integer(0),
			"max_nodes":   bounded(1, 300, 300),
		}, "document_id",
	)
}
func ReadChunkContext() *mcp.Tool {
	return publicTool(ReadChunkContextName,
		"命中内容不完整时，用 document_id 和 chunk_index 扩读相邻原文。已知快照版本时传 version 固定版本。",
		schema{
			"document_id": integer(1),
			"chunk_index": integer(0),
			"before":      bounded(0, 3, 1),
			"after":       bounded(0, 3, 1),
			"version":     integer(0),
			"max_chars":   bounded(200, 16000, 8000),
		}, "document_id", "chunk_index",
	)
}
func ManageIngestTask() *mcp.Tool {
	return publicTool(ManageIngestTaskName, "查询或取消 ingest_note_or_url 返回的任务。get 需要 retrieve 权限，返回 working/completed/failed/cancelled 和建议轮询间隔 poll_interval_ms。cancel 需要 ingest 写权限，仅可取消未完成且允许取消的任务。", schema{
		"job_id": integer(1), "action": schema{"type": "string", "enum": []string{"get", "cancel"}}, "reason": textField(200),
	}, "job_id", "action")
}
func IngestNoteOrURL() *mcp.Tool {
	return publicTool(IngestNoteOrURLName,
		"仅在用户明确要求沉淀笔记或收录网页时调用。需要目标库授权及独立 ingest 写权限。url 与 title + content 二选一，笔记最多 102400 UTF-8 字节。提交后异步入库，返回文档与任务句柄。",
		schema{
			"kb_id":   integer(1),
			"url":     textField(2048),
			"title":   textField(200),
			"content": textField(102400),
		}, "kb_id",
	)
}

// RetrieveKnowledge 返回 retrieve_knowledge 工具的完整定义，包含描述和 JSON Schema。
// 工具用于在授权知识库范围内检索可引用的知识证据。
func RetrieveKnowledge() *mcp.Tool {
	return &mcp.Tool{
		Name: RetrieveKnowledgeName,
		Description: "根据用户问题，在授权知识库范围内检索可引用的知识证据，" +
			"若片段被截断或提及附录、其他章节，用引用中的 document_id 查 get_document_outline，或结合 chunk_index 调 read_chunk_context。",
		InputSchema: map[string]interface{}{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []string{"query"},
			"properties": map[string]interface{}{
				"query": map[string]interface{}{
					"type":        "string",
					"description": "用户问题或检索 query",
					"maxLength":   2000,
				},
				"kb_ids": map[string]interface{}{
					"type":        "array",
					"description": "知识库 ID 列表，推荐使用",
					"maxItems":    100,
					"items": map[string]interface{}{
						"type":    "integer",
						"minimum": 1,
					},
				},
				"kb_id": map[string]interface{}{
					"type":        "integer",
					"description": "单知识库 ID，兼容字段",
					"minimum":     1,
				},
				"top_k": map[string]interface{}{
					"type":        "integer",
					"description": "期望召回数量，最终上限由 RAG 平台控制",
					"minimum":     1,
					"maximum":     20,
				},
				"strategy_profile": map[string]interface{}{
					"type":        "string",
					"enum":        domain.ValidStrategyProfiles(),
					"description": "日常查询默认 standard，制度合规与精确条款用 strict_policy，跨段研读用 deep_study。",
				},
				"metadata_filter": map[string]interface{}{
					"type":        "object",
					"description": "允许 document_id、category、language、source_file_type、split_stage、title、created_at。支持 eq、in，日期支持 eq、gte、lte。条件按 AND 组合，禁止 tenant_id、kb_id 等权限字段。",
				},
			},
		},
	}
}
