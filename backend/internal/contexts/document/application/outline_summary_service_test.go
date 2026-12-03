package application

import (
	"context"
	"errors"
	"fmt"
	"interview-agents/internal/contexts/document/domain"
	"strings"
	"sync"
	"testing"
	"time"
)

type summaryFixture struct {
	snap    domain.SummarySnapshot
	mu      sync.Mutex
	updates map[string]domain.SummaryUpdate
	calls   []string
	fail    string
	skipped bool
}

func (f *summaryFixture) Load(context.Context, domain.SummaryVersion) (domain.SummarySnapshot, error) {
	s := f.snap
	s.Nodes = append([]domain.SummaryNode(nil), s.Nodes...)
	return s, nil
}
func (f *summaryFixture) Skip(context.Context, domain.SummaryVersion) error {
	f.skipped = true
	return nil
}
func (f *summaryFixture) Save(ctx context.Context, v domain.SummaryVersion, n domain.SummaryNode, u domain.SummaryUpdate) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.updates[n.NodeKey] = u
	return nil
}
func (f *summaryFixture) Summarize(ctx context.Context, title, path, body string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, title+" "+body)
	if title == f.fail {
		return "", errors.New("私密原文和凭证")
	}
	return "摘要：" + title, nil
}
func TestOutlineSummaryLifecycle(t *testing.T) {
	f := &summaryFixture{updates: map[string]domain.SummaryUpdate{}}
	for i := 0; i < 12; i++ {
		f.snap.Chunks = append(f.snap.Chunks, domain.SummaryChunk{ChunkIndex: i, Content: fmt.Sprint(i)})
	}
	f.snap.Nodes = []domain.SummaryNode{{NodeKey: "root", Title: "总览", Level: 1, ChunkEnd: 11}, {NodeKey: "a", ParentNodeKey: "root", Title: "甲", Level: 2, ChunkEnd: 5}, {NodeKey: "b", ParentNodeKey: "root", Title: "乙", Level: 2, ChunkStart: 6, ChunkEnd: 11}}
	s := OutlineSummaryService{Store: f, Model: f, MinChunks: 13, MaxChars: 120, Concurrency: 2, Timeout: time.Second}
	build := func(opts domain.SummaryBuildOptions) {
		t.Helper()
		if err := s.BuildForDocumentVersion(context.Background(), domain.SummaryVersion{TenantID: 1, KBID: 2, DocumentID: 3, Version: 2}, opts); err != nil {
			t.Fatal(err)
		}
	}
	build(domain.SummaryBuildOptions{})
	if !f.skipped || len(f.calls) > 0 {
		t.Fatal(f)
	}
	s.MinChunks = 12
	build(domain.SummaryBuildOptions{})
	if len(f.calls) != 3 || !strings.Contains(f.calls[2], "摘要：甲") || !strings.Contains(f.calls[2], "摘要：乙") {
		t.Fatal(f.calls)
	}
	f.snap.Previous = map[string]string{}
	for _, u := range f.updates {
		if u.Status != "ready" || len(u.Hash) != 64 {
			t.Fatal(u)
		}
		f.snap.Previous[u.Hash] = u.Summary
	}
	f.snap.Chunks[0].Content = "变更"
	f.calls = nil
	build(domain.SummaryBuildOptions{})
	if len(f.calls) != 2 || !strings.HasPrefix(f.calls[0], "甲 ") || !strings.HasPrefix(f.calls[1], "总览 ") {
		t.Fatal(f.calls)
	}
	f.fail = "乙"
	build(domain.SummaryBuildOptions{ForceRebuild: true})
	if u := f.updates["b"]; u.Status != "failed" || u.Error == "" || strings.Contains(u.Error, "凭证") || f.updates["a"].Status != "ready" {
		t.Fatal(f.updates)
	}
	for i, n := range f.snap.Nodes {
		f.snap.Nodes[i].SummaryStatus = f.updates[n.NodeKey].Status
		f.snap.Nodes[i].Summary = f.updates[n.NodeKey].Summary
	}
	f.fail = ""
	f.calls = nil
	build(domain.SummaryBuildOptions{OnlyFailed: true, ForceRebuild: true})
	if len(f.calls) != 1 || !strings.HasPrefix(f.calls[0], "乙 ") || f.updates["b"].Status != "ready" {
		t.Fatal(f.calls, f.updates)
	}
}
