package domain

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"unicode/utf8"
)

const (
	DefaultWindowBefore   = 1
	DefaultWindowAfter    = 1
	MaxWindowRadius       = 5
	MaxRangeChunks        = 20
	DefaultMaxWindowChars = 12000
	MaxWindowCharsLimit   = 16000
)

var (
	ErrSnapshotNotReady   = errors.New("缺少可读版本快照，请确认版本或重新入库")
	ErrInvalidWindowRange = errors.New("扩读窗口参数无效")
)

type DocumentReadRepository interface {
	GetDocumentByID(context.Context, uint64, ActorScope, []uint64, bool) (*Document, error)
	ListOutlineNodes(ctx context.Context, tenantID, kbID, docID uint64, version uint32) ([]OutlineNodeRecord, error)
	ListChunkSnapshotsByRange(ctx context.Context, tenantID, kbID, docID uint64, version uint32, startIdx, endIdx int) ([]ChunkSnapshotRecord, error)
	CountChunkSnapshots(ctx context.Context, tenantID, kbID, docID uint64, version uint32) (int, error)
}

type OutlineNodeRecord struct {
	Summary       string `json:"summary"`
	SummaryStatus string `json:"summary_status"`
	NodeKey       string `json:"node_key"`
	ParentNodeKey string `json:"parent_node_key"`
	SortOrder     int    `json:"sort_order"`
	Level         int    `json:"level"`
	Title         string `json:"title"`
	SectionPath   string `json:"section_path"`
	OutlineMode   string `json:"outline_mode"`
	PageStart     int    `json:"page_start"`
	PageEnd       int    `json:"page_end"`
	ChunkStart    int    `json:"chunk_start"`
	ChunkEnd      int    `json:"chunk_end"`
	ChunkCount    int    `json:"chunk_count"`
}

type OutlineTreeNode struct {
	OutlineNodeRecord
	Children []*OutlineTreeNode `json:"children"`
}

// BuildOutlineTree 按先序号挂接；缺失或无效的父引用保留为根节点。
func BuildOutlineTree(flat []OutlineNodeRecord) []*OutlineTreeNode {
	ordered := slices.Clone(flat)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].SortOrder < ordered[j].SortOrder })
	roots := make([]*OutlineTreeNode, 0)
	seen := make(map[string]*OutlineTreeNode, len(flat))
	for _, row := range ordered {
		n := &OutlineTreeNode{OutlineNodeRecord: row, Children: []*OutlineTreeNode{}}
		if parent := seen[row.ParentNodeKey]; parent != nil {
			parent.Children = append(parent.Children, n)
		} else {
			roots = append(roots, n)
		}
		seen[row.NodeKey] = n
	}
	return roots
}

type ChunkSnapshotRecord struct {
	ChunkIndex  int    `json:"chunk_index"`
	ChunkID     string `json:"chunk_id"`
	Content     string `json:"content"`
	ContentType string `json:"content_type"`
	SectionPath string `json:"section_path"`
	PageNumber  int    `json:"page_number"`
	TokenCount  int    `json:"token_count"`
}

type ChunkWindowParams struct {
	ChunkIndex, Before, After, ChunkStart, ChunkEnd, MaxChars *int
}
type ChunkWindowBounds struct {
	RangeStart int  `json:"range_start"`
	RangeEnd   int  `json:"range_end"`
	HasPrev    bool `json:"has_prev"`
	HasNext    bool `json:"has_next"`
	Truncated  bool `json:"truncated"`
	charBudget int
}

func windowRadius(value *int, fallback int) int {
	if value == nil {
		return fallback
	}
	return min(max(*value, 0), MaxWindowRadius)
}

// ResolveChunkWindowBounds 在读原文前限定查询区间和本次字符预算。
func ResolveChunkWindowBounds(total int, p ChunkWindowParams) (ChunkWindowBounds, error) {
	var b ChunkWindowBounds
	if total <= 0 {
		return b, ErrSnapshotNotReady
	}
	b.charBudget = DefaultMaxWindowChars
	if p.MaxChars != nil {
		if *p.MaxChars < 1 {
			return b, fmt.Errorf("%w：max_chars 必须大于零", ErrInvalidWindowRange)
		}
		b.charBudget = min(*p.MaxChars, MaxWindowCharsLimit)
	}
	if p.ChunkStart != nil || p.ChunkEnd != nil {
		if p.ChunkStart == nil || p.ChunkEnd == nil || p.ChunkIndex != nil || p.Before != nil || p.After != nil {
			return b, fmt.Errorf("%w：区间模式须同时指定 chunk_start 和 chunk_end，且不能混用滑窗参数", ErrInvalidWindowRange)
		}
		start, end := *p.ChunkStart, *p.ChunkEnd
		if start < 0 || start >= total || end < start {
			return b, ErrInvalidWindowRange
		}
		b.RangeStart = start
		b.RangeEnd = start + min(end-start, total-1-start, MaxRangeChunks-1)
		b.Truncated = b.RangeEnd < end
	} else {
		if p.ChunkIndex == nil || *p.ChunkIndex < 0 || *p.ChunkIndex >= total {
			return b, fmt.Errorf("%w：chunk_index 超出范围或缺失", ErrInvalidWindowRange)
		}
		i := *p.ChunkIndex
		b.RangeStart = max(0, i-windowRadius(p.Before, DefaultWindowBefore))
		b.RangeEnd = i + min(total-1-i, windowRadius(p.After, DefaultWindowAfter))
	}
	b.HasPrev = b.RangeStart > 0
	b.HasNext = b.RangeEnd < total-1
	return b, nil
}

type WindowChunk struct {
	ChunkSnapshotRecord
	IsTarget     bool   `json:"is_target"`
	SectionTitle string `json:"section_title,omitempty"`
}

// ApplyCharBudget 按 Unicode 字符裁剪。滑窗先给命中块预留预算，再保留相邻上下文。
func (b *ChunkWindowBounds) ApplyCharBudget(rows []ChunkSnapshotRecord, target *int, total int) ([]WindowChunk, int) {
	if target != nil {
		center := *target - b.RangeStart
		if center >= 0 && center < len(rows) {
			left := b.charBudget - min(b.charBudget, utf8.RuneCountInString(rows[center].Content))
			first := center
			for first > 0 {
				count := utf8.RuneCountInString(rows[first-1].Content)
				if count > left {
					break
				}
				left -= count
				first--
			}
			if first > 0 {
				rows = rows[first:]
				b.Truncated = true
			}
		}
	}
	chunks := make([]WindowChunk, 0, len(rows))
	used := 0
	for _, row := range rows {
		if used == b.charBudget {
			b.Truncated = true
			break
		}
		for pos := range row.Content {
			if used == b.charBudget {
				row.Content = row.Content[:pos]
				b.Truncated = true
				break
			}
			used++
		}
		chunks = append(chunks, WindowChunk{ChunkSnapshotRecord: row, IsTarget: target != nil && row.ChunkIndex == *target, SectionTitle: row.SectionPath})
	}
	if len(chunks) > 0 {
		b.RangeStart = chunks[0].ChunkIndex
		b.RangeEnd = chunks[len(chunks)-1].ChunkIndex
		b.HasPrev = b.RangeStart > 0
		b.HasNext = b.RangeEnd < total-1
	}
	return chunks, used
}
