package application

import (
	"crypto/sha256"
	"fmt"
	"strings"

	"interview-agents/internal/contexts/kb/domain"
)

// NewNoteUpload 保留原始正文空白，并对实际入库的 Markdown 计算去重哈希。
func NewNoteUpload(scope domain.ActorScope, kbID uint64, note domain.PublicIngestInput) UploadDocumentCommand {
	title := strings.Join(strings.Fields(note.Title), " ")
	content := note.Content
	if !strings.HasPrefix(content, "# ") {
		content = "# " + title + "\n\n" + content
	}
	name := domain.BuildURLDocumentFileName(strings.ReplaceAll(title, "..", "-"), "")
	data := []byte(content)
	return UploadDocumentCommand{
		Scope: scope, KBID: kbID,
		FileName: name, FileType: "md", ContentType: "text/markdown; charset=utf-8",
		Content: data, Hash: fmt.Sprintf("%x", sha256.Sum256(data)),
	}
}
