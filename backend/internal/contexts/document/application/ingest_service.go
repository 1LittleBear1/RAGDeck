package application

import (
	"context"
	"fmt"
	"strings"
	"time"

	"interview-agents/internal/contexts/document/domain"
)

// IngestDocumentService 文档入库应用服务，编排解析、切分、索引写入。
// 由 queue consumer 调用，不处理 job 生命周期（claim/retry/ack 由 consumer 管理）。
type IngestDocumentService struct {
	normalizer domain.DocumentNormalizer
	chunker    domain.ChunkingPolicy
	indexer    domain.IndexerPort
	collection domain.CollectionResolverPort
	docRepo    DocumentRecordPort
	kbRepo     KnowledgeBasePort
	ctxOptions domain.ContextOptions
}

// NewIngestDocumentService 创建入库服务
func NewIngestDocumentService(
	normalizer domain.DocumentNormalizer,
	chunker domain.ChunkingPolicy,
	indexer domain.IndexerPort,
	collection domain.CollectionResolverPort,
	docRepo DocumentRecordPort,
	kbRepo KnowledgeBasePort,
	ctxOptions domain.ContextOptions,
) *IngestDocumentService {
	return &IngestDocumentService{
		normalizer: normalizer,
		chunker:    chunker,
		indexer:    indexer,
		collection: collection,
		docRepo:    docRepo,
		kbRepo:     kbRepo,
		ctxOptions: ctxOptions,
	}
}

// Ingest 执行文档入库的核心编排：解析 → 切分 → 索引写入。
// 不包含 job 状态管理和 document 状态更新，这些由 consumer 负责。
func (s *IngestDocumentService) Ingest(ctx context.Context, cmd domain.IngestCommand) (IngestResult, error) {
	// 1. 加载文档记录
	docRecord, err := s.docRepo.GetByID(cmd.DocumentID)
	if err != nil {
		return IngestResult{}, NewIngestError(domain.ErrorTypeUnknown, "failed to load source document", err)
	}

	// 2. 解析规范化文档
	normalizedDoc, normalizedPath, err := s.normalizer.Normalize(ctx, cmd.FilePath, cmd.FileType, docRecord.FileName)
	if err != nil {
		return IngestResult{}, NewIngestError(domain.ErrorTypeParse, "failed to normalize source document", err)
	}

	// 3. 加载知识库（获取 tenant ID）
	kb, err := s.kbRepo.GetByID(cmd.KBID)
	if err != nil {
		return IngestResult{}, NewIngestError(domain.ErrorTypeUnknown, "failed to load knowledge base", err)
	}

	// 4. 解析 collection
	collection, err := s.collection.Resolve(cmd.KBID, cmd.Collection)
	if err != nil {
		return IngestResult{}, NewIngestError(domain.ErrorTypeMilvus, "failed to resolve knowledge base collection", err)
	}

	// 5. 构建基础元数据
	tenantID := kb.TenantID
	if tenantID == 0 {
		tenantID = docRecord.TenantID
	}
	sourceFileType := domain.NormalizeSourceFileType(cmd.FileType, docRecord.FileName)
	baseMeta := &domain.ChunkMetadata{
		TenantID:        tenantID,
		OperatorAdminID: uint64(cmd.OperatorAdminID),
		KBID:            cmd.KBID,
		DocumentID:      cmd.DocumentID,
		FileName:        docRecord.FileName,
		SourceFileType:  sourceFileType,
		SplitStrategy:   domain.DefaultSplitStrategyForSourceType(sourceFileType),
		SplitVersion:    domain.VersionForStrategy(domain.DefaultSplitStrategyForSourceType(sourceFileType)),
		Collection:      collection,
		NormalizedPath:  normalizedPath,
	}

	// 6. 切分文档
	chunks, err := s.chunker.Split(ctx, normalizedDoc, baseMeta.ToMap(), normalizedPath)
	if err != nil {
		return IngestResult{}, NewIngestError(domain.ErrorTypeParse, "failed to split knowledge document", err)
	}
	if len(chunks) == 0 {
		return IngestResult{}, NewIngestError(domain.ErrorTypeParse, "empty chunks after split", nil)
	}

	// 7. 在生成 ID、embedding 和写入索引前拒绝不可索引的 Markdown 噪声。
	indexableChunks, qualityReport := domain.FilterIndexableChunks(chunks)
	if len(indexableChunks) == 0 {
		return IngestResult{}, NewIngestError(
			domain.ErrorTypeParse,
			fmt.Sprintf("no indexable chunks after quality validation: rejected=%d reasons=%v", qualityReport.Rejected, qualityReport.Reasons),
			nil,
		)
	}
	chunks = indexableChunks

	// 8. 补充缺失的 chunk ID
	ensureChunkIDs(chunks, cmd.KBID, cmd.DocumentID)

	// 9. 为切片构建 embedding 内容
	domain.PrepareChunks(chunks, s.ctxOptions)

	// 10. 统计切片信息
	stats := domain.SummarizeChunks(chunks)

	// 11. 写入索引
	totalChunks := len(chunks)
	if strings.TrimSpace(collection) != "" {
		if _, err := s.indexer.StoreForCollection(ctx, collection, chunks); err != nil {
			return IngestResult{}, NewIngestError(domain.ErrorTypeMilvus, "failed to store chunks to milvus", err)
		}
	} else {
		if _, err := s.indexer.Store(ctx, chunks); err != nil {
			return IngestResult{}, NewIngestError(domain.ErrorTypeMilvus, "failed to store chunks to milvus", err)
		}
	}

	return IngestResult{
		TotalChunks:   totalChunks,
		Stats:         stats,
		QualityReport: qualityReport,
	}, nil
}

// ensureChunkIDs 为缺失 ID 的切片补充唯一标识
func ensureChunkIDs(chunks []domain.DocumentChunk, kbID, documentID uint64) {
	now := time.Now().UnixNano()
	for i := range chunks {
		chunk := &chunks[i]
		if strings.TrimSpace(chunk.ID) == "" {
			chunk.ID = fmt.Sprintf("kb_%d_doc_%d_chunk_%d_%d", kbID, documentID, i, now)
		}
	}
}
