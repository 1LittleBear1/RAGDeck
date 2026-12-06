package domain

import (
	"errors"
	"math"
	"testing"
)

func TestBuildOutlineTree(t *testing.T) {
	flat := []OutlineNodeRecord{{NodeKey: "child", ParentNodeKey: "root", SortOrder: 3}, {NodeKey: "orphan", ParentNodeKey: "absent", SortOrder: 2}, {NodeKey: "root", SortOrder: 1}}
	roots := BuildOutlineTree(flat)
	if len(roots) != 2 || roots[1].NodeKey != "orphan" || len(roots[0].Children) != 1 || roots[0].Children[0].NodeKey != "child" || flat[0].NodeKey != "child" {
		t.Fatal(roots)
	}
}
func TestWindowParameterGuards(t *testing.T) {
	i, negative, large, zero := 6, -2, math.MaxInt, 0
	for _, p := range []ChunkWindowParams{{}, {ChunkIndex: &negative}, {ChunkStart: &i}, {ChunkStart: &i, ChunkEnd: &zero}, {ChunkStart: &zero, ChunkEnd: &i, After: &i}, {ChunkIndex: &zero, ChunkStart: &zero, ChunkEnd: &i}, {ChunkIndex: &i, MaxChars: &zero}} {
		if _, err := ResolveChunkWindowBounds(30, p); !errors.Is(err, ErrInvalidWindowRange) {
			t.Fatal(p, err)
		}
	}
	b, err := ResolveChunkWindowBounds(30, ChunkWindowParams{ChunkIndex: &i, Before: &negative, After: &large, MaxChars: &large})
	if err != nil || b.RangeStart != 6 || b.RangeEnd != 11 || b.charBudget != 16000 {
		t.Fatal(b, err)
	}
	b, err = ResolveChunkWindowBounds(30, ChunkWindowParams{ChunkStart: &i, ChunkEnd: &large})
	if err != nil || b.RangeEnd != 25 || !b.Truncated || !b.HasNext {
		t.Fatal(b, err)
	}
}

func TestBudgetKeepsTarget(t *testing.T) {
	index, budget := 1, 2
	b, err := ResolveChunkWindowBounds(3, ChunkWindowParams{ChunkIndex: &index, MaxChars: &budget})
	if err != nil {
		t.Fatal(err)
	}
	rows := []ChunkSnapshotRecord{{ChunkIndex: 0, Content: "冗长前文"}, {ChunkIndex: 1, Content: "中🙂文"}, {ChunkIndex: 2, Content: "后文"}}
	got, chars := b.ApplyCharBudget(rows, &index, 3)
	if chars != 2 || len(got) != 1 || got[0].Content != "中🙂" || !got[0].IsTarget || !b.Truncated || !b.HasPrev || !b.HasNext || b.RangeStart != 1 || b.RangeEnd != 1 {
		t.Fatal(got, b, chars)
	}
}
