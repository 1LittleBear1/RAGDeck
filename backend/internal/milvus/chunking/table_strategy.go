package chunking

import (
	"context"
	"fmt"
	"strings"

	"github.com/cloudwego/eino/schema"

	"interview-agents/internal/documentparser"
)

// TableAwareStrategy 表格感知切分策略，在委托策略切分基础上额外为每个表格生成独立检索切片。
type TableAwareStrategy struct {
	delegate Strategy
}

// NewTableAwareStrategy 创建表格感知策略实例，delegate 为底层委托的切分策略。
func NewTableAwareStrategy(delegate Strategy) *TableAwareStrategy {
	return &TableAwareStrategy{delegate: delegate}
}

// Split 先由委托策略完成基础切分，再遍历文档表格生成表格检索切片，按行续切并重复表头。
func (s *TableAwareStrategy) Split(ctx context.Context, req Request) ([]*schema.Document, error) {
	if s == nil || s.delegate == nil {
		return nil, fmt.Errorf("table-aware strategy delegate is not initialized")
	}
	if req.Document == nil {
		return nil, fmt.Errorf("normalized document is nil")
	}
	chunks, err := s.delegate.Split(ctx, req)
	if err != nil {
		return nil, err
	}
	for _, table := range req.Document.Tables {
		if !validSpan(req.Document.ContentMarkdown, table.MarkdownStart, table.MarkdownEnd) && len(table.Rows) == 0 {
			continue
		}
		content := buildTableRetrievalContent(req.Document.ContentMarkdown, table)
		if strings.TrimSpace(content) == "" {
			continue
		}
		meta := cloneMetadata(req.BaseMeta)
		meta["chunking_strategy"] = StrategyTableAware
		meta["chunking_unit"] = "table"
		meta["normalized_path"] = req.NormalizedPath
		meta["table_ids"] = []string{table.ID}
		meta["child_start_offset"] = table.MarkdownStart
		meta["child_end_offset"] = table.MarkdownEnd
		meta["table_row_count"] = len(table.Rows)
		if table.Page > 0 {
			meta["page_start"] = table.Page
			meta["page_end"] = table.Page
		}
		if table.Quality.Status != "" {
			meta["table_quality_status"] = table.Quality.Status
		}
		if table.MergedCells {
			meta["table_merged_cells"] = true
		}
		if table.Nested {
			meta["table_nested"] = true
		}
		title, body, _ := strings.Cut(content, "\n\n")
		head, sep, rows := tableLines(body)
		segments := splitTableLines(title+"\n\n"+head+"\n"+sep, rows, 0, req.chunkLimit())
		for index, segment := range segments {
			if len(segment.content) > defaultMaxChunkContentBytes {
				return nil, fmt.Errorf("table %s header and column delimiters exceed %d bytes", table.ID, defaultMaxChunkContentBytes)
			}
			segmentMeta := cloneMetadata(meta)
			if len(segments) > 1 {
				segmentMeta["table_segment_index"] = index
				segmentMeta["table_segment_count"] = len(segments)
			}
			chunks = append(chunks, &schema.Document{
				Content:  segment.content,
				MetaData: segmentMeta,
			})
		}
	}
	if MatchOCRAware(req.Document) {
		annotateOCRQuality(chunks, req.Document, defaultOCRConfidenceThreshold, false)
	}
	finalizeChunks(req, chunks)
	return chunks, nil
}

func buildTableRetrievalContent(markdown string, table documentparser.NormalizedTable) string {
	title := "Table " + table.ID
	if validUTF8Span(markdown, table.MarkdownStart, table.MarkdownEnd) {
		source := sliceBySpan(markdown, table.MarkdownStart, table.MarkdownEnd)
		head, sep, _ := tableLines(source)
		if documentparser.IsPipeRow(head) && documentparser.IsPipeSeparator(sep) {
			if !table.MergedCells {
				return title + "\n\n" + source
			}
			if len(table.Rows) == 0 {
				_, parsed := documentparser.NormalizeMarkdownPipeTables(source)
				if len(parsed) > 0 {
					table.Rows = parsed[0].Rows
				}
			}
		}
		// 外部解析器可能仅给出文本跨度，保留其内容作为单列检索表。
		if len(table.Rows) == 0 && source != "" {
			var fallback strings.Builder
			fallback.WriteString(title + "\n\n| 内容 |\n| --- |")
			for line := range strings.SplitSeq(source, "\n") {
				fallback.WriteString("\n| " + strings.ReplaceAll(line, "|", "\\|") + " |")
			}
			return fallback.String()
		}
	}
	if len(table.Rows) == 0 {
		return ""
	}
	headers := make([]string, len(table.Rows[0].Cells))
	separators := make([]string, len(headers))
	for i, cell := range table.Rows[0].Cells {
		headers[i] = strings.TrimSpace(cell.Text)
		separators[i] = "---"
	}
	content := title + "\nRows:\n\n| " + strings.Join(headers, " | ") + " |\n| " + strings.Join(separators, " | ") + " |"
	if rows := renderTableRows(table); rows != "" {
		content += "\n" + rows
	}
	return content
}

func renderTableRows(table documentparser.NormalizedTable) string {
	if len(table.Rows) == 0 {
		return ""
	}
	headers := table.Rows[0].Cells
	previous := make([]string, len(headers))
	lines := make([]string, 0, len(table.Rows)-1)
	for _, row := range table.Rows[1:] {
		count := len(row.Cells)
		if table.MergedCells {
			count = maxInt(count, len(headers))
		}
		values := make([]string, 0, count)
		for i := 0; i < count; i++ {
			value := ""
			if i < len(row.Cells) {
				value = strings.TrimSpace(row.Cells[i].Text)
			}
			if i < len(headers) {
				if table.MergedCells && value == "" {
					value = previous[i]
				}
				previous[i] = value
				if name := strings.TrimSpace(headers[i].Text); name != "" {
					value = name + ": " + value
				}
			}
			values = append(values, value)
		}
		lines = append(lines, "| "+strings.Join(values, " | ")+" |")
	}
	return strings.Join(lines, "\n")
}
