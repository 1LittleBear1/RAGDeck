package domain

import (
	"reflect"
	"strconv"
	"testing"
)

func TestNormalizedFingerprints(t *testing.T) {
	chunks := []DocumentChunk{{Content: "正文\r\n相同", Metadata: map[string]any{"hierarchy_path": "甲"}}, {Content: "正文\n相同", Metadata: map[string]any{"hierarchy_path": "乙"}}}
	PrepareChunks(chunks, ContextOptions{Enabled: true})
	a, b := chunks[0].Metadata, chunks[1].Metadata
	if a[KeyContentHash] != b[KeyContentHash] || a[KeyEmbeddingHash] == b[KeyEmbeddingHash] || len(a[KeyEmbeddingHash].(string)) != 64 || len(a[KeyContentHash].(string)) != 64 {
		t.Fatalf("指纹异常: %v %v", a, b)
	}
	if ComputeEmbeddingHash("a\r\nb") != ComputeEmbeddingHash("a\nb") {
		t.Fatal("换行影响指纹")
	}
	id := BuildDeterministicChunkID(1, 2, 3, 0, "hash")
	if id != BuildDeterministicChunkID(1, 2, 3, 0, "hash") || id == BuildDeterministicChunkID(1, 2, 4, 0, "hash") {
		t.Fatal(id)
	}
}

func TestDiffMultiset(t *testing.T) {
	for _, tc := range []struct {
		name, prev, next string
		reuse, added     int
		removed          []string
	}{
		{"未变", "abc", "abc", 3, 0, nil}, {"改一段", "abc", "adc", 2, 1, []string{"1"}}, {"多一份", "aa", "aaa", 2, 1, nil}, {"少一份", "aaa", "aa", 2, 0, []string{"2"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var prev []ChunkSnapshotRef
			var next []DocumentChunk
			for i, h := range tc.prev {
				prev = append(prev, ChunkSnapshotRef{string(h), strconv.Itoa(i)})
			}
			for _, h := range tc.next {
				next = append(next, DocumentChunk{Metadata: map[string]any{KeyEmbeddingHash: string(h)}})
			}
			plan := DiffChunkSnapshots(prev, next)
			if len(plan.Reused) != tc.reuse || len(plan.Added) != tc.added || !reflect.DeepEqual(plan.RemovedMilvusIDs, tc.removed) {
				t.Fatalf("%+v", plan)
			}
			if tc.prev == "aaa" && (plan.Reused[0].ID != "0" || plan.Reused[1].ID != "1") {
				t.Fatal(plan.Reused)
			}
		})
	}
}
