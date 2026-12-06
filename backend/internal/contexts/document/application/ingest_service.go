package application

import (
	"context"
	"errors"
	"fmt"
	"log"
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
	snapshots  domain.VersionSnapshotPort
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
	snapshots ...domain.VersionSnapshotPort,
) *IngestDocumentService {
	var snapshotPort domain.VersionSnapshotPort
	if len(snapshots) > 0 {
		snapshotPort = snapshots[0]
	}
	return &IngestDocumentService{
		snapshots:  snapshotPort,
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
	result, err := s.ingest(ctx, cmd)
	if err != nil && cmd.SnapshotVersion != 0 && s.snapshots != nil && !errors.Is(err, domain.ErrIngestPersistence) && ctx.Err() == nil {
		if markErr := s.snapshots.MarkFailed(ctx, cmd, err.Error()); markErr != nil {
			return result, errors.Join(domain.ErrIngestPersistence, err, markErr)
		}
	}
	return result, err
}

func (s *IngestDocumentService) ingest(ctx context.Context, cmd domain.IngestCommand) (IngestResult, error) {
	// 1. 加载文档记录
	docRecord, err := s.docRepo.GetByID(cmd.DocumentID)
	if err != nil {
		return IngestResult{}, NewIngestError(domain.ErrorTypeUnknown, "failed to load source document", err)
	}

	if cmd.FileName != "" {
		docRecord.FileName = cmd.FileName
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

	domain.PrepareChunks(chunks, s.ctxOptions)
	for i := range chunks {
		hash := chunks[i].Metadata[domain.KeyEmbeddingHash].(string)
		if cmd.SnapshotVersion > 0 || chunks[i].ID == "" {
			chunks[i].ID = domain.BuildDeterministicChunkID(cmd.KBID, cmd.DocumentID, cmd.SnapshotVersion, i, hash)
		}
		if cmd.SnapshotVersion > 0 {
			chunks[i].Metadata[domain.KeySnapshotVersion] = cmd.SnapshotVersion
		}
	}
	result := IngestResult{TotalChunks: len(chunks), Stats: domain.SummarizeChunks(chunks), SnapshotVersion: cmd.SnapshotVersion}
	if cmd.SnapshotVersion == 0 {
		write := func(writeCtx context.Context) error {
			var storeErr error
			if strings.TrimSpace(collection) == "" {
				_, storeErr = s.indexer.Store(writeCtx, chunks)
			} else {
				_, storeErr = s.indexer.StoreForCollection(writeCtx, collection, chunks)
			}
			return storeErr
		}
		if s.snapshots != nil {
			err = s.snapshots.WriteLegacy(ctx, cmd, len(chunks), write)
		} else {
			err = write(ctx)
		}
		if err != nil {
			return IngestResult{}, NewIngestError(domain.ErrorTypeMilvus, "写入向量失败", err)
		}
		result.AddedChunks = len(chunks)
		return result, nil
	}
	if s.snapshots == nil {
		return IngestResult{}, fmt.Errorf("版本快照仓储未配置")
	}
	cmd.Collection = collection
	for {
		r, e := s.ingestVersion(ctx, cmd, collection, chunks, result)
		if !errors.Is(e, domain.ErrSnapshotBaseChanged) || ctx.Err() != nil {
			return r, e
		}
	}
}

func (s *IngestDocumentService) ingestVersion(ctx context.Context, cmd domain.IngestCommand, collection string, chunks []domain.DocumentChunk, result IngestResult) (IngestResult, error) {
	var addedIDs, removed []string
	var superseded bool
	err := s.snapshots.WithVersion(ctx, cmd, func(txCtx context.Context) error {
		base, prev, err := s.snapshots.LoadActive(txCtx, cmd.DocumentID)
		if err != nil {
			return err
		}
		if base == cmd.SnapshotVersion {
			return nil
		}
		if base > cmd.SnapshotVersion {
			return s.snapshots.MarkSuperseded(txCtx, cmd)
		}
		plan := domain.DiffChunkSnapshots(prev, chunks)
		for _, c := range plan.Added {
			addedIDs = append(addedIDs, c.ID)
		}
		if len(plan.Added) > 0 {
			if _, err = s.indexer.StoreForCollection(txCtx, collection, plan.Added); err != nil {
				return NewIngestError(domain.ErrorTypeMilvus, "写入新增向量失败", err)
			}
		}
		outline := domain.BuildDocumentOutline(plan.Ordered)
		active, err := s.snapshots.Commit(txCtx, cmd, base, plan, outline)
		if err != nil {
			return err
		}
		superseded = !active
		if active {
			removed = plan.RemovedMilvusIDs
			result.AddedChunks = len(plan.Added)
			result.ReusedChunks = len(plan.Reused)
		}
		return nil
	})
	if (err != nil || superseded) && len(addedIDs) > 0 {
		cleanErr := s.cleanupStaging(ctx, cmd, collection, addedIDs)
		if cleanErr != nil {
			return IngestResult{}, errors.Join(domain.ErrIngestPersistence, fmt.Errorf("入库错误 %v，清理暂存向量失败: %w", err, cleanErr))
		}
	}
	if err != nil {
		var ingestErr *IngestError
		if !errors.As(err, &ingestErr) && !errors.Is(err, domain.ErrSnapshotBaseChanged) {
			return IngestResult{}, errors.Join(domain.ErrIngestPersistence, err)
		}
		return IngestResult{}, err
	}
	if len(removed) > 0 {
		if err := s.indexer.DeleteByIDs(ctx, collection, removed); err != nil {
			log.Printf("[KB Ingest] 清理旧向量失败 document_id=%d version=%d collection=%s ids=%v err=%v", cmd.DocumentID, cmd.SnapshotVersion, collection, removed, err)
		} else {
			result.DeletedChunks = len(removed)
		}
	}
	return result, nil
}

// 提交响应可能丢失，重新取得版本锁并核对账本后才能删除向量。
func (s *IngestDocumentService) cleanupStaging(ctx context.Context, cmd domain.IngestCommand, collection string, ids []string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	return s.snapshots.WithVersion(ctx, cmd, func(locked context.Context) error {
		current, refs, err := s.snapshots.LoadActive(locked, cmd.DocumentID)
		if err != nil {
			return err
		}
		if current == cmd.SnapshotVersion {
			return nil
		}
		live := make(map[string]bool, len(refs))
		for _, r := range refs {
			live[r.MilvusID] = true
		}
		var unused []string
		for _, id := range ids {
			if !live[id] {
				unused = append(unused, id)
			}
		}
		if len(unused) == 0 {
			return nil
		}
		return s.indexer.DeleteByIDs(locked, collection, unused)
	})
}
