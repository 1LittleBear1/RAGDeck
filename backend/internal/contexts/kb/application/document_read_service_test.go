package application

import (
	"context"
	"errors"
	docdomain "interview-agents/internal/contexts/document/domain"
	"testing"

	"interview-agents/internal/contexts/kb/domain"
)

type readFixture struct {
	doc         domain.Document
	total       int
	readVersion uint32
}

func (r *readFixture) GetDocumentByID(context.Context, uint64, domain.ActorScope, []uint64, bool) (*domain.Document, error) {
	return &r.doc, nil
}
func (r *readFixture) CountChunkSnapshots(ctx context.Context, tenantID, kbID, id uint64, version uint32) (int, error) {
	r.readVersion = version
	return r.total, nil
}
func (r *readFixture) ListOutlineNodes(ctx context.Context, tenantID, kbID, id uint64, version uint32) ([]domain.OutlineNodeRecord, error) {
	return []domain.OutlineNodeRecord{{NodeKey: "r", OutlineMode: "heading"}, {NodeKey: "c", ParentNodeKey: "r", SortOrder: 1}}, nil
}
func (r *readFixture) ListChunkSnapshotsByRange(ctx context.Context, tenantID, kbID, id uint64, version uint32, start, end int) ([]domain.ChunkSnapshotRecord, error) {
	var rows []domain.ChunkSnapshotRecord
	for i := start; i <= end; i++ {
		rows = append(rows, domain.ChunkSnapshotRecord{ChunkIndex: i, Content: "中文🙂"})
	}
	return rows, nil
}

type readKBFixture struct {
	mockKBRepo
	kb domain.KnowledgeBase
}

func (r *readKBFixture) ListByIDs(context.Context, []uint64) ([]*domain.KnowledgeBase, error) {
	return []*domain.KnowledgeBase{&r.kb}, nil
}

func TestReadDocumentVersionsAndScope(t *testing.T) {
	ctx := context.Background()
	repo := &readFixture{doc: domain.Document{ID: 3, KbID: 2, ActiveVersion: 2}, total: 32}
	svc := NewDocumentReadService(repo, &readKBFixture{kb: domain.KnowledgeBase{ID: 2, TenantID: 8, UserID: 9}})
	cmd := QueryDocumentOutlineCommand{DocumentID: 3, Scope: domain.ActorScope{UserID: 9, TenantID: 8}}
	for _, version := range []uint32{0, 1} {
		cmd.Version = version
		result, err := svc.GetOutline(ctx, cmd)
		want := version
		if want == 0 {
			want = 2
		}
		if err != nil || result.Version != want || repo.readVersion != want || result.TotalChunks != 32 || result.NodeCount != 2 || len(result.Nodes) != 1 || len(result.Nodes[0].Children) != 1 {
			t.Fatal(result, err)
		}
	}
	cmd.Version = 0
	repo.doc.ActiveVersion = 0
	for _, tenant := range []uint64{0, 7, 8} {
		cmd.Scope.TenantID = tenant
		want := domain.ErrDocumentNotFound
		if tenant == 8 {
			want = domain.ErrSnapshotNotReady
		}
		_, err := svc.GetOutline(ctx, cmd)
		if !errors.Is(err, want) {
			t.Fatal(err)
		}
		_, err = svc.ReadChunkWindow(ctx, ReadChunkWindowCommand{QueryDocumentOutlineCommand: cmd})
		if !errors.Is(err, want) {
			t.Fatal(err)
		}
	}
	repo.doc.ActiveVersion = 2
	repo.total = 0
	if _, err := svc.GetOutline(ctx, cmd); !errors.Is(err, domain.ErrSnapshotNotReady) {
		t.Fatal(err)
	}
}

func TestReadChunkWindow(t *testing.T) {
	repo := &readFixture{doc: domain.Document{ID: 3, KbID: 2, ActiveVersion: 2}, total: 40}
	svc := NewDocumentReadService(repo, &readKBFixture{kb: domain.KnowledgeBase{ID: 2, TenantID: 8}})
	base := QueryDocumentOutlineCommand{DocumentID: 3, Scope: domain.ActorScope{UserID: 9, TenantID: 8}}
	zero, one, three, five, ten, fifteen, last := 0, 1, 3, 5, 10, 15, 39
	for _, tc := range []struct {
		name       string
		p          domain.ChunkWindowParams
		start, end int
		truncated  bool
	}{
		{"默认滑窗", domain.ChunkWindowParams{ChunkIndex: &five}, 4, 6, false},
		{"文首", domain.ChunkWindowParams{ChunkIndex: &zero, Before: &three, After: &one}, 0, 1, false},
		{"文末", domain.ChunkWindowParams{ChunkIndex: &last}, 38, 39, false},
		{"章节直读", domain.ChunkWindowParams{ChunkStart: &ten, ChunkEnd: &fifteen}, 10, 15, false},
		{"限制二十块", domain.ChunkWindowParams{ChunkStart: &ten, ChunkEnd: &last}, 10, 29, true},
		{"字符预算", domain.ChunkWindowParams{ChunkStart: &ten, ChunkEnd: &fifteen, MaxChars: &five}, 10, 11, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := svc.ReadChunkWindow(context.Background(), ReadChunkWindowCommand{base, tc.p})
			if err != nil || result.RangeStart != tc.start || result.RangeEnd != tc.end || result.Truncated != tc.truncated || len(result.Chunks) != tc.end-tc.start+1 || result.HasPrev != (tc.start > 0) || result.HasNext != (tc.end < 39) {
				t.Fatal(result, err)
			}
			for i, c := range result.Chunks {
				if c.ChunkIndex != tc.start+i || c.IsTarget != (tc.p.ChunkIndex != nil && *tc.p.ChunkIndex == c.ChunkIndex) {
					t.Fatal(c)
				}
			}
			if tc.p.MaxChars != nil && (result.TotalChars != 5 || result.Chunks[1].Content != "中文") {
				t.Fatal(result)
			}
		})
	}
}

type recordingSummary struct {
	v    docdomain.SummaryVersion
	opts docdomain.SummaryBuildOptions
}

func (s *recordingSummary) Start(v docdomain.SummaryVersion, opts docdomain.SummaryBuildOptions) {
	s.v = v
	s.opts = opts
}
func TestStartSummaryUsesAuthorizedActiveVersion(t *testing.T) {
	f := &readFixture{doc: domain.Document{ID: 4, TenantID: 2, KbID: 3, ActiveVersion: 5}}
	starter := &recordingSummary{}
	svc := NewDocumentReadService(f, nil, starter)
	cmd := QueryDocumentOutlineCommand{Scope: domain.ActorScope{TenantID: 2, UserID: 1}, DocumentID: 4}
	opts := docdomain.SummaryBuildOptions{ForceRebuild: true, OnlyFailed: true}
	version, err := svc.StartSummary(context.Background(), cmd, opts)
	if err != nil || version != 5 || starter.v.TenantID != 2 || starter.v.KBID != 3 || starter.opts != opts {
		t.Fatal(starter, version, err)
	}
	cmd.Scope.TenantID = 9
	if _, err := svc.StartSummary(context.Background(), cmd, opts); !errors.Is(err, ErrKBAccessDenied) {
		t.Fatal(err)
	}
}
