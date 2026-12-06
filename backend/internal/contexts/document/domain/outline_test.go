package domain

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func outlineChunk(path string, page int, content string) DocumentChunk {
	return DocumentChunk{Content: content, Metadata: map[string]any{"section_path": path, "page_number": page}}
}

func TestOutlineHierarchy(t *testing.T) {
	chunks := []DocumentChunk{
		outlineChunk("", 0, "说明"), outlineChunk("", 4, "# 售后\n正文"), outlineChunk("", 0, "## 换货\n正文"),
		outlineChunk("售后 > 换货", 2, "甲"), outlineChunk("售后/退货", 8, "乙"), outlineChunk("售后 | 换货", 0, "丙"),
	}
	nodes := BuildDocumentOutline(chunks)
	if len(nodes) != 5 || !reflect.DeepEqual(nodes, BuildDocumentOutline(chunks)) {
		t.Fatal(nodes)
	}
	root := nodes[1]
	if nodes[0].Title != "前言" || root.Title != "售后" || root.ChunkStart != 1 || root.ChunkEnd != 5 || root.ChunkCount != 5 || root.PageStart != 2 || root.PageEnd != 8 {
		t.Fatal(nodes)
	}
	for i, n := range nodes[2:] {
		if n.Level != 2 || n.SortOrder != i+2 || n.ParentNodeKey != root.NodeKey || n.OutlineMode != OutlineModeHeading {
			t.Fatal(n)
		}
	}
	if nodes[2].ChunkCount != 2 || nodes[2].PageStart != 2 || nodes[2].ChunkStart != 2 || nodes[2].ChunkEnd != 3 || nodes[2].SectionPath != "售后 > 换货" || nodes[2].NodeKey == nodes[4].NodeKey {
		t.Fatal(nodes)
	}
}

func TestOutlineDepthAndNodeLimits(t *testing.T) {
	deep := BuildDocumentOutline([]DocumentChunk{outlineChunk("一/二/三/四/五/六/七", 1, "正文")})
	if len(deep) != 6 || deep[5].Level != 6 || deep[5].ChunkCount != 1 {
		t.Fatal(deep)
	}
	chunks := make([]DocumentChunk, DefaultMaxOutlineNodes+1)
	for i := range chunks {
		chunks[i] = outlineChunk(fmt.Sprintf("政策/子节%d", i), 1, "")
	}
	folded := BuildDocumentOutline(chunks)
	if len(folded) != 1 || folded[0].OutlineMode != OutlineModeHeading || folded[0].ChunkCount != len(chunks) {
		t.Fatal(folded)
	}
	for i := range chunks {
		chunks[i] = outlineChunk(fmt.Sprintf("章节%d", i), 2, "")
	}
	flat := BuildDocumentOutline(chunks)
	if len(flat) != 1 || flat[0].OutlineMode != OutlineModePage || flat[0].ChunkCount != len(chunks) {
		t.Fatal(flat)
	}
	n := BuildDocumentOutline([]DocumentChunk{outlineChunk(strings.Repeat("长", 513), 0, "")})
	if len([]rune(n[0].Title)) != 512 {
		t.Fatal(n)
	}
}

func TestOutlineFallbacks(t *testing.T) {
	chunks := []DocumentChunk{outlineChunk("", 5, "正文"), outlineChunk("", 2, "#无空格"), outlineChunk("", 5, "正文")}
	pages := BuildDocumentOutline(chunks)
	if len(pages) != 2 || pages[0].Title != "第 2 页" || pages[1].Title != "第 5 页" || pages[1].ChunkCount != 2 || pages[1].ChunkEnd != 2 || pages[0].OutlineMode != OutlineModePage {
		t.Fatal(pages)
	}
	chunks = make([]DocumentChunk, 21)
	for i := range chunks {
		chunks[i] = outlineChunk("合同.txt", 0, "原文")
		chunks[i].Metadata["parent_build_strategy"] = "paragraph_window"
	}
	groups := BuildDocumentOutline(chunks)
	if len(groups) != 3 || groups[0].Title != "片段 1-10" || groups[1].ChunkStart != 10 || groups[2].ChunkCount != 1 || groups[2].OutlineMode != OutlineModeChunkGroup {
		t.Fatal(groups)
	}
	many := BuildDocumentOutline(make([]DocumentChunk, 3001))
	if len(many) > 300 || many[len(many)-1].ChunkEnd != 3000 {
		t.Fatal(len(many))
	}
	if len(BuildDocumentOutline(nil)) != 0 {
		t.Fatal("空切片不应生成目录")
	}
}
