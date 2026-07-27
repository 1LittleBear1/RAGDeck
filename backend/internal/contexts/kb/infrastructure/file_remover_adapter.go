package infrastructure

import (
	"errors"
	"os"
)

// OSFileRemover 操作系统文件删除适配器，实现 domain.SourceFileRemover 接口。
// 封装现有 handler 中的 os.Remove + os.ErrNotExist 检查逻辑。
type OSFileRemover struct{}

// NewOSFileRemover 创建操作系统文件删除适配器。
func NewOSFileRemover() *OSFileRemover {
	return &OSFileRemover{}
}

// Remove 删除文件，文件不存在时不报错。
// 与 handler.DeleteKnowledgeBase 和 DeleteDocument 中的 os.Remove + errors.Is(err, os.ErrNotExist) 检查保持一致。
func (a *OSFileRemover) Remove(path string) error {
	err := os.Remove(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
