package chunkmeta

import (
	"testing"
)

// TestNormalizeSourceFileType 验证源文件类型归一化在各种输入下的稳定性。
// 该函数被 consumer、splitter、chunking 多个下游模块依赖，类型识别错误会导致切片策略路由失效。
func TestNormalizeSourceFileType(t *testing.T) {
	cases := []struct {
		name     string
		fileType string
		fileName string
		want     string
	}{
		{"md_extension", "md", "", SourceFileTypeMarkdown},
		{"markdown_full", "markdown", "", SourceFileTypeMarkdown},
		{"md_uppercase", "MD", "", SourceFileTypeMarkdown},
		{"md_with_spaces", " md ", "", SourceFileTypeMarkdown},
		{"txt_extension", "txt", "", SourceFileTypeTXT},
		{"text_alias", "text", "", SourceFileTypeTXT},
		{"pdf_extension", "pdf", "", SourceFileTypePDF},
		{"empty_uses_filename_extension", "", "guide.md", SourceFileTypeMarkdown},
		{"empty_uses_filename_txt", "", "notes.txt", SourceFileTypeTXT},
		{"empty_uses_filename_pdf", "", "doc.pdf", SourceFileTypePDF},
		{"empty_filename_and_type", "", "", SourceFileTypeUnknownFallback},
		{"unknown_type_passthrough", "docx", "", "docx"},
		{"empty_type_empty_filename_no_ext", "", "README", SourceFileTypeUnknownFallback},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := NormalizeSourceFileType(tc.fileType, tc.fileName)
			if got != tc.want {
				t.Fatalf("NormalizeSourceFileType(%q, %q) = %q, want %q", tc.fileType, tc.fileName, got, tc.want)
			}
		})
	}
}

// TestDefaultSplitStrategyForSourceType 验证不同源文件类型映射到预期的默认切片策略。
// markdown 必须走 markdown_structure_v1，其他类型走 recursive_v1，否则会丢失标题层级元数据。
func TestDefaultSplitStrategyForSourceType(t *testing.T) {
	cases := []struct {
		fileType string
		want     string
	}{
		{SourceFileTypeMarkdown, SplitStrategyMarkdownV1},
		{SourceFileTypeTXT, SplitStrategyRecursiveV1},
		{SourceFileTypePDF, SplitStrategyRecursiveV1},
		{SourceFileTypeUnknownFallback, SplitStrategyRecursiveV1},
		{"docx", SplitStrategyRecursiveV1},
	}
	for _, tc := range cases {
		t.Run(tc.fileType, func(t *testing.T) {
			got := DefaultSplitStrategyForSourceType(tc.fileType)
			if got != tc.want {
				t.Fatalf("DefaultSplitStrategyForSourceType(%q) = %q, want %q", tc.fileType, got, tc.want)
			}
		})
	}
}

// TestVersionForStrategy 验证切片策略版本号解析的稳定性。
// 版本号错误会导致 parent-child 元数据对齐失败，影响检索时的父子上下文回填。
func TestVersionForStrategy(t *testing.T) {
	cases := []struct {
		strategy string
		want     string
	}{
		{"", ""},
		{SplitStrategyLegacyRecursive, "legacy"},
		{SplitStrategyMarkdownV1, "v1"},
		{SplitStrategyRecursiveV1, "v1"},
		{"custom_v2", "v2"},
		{"no_version_suffix", "v1"},
		{"multiple_v3_parts_v5", "v5"},
	}
	for _, tc := range cases {
		t.Run(tc.strategy, func(t *testing.T) {
			got := VersionForStrategy(tc.strategy)
			if got != tc.want {
				t.Fatalf("VersionForStrategy(%q) = %q, want %q", tc.strategy, got, tc.want)
			}
		})
	}
}

// TestApplyDefaultsFillsMissingKeys 验证 ApplyDefaults 为缺失的元数据键填充默认值。
// 该函数在 splitter、reranker、parent_child 多处被调用，缺失默认值会导致检索元数据不完整。
func TestApplyDefaultsFillsMissingKeys(t *testing.T) {
	metadata := map[string]interface{}{}
	result := ApplyDefaults(metadata, SplitStrategyMarkdownV1)

	if result[KeySplitStrategy] != SplitStrategyMarkdownV1 {
		t.Fatalf("expected split strategy to be set to default, got %v", result[KeySplitStrategy])
	}
	if result[KeySplitVersion] != "v1" {
		t.Fatalf("expected split version v1, got %v", result[KeySplitVersion])
	}
	if result[KeySplitStage] != SplitStagePrimary {
		t.Fatalf("expected primary split stage, got %v", result[KeySplitStage])
	}
	if result[KeySemanticSplitEnabled] != false {
		t.Fatalf("expected semantic split disabled by default, got %v", result[KeySemanticSplitEnabled])
	}
	if result[KeyEmbeddingBuildStrategy] != EmbeddingBuildStrategyRaw {
		t.Fatalf("expected raw embedding build strategy, got %v", result[KeyEmbeddingBuildStrategy])
	}
	if result[KeyContextVersion] != ContextVersionRawContent {
		t.Fatalf("expected raw context version, got %v", result[KeyContextVersion])
	}
}

// TestApplyDefaultsPreservesExistingValues 验证 ApplyDefaults 不会覆盖已存在的元数据值。
// 这避免了上游显式设置的策略被默认值意外重置。
func TestApplyDefaultsPreservesExistingValues(t *testing.T) {
	metadata := map[string]interface{}{
		KeySplitStrategy:          SplitStrategyRecursiveV1,
		KeySplitVersion:           "custom",
		KeySplitStage:             "secondary",
		KeySemanticSplitEnabled:   true,
		KeyEmbeddingBuildStrategy: EmbeddingBuildStrategyTitleSection,
		KeyContextVersion:         ContextVersionChunkContextV1,
	}
	result := ApplyDefaults(metadata, SplitStrategyMarkdownV1)

	if result[KeySplitStrategy] != SplitStrategyRecursiveV1 {
		t.Fatalf("expected existing split strategy to be preserved, got %v", result[KeySplitStrategy])
	}
	if result[KeySplitVersion] != "custom" {
		t.Fatalf("expected existing split version to be preserved, got %v", result[KeySplitVersion])
	}
	if result[KeySplitStage] != "secondary" {
		t.Fatalf("expected existing split stage to be preserved, got %v", result[KeySplitStage])
	}
	if result[KeySemanticSplitEnabled] != true {
		t.Fatalf("expected existing semantic split flag to be preserved, got %v", result[KeySemanticSplitEnabled])
	}
	if result[KeyEmbeddingBuildStrategy] != EmbeddingBuildStrategyTitleSection {
		t.Fatalf("expected existing embedding build strategy to be preserved, got %v", result[KeyEmbeddingBuildStrategy])
	}
	if result[KeyContextVersion] != ContextVersionChunkContextV1 {
		t.Fatalf("expected existing context version to be preserved, got %v", result[KeyContextVersion])
	}
}

// TestApplyDefaultsFallsBackToLegacyWhenNoStrategy 验证当没有默认策略且元数据中也没有策略时，回退到 legacy 策略。
func TestApplyDefaultsFallsBackToLegacyWhenNoStrategy(t *testing.T) {
	metadata := map[string]interface{}{}
	result := ApplyDefaults(metadata, "")

	if result[KeySplitStrategy] != SplitStrategyLegacyRecursive {
		t.Fatalf("expected legacy recursive strategy fallback, got %v", result[KeySplitStrategy])
	}
	if result[KeySplitVersion] != "legacy" {
		t.Fatalf("expected legacy version, got %v", result[KeySplitVersion])
	}
}

// TestApplyDefaultsHandlesNilMap 验证 ApplyDefaults 在传入 nil 时不会 panic 并返回初始化的 map。
func TestApplyDefaultsHandlesNilMap(t *testing.T) {
	result := ApplyDefaults(nil, SplitStrategyMarkdownV1)
	if result == nil {
		t.Fatalf("expected non-nil metadata map")
	}
	if result[KeySplitStrategy] != SplitStrategyMarkdownV1 {
		t.Fatalf("expected default strategy on nil input, got %v", result[KeySplitStrategy])
	}
}

// TestReadStringHandlesVariousTypes 验证 readString 能正确处理不同类型的元数据值。
// 元数据来自 Milvus 反序列化，类型可能不稳定，readString 必须健壮处理。
func TestReadStringHandlesVariousTypes(t *testing.T) {
	cases := []struct {
		name string
		value interface{}
		want  string
	}{
		{"string", "hello", "hello"},
		{"string_with_spaces", "  spaced  ", "spaced"},
		{"int", 42, "42"},
		{"int64", int64(100), "100"},
		{"float64", 3.14, "3.14"},
		{"bool_true", true, "true"},
		{"nil", nil, ""},
		{"missing", nil, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			metadata := map[string]interface{}{}
			if tc.value != nil {
				metadata["key"] = tc.value
			}
			got := readString(metadata, "key")
			if got != tc.want {
				t.Fatalf("readString(%v) = %q, want %q", tc.value, got, tc.want)
			}
		})
	}
}

// TestReadStringHandlesNilMap 验证 readString 在 nil map 上不会 panic。
func TestReadStringHandlesNilMap(t *testing.T) {
	got := readString(nil, "key")
	if got != "" {
		t.Fatalf("expected empty string for nil map, got %q", got)
	}
}
