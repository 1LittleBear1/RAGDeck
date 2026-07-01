package splitter

import (
	"strings"
	"testing"

	"interview-agents/internal/milvus/chunkmeta"

	"github.com/cloudwego/eino/schema"
)

// TestShouldGenerateAgenticShadowDisabled 验证功能未启用时不生成 shadow。
func TestShouldGenerateAgenticShadowDisabled(t *testing.T) {
	service := &DocumentSplitterService{}
	if service.shouldGenerateAgenticShadow(&schema.Document{Content: "x"}) {
		t.Fatalf("expected false when agentic shadow is disabled")
	}
}

// TestShouldGenerateAgenticShadowWrongMode 验证模式不是 shadow 时不生成。
func TestShouldGenerateAgenticShadowWrongMode(t *testing.T) {
	service := &DocumentSplitterService{
		agenticConfig: AgenticShadowConfig{
			Enabled: true,
			Mode:    "experimental",
		},
	}
	if service.shouldGenerateAgenticShadow(&schema.Document{Content: "x"}) {
		t.Fatalf("expected false when mode is not shadow")
	}
}

// TestShouldGenerateAgenticShadowNilDoc 验证 nil 文档安全返回 false。
func TestShouldGenerateAgenticShadowNilDoc(t *testing.T) {
	service := &DocumentSplitterService{
		agenticConfig: AgenticShadowConfig{
			Enabled: true,
			Mode:    chunkmeta.AgenticChunkingModeShadow,
		},
	}
	if service.shouldGenerateAgenticShadow(nil) {
		t.Fatalf("expected false for nil document")
	}
}

// TestShouldGenerateAgenticShadowExceedsMaxChars 验证文档超长时不生成 shadow。
// 这防止了对超大文档的意外 shadow 处理，控制计算成本。
func TestShouldGenerateAgenticShadowExceedsMaxChars(t *testing.T) {
	service := &DocumentSplitterService{
		agenticConfig: AgenticShadowConfig{
			Enabled:          true,
			Mode:             chunkmeta.AgenticChunkingModeShadow,
			MaxDocumentChars: 100,
		},
	}
	longContent := strings.Repeat("a", 101)
	doc := &schema.Document{Content: longContent}
	if service.shouldGenerateAgenticShadow(doc) {
		t.Fatalf("expected false when document exceeds max chars")
	}
}

// TestShouldGenerateAgenticShadowAtMaxCharsBoundary 验证恰好等于上限时仍允许生成。
func TestShouldGenerateAgenticShadowAtMaxCharsBoundary(t *testing.T) {
	service := &DocumentSplitterService{
		agenticConfig: AgenticShadowConfig{
			Enabled:          true,
			Mode:             chunkmeta.AgenticChunkingModeShadow,
			MaxDocumentChars: 100,
		},
	}
	content := strings.Repeat("a", 100)
	doc := &schema.Document{Content: content}
	// 没有配置 AllowedKBIDs，应允许生成
	if !service.shouldGenerateAgenticShadow(doc) {
		t.Fatalf("expected true when document length equals max chars and no kb allowlist")
	}
}

// TestShouldGenerateAgenticShadowEmptyAllowlistAllowsAll 验证空白名单时允许所有知识库。
func TestShouldGenerateAgenticShadowEmptyAllowlistAllowsAll(t *testing.T) {
	service := &DocumentSplitterService{
		agenticConfig: AgenticShadowConfig{
			Enabled:          true,
			Mode:             chunkmeta.AgenticChunkingModeShadow,
			MaxDocumentChars: 1000,
			AllowedKBIDs:     map[uint64]struct{}{},
		},
	}
	doc := &schema.Document{
		Content: "short content",
		MetaData: map[string]interface{}{
			"kb_id": uint64(999),
		},
	}
	if !service.shouldGenerateAgenticShadow(doc) {
		t.Fatalf("expected true when allowlist is empty (allows all)")
	}
}

// TestShouldGenerateAgenticShadowAllowlistMatch 验证文档 kb_id 在白名单中时允许生成。
func TestShouldGenerateAgenticShadowAllowlistMatch(t *testing.T) {
	service := &DocumentSplitterService{
		agenticConfig: AgenticShadowConfig{
			Enabled:          true,
			Mode:             chunkmeta.AgenticChunkingModeShadow,
			MaxDocumentChars: 1000,
			AllowedKBIDs: map[uint64]struct{}{
				42: {},
			},
		},
	}
	doc := &schema.Document{
		Content: "short content",
		MetaData: map[string]interface{}{
			"kb_id": uint64(42),
		},
	}
	if !service.shouldGenerateAgenticShadow(doc) {
		t.Fatalf("expected true when kb_id is in allowlist")
	}
}

// TestShouldGenerateAgenticShadowAllowlistMismatch 验证文档 kb_id 不在白名单时拒绝生成。
func TestShouldGenerateAgenticShadowAllowlistMismatch(t *testing.T) {
	service := &DocumentSplitterService{
		agenticConfig: AgenticShadowConfig{
			Enabled:          true,
			Mode:             chunkmeta.AgenticChunkingModeShadow,
			MaxDocumentChars: 1000,
			AllowedKBIDs: map[uint64]struct{}{
				42: {},
			},
		},
	}
	doc := &schema.Document{
		Content: "short content",
		MetaData: map[string]interface{}{
			"kb_id": uint64(99),
		},
	}
	if service.shouldGenerateAgenticShadow(doc) {
		t.Fatalf("expected false when kb_id is not in allowlist")
	}
}

// TestShouldGenerateAgenticShadowNilMetadataWithAllowlist 验证有白名单但文档无元数据时拒绝生成。
func TestShouldGenerateAgenticShadowNilMetadataWithAllowlist(t *testing.T) {
	service := &DocumentSplitterService{
		agenticConfig: AgenticShadowConfig{
			Enabled:          true,
			Mode:             chunkmeta.AgenticChunkingModeShadow,
			MaxDocumentChars: 1000,
			AllowedKBIDs: map[uint64]struct{}{
				42: {},
			},
		},
	}
	doc := &schema.Document{Content: "short content"}
	if service.shouldGenerateAgenticShadow(doc) {
		t.Fatalf("expected false when metadata is nil and allowlist is configured")
	}
}

// TestShouldGenerateAgenticShadowWrongTypeID 验证 kb_id 类型不是 uint64 时拒绝生成。
func TestShouldGenerateAgenticShadowWrongTypeID(t *testing.T) {
	service := &DocumentSplitterService{
		agenticConfig: AgenticShadowConfig{
			Enabled:          true,
			Mode:             chunkmeta.AgenticChunkingModeShadow,
			MaxDocumentChars: 1000,
			AllowedKBIDs: map[uint64]struct{}{
				42: {},
			},
		},
	}
	doc := &schema.Document{
		Content: "short content",
		MetaData: map[string]interface{}{
			"kb_id": 42, // int 而非 uint64
		},
	}
	if service.shouldGenerateAgenticShadow(doc) {
		t.Fatalf("expected false when kb_id type is not uint64")
	}
}

// TestShouldGenerateAgenticShadowWhitespaceContent 验证纯空白内容文档的处理。
// 空白内容 rune 数为 0，不超过 MaxDocumentChars，应通过长度检查。
func TestShouldGenerateAgenticShadowWhitespaceContent(t *testing.T) {
	service := &DocumentSplitterService{
		agenticConfig: AgenticShadowConfig{
			Enabled:          true,
			Mode:             chunkmeta.AgenticChunkingModeShadow,
			MaxDocumentChars: 1000,
		},
	}
	doc := &schema.Document{Content: "   \n\t  "}
	if !service.shouldGenerateAgenticShadow(doc) {
		t.Fatalf("expected true for whitespace content within char limit with empty allowlist")
	}
}

// TestConfigureAgenticShadowDefaultsMaxDocumentChars 验证 ConfigureAgenticShadow 在 maxDocumentChars<=0 时使用默认值。
func TestConfigureAgenticShadowDefaultsMaxDocumentChars(t *testing.T) {
	service := &DocumentSplitterService{}
	service.ConfigureAgenticShadow(true, chunkmeta.AgenticChunkingModeShadow, 0, nil)

	if service.agenticConfig.MaxDocumentChars != 30000 {
		t.Fatalf("expected default max document chars 30000, got %d", service.agenticConfig.MaxDocumentChars)
	}
	if !service.agenticConfig.Enabled {
		t.Fatalf("expected enabled to be true")
	}
	if service.agenticConfig.Mode != chunkmeta.AgenticChunkingModeShadow {
		t.Fatalf("expected mode to be shadow, got %q", service.agenticConfig.Mode)
	}
}

// TestConfigureAgenticShadowFiltersZeroKBIDs 验证 ConfigureAgenticShadow 过滤掉 kb_id=0 的无效条目。
func TestConfigureAgenticShadowFiltersZeroKBIDs(t *testing.T) {
	service := &DocumentSplitterService{}
	service.ConfigureAgenticShadow(true, chunkmeta.AgenticChunkingModeShadow, 1000, []uint64{0, 42, 0, 99})

	if len(service.agenticConfig.AllowedKBIDs) != 2 {
		t.Fatalf("expected 2 valid kb ids after filtering zeros, got %d", len(service.agenticConfig.AllowedKBIDs))
	}
	if _, exists := service.agenticConfig.AllowedKBIDs[42]; !exists {
		t.Fatalf("expected kb_id 42 to be in allowlist")
	}
	if _, exists := service.agenticConfig.AllowedKBIDs[99]; !exists {
		t.Fatalf("expected kb_id 99 to be in allowlist")
	}
}

// TestConfigureAgenticShadowNilReceiver 验证 ConfigureAgenticShadow 在 nil 接收者上安全返回。
func TestConfigureAgenticShadowNilReceiver(t *testing.T) {
	var service *DocumentSplitterService
	// 不应 panic
	service.ConfigureAgenticShadow(true, chunkmeta.AgenticChunkingModeShadow, 1000, nil)
}
