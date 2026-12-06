package main

import (
	"context"
	"encoding/json"
	"fmt"
	infra "interview-agents/internal/contexts/evaluation/infrastructure"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestImportBindsReceipts(t *testing.T) {
	dir := "../../scripts/evaluation/s24_demo_corpus"
	bundle, err := infra.LoadDatasetBundle(filepath.Join(dir, "dataset_s24_demo_25.json"))
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 3; i++ {
		p := fmt.Sprintf("S24_%d_", i)
		t.Setenv(p+"TENANT_ID", strconv.Itoa(10+i))
		t.Setenv(p+"KB_ID", strconv.Itoa(50+i))
		t.Setenv(p+"API_KEY", fmt.Sprint("key-", 50+i))
	}
	seen := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var id int
		if _, err := fmt.Sscanf(r.URL.Path, "/v1/knowledge-bases/%d/ingest", &id); err != nil || r.Header.Get("Authorization") != fmt.Sprint("Bearer key-", id) {
			t.Error(r.URL.Path)
			w.WriteHeader(401)
			return
		}
		var note struct{ Title, Content string }
		if err := json.NewDecoder(r.Body).Decode(&note); err != nil || !strings.HasPrefix(note.Content, "# ") {
			t.Error(note.Title, err)
		}
		doc := 100 + len(seen)
		seen[note.Title] = doc
		if err := json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"task_status": "completed", "kb_id": id, "document_id": doc}}); err != nil {
			t.Error(err)
		}
	}))
	defer srv.Close()
	bound, err := importDemo(context.Background(), srv.URL, dir, filepath.Join(dir, "manifest.yaml"), bundle)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range bound.Cases {
		if c.TenantID < 11 || c.KBIDs[0] != c.TenantID+40 {
			t.Fatal(c)
		}
		if c.Bucket == "multi_doc_filter" {
			name := strings.TrimSuffix(c.AnchorQuotes[0].FileName, ".md")
			if c.MetadataFilter["document_id"] != uint64(seen[name]) {
				t.Fatal(name, c.MetadataFilter)
			}
		}
	}
}
