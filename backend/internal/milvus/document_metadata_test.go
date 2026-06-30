package milvus

import (
	"testing"

	"interview-agents/internal/milvus/chunkmeta"
	"interview-agents/internal/milvus/retrieval"

	"github.com/cloudwego/eino/schema"
)

// DocumentMetadata.ToMap 是检索链路、索引写入、调试追踪共同依赖的核心序列化工具，
// 其内部包含大量“零值跳过 / 条件字段 / 偏移联动”的分支逻辑。
// 任何分支回归都会导致写入 Milvus 的 metadata 缺字段或错位，进而污染检索过滤与父子上下文还原。
// 以下用例固化每一条条件分支的边界行为。

func TestNewDocumentMetadata_DerivesTitleAndDefaults(t *testing.T) {
	m := NewDocumentMetadata("docs/go/intro.md", retrieval.LanguageGolang, retrieval.CategoryBasic)
	if m.FileName != "intro.md" {
		t.Fatalf("FileName = %q, want intro.md", m.FileName)
	}
	// 标题应剥离扩展名
	if m.Title != "intro" {
		t.Fatalf("Title = %q, want intro", m.Title)
	}
	if m.Language != retrieval.LanguageGolang {
		t.Fatalf("Language = %v", m.Language)
	}
	if m.Category != retrieval.CategoryBasic {
		t.Fatalf("Category = %v", m.Category)
	}
	// 构造时必须注入 chunkmeta 默认策略，下游依赖这些字段判断分块阶段
	if m.SplitStage != chunkmeta.SplitStagePrimary {
		t.Fatalf("SplitStage = %q, want %q", m.SplitStage, chunkmeta.SplitStagePrimary)
	}
	if m.EmbeddingBuildStrategy != chunkmeta.EmbeddingBuildStrategyRaw {
		t.Fatalf("EmbeddingBuildStrategy = %q, want %q", m.EmbeddingBuildStrategy, chunkmeta.EmbeddingBuildStrategyRaw)
	}
	if m.ContextVersion != chunkmeta.ContextVersionRawContent {
		t.Fatalf("ContextVersion = %q, want %q", m.ContextVersion, chunkmeta.ContextVersionRawContent)
	}
	if m.Extra == nil {
		t.Fatal("Extra should be initialized to non-nil map")
	}
}

func TestNewKBDocumentMetadata_IdentityAndDefaults(t *testing.T) {
	m := NewKBDocumentMetadata(7, 2, 3, 9, "file.txt")
	if m.TenantID != 7 || m.OperatorAdminID != 2 || m.KBID != 3 || m.DocumentID != 9 {
		t.Fatalf("identity fields mismatch: %+v", m)
	}
	if m.KBScope != "global" {
		t.Fatalf("KBScope = %q, want global", m.KBScope)
	}
	if m.FileName != "file.txt" {
		t.Fatalf("FileName = %q", m.FileName)
	}
	if m.SplitStage != chunkmeta.SplitStagePrimary {
		t.Fatalf("SplitStage = %q", m.SplitStage)
	}
	if m.EmbeddingBuildStrategy != chunkmeta.EmbeddingBuildStrategyRaw {
		t.Fatalf("EmbeddingBuildStrategy = %q", m.EmbeddingBuildStrategy)
	}
}

func TestDocumentMetadata_ToMap_OmitsZeroValueConditionalFields(t *testing.T) {
	// 仅设置基础字段，所有条件字段保持零值
	m := &DocumentMetadata{
		Language:  retrieval.LanguageGolang,
		Category:  retrieval.CategoryBasic,
		FilePath:  "/tmp/go.md",
		FileName:  "go.md",
		Title:     "go",
		CreatedAt: "2026-01-01T00:00:00Z",
	}
	result := m.ToMap()

	// 基础字段必须存在
	if result["language"] != string(retrieval.LanguageGolang) {
		t.Fatalf("language = %v", result["language"])
	}
	if result["category"] != string(retrieval.CategoryBasic) {
		t.Fatalf("category = %v", result["category"])
	}
	if result["file_path"] != "/tmp/go.md" {
		t.Fatalf("file_path = %v", result["file_path"])
	}
	if result["title"] != "go" {
		t.Fatalf("title = %v", result["title"])
	}
	if result["created_at"] != "2026-01-01T00:00:00Z" {
		t.Fatalf("created_at = %v", result["created_at"])
	}

	// 零值条件字段必须被跳过，避免污染 Milvus metadata
	zeroValueKeys := []string{
		"source", "operator_admin_id", "kb_scope", "tenant_id", "kb_id",
		"document_id", "total_chunks", "chunk_id", "child_id",
		"child_start_offset", "child_end_offset",
		"parent_id", "parent_start_offset", "parent_end_offset", "parent_token_count",
		"section_title", "hierarchy_path",
		"parent_build_strategy", "parent_build_version",
		"parent_truncated", "parent_child_available",
		chunkmeta.KeySplitStrategy, chunkmeta.KeySplitVersion, chunkmeta.KeySplitStage,
		chunkmeta.KeySourceFileType,
		chunkmeta.KeySemanticSplitEnabled, chunkmeta.KeySemanticSplitScore,
		chunkmeta.KeySemanticParentSection,
		chunkmeta.KeyEmbeddingBuildStrategy, chunkmeta.KeyContextVersion,
	}
	for _, key := range zeroValueKeys {
		if _, ok := result[key]; ok {
			t.Fatalf("zero-value field %q should be omitted, got result[%q]=%v", key, key, result[key])
		}
	}
}

func TestDocumentMetadata_ToMap_IncludesConditionalFieldsWhenSet(t *testing.T) {
	m := &DocumentMetadata{
		Language:               retrieval.LanguageGolang,
		FilePath:               "/tmp/go.md",
		FileName:               "go.md",
		Title:                  "go",
		CreatedAt:              "2026-01-01T00:00:00Z",
		Source:                 "upload",
		OperatorAdminID:        5,
		KBScope:                "scoped",
		TenantID:               9,
		KBID:                   3,
		DocumentID:             11,
		ChunkIndex:             2,
		TotalChunks:            4,
		ChunkID:                "chunk-1",
		ChildID:                "child-1",
		ChildStartOffset:       10,
		ChildEndOffset:         20,
		ParentID:               "parent-1",
		ParentStartOffset:      0,
		ParentEndOffset:        100,
		ParentTokenCount:       200,
		ParentTruncated:        true,
		ParentChildAvailable:   true,
		SectionTitle:           "Section",
		HierarchyPath:          "root/section",
		ParentBuildStrategy:    "sibling_window",
		ParentBuildVersion:     "v1",
		SplitStrategy:          chunkmeta.SplitStrategyRecursiveV1,
		SplitVersion:           "v1",
		SplitStage:             chunkmeta.SplitStagePrimary,
		SourceFileType:         chunkmeta.SourceFileTypeMarkdown,
		SemanticSplitEnabled:   true,
		SemanticSplitScore:     0.87,
		SemanticParentSectionID: "sec-1",
		EmbeddingBuildStrategy: chunkmeta.EmbeddingBuildStrategyRaw,
		ContextVersion:         chunkmeta.ContextVersionRawContent,
	}
	result := m.ToMap()

	// 数值类型字段需保持原类型，避免下游类型断言失败
	if result["source"] != "upload" {
		t.Fatalf("source = %v", result["source"])
	}
	if result["operator_admin_id"] != uint(5) {
		t.Fatalf("operator_admin_id = %v (type %T), want uint(5)", result["operator_admin_id"], result["operator_admin_id"])
	}
	if result["tenant_id"] != uint64(9) {
		t.Fatalf("tenant_id = %v (type %T), want uint64(9)", result["tenant_id"], result["tenant_id"])
	}
	if result["kb_id"] != uint64(3) {
		t.Fatalf("kb_id = %v", result["kb_id"])
	}
	if result["document_id"] != uint64(11) {
		t.Fatalf("document_id = %v", result["document_id"])
	}
	if result["chunk_index"] != 2 {
		t.Fatalf("chunk_index = %v", result["chunk_index"])
	}
	if result["total_chunks"] != 4 {
		t.Fatalf("total_chunks = %v", result["total_chunks"])
	}
	// 父子字段联动：ParentID 非空时应一并写入偏移与 token 计数
	if result["parent_id"] != "parent-1" {
		t.Fatalf("parent_id = %v", result["parent_id"])
	}
	if result["parent_end_offset"] != 100 {
		t.Fatalf("parent_end_offset = %v", result["parent_end_offset"])
	}
	if result["parent_token_count"] != 200 {
		t.Fatalf("parent_token_count = %v", result["parent_token_count"])
	}
	// 布尔字段仅 true 时写入
	if result["parent_truncated"] != true {
		t.Fatalf("parent_truncated = %v", result["parent_truncated"])
	}
	if result["parent_child_available"] != true {
		t.Fatalf("parent_child_available = %v", result["parent_child_available"])
	}
	// chunkmeta 命名键
	if result[chunkmeta.KeySplitStrategy] != chunkmeta.SplitStrategyRecursiveV1 {
		t.Fatalf("split_strategy = %v", result[chunkmeta.KeySplitStrategy])
	}
	if result[chunkmeta.KeySourceFileType] != chunkmeta.SourceFileTypeMarkdown {
		t.Fatalf("source_file_type = %v", result[chunkmeta.KeySourceFileType])
	}
	if result[chunkmeta.KeySemanticSplitEnabled] != true {
		t.Fatalf("semantic_split_enabled = %v", result[chunkmeta.KeySemanticSplitEnabled])
	}
	if result[chunkmeta.KeySemanticSplitScore] != 0.87 {
		t.Fatalf("semantic_split_score = %v", result[chunkmeta.KeySemanticSplitScore])
	}
	if result[chunkmeta.KeySemanticParentSection] != "sec-1" {
		t.Fatalf("semantic_parent_section_id = %v", result[chunkmeta.KeySemanticParentSection])
	}
	// ChildID 与 ChunkID 任一非空时应写入 child 偏移
	if result["child_start_offset"] != 10 {
		t.Fatalf("child_start_offset = %v", result["child_start_offset"])
	}
	if result["child_end_offset"] != 20 {
		t.Fatalf("child_end_offset = %v", result["child_end_offset"])
	}
}

func TestDocumentMetadata_ToMap_ChildOffsetsRequireChunkOrChildID(t *testing.T) {
	// 仅设置 child 偏移但不设置 ChunkID/ChildID 时，偏移不应被写入
	m := &DocumentMetadata{
		ChildStartOffset: 10,
		ChildEndOffset:   20,
	}
	result := m.ToMap()
	if _, ok := result["child_start_offset"]; ok {
		t.Fatalf("child_start_offset should be omitted when neither ChunkID nor ChildID is set, got %v", result["child_start_offset"])
	}
}

func TestDocumentMetadata_ToMap_ExtraMergedIntoResult(t *testing.T) {
	// Extra 在 ToMap 末尾合并进结果，用于承载自定义扩展字段。
	// 注意：若 Extra 键与已有基础字段同名会覆盖原值（这是当前实现行为），此处仅验证扩展字段能进入结果。
	m := &DocumentMetadata{
		Extra: map[string]interface{}{
			"custom_field": "custom_value",
		},
	}
	result := m.ToMap()
	if result["custom_field"] != "custom_value" {
		t.Fatalf("custom_field = %v, want custom_value", result["custom_field"])
	}
}

// EnrichDocumentsWithMetadata 负责把文档级元数据下放到每个分块，
// 必须保证 chunk 已有的自定义元数据不被覆盖（否则会丢失上游标注），
// 同时正确写入 ChunkIndex / TotalChunks 用于检索结果排序。
func TestEnrichDocumentsWithMetadata_PreservesExistingMetadata(t *testing.T) {
	base := &DocumentMetadata{
		Language:  retrieval.LanguageGolang,
		FilePath:  "/tmp/go.md",
		FileName:  "go.md",
		Title:     "go",
		CreatedAt: "2026-01-01T00:00:00Z",
		KBID:      3,
	}
	chunks := []*schema.Document{
		{Content: "a", MetaData: map[string]interface{}{"custom": "keep"}},
		{Content: "b"}, // MetaData 为 nil，应被初始化并填充
		nil,            // nil chunk 必须被跳过且保留原位
	}
	result := EnrichDocumentsWithMetadata(chunks, base)

	if len(result) != 3 {
		t.Fatalf("result len = %d, want 3", len(result))
	}
	// 第一个 chunk：已有 custom 不应被 base 覆盖
	if result[0].MetaData["custom"] != "keep" {
		t.Fatalf("existing custom metadata overwritten: %+v", result[0].MetaData)
	}
	// base 字段应被合并进来
	if result[0].MetaData["title"] != "go" {
		t.Fatalf("base title not merged: %+v", result[0].MetaData)
	}
	if result[0].MetaData["kb_id"] != uint64(3) {
		t.Fatalf("kb_id not merged: %+v", result[0].MetaData)
	}
	// chunk index 必须基于原切片位置，而非压缩后的位置
	if result[0].MetaData["chunk_index"] != 0 {
		t.Fatalf("chunk_index[0] = %v, want 0", result[0].MetaData["chunk_index"])
	}
	if result[1].MetaData["chunk_index"] != 1 {
		t.Fatalf("chunk_index[1] = %v, want 1", result[1].MetaData["chunk_index"])
	}
	// total_chunks 应等于传入切片长度（含 nil）
	if result[1].MetaData["total_chunks"] != 3 {
		t.Fatalf("total_chunks = %v, want 3", result[1].MetaData["total_chunks"])
	}
	// nil chunk 保持 nil，避免下游空指针解引用变更
	if result[2] != nil {
		t.Fatalf("expected nil chunk preserved as nil, got %+v", result[2])
	}
}

func TestEnrichDocumentsWithMetadata_EmptyInput(t *testing.T) {
	base := &DocumentMetadata{Title: "go"}
	result := EnrichDocumentsWithMetadata(nil, base)
	if len(result) != 0 {
		t.Fatalf("result len = %d, want 0 for nil input", len(result))
	}
}
