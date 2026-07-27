package domain

import (
	"testing"
)

func TestNormalizeSourceFileType(t *testing.T) {
	tests := []struct {
		fileType string
		fileName string
		want     string
	}{
		{"md", "", SourceFileTypeMarkdown},
		{"markdown", "", SourceFileTypeMarkdown},
		{"MD", "", SourceFileTypeMarkdown},
		{"txt", "", SourceFileTypeTXT},
		{"text", "", SourceFileTypeTXT},
		{"pdf", "", SourceFileTypePDF},
		{"", "report.md", SourceFileTypeMarkdown},
		{"", "notes.txt", SourceFileTypeTXT},
		{"", "doc.pdf", SourceFileTypePDF},
		{"", "", SourceFileTypeUnknown},
		{"docx", "", "docx"},
		{"html", "", "html"},
	}

	for _, tt := range tests {
		got := NormalizeSourceFileType(tt.fileType, tt.fileName)
		if got != tt.want {
			t.Errorf("NormalizeSourceFileType(%q, %q) = %q, want %q", tt.fileType, tt.fileName, got, tt.want)
		}
	}
}

func TestDefaultSplitStrategyForSourceType(t *testing.T) {
	if got := DefaultSplitStrategyForSourceType(SourceFileTypeMarkdown); got != SplitStrategyMarkdownV1 {
		t.Errorf("markdown strategy = %q, want %q", got, SplitStrategyMarkdownV1)
	}
	if got := DefaultSplitStrategyForSourceType(SourceFileTypePDF); got != SplitStrategyRecursiveV1 {
		t.Errorf("pdf strategy = %q, want %q", got, SplitStrategyRecursiveV1)
	}
	if got := DefaultSplitStrategyForSourceType(SourceFileTypeTXT); got != SplitStrategyRecursiveV1 {
		t.Errorf("txt strategy = %q, want %q", got, SplitStrategyRecursiveV1)
	}
}

func TestVersionForStrategy(t *testing.T) {
	tests := []struct {
		strategy string
		want     string
	}{
		{SplitStrategyRecursiveV1, "v1"},
		{SplitStrategyMarkdownV1, "v1"},
		{SplitStrategyLegacyRecursive, "legacy"},
		{"", ""},
		{"custom_v2", "v2"},
		{"custom", "v1"},
	}

	for _, tt := range tests {
		got := VersionForStrategy(tt.strategy)
		if got != tt.want {
			t.Errorf("VersionForStrategy(%q) = %q, want %q", tt.strategy, got, tt.want)
		}
	}
}

func TestChunkMetadataToMap(t *testing.T) {
	meta := &ChunkMetadata{
		TenantID:        1,
		OperatorAdminID: 2,
		KBID:            3,
		DocumentID:      4,
		FileName:        "test.pdf",
		SourceFileType:  SourceFileTypePDF,
		SplitStrategy:   SplitStrategyRecursiveV1,
		SplitVersion:    "v1",
		Collection:      "kb_3",
		NormalizedPath:  "/data/test.pdf.normalized.json",
		Extra: map[string]any{
			"custom_key": "custom_value",
		},
	}

	m := meta.ToMap()

	if m["tenant_id"] != uint64(1) {
		t.Errorf("tenant_id = %v, want 1", m["tenant_id"])
	}
	if m[KeySourceFileType] != SourceFileTypePDF {
		t.Errorf("source_file_type = %v, want %s", m[KeySourceFileType], SourceFileTypePDF)
	}
	if m[KeySplitStrategy] != SplitStrategyRecursiveV1 {
		t.Errorf("split_strategy = %v, want %s", m[KeySplitStrategy], SplitStrategyRecursiveV1)
	}
	if m[KeyCollection] != "kb_3" {
		t.Errorf("collection = %v, want kb_3", m[KeyCollection])
	}
	if m["custom_key"] != "custom_value" {
		t.Errorf("custom_key = %v, want custom_value", m["custom_key"])
	}

	// nil 安全
	nilMap := (*ChunkMetadata)(nil).ToMap()
	if len(nilMap) != 0 {
		t.Errorf("nil ChunkMetadata ToMap should be empty, got %d items", len(nilMap))
	}
}

func TestSummarizeChunks(t *testing.T) {
	chunks := []DocumentChunk{
		{
			ID:       "chunk_1",
			Content:  "Hello world",
			Metadata: map[string]any{},
		},
		{
			ID:      "chunk_2",
			Content: "This is a longer chunk content for testing",
			Metadata: map[string]any{
				KeyEmbeddingContent:     "prefix\nchunk_2",
				KeySemanticSplitEnabled: true,
				KeySplitStrategy:        SplitStrategyMarkdownV1,
			},
		},
	}

	stats := SummarizeChunks(chunks)

	if stats.AvgChunkChars <= 0 {
		t.Errorf("AvgChunkChars should be positive, got %f", stats.AvgChunkChars)
	}
	if stats.SemanticResplitCount != 1 {
		t.Errorf("SemanticResplitCount = %d, want 1", stats.SemanticResplitCount)
	}
	if stats.MarkdownStructureChunkCount != 1 {
		t.Errorf("MarkdownStructureChunkCount = %d, want 1", stats.MarkdownStructureChunkCount)
	}
	if stats.AvgEmbeddingChars <= 0 {
		t.Errorf("AvgEmbeddingChars should be positive, got %f", stats.AvgEmbeddingChars)
	}

	// 空列表
	emptyStats := SummarizeChunks(nil)
	if emptyStats.AvgChunkChars != 0 || emptyStats.P95ChunkChars != 0 {
		t.Errorf("empty chunks stats should be zero, got %+v", emptyStats)
	}
}

func TestReadStringMeta(t *testing.T) {
	m := map[string]any{
		"str":   "hello",
		"num":   42,
		"empty": "",
	}

	if got := readStringMeta(m, "str"); got != "hello" {
		t.Errorf("readStringMeta(str) = %q, want hello", got)
	}
	if got := readStringMeta(m, "num"); got != "42" {
		t.Errorf("readStringMeta(num) = %q, want 42", got)
	}
	if got := readStringMeta(m, "missing"); got != "" {
		t.Errorf("readStringMeta(missing) = %q, want empty", got)
	}
	if got := readStringMeta(nil, "anything"); got != "" {
		t.Errorf("readStringMeta(nil, ...) = %q, want empty", got)
	}
}
