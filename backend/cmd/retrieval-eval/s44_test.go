package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
	d "interview-agents/internal/contexts/evaluation/domain"
	infra "interview-agents/internal/contexts/evaluation/infrastructure"
	kb "interview-agents/internal/contexts/kb/domain"
	"interview-agents/internal/documentparser"
	"interview-agents/internal/milvus/chunking"
)

type publicMock struct{}

func (publicMock) Search(_ context.Context, c d.DatasetCase) (d.SearchOutcome, error) {
	if len(c.RelevantIDs) == 0 {
		return d.SearchOutcome{Refused: true}, nil
	}
	return d.SearchOutcome{Items: []d.RetrievedItem{{ResultID: c.RelevantIDs[0]}}}, nil
}

func TestS44PublicCorpusAndReports(t *testing.T) {
	root := "../../scripts/evaluation/s44_public_corpus"
	b, err := infra.LoadDatasetBundle(filepath.Join(root, "dataset_s44_public_50.json"))
	if err != nil {
		t.Fatal(err)
	}
	pb, err := infra.LoadProfileBundle(filepath.Join(root, "profiles_s44_ablation.json"))
	if err != nil {
		t.Fatal(err)
	}
	ps := pb.Profiles
	if err := d.ValidateStrategyProfiles(ps); err != nil {
		t.Fatal(err)
	}
	names := []string{"L0_dense_only", "L1_hybrid_bm25", "L2_hybrid_rerank_profile", "L3_pageindex_window", "L4_agentic_loop"}
	if len(ps) != len(names) {
		t.Fatal(ps)
	}
	for i, p := range ps {
		mode := "fast"
		if i == 4 {
			mode = "agentic"
		}
		domain := ""
		if i == 2 {
			domain = "standard"
		}
		if i >= 3 {
			domain = "deep_study"
		}
		if p.Name != names[i] || p.Baseline != (i == 0) || p.Candidate != (i == 4) || (p.Mode == "dense") != (i == 0) || (i > 0 && (p.Mode != "hybrid" || p.FusionStrategy != "rrf_v1")) || p.SkipRerank != (i == 1) || p.EnableAdvancedRerank != (i >= 2) || p.DomainProfile != domain || p.RetrievalMode != mode || p.EnableTreeNavigation == nil || *p.EnableTreeNavigation != (i >= 3) || p.EnableParentChildRetrieval != (i >= 3) {
			t.Fatal(p)
		}
	}
	var manifest struct {
		Sources []struct {
			Path   string
			Tenant uint64 `yaml:"tenant_id"`
			KB     uint64 `yaml:"kb_id"`
		}
	}
	raw, err := os.ReadFile(filepath.Join(root, "manifest.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if err = yaml.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	if len(manifest.Sources) < 8 || len(manifest.Sources) > 12 {
		t.Fatal(len(manifest.Sources))
	}
	var rows []infra.SnapshotChunk
	long := 0
	for i, s := range manifest.Sources {
		if filepath.ToSlash(filepath.Dir(s.Path)) != "docs" {
			t.Fatal(s.Path)
		}
		content, err := os.ReadFile(filepath.Join(root, s.Path))
		if err != nil {
			t.Fatal(err)
		}
		doc, err := documentparser.NormalizeLocal(t.Context(), documentparser.LocalRequest{FileName: filepath.Base(s.Path), FileType: "md", Content: content})
		if err != nil {
			t.Fatal(err)
		}
		chunks, err := chunking.NewLocalMarkdownStrategy().Split(t.Context(), chunking.Request{Document: doc})
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s: %d 块", s.Path, len(chunks))
		if len(chunks) > 12 {
			long++
		}
		for n, ch := range chunks {
			rows = append(rows, infra.SnapshotChunk{DocumentID: uint64(i + 1), KBID: s.KB, TenantID: s.Tenant, FileName: filepath.Base(s.Path), ChunkSnapshotRecord: kb.ChunkSnapshotRecord{ChunkID: fmt.Sprintf("%d-%d", i, n), ChunkIndex: n, Content: ch.Content}})
		}
	}
	if long < 4 {
		t.Fatal("满足目录树阈值的文档数", long)
	}
	snap, err := infra.NewSnapshot(rows)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	counts := map[string]int{}
	for _, c := range b.Cases {
		if c.ID == "" || ids[c.ID] || !slices.Contains(d.PublicBuckets(), c.Bucket) {
			t.Fatal(c)
		}
		ids[c.ID] = true
		counts[c.Bucket]++
		refuse := c.Bucket == "out_of_domain_refusal"
		if (c.ExpectedBehavior == "refuse") != refuse || (!refuse && (c.ExpectedBehavior != "answer" || len(c.AnchorQuotes) == 0)) {
			t.Fatal(c)
		}
	}
	if len(ids) < 45 || len(ids) > 50 {
		t.Fatal(len(ids))
	}
	for _, bucket := range d.PublicBuckets() {
		if counts[bucket] < 8 || counts[bucket] > 10 {
			t.Fatal(bucket, counts)
		}
	}
	runner := d.Runner{Snapshot: snap, Factory: func(d.StrategyProfile) (d.Searcher, error) { return publicMock{}, nil }}
	report, err := runner.Run(t.Context(), b.Cases, ps, d.DefaultGateThresholds(), "", "")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	jp, mp := filepath.Join(dir, "mock.json"), filepath.Join(dir, "mock.md")
	if err := infra.SaveReportJSON(jp, report); err != nil {
		t.Fatal(err)
	}
	if err := infra.SaveReportMarkdown(mp, report); err != nil {
		t.Fatal(err)
	}
	raw, err = os.ReadFile(jp)
	if err != nil {
		t.Fatal(err)
	}
	var saved d.Report
	if err = json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	md, err := os.ReadFile(mp)
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Results) != 5 {
		t.Fatal(len(saved.Results))
	}
	for i, r := range saved.Results {
		if r.Strategy.Name != names[i] || len(r.Buckets) != 5 {
			t.Fatal(r.Strategy, r.Buckets)
		}
		for _, s := range r.Buckets {
			if s.Cases != counts[s.Bucket] || !strings.Contains(string(md), "| "+s.Bucket+" | "+names[i]+" |") {
				t.Fatal(s)
			}
		}
		for _, q := range r.Queries {
			if (q.Window != nil) != (q.Bucket == "cross_section_exception" && i >= 3) {
				t.Fatal(q.QueryID, i)
			}
		}
	}
}
