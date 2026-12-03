package domain

import (
	"fmt"
	"sort"
	"strings"
)

const (
	OutlineModeHeading     = "heading"
	OutlineModePage        = "page"
	OutlineModeChunkGroup  = "chunk_group"
	DefaultMaxOutlineDepth = 6
	DefaultMaxOutlineNodes = 300
	DefaultChunkGroupSize  = 10
)

type OutlineNode struct {
	NodeKey, ParentNodeKey                               string
	SortOrder, Level                                     int
	Title, SectionPath, OutlineMode                      string
	PageStart, PageEnd, ChunkStart, ChunkEnd, ChunkCount int
}

// BuildDocumentOutline 按新版本的切片序号建树；复用向量的旧编号不参与计算。
func BuildDocumentOutline(chunks []DocumentChunk) []OutlineNode {
	// 超限时减少可见层数并重新聚合，工作中的节点数也受上限约束。
	for depth := DefaultMaxOutlineDepth; depth > 0; depth-- {
		nodes, overflow := headingOutline(chunks, depth)
		if !overflow {
			if len(nodes) > 0 {
				return nodes
			}
			break
		}
	}
	return fallbackOutline(chunks)
}

func headingOutline(chunks []DocumentChunk, depth int) ([]OutlineNode, bool) {
	var nodes []OutlineNode
	var open []int
	var path []string
	var ranks []int
	for i, chunk := range chunks {
		parts, rank := outlineHeading(chunk)
		if len(parts) > 0 {
			if rank > 0 {
				// Markdown 跳级时挂在最近的较浅标题下。
				n := len(ranks)
				for n > 0 && ranks[n-1] >= rank {
					n--
				}
				path = append(path[:n], parts[0])
				ranks = append(ranks[:n], rank)
			} else {
				path = parts[:min(len(parts), DefaultMaxOutlineDepth)]
				ranks = ranks[:0]
				for j := range path {
					ranks = append(ranks, j+1)
				}
			}
			if len(nodes) == 0 && i > 0 {
				intro := newOutlineNode(0, 1, "前言", "前言", "", OutlineModeHeading)
				for j := 0; j < i; j++ {
					intro.include(j, chunkPage(chunks[j]))
				}
				nodes = append(nodes, intro)
			}
			parentKey := ""
			same := 0
			for same < min(len(open), len(path), depth) && nodes[open[same]].Title == path[same] {
				parentKey = nodes[open[same]].NodeKey
				same++
			}
			open = open[:same]
			for j := same; j < min(len(path), depth); j++ {
				if len(nodes) >= DefaultMaxOutlineNodes {
					return nil, true
				}
				node := newOutlineNode(len(nodes), j+1, path[j], strings.Join(path[:j+1], " > "), parentKey, OutlineModeHeading)
				open = append(open, len(nodes))
				nodes = append(nodes, node)
				parentKey = node.NodeKey
			}
		}
		page := chunkPage(chunk)
		for _, idx := range open {
			nodes[idx].include(i, page)
		}
	}
	return nodes, false
}

func outlineHeading(c DocumentChunk) ([]string, int) {
	raw, _ := c.Metadata["section_path"].(string)
	// 段落窗口的路径由文件名兜底，不能把整个无标题文档误识别为一章。
	if c.Metadata["parent_build_strategy"] != "paragraph_window" {
		separator := "/"
		switch {
		case c.Metadata["parent_build_strategy"] == "heading_section" || strings.Contains(raw, " > "):
			separator = " > "
		case strings.Contains(raw, " | "):
			separator = " | "
		}
		var parts []string
		for part := range strings.SplitSeq(raw, separator) {
			if title := strings.TrimSpace(part); title != "" {
				parts = append(parts, outlineTitle(title))
				if len(parts) == DefaultMaxOutlineDepth {
					break
				}
			}
		}
		if len(parts) > 0 {
			return parts, 0
		}
	}
	line, _, _ := strings.Cut(c.Content, "\n")
	line = strings.TrimSpace(line)
	rest := strings.TrimLeft(line, "#")
	rank := len(line) - len(rest)
	if rank < 1 || rank > 6 || len(rest) == 0 || (rest[0] != ' ' && rest[0] != '\t') {
		return nil, 0
	}
	title := strings.TrimSpace(rest)
	if title == "" {
		return nil, 0
	}
	return []string{outlineTitle(title)}, rank
}

func outlineTitle(s string) string {
	runes := []rune(s)
	if len(runes) > 512 {
		return string(runes[:512])
	}
	return s
}

func newOutlineNode(order, level int, title, path, parent, mode string) OutlineNode {
	return OutlineNode{NodeKey: fmt.Sprintf("n_%d", order+1), ParentNodeKey: parent, SortOrder: order, Level: level, Title: title, SectionPath: path, OutlineMode: mode}
}

func chunkPage(c DocumentChunk) int {
	page, _ := c.Metadata["page_number"].(int)
	return max(page, 0)
}

func (n *OutlineNode) include(i, page int) {
	if n.ChunkCount == 0 {
		n.ChunkStart = i
	}
	n.ChunkCount++
	n.ChunkEnd = i
	if page > 0 && (n.PageStart == 0 || page < n.PageStart) {
		n.PageStart = page
	}
	n.PageEnd = max(n.PageEnd, page)
}

func fallbackOutline(chunks []DocumentChunk) []OutlineNode {
	pages := make(map[int]*OutlineNode)
	for i, c := range chunks {
		p := chunkPage(c)
		if pages[p] == nil {
			pages[p] = &OutlineNode{}
		}
		pages[p].include(i, p)
		if len(pages) > DefaultMaxOutlineNodes {
			break
		}
	}
	_, unknown := pages[0]
	if len(pages) > 0 && (!unknown || len(pages) > 1) && len(pages) <= DefaultMaxOutlineNodes {
		keys := make([]int, 0, len(pages))
		for p := range pages {
			keys = append(keys, p)
		}
		sort.Ints(keys)
		nodes := make([]OutlineNode, 0, len(keys))
		for _, p := range keys {
			title := fmt.Sprintf("第 %d 页", p)
			if p == 0 {
				title = "未标页码"
			}
			n := newOutlineNode(len(nodes), 1, title, title, "", OutlineModePage)
			span := pages[p]
			n.PageStart, n.PageEnd = p, p
			n.ChunkStart, n.ChunkEnd, n.ChunkCount = span.ChunkStart, span.ChunkEnd, span.ChunkCount
			nodes = append(nodes, n)
		}
		return nodes
	}
	// 极长文档扩大分组步长，保证最后一块仍可从目录定位到。
	size := max(DefaultChunkGroupSize, (len(chunks)+DefaultMaxOutlineNodes-1)/DefaultMaxOutlineNodes)
	var nodes []OutlineNode
	for start := 0; start < len(chunks); start += size {
		end := min(start+size, len(chunks))
		title := fmt.Sprintf("片段 %d-%d", start+1, end)
		n := newOutlineNode(len(nodes), 1, title, title, "", OutlineModeChunkGroup)
		for i := start; i < end; i++ {
			n.include(i, chunkPage(chunks[i]))
		}
		nodes = append(nodes, n)
	}
	return nodes
}
