package domain

import (
	"context"
	"time"
)

type SummaryVersion struct {
	TenantID, KBID, DocumentID uint64
	Version                    uint32
}
type SummaryBuildOptions struct{ OnlyFailed, ForceRebuild bool }
type SummaryNode struct {
	NodeKey, ParentNodeKey, Title, SectionPath, Summary, SummaryStatus, SectionHash string
	Level, ChunkStart, ChunkEnd                                                     int
	SummaryUpdatedAt                                                                *time.Time
}
type SummaryChunk struct {
	ChunkIndex           int
	Content, ContentHash string
}
type SummarySnapshot struct {
	Nodes    []SummaryNode
	Chunks   []SummaryChunk
	Previous map[string]string
}
type SummaryUpdate struct{ Status, Summary, Hash, Error string }
type OutlineSummaryStore interface {
	Load(context.Context, SummaryVersion) (SummarySnapshot, error)
	Skip(context.Context, SummaryVersion) error
	Save(context.Context, SummaryVersion, SummaryNode, SummaryUpdate) error
}
type OutlineSummarizerPort interface {
	Summarize(ctx context.Context, title, path, text string) (string, error)
}
