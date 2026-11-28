package infrastructure

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"interview-agents/internal/cleaner"
	"interview-agents/internal/config"
	"interview-agents/internal/documentparser"
)

func TestNormalizerAdapterCleaningFlag(t *testing.T) {
	old := config.Global.RAG
	t.Cleanup(func() { config.Global.RAG = old })
	const raw = "<div>正文</div>\n\n| 列 |\n| --- |\n| 数据 |"
	path := filepath.Join(t.TempDir(), "guide.md")
	if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	config.Global.RAG.Cleaner.StripHTML = true
	for _, enabled := range []bool{false, true} {
		config.Global.RAG.FeatureFlags.EnableCleaning = enabled
		doc, sidecar, err := NewNormalizerAdapter().Normalize(t.Context(), path, "md", "guide.md")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(sidecar); err != nil {
			t.Fatal(err)
		}
		want, score := raw, 1.0
		if enabled {
			want = strings.ReplaceAll(strings.ReplaceAll(raw, "<div>", ""), "</div>", "")
			score, _ = cleaner.ScoreDocumentQuality(raw)
		}
		if doc.ContentMarkdown != want || doc.Quality.Score != score || doc.ContentMarkdownRaw != raw {
			t.Fatalf("enabled=%v doc=%+v", enabled, doc)
		}
		if len(doc.Tables) != 1 {
			t.Fatalf("tables=%+v", doc.Tables)
		}
		table := doc.Tables[0]
		if got := want[table.MarkdownStart:table.MarkdownEnd]; got != "| 列 |\n| --- |\n| 数据 |" {
			t.Fatalf("span=%q", got)
		}
	}
}

func TestCleaningRetainsParserWarningsAndProviderOffsets(t *testing.T) {
	const raw = "A\n\n\n\nB"
	doc := &documentparser.NormalizedDocument{
		ContentMarkdown: raw, Source: documentparser.NormalizedSource{FileType: "pdf"},
		Quality: documentparser.ParseQuality{Status: "ok", Warnings: []string{"ocr fallback"}},
		Blocks:  []documentparser.NormalizedBlock{{MarkdownStart: 5, MarkdownEnd: 6}},
	}
	err := cleaner.CleanParsedDocument(t.Context(), doc, cleaner.NewPipeline(cleaner.DefaultCleanOptions(), true))
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Quality.Warnings) < 2 || doc.Quality.Warnings[0] != "ocr fallback" || doc.ContentMarkdown != raw {
		t.Fatalf("%+v", doc)
	}
}
