package chunking

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/cloudwego/eino-ext/components/document/transformer/splitter/recursive"
	"github.com/cloudwego/eino/schema"

	"interview-agents/internal/documentparser"
	"interview-agents/internal/milvus/splitter"
)

func TestMarkdownStrategySplitsMarkdownAndAnnotatesProvenance(t *testing.T) {
	splitterService, err := splitter.NewDocumentSplitterService(context.Background(), &recursive.Config{
		ChunkSize:   80,
		OverlapSize: 8,
		KeepType:    0,
	})
	if err != nil {
		t.Fatalf("NewDocumentSplitterService returned error: %v", err)
	}

	normalized := &documentparser.NormalizedDocument{
		ContentMarkdown: "# Guide\n\n## API\nThe API layer handles routing and validation.\n\n| 字段 | 含义 |\n|---|---|\n| id | 编号 |\n",
		Source: documentparser.NormalizedSource{
			FileName: "guide.md",
			FileType: "md",
		},
		Blocks: []documentparser.NormalizedBlock{
			{ID: "p1-b1", Page: 1, MarkdownStart: 0, MarkdownEnd: 64, Confidence: 0.99},
		},
		Tables: []documentparser.NormalizedTable{
			{ID: "t-001", Page: 1, MarkdownStart: 65, MarkdownEnd: 108},
		},
		Quality:   documentparser.ParseQuality{Status: "ok", Score: 1},
		Extractor: documentparser.ExtractorInfo{Provider: "local", Version: documentparser.NormalizerVersion},
	}

	strategy := NewMarkdownStrategy(splitterService)
	chunks, err := strategy.Split(context.Background(), Request{
		Document:       normalized,
		BaseMeta:       map[string]interface{}{"document_id": uint64(42), "title": "Guide"},
		NormalizedPath: "/tmp/guide.md.normalized.json",
	})
	if err != nil {
		t.Fatalf("Split returned error: %v", err)
	}
	if len(chunks) == 0 {
		t.Fatalf("expected chunks, got 0")
	}

	first := chunks[0]
	if first.MetaData["document_id"] != uint64(42) {
		t.Fatalf("document_id metadata = %v", first.MetaData["document_id"])
	}
	if first.MetaData["normalized_path"] != "/tmp/guide.md.normalized.json" {
		t.Fatalf("normalized_path metadata = %v", first.MetaData["normalized_path"])
	}
	if first.MetaData["page_start"] != 1 || first.MetaData["page_end"] != 1 {
		t.Fatalf("page metadata = %v/%v", first.MetaData["page_start"], first.MetaData["page_end"])
	}
	if got := first.MetaData["block_ids"].([]string)[0]; got != "p1-b1" {
		t.Fatalf("block_ids[0] = %q", got)
	}

	foundTableChunk := false
	for _, chunk := range chunks {
		if chunk == nil || chunk.MetaData == nil {
			continue
		}
		tableIDs, ok := chunk.MetaData["table_ids"].([]string)
		if ok && len(tableIDs) > 0 && tableIDs[0] == "t-001" {
			foundTableChunk = true
		}
	}
	if !foundTableChunk {
		t.Fatalf("expected at least one chunk to carry table provenance")
	}
}

func TestMarkdownStrategyKeepsFormulaHeadingAsHardBoundary(t *testing.T) {
	splitterService, err := splitter.NewDocumentSplitterService(context.Background(), &recursive.Config{
		ChunkSize:   1000,
		OverlapSize: 200,
		KeepType:    0,
	})
	if err != nil {
		t.Fatalf("NewDocumentSplitterService returned error: %v", err)
	}

	normalized := &documentparser.NormalizedDocument{
		ContentMarkdown: "## 在线客户端数量费用\n\n### 在线客户端数量计数规则\n\n1个生产者或1个消费者对象计数为1个在线客户端。\n\n### **计费公式**\n\n当实例的在线客户端数量超过免费额度时，超出部分将被视为付费连接，需按照以下方式进行计费。不足1小时，按1小时计算。\n\n`在线客户端数量费用＝付费在线客户端数量（个）×在线客户端数量单价（元/个/小时）`\n",
		Source: documentparser.NormalizedSource{
			FileName: "billing.md",
			FileType: "md",
		},
		Quality:   documentparser.ParseQuality{Status: "ok", Score: 1},
		Extractor: documentparser.ExtractorInfo{Provider: "local", Version: documentparser.NormalizerVersion},
	}

	strategy := NewMarkdownStrategy(splitterService)
	chunks, err := strategy.Split(context.Background(), Request{
		Document:       normalized,
		BaseMeta:       map[string]interface{}{"document_id": uint64(7), "title": "计费文档"},
		NormalizedPath: "/tmp/billing.md.normalized.json",
	})
	if err != nil {
		t.Fatalf("Split returned error: %v", err)
	}

	foundFormulaChunk := false
	for _, chunk := range chunks {
		if chunk == nil {
			continue
		}
		content := chunk.Content
		if strings.Contains(content, "计数规则") && strings.Contains(content, "计费公式") {
			t.Fatalf("expected heading boundary to be hard, got merged chunk: %q", content)
		}
		if strings.Contains(content, "计费公式") {
			foundFormulaChunk = true
			if !strings.Contains(content, "在线客户端数量费用＝付费在线客户端数量") {
				t.Fatalf("formula chunk is missing formula expression: %q", content)
			}
			if got := chunk.MetaData["chunking_unit"]; got != "formula" {
				t.Fatalf("formula chunking_unit = %v, want formula", got)
			}
			if got := chunk.MetaData["section_title"]; got != "计费公式" {
				t.Fatalf("formula section_title = %v, want 计费公式", got)
			}
			if got := chunk.MetaData["hierarchy_path"]; got != "在线客户端数量费用 > 计费公式" {
				t.Fatalf("formula hierarchy_path = %v", got)
			}
			assertParentChildMetadata(t, chunk)
		}
	}
	if !foundFormulaChunk {
		t.Fatalf("expected formula chunk, got %d chunks", len(chunks))
	}
}

func TestMarkdownStrategyIgnoresHeadingsInsideFencedCode(t *testing.T) {
	splitterService, err := splitter.NewDocumentSplitterService(context.Background(), &recursive.Config{
		ChunkSize:   1000,
		OverlapSize: 200,
		KeepType:    0,
	})
	if err != nil {
		t.Fatalf("NewDocumentSplitterService returned error: %v", err)
	}

	normalized := &documentparser.NormalizedDocument{
		ContentMarkdown: "## 示例代码\n\n```markdown\n### 这不是标题\n公式说明在代码块中。\n```\n\n代码块后的说明仍属于示例代码章节。\n",
		Source: documentparser.NormalizedSource{
			FileName: "code.md",
			FileType: "md",
		},
		Quality:   documentparser.ParseQuality{Status: "ok", Score: 1},
		Extractor: documentparser.ExtractorInfo{Provider: "local", Version: documentparser.NormalizerVersion},
	}

	strategy := NewMarkdownStrategy(splitterService)
	chunks, err := strategy.Split(context.Background(), Request{
		Document:       normalized,
		BaseMeta:       map[string]interface{}{"document_id": uint64(8), "title": "代码文档"},
		NormalizedPath: "/tmp/code.md.normalized.json",
	})
	if err != nil {
		t.Fatalf("Split returned error: %v", err)
	}

	foundCodeSection := false
	for _, chunk := range chunks {
		if chunk == nil || chunk.MetaData == nil {
			continue
		}
		if got := chunk.MetaData["section_title"]; got == "这不是标题" {
			t.Fatalf("heading inside fenced code produced its own section: %#v", chunk.MetaData)
		}
		if chunk.MetaData["section_title"] == "示例代码" {
			foundCodeSection = true
			if !strings.Contains(chunk.Content, "### 这不是标题") || !strings.Contains(chunk.Content, "代码块后的说明") {
				t.Fatalf("code section should preserve fenced-code heading and trailing text together, got %q", chunk.Content)
			}
			assertParentChildMetadata(t, chunk)
		}
	}
	if !foundCodeSection {
		t.Fatalf("expected 示例代码 section, got %d chunks", len(chunks))
	}
}

func assertParentChildMetadata(t *testing.T, chunk *schema.Document) {
	t.Helper()
	if chunk == nil {
		t.Fatalf("chunk is nil")
	}
	if chunk.MetaData == nil {
		t.Fatalf("chunk metadata is nil")
	}
	chunkID, ok := chunk.MetaData["chunk_id"].(string)
	if !ok || strings.TrimSpace(chunkID) == "" {
		t.Fatalf("chunk_id = %v, want non-empty string", chunk.MetaData["chunk_id"])
	}
	if got := chunk.MetaData["child_id"]; got != chunkID {
		t.Fatalf("child_id = %v, want %q", got, chunkID)
	}
	parentID, ok := chunk.MetaData["parent_id"].(string)
	if !ok || strings.TrimSpace(parentID) == "" {
		t.Fatalf("parent_id = %v, want non-empty string", chunk.MetaData["parent_id"])
	}
	if got := chunk.MetaData["parent_child_available"]; got != true {
		t.Fatalf("parent_child_available = %v, want true", got)
	}

	childStart := readIntMetadata(chunk.MetaData, "child_start_offset")
	childEnd := readIntMetadata(chunk.MetaData, "child_end_offset")
	parentStart := readIntMetadata(chunk.MetaData, "parent_start_offset")
	parentEnd := readIntMetadata(chunk.MetaData, "parent_end_offset")
	if parentStart > childStart || parentEnd < childEnd {
		t.Fatalf("parent offsets %d/%d do not cover child offsets %d/%d", parentStart, parentEnd, childStart, childEnd)
	}
	if got := chunk.MetaData["parent_build_version"]; got != "phase3-parent-child-v1" {
		t.Fatalf("parent_build_version = %v", got)
	}
}

type unexpectedFallback struct{}

func (unexpectedFallback) SplitMarkdownDocument(context.Context, *schema.Document) ([]*schema.Document, error) {
	return nil, fmt.Errorf("unexpected recursive fallback")
}

func splitForTest(t *testing.T, content string, req Request) []*schema.Document {
	t.Helper()
	req.Document = &documentparser.NormalizedDocument{ContentMarkdown: content}
	chunks, err := NewMarkdownStrategy(unexpectedFallback{}).Split(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	return chunks
}

func TestLongCodeRepeatsFenceAndPreservesSource(t *testing.T) {
	for _, opener := range []string{"```go", "~~~yaml"} {
		closeLine := opener[:3]
		body := "func first() {\n\treturn\n}\n\n" + strings.Repeat("  # 中文缩进\n", 18) + "  end\n"
		source := opener + "\n" + body + closeLine
		chunks := splitForTest(t, source, Request{MaxChunkRunes: 65})
		if len(chunks) < 2 {
			t.Fatal("expected continuation")
		}
		var recovered strings.Builder
		next := 0
		for i, c := range chunks {
			if c.MetaData["content_type"] != "code" || c.MetaData["chunk_index"] != i ||
				!strings.HasPrefix(c.Content, opener+"\n") || !strings.HasSuffix(c.Content, "\n"+closeLine) || utf8.RuneCountInString(c.Content) > 65 {
				t.Fatalf("%q %+v", c.Content, c.MetaData)
			}
			recovered.WriteString(strings.TrimSuffix(strings.TrimPrefix(c.Content, opener+"\n"), closeLine))
			start, end := readIntMetadata(c.MetaData, "child_start_offset"), readIntMetadata(c.MetaData, "child_end_offset")
			if start != next || end <= start || end > len(source) {
				t.Fatalf("span %d:%d after %d", start, end, next)
			}
			next = end
		}
		if next != len(source) || recovered.String() != body {
			t.Fatalf("recovered=%q", recovered.String())
		}
	}
}

func TestMarkdownTableRepeatsHeaderAndDataOnce(t *testing.T) {
	const header = "| 地区 | 条件 |\n| --- | --- |"
	rows := ""
	for i := 0; i < 24; i++ {
		rows += fmt.Sprintf("\n| 区%02d | 保留 |", i)
	}
	chunks := splitForTest(t, header+rows, Request{MaxChunkRunes: 80})
	if len(chunks) < 2 {
		t.Fatal("expected continuation")
	}
	var got strings.Builder
	for i, c := range chunks {
		if c.MetaData["chunk_index"] != i || c.MetaData["content_type"] != "table" || !strings.HasPrefix(c.Content, header+"\n") {
			t.Fatalf("%q %+v", c.Content, c.MetaData)
		}
		got.WriteString(strings.TrimPrefix(c.Content, header))
	}
	if got.String() != rows {
		t.Fatalf("rows %q", got.String())
	}
}

func TestPolicyHierarchyAndChineseRuneBudget(t *testing.T) {
	text := "第一章 总则\n管理要求。\n第一条 申请。\n第二条 复核。\n第二章 附则\n施行日期。"
	chunks := splitForTest(t, text, Request{Profile: "strict_policy"})
	paths := []string{"第一章 总则", "第一章 总则 > 第一条", "第一章 总则 > 第二条", "第二章 附则"}
	if len(chunks) != len(paths) {
		t.Fatalf("chunks=%d", len(chunks))
	}
	for i, c := range chunks {
		if c.MetaData["content_type"] != "text" || c.MetaData["section_path"] != paths[i] || c.MetaData["hierarchy_path"] != paths[i] || c.MetaData["chunk_index"] != i {
			t.Fatalf("%+v", c.MetaData)
		}
	}
	source := "# 指南\n\n" + strings.Repeat("中", 600)
	chunks = splitForTest(t, source, Request{})
	if len(chunks) != 1 || chunks[0].Content != source || approximateTokenCount(strings.Repeat("中", 600)) != 600 {
		t.Fatal("unexpected rune or token count")
	}
	if approximateTokenCount("中文 API") != 3 {
		t.Fatal("unexpected mixed token count")
	}
}

func TestProfilesAndMixedContent(t *testing.T) {
	code := "```txt\n" + strings.Repeat("字", 1250) + "\n```"
	if got := splitForTest(t, code, Request{Profile: "tech_doc"}); len(got) != 1 || got[0].Content != code {
		t.Fatal("expected atomic tech code block")
	}
	chunks := splitForTest(t, "## 接口\n\n说明。\n\n~~~go\nfunc demo() {}\n~~~", Request{})
	if len(chunks) != 1 || chunks[0].MetaData["content_type"] != "mixed" || chunks[0].MetaData["section_path"] != "接口" {
		t.Fatalf("%+v", chunks)
	}
	for profile, limit := range map[string]int{"": 800, "general": 800, "strict_policy": 500, "tech_doc": 1000} {
		if (Request{Profile: profile}).chunkLimit() != limit {
			t.Fatal(profile)
		}
	}
}

func TestHeadingBeforeSplitGoBlock(t *testing.T) {
	for _, tc := range []struct {
		name, body  string
		keepHeading bool
	}{
		{"多段函数", strings.Repeat("func 示例() {\n\treturn\n}\n\n", 200), true},
		{"字节已满", "//" + strings.Repeat("字", 3000) + "\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const heading = "### 示例代码\n\n"
			const open = "```go\n"
			const close = "\n```"
			source := heading + open + tc.body + "```"
			chunks := splitForTest(t, source, Request{Profile: "tech_doc"})
			if len(chunks) < 2 {
				t.Fatal("长代码块应当拆分")
			}
			wantStart := len(heading)
			if tc.keepHeading {
				wantStart = 0
			}
			if chunks[0].MetaData["child_start_offset"] != wantStart {
				t.Fatalf("首片起点 = %v，期望 %d", chunks[0].MetaData["child_start_offset"], wantStart)
			}
			for i, c := range chunks {
				prefix := open
				if i == 0 && tc.keepHeading {
					prefix = heading + open
				}
				if !strings.HasPrefix(c.Content, prefix) || !strings.HasSuffix(c.Content, close) ||
					len(c.Content) > defaultMaxChunkContentBytes || c.MetaData["section_path"] != "示例代码" ||
					c.MetaData["section_segment_index"] != i || c.MetaData["section_segment_count"] != len(chunks) {
					t.Fatalf("切片 %d 围栏、字节数或元数据异常：%+v", i, c.MetaData)
				}
			}
		})
	}
}

func TestFeishuEscapesInHeadingPath(t *testing.T) {
	source := "# 6\\.向量数据库持久化\n\n##### 向量数据库方案（PostgreSQL \\+ pgvector）\n\n正文。"
	chunks := splitForTest(t, source, Request{})
	const title = "向量数据库方案（PostgreSQL + pgvector）"
	if len(chunks) != 1 || chunks[0].MetaData["section_title"] != title ||
		chunks[0].MetaData["section_path"] != "6.向量数据库持久化 > "+title {
		t.Fatalf("标题路径未正确还原：%+v", chunks)
	}
}

func TestHeadingPathKeepsInlineCodeEscapes(t *testing.T) {
	chunks := splitForTest(t, "# 6\\.配置 `dir\\.local\\chat.yaml`\n\n正文", Request{})
	if len(chunks) != 1 || chunks[0].MetaData["section_path"] != `6.配置 dir\.local\chat.yaml` {
		t.Fatalf("标题路径破坏了行内代码：%+v", chunks)
	}
}

func TestHeadingOnlyDocumentSkipsRecursiveFallback(t *testing.T) {
	chunks := splitForTest(t, "# 手册\n\n## 截图\n", Request{})
	if len(chunks) != 0 {
		t.Fatalf("纯标题文档产生 %d 个切片", len(chunks))
	}
}

func TestIsOrphanMarkdownHeading(t *testing.T) {
	for _, source := range []string{"### 标题", " # 一级\r\n\r\n  ### 二级 ###", "标题\n====", "###"} {
		if !IsOrphanMarkdownHeading(source) {
			t.Errorf("漏报纯标题：%q", source)
		}
	}
	for _, source := range []string{"\n ", "#配置", "    # 缩进代码", "~~~sh\n# 注释\n~~~", "## 标题\n正文", "---"} {
		if IsOrphanMarkdownHeading(source) {
			t.Errorf("误报纯标题：%q", source)
		}
	}
}

func TestHeadingSegmentFilteredBeforeNumbering(t *testing.T) {
	chunks := splitForTest(t, "## 截图示例\n\n第一段文字。\n\n第二段文字。", Request{MaxChunkRunes: 8})
	if len(chunks) != 2 {
		t.Fatalf("期望只保留两段正文，实际有 %d 片", len(chunks))
	}
	for i, chunk := range chunks {
		if chunk.MetaData["section_segment_index"] != i || chunk.MetaData["section_segment_count"] != 2 {
			t.Fatalf("删除独立标题后的片号异常：%+v", chunk.MetaData)
		}
	}
}
