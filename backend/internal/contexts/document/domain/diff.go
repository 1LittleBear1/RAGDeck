package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

func normalizeNewlines(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}

func normalizedHash(s string) string {
	s = normalizeNewlines(s)
	sum := sha256.Sum256([]byte(strings.TrimSpace(s)))
	return hex.EncodeToString(sum[:])
}
func ComputeContentHash(content string) string            { return normalizedHash(content) }
func ComputeEmbeddingHash(embeddingContent string) string { return normalizedHash(embeddingContent) }
func BuildDeterministicChunkID(kbID, documentID uint64, version uint32, chunkIndex int, embeddingHash string) string {
	return fmt.Sprintf("kb_%d_doc_%d_v%d_%d_%s", kbID, documentID, version, chunkIndex, embeddingHash)
}

type ChunkSnapshotRef struct {
	EmbeddingHash string
	MilvusID      string
}
type ChunkDiffPlan struct {
	Reused, Added    []DocumentChunk
	Ordered          []DocumentChunk
	RemovedMilvusIDs []string
}

// 同一指纹按旧块顺序逐个消费，保留新旧两侧的重复次数与原始顺序。
func DiffChunkSnapshots(prev []ChunkSnapshotRef, next []DocumentChunk) ChunkDiffPlan {
	buckets := make(map[string][]int)
	for i, r := range prev {
		buckets[r.EmbeddingHash] = append(buckets[r.EmbeddingHash], i)
	}
	used := make([]bool, len(prev))
	var plan ChunkDiffPlan
	for _, chunk := range next {
		h, _ := chunk.Metadata[KeyEmbeddingHash].(string)
		q := buckets[h]
		if len(q) > 0 && h != "" {
			used[q[0]] = true
			chunk.ID = prev[q[0]].MilvusID
			buckets[h] = q[1:]
			plan.Reused = append(plan.Reused, chunk)
		} else {
			plan.Added = append(plan.Added, chunk)
		}
		plan.Ordered = append(plan.Ordered, chunk)
	}
	for i, r := range prev {
		if !used[i] {
			plan.RemovedMilvusIDs = append(plan.RemovedMilvusIDs, r.MilvusID)
		}
	}
	return plan
}
