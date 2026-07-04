package infrastructure

import (
	"testing"

	"interview-agents/internal/contexts/document/domain"
	"interview-agents/internal/documentparser"

	"github.com/cloudwego/eino/schema"
)

func TestNormalizedDocumentRoundTrip(t *testing.T) {
	original := &documentparser.NormalizedDocument{
		ContentMarkdown:    "# Test\n\nHello",
		ContentMarkdownRaw: "# Test\n\nHello raw",
		Source: documentparser.NormalizedSource{
			FileName:   "test.pdf",
			FileType:   "pdf",
			SourcePath: "/data/test.pdf",
			PageCount:  3,
		},
		Blocks: []documentparser.NormalizedBlock{
			{ID: "b1", Type: "heading", Page: 1, Text: "Test", MarkdownStart: 0, MarkdownEnd: 6, Confidence: 0.95},
		},
		Tables: []documentparser.NormalizedTable{
			{ID: "t1", Page: 2, MarkdownStart: 10, MarkdownEnd: 50, Rows: []documentparser.TableRow{
				{Cells: []documentparser.TableCell{{Text: "A", IsHeader: true}, {Text: "B"}}},
			}},
		},
		Quality: documentparser.ParseQuality{Status: "ok", Score: 0.9, Warnings: []string{"low_ocr"}},
		Extractor: documentparser.ExtractorInfo{Provider: "docling", Version: "1.0"},
		Canonicalization: documentparser.CanonicalizationInfo{
			Version:       "v1",
			AppliedRules:  []string{"merge_headings"},
			RawSHA1:       "abc123",
			CanonicalSHA1: "def456",
		},
	}

	// 转换为视图再转回来
	view := normalizedDocumentToView(original)
	restored := viewToNormalizedDocument(view)

	if restored.ContentMarkdown != original.ContentMarkdown {
		t.Errorf("ContentMarkdown round-trip failed: got %q, want %q", restored.ContentMarkdown, original.ContentMarkdown)
	}
	if restored.Source.FileName != original.Source.FileName {
		t.Errorf("Source.FileName round-trip failed: got %q, want %q", restored.Source.FileName, original.Source.FileName)
	}
	if len(restored.Blocks) != len(original.Blocks) {
		t.Errorf("Blocks length round-trip failed: got %d, want %d", len(restored.Blocks), len(original.Blocks))
	}
	if len(restored.Tables) != len(original.Tables) {
		t.Errorf("Tables length round-trip failed: got %d, want %d", len(restored.Tables), len(original.Tables))
	}
	if restored.Quality.Score != original.Quality.Score {
		t.Errorf("Quality.Score round-trip failed: got %f, want %f", restored.Quality.Score, original.Quality.Score)
	}
	if restored.Extractor.Provider != original.Extractor.Provider {
		t.Errorf("Extractor.Provider round-trip failed: got %q, want %q", restored.Extractor.Provider, original.Extractor.Provider)
	}
}

func TestNormalizedDocumentToViewNil(t *testing.T) {
	view := normalizedDocumentToView(nil)
	if view.ContentMarkdown != "" {
		t.Errorf("nil document should produce empty view")
	}
}

func TestViewToNormalizedDocumentEmpty(t *testing.T) {
	doc := viewToNormalizedDocument(domain.NormalizedDocumentView{})
	if doc != nil {
		t.Errorf("empty view should produce nil document")
	}
}

func TestSchemaDocsToChunks(t *testing.T) {
	docs := []*schema.Document{
		{ID: "chunk_1", Content: "Hello", MetaData: map[string]interface{}{"page": 1}},
		{ID: "chunk_2", Content: "World", MetaData: map[string]interface{}{"page": 2}},
		nil,
	}

	chunks := schemaDocsToChunks(docs)
	if len(chunks) != 3 {
		t.Fatalf("len(chunks) = %d, want 3", len(chunks))
	}
	if chunks[0].ID != "chunk_1" {
		t.Errorf("chunks[0].ID = %q, want chunk_1", chunks[0].ID)
	}
	if chunks[0].Content != "Hello" {
		t.Errorf("chunks[0].Content = %q, want Hello", chunks[0].Content)
	}
	if chunks[1].Metadata["page"] != 2 {
		t.Errorf("chunks[1].Metadata[page] = %v, want 2", chunks[1].Metadata["page"])
	}
}

func TestChunksToSchemaDocs(t *testing.T) {
	chunks := []domain.DocumentChunk{
		{ID: "c1", Content: "test1", Metadata: map[string]any{"key": "val1"}},
		{ID: "c2", Content: "test2", Metadata: map[string]any{"key": "val2"}},
	}

	docs := chunksToSchemaDocs(chunks)
	if len(docs) != 2 {
		t.Fatalf("len(docs) = %d, want 2", len(docs))
	}
	if docs[0].ID != "c1" {
		t.Errorf("docs[0].ID = %q, want c1", docs[0].ID)
	}
	if docs[0].Content != "test1" {
		t.Errorf("docs[0].Content = %q, want test1", docs[0].Content)
	}
}

func TestChunksToSchemaDocsNil(t *testing.T) {
	docs := chunksToSchemaDocs(nil)
	if docs != nil {
		t.Errorf("nil chunks should produce nil docs, got %v", docs)
	}
}

func TestSchemaDocsToChunksEmpty(t *testing.T) {
	chunks := schemaDocsToChunks(nil)
	if chunks != nil {
		t.Errorf("nil docs should produce nil chunks, got %v", chunks)
	}
}
