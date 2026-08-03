package chunking

import (
	"context"
	"fmt"
	"strings"

	"github.com/cloudwego/eino/schema"

	"interview-agents/internal/documentparser"
)

// 切分策略名称常量，用于在切片元数据中标记所使用的策略。
const (
	StrategyMarkdown       = "markdown"
	StrategyTableAware     = "table-aware"
	StrategyStructureAware = "structure-aware"
	StrategyOCRAware       = "ocr-aware"
)

// Matcher 文档匹配器，判断归一化文档是否满足某条路由的触发条件。
type Matcher func(*documentparser.NormalizedDocument) bool

// RoutedStrategy 路由策略项，由名称、匹配器与具体策略组成。
type RoutedStrategy struct {
	Name     string
	Match    Matcher
	Strategy Strategy
}

// StrategyRouter 策略路由器，按路由顺序匹配文档并委托对应策略切分，无匹配时使用默认策略。
type StrategyRouter struct {
	defaultStrategy Strategy
	routes          []RoutedStrategy
}

// NewStrategyRouter 创建策略路由器实例，defaultStrategy 为无匹配时的兜底策略，routes 为有序路由列表。
func NewStrategyRouter(defaultStrategy Strategy, routes []RoutedStrategy) *StrategyRouter {
	return &StrategyRouter{
		defaultStrategy: defaultStrategy,
		routes:          routes,
	}
}

// Split 按路由顺序匹配文档，命中则委托对应策略切分并标记路由名称；无命中时使用默认策略。
func (r *StrategyRouter) Split(ctx context.Context, req Request) ([]*schema.Document, error) {
	if r == nil || r.defaultStrategy == nil {
		return nil, fmt.Errorf("chunking strategy router has no default strategy")
	}
	for _, route := range r.routes {
		if route.Strategy == nil || route.Match == nil || !route.Match(req.Document) {
			continue
		}
		chunks, err := route.Strategy.Split(ctx, req)
		if err != nil {
			return nil, err
		}
		tagChunkingRoute(chunks, firstNonEmpty(route.Name, StrategyMarkdown))
		return chunks, nil
	}

	chunks, err := r.defaultStrategy.Split(ctx, req)
	if err != nil {
		return nil, err
	}
	tagChunkingRoute(chunks, StrategyMarkdown)
	return chunks, nil
}

// MatchHasTables 判断文档是否包含表格，用于触发表格感知策略。
func MatchHasTables(doc *documentparser.NormalizedDocument) bool {
	return doc != nil && len(doc.Tables) > 0
}

// MatchOCRAware 判断文档是否为 OCR 来源的 PDF（含 OCR 警告或块置信度），用于触发 OCR 感知策略。
func MatchOCRAware(doc *documentparser.NormalizedDocument) bool {
	if doc == nil || documentparser.NormalizeFileType(doc.Source.FileType) != "pdf" {
		return false
	}
	if strings.Contains(strings.ToLower(strings.Join(doc.Quality.Warnings, " ")), "ocr") {
		return true
	}
	for _, block := range doc.Blocks {
		if block.Confidence > 0 {
			return true
		}
	}
	return false
}

// MatchHasStructure 判断文档是否具备结构块且为 docx/pdf/html 类型，用于触发结构感知策略。
func MatchHasStructure(doc *documentparser.NormalizedDocument) bool {
	if doc == nil || len(doc.Blocks) == 0 {
		return false
	}
	switch documentparser.NormalizeFileType(doc.Source.FileType) {
	case "docx", "pdf", "html", "htm":
		return true
	default:
		return false
	}
}

func tagChunkingRoute(chunks []*schema.Document, route string) {
	for _, chunk := range chunks {
		if chunk == nil {
			continue
		}
		if chunk.MetaData == nil {
			chunk.MetaData = map[string]interface{}{}
		}
		chunk.MetaData["chunking_route"] = route
	}
}
