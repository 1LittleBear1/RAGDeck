package infrastructure

import (
	"bytes"
	"context"
	"os"
	"path/filepath"

	"interview-agents/internal/contexts/kb/domain"
	"interview-agents/internal/storage"
)

// StorageAdapter 文件存储适配器，实现 domain.StoragePort 接口。
// 封装现有 handler.getKnowledgeOSS 的本地文件存储逻辑。
type StorageAdapter struct {
	basePath string
}

// NewStorageAdapter 创建文件存储适配器。
// basePath 通常是 uploads/knowledge 目录。
func NewStorageAdapter(basePath string) *StorageAdapter {
	return &StorageAdapter{basePath: basePath}
}

// NewStorageAdapterFromWorkingDir 从工作目录创建文件存储适配器。
// 与 handler.getKnowledgeOSS 保持一致：使用 filepath.Join(wd, "uploads", "knowledge")。
func NewStorageAdapterFromWorkingDir() (*StorageAdapter, error) {
	wd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	return NewStorageAdapter(filepath.Join(wd, "uploads", "knowledge")), nil
}

// PutObject 上传文件到本地存储。
// 与 handler.UploadDocument 中的 ossClient.PutObject 调用保持一致。
func (a *StorageAdapter) PutObject(ctx context.Context, objectKey string, content []byte, contentType string) (domain.StoredFile, error) {
	ossClient, err := storage.NewLocalOSS(a.basePath)
	if err != nil {
		return domain.StoredFile{}, err
	}
	storagePath, err := ossClient.PutObject(ctx, objectKey, bytes.NewReader(content), int64(len(content)), contentType)
	if err != nil {
		return domain.StoredFile{}, err
	}
	return domain.StoredFile{
		StoragePath: storagePath,
		ContentType: contentType,
	}, nil
}
