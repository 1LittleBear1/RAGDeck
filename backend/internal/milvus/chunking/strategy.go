// Package chunking 实现文档切分策略：将归一化文档转换为可索引的 schema 文档切片。
// 支持按 Markdown 标题结构、表格感知、结构感知、OCR 感知等策略切分，并通过路由器按文档特征选择策略。
package chunking

import (
	"context"

	"github.com/cloudwego/eino/schema"

	"interview-agents/internal/documentparser"
)

// Request 承载构建切片所需的归一化文档与入库元数据。
type Request struct {
	Document       *documentparser.NormalizedDocument
	BaseMeta       map[string]interface{}
	NormalizedPath string
	Profile        string
	MaxChunkRunes  int
}

// Strategy 切分策略接口，将归一化文档转换为可索引的 schema 文档切片。
type Strategy interface {
	Split(ctx context.Context, req Request) ([]*schema.Document, error)
}

func (r Request) chunkLimit() int {
	if r.MaxChunkRunes > 0 {
		return r.MaxChunkRunes
	}
	switch r.Profile {
	case "strict_policy":
		return 500
	case "tech_doc":
		return 1000
	default:
		return 800
	}
}

func (r Request) codeLimit() int {
	if r.Profile == "tech_doc" && r.MaxChunkRunes <= 0 {
		return 1600
	}
	return r.chunkLimit()
}
