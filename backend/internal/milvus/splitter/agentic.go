package splitter

import (
	"strings"

	"interview-agents/internal/milvus/chunkmeta"

	"github.com/cloudwego/eino/schema"
)

// shouldGenerateAgenticShadow 判断是否应该为当前文档生成 Agentic 切分影子数据。
// 条件：Agentic 配置已启用、模式为 shadow、文档大小在限制内、知识库 ID 在允许列表中。
func (s *DocumentSplitterService) shouldGenerateAgenticShadow(doc *schema.Document) bool {
	if s == nil || !s.agenticConfig.Enabled {
		return false
	}
	if strings.TrimSpace(s.agenticConfig.Mode) != chunkmeta.AgenticChunkingModeShadow {
		return false
	}
	if doc == nil {
		return false
	}
	if len([]rune(strings.TrimSpace(doc.Content))) > s.agenticConfig.MaxDocumentChars {
		return false
	}
	if len(s.agenticConfig.AllowedKBIDs) == 0 {
		return true
	}
	if doc.MetaData == nil {
		return false
	}
	if kbID, ok := doc.MetaData["kb_id"].(uint64); ok {
		_, allowed := s.agenticConfig.AllowedKBIDs[kbID]
		return allowed
	}
	return false
}
