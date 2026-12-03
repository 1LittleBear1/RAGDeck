package infrastructure

import (
	"context"
	d "interview-agents/internal/contexts/evaluation/domain"
	kb "interview-agents/internal/contexts/kb/domain"
	"strings"
	"testing"
)

type oneHit struct{}

func (oneHit) Search(context.Context, d.DatasetCase) (d.SearchOutcome, error) {
	return d.SearchOutcome{Items: []d.RetrievedItem{{ResultID: "old"}}}, nil
}
func TestSnapshotWindowAndAlias(t *testing.T) {
	rows := []SnapshotChunk{{DocumentID: 1, TenantID: 2, KBID: 3, FileName: "A", MilvusID: "old", ChunkSnapshotRecord: kb.ChunkSnapshotRecord{ChunkID: "main", SectionPath: "保修", Content: "电池\n 保修１２个月"}}, {DocumentID: 1, TenantID: 2, KBID: 3, FileName: "A", ChunkSnapshotRecord: kb.ChunkSnapshotRecord{ChunkIndex: 1, ChunkID: "note", Content: "进水除外"}}}
	s, err := NewSnapshot(rows)
	if err != nil {
		t.Fatal(err)
	}
	c := d.DatasetCase{ID: "q", TenantID: 2, KBIDs: []uint64{3}, Bucket: "cross_section_detail", AnchorQuotes: []d.AnchorTarget{{FileName: "A", SectionHint: "保修", Quote: "电池保修12个月"}}, CrossChunkAnchors: []d.AnchorTarget{{FileName: "A", Quote: "进水除外"}}}
	r := d.Runner{Snapshot: s, Factory: func(d.StrategyProfile) (d.Searcher, error) { return oneHit{}, nil }}
	rep, err := r.Run(context.Background(), []d.DatasetCase{c}, []d.StrategyProfile{{Name: "s"}}, d.GateThresholds{}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	q := rep.Results[0].Queries[0]
	if q.RecallAtK != 0.5 || q.Window.Single != 0.5 || q.Window.Expanded != 1 || q.Window.AddedChars != 4 {
		t.Fatal(q)
	}
	c.TenantID++
	if _, err = d.ResolveDataset([]d.DatasetCase{c}, s); err == nil || !strings.Contains(err.Error(), "电池") {
		t.Fatal(err)
	}
}
