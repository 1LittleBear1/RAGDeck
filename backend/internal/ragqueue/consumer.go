package ragqueue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"interview-agents/internal/contexts/document/infrastructure/summary"
	"log"
	"math"
	"math/rand"
	"os"
	"sort"
	"strings"
	"time"

	"interview-agents/internal/config"
	"interview-agents/internal/contexts/document/application"
	"interview-agents/internal/contexts/document/domain"
	"interview-agents/internal/contexts/document/infrastructure"
	"interview-agents/internal/documentparser"
	"interview-agents/internal/documentparser/canonical"
	"interview-agents/internal/milvus"
	"interview-agents/internal/milvus/chunking"
	"interview-agents/internal/milvus/chunkmeta"
	"interview-agents/internal/model"
	"interview-agents/internal/observability/metrics"

	"github.com/cloudwego/eino/schema"
)

type knowledgeIngestErrorType string

type knowledgeIngestStats struct {
	AvgChunkChars               float64
	P95ChunkChars               int
	AvgEmbeddingChars           float64
	SemanticResplitCount        int
	MarkdownStructureChunkCount int
}

const (
	knowledgeIngestErrorTypePayload   knowledgeIngestErrorType = "invalid_payload"
	knowledgeIngestErrorTypeParse     knowledgeIngestErrorType = "parse_error"
	knowledgeIngestErrorTypeEmbedding knowledgeIngestErrorType = "embedding_error"
	knowledgeIngestErrorTypeMilvus    knowledgeIngestErrorType = "milvus_write_error"
	knowledgeIngestErrorTypeUnknown   knowledgeIngestErrorType = "unknown_error"
)

const (
	knowledgeRetryScannerBatchSize = 50
	maxKnowledgeRetryBackoff       = 5 * time.Minute
)

func init() {
	rand.Seed(time.Now().UnixNano())
}

// HandleKnowledgeIngest 仅在向量写入成功或重投已完成任务时发送缓存失效通知。
func HandleKnowledgeIngest(ctx context.Context, message *Message, invalidate func(context.Context, uint64, uint64) error) error {
	return handleKnowledgeIngest(ctx, message, invalidate, ingestKnowledgeDocumentViaService)
}

func handleKnowledgeIngest(ctx context.Context, message *Message, invalidate func(context.Context, uint64, uint64) error, ingest func(context.Context, KnowledgeIngestPayload) (int, knowledgeIngestStats, error)) error {
	if IsKnowledgeIngestPaused() {
		return fmt.Errorf("入库已暂停")
	}

	start := time.Now()

	payload, err := parseKnowledgeIngestPayload(message.Payload)
	if err != nil {
		log.Printf("[KB Ingest] payload parse failed: err=%v", err)
		metrics.ObserveIngest(time.Since(start), string(model.KBIngestJobStatusFailed), string(knowledgeIngestErrorTypePayload))
		return err
	}

	job, err := model.KBIngestJobDao.GetByID(payload.JobID)
	if err != nil {
		return fmt.Errorf("读取入库任务: %w", err)
	}
	if job.KbID != payload.KBID || job.DocumentID != payload.DocumentID {
		return fmt.Errorf("入库消息与任务记录不一致")
	}
	notify := func() error {
		if invalidate == nil {
			return nil
		}
		tenant := job.TenantID
		if tenant == 0 {
			kb, err := model.KBKnowledgeBaseDao.GetByID(job.KbID)
			if err != nil {
				return fmt.Errorf("读取知识库归属: %w", err)
			}
			tenant = kb.TenantID
		}
		return invalidate(ctx, tenant, job.KbID)
	}
	switch job.Status {
	case model.KBIngestJobStatusCompleted:
		return notify()
	case model.KBIngestJobStatusFailed, model.KBIngestJobStatusDead, model.KBIngestJobStatusCanceled:
		return nil
	}
	if payload.SnapshotVersion != 0 && payload.SnapshotVersion != job.SnapshotVersion {
		return fmt.Errorf("消息版本与任务不符")
	}
	payload.SnapshotVersion = job.SnapshotVersion
	if job.Status == model.KBIngestJobStatusRetrying && job.NextRetryAt != nil && job.NextRetryAt.After(time.Now()) {
		return nil
	}
	leaseDuration := (streamPendingIdle() * 3 / 4).Truncate(time.Millisecond)
	until, err := model.KBIngestJobDao.ClaimForProcessingWithLease(job.ID, leaseDuration)
	if err != nil {
		return err
	}
	if until == nil {
		return fmt.Errorf("未取得任务租约: %d", job.ID)
	}
	started := until.Add(-leaseDuration)
	payload.ClaimStartedAt = started
	workCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	go renewKnowledgeLease(workCtx, cancel, job.ID, started, leaseDuration)
	if job.SnapshotVersion > 0 {
		v, e := model.JobSourceVersion(job)
		if e != nil {
			return e
		}
		if job.Status == model.KBIngestJobStatusProcessing {
			if err := infrastructure.RecoverInterruptedVersion(workCtx, domain.IngestCommand{
				DocumentID:      job.DocumentID,
				KBID:            job.KbID,
				JobID:           job.ID,
				SnapshotVersion: job.SnapshotVersion,
				Collection:      payload.Collection,
			}); err != nil {
				return err
			}
		}
		if v.Status == "active" || v.Status == "superseded" {
			if e := model.KBIngestJobDao.FinishLease(job, started, model.KBIngestJobStatusCompleted, "", "", nil, v.ChunkCount); e != nil {
				return e
			}
			if v.Status == "active" {
				startOutlineSummary(job)
			}
			return notify()
		}
		payload.FilePath, payload.FileType = v.StoragePath, v.FileType
		payload.FileName = v.FileName
	}
	if err := model.KBDocumentDao.UpdateStagingStatus(model.GetDB(), job.DocumentID, job.SnapshotVersion, model.KBDocumentStatusProcessing, ""); err != nil {
		return err
	}
	totalChunks, ingestStats, ingestErr := ingest(workCtx, payload)
	if workCtx.Err() != nil {
		return workCtx.Err()
	}
	if errors.Is(ingestErr, domain.ErrIngestPersistence) {
		return ingestErr
	}
	if ingestErr != nil {
		return handleKnowledgeIngestFailure(job, payload, started, ingestErr, start)
	}
	if err := model.KBIngestJobDao.FinishLease(job, started, model.KBIngestJobStatusCompleted, "", "", nil, totalChunks); err != nil {
		return err
	}

	startOutlineSummary(job)
	logKnowledgeIngest(payload, string(model.KBIngestJobStatusCompleted), "", totalChunks, ingestStats, time.Since(start))
	metrics.ObserveIngest(time.Since(start), string(model.KBIngestJobStatusCompleted), "none")
	return notify()
}

func startOutlineSummary(job *model.KBIngestJob) {
	if job.SnapshotVersion > 0 && job.TenantID > 0 {
		summary.Service().Start(domain.SummaryVersion{TenantID: job.TenantID, KBID: job.KbID, DocumentID: job.DocumentID, Version: job.SnapshotVersion}, domain.SummaryBuildOptions{})
	}
}

func StartRetryCompensator(ctx context.Context) {
	startKnowledgeRetryCompensator(ctx)
}

func parseKnowledgeIngestPayload(raw map[string]interface{}) (KnowledgeIngestPayload, error) {
	payloadBytes, err := json.Marshal(raw)
	if err != nil {
		return KnowledgeIngestPayload{}, fmt.Errorf("failed to marshal payload: %w", err)
	}

	var payload KnowledgeIngestPayload
	if err := json.Unmarshal(payloadBytes, &payload); err != nil {
		return KnowledgeIngestPayload{}, fmt.Errorf("invalid knowledge_ingest payload: %w", err)
	}
	if payload.OperatorAdminID == 0 {
		payload.OperatorAdminID = payload.UserID
	}

	if payload.OperatorAdminID == 0 || payload.KBID == 0 || payload.DocumentID == 0 || payload.JobID == 0 || strings.TrimSpace(payload.FilePath) == "" {
		return KnowledgeIngestPayload{}, fmt.Errorf(
			"invalid knowledge_ingest payload values: operator_admin_id=%d kb_id=%d document_id=%d job_id=%d file_path=%q",
			payload.OperatorAdminID, payload.KBID, payload.DocumentID, payload.JobID, payload.FilePath,
		)
	}
	payload.UserID = payload.OperatorAdminID
	return payload, nil
}

func ingestKnowledgeDocument(ctx context.Context, payload KnowledgeIngestPayload) (int, knowledgeIngestStats, error) {
	manager, err := milvus.GetMilvusManager()
	if err != nil {
		return 0, knowledgeIngestStats{}, buildKnowledgeIngestError(knowledgeIngestErrorTypeMilvus, "failed to get milvus manager", err)
	}
	if manager.GetChunkingStrategy() == nil || manager.GetIndexerService() == nil {
		return 0, knowledgeIngestStats{}, buildKnowledgeIngestError(knowledgeIngestErrorTypeMilvus, "milvus services are not initialized", nil)
	}

	docRecord, err := model.KBDocumentDao.GetByID(payload.DocumentID)
	if err != nil {
		return 0, knowledgeIngestStats{}, buildKnowledgeIngestError(knowledgeIngestErrorTypeUnknown, "failed to load source document", err)
	}
	normalizedDoc, normalizedPath, err := extractNormalizedKnowledgeDocument(ctx, payload.FilePath, payload.FileType, docRecord.FileName)
	if err != nil {
		return 0, knowledgeIngestStats{}, buildKnowledgeIngestError(knowledgeIngestErrorTypeParse, "failed to normalize source document", err)
	}

	kbRecord, err := model.KBKnowledgeBaseDao.GetByID(payload.KBID)
	if err != nil {
		return 0, knowledgeIngestStats{}, buildKnowledgeIngestError(knowledgeIngestErrorTypeUnknown, "failed to load knowledge base", err)
	}
	tenantID := kbRecord.TenantID
	if tenantID == 0 {
		tenantID = docRecord.TenantID
	}

	collection, err := resolveKnowledgeBaseCollectionForIngest(payload.KBID, payload.Collection)
	if err != nil {
		return 0, knowledgeIngestStats{}, buildKnowledgeIngestError(knowledgeIngestErrorTypeMilvus, "failed to resolve knowledge base collection", err)
	}

	baseMeta := milvus.NewKBDocumentMetadata(tenantID, payload.OperatorAdminID, payload.KBID, payload.DocumentID, docRecord.FileName)
	sourceFileType := chunkmeta.NormalizeSourceFileType(payload.FileType, docRecord.FileName)
	baseMeta.SourceFileType = sourceFileType
	baseMeta.SplitStrategy = chunkmeta.DefaultSplitStrategyForSourceType(sourceFileType)
	baseMeta.SplitVersion = chunkmeta.VersionForStrategy(baseMeta.SplitStrategy)
	baseMeta.Extra["collection"] = collection
	baseMeta.Extra["normalized_path"] = normalizedPath
	chunks, err := manager.GetChunkingStrategy().Split(ctx, chunking.Request{
		Document:       normalizedDoc,
		BaseMeta:       baseMeta.ToMap(),
		NormalizedPath: normalizedPath,
	})
	if err != nil {
		errorCode := classifyKnowledgeIngestError(err)
		return 0, knowledgeIngestStats{}, buildKnowledgeIngestError(errorCode, "failed to split knowledge document", err)
	}
	if len(chunks) == 0 {
		return 0, knowledgeIngestStats{}, buildKnowledgeIngestError(knowledgeIngestErrorTypeParse, "empty chunks after split", nil)
	}

	totalChunks := len(chunks)
	for i, chunk := range chunks {
		if chunk == nil {
			continue
		}
		if chunk.ID == "" {
			chunk.ID = fmt.Sprintf("kb_%d_doc_%d_chunk_%d_%d", payload.KBID, payload.DocumentID, i, time.Now().UnixNano())
		}
	}
	chunkmeta.PrepareChunksForIndexing(chunks, chunkmeta.ContextOptions{
		Enabled:               config.Global.DocumentSplitter.ContextualEmbeddingEnabled,
		Strategy:              config.Global.DocumentSplitter.ContextualEmbeddingStrategy,
		MaxPrefixChars:        config.Global.DocumentSplitter.ContextualEmbeddingMaxPrefixChars,
		MaxContentChars:       config.Global.DocumentSplitter.ContextualEmbeddingMaxContentChars,
		SaveContentForDebug:   config.Global.DocumentSplitter.SaveEmbeddingContentForDebug,
		StoredContentMaxChars: config.Global.DocumentSplitter.EmbeddingContentMaxLength,
	})
	ingestStats := summarizeKnowledgeChunks(chunks)
	indexerService := manager.GetIndexerService()
	if strings.TrimSpace(collection) != "" {
		indexerService, err = manager.NewIndexerServiceForCollection(ctx, collection)
		if err != nil {
			return 0, knowledgeIngestStats{}, buildKnowledgeIngestError(knowledgeIngestErrorTypeMilvus, "failed to create collection-specific indexer", err)
		}
	}

	if _, err := indexerService.Store(ctx, chunks); err != nil {
		errorCode := classifyKnowledgeIngestError(err)
		return 0, knowledgeIngestStats{}, buildKnowledgeIngestError(errorCode, "failed to store chunks to milvus", err)
	}

	return totalChunks, ingestStats, nil
}

// ingestKnowledgeDocumentViaService 通过 DDD application 层 IngestDocumentService 执行入库编排。
// 行为与旧路径 ingestKnowledgeDocument 一致，但委托给 application.IngestDocumentService。
// 旧函数 ingestKnowledgeDocument 保留为兼容层，不删除。
func ingestKnowledgeDocumentViaService(ctx context.Context, payload KnowledgeIngestPayload) (int, knowledgeIngestStats, error) {
	ctxOptions := domain.ContextOptions{
		Enabled:               config.Global.DocumentSplitter.ContextualEmbeddingEnabled,
		Strategy:              config.Global.DocumentSplitter.ContextualEmbeddingStrategy,
		MaxPrefixChars:        config.Global.DocumentSplitter.ContextualEmbeddingMaxPrefixChars,
		MaxContentChars:       config.Global.DocumentSplitter.ContextualEmbeddingMaxContentChars,
		SaveContentForDebug:   config.Global.DocumentSplitter.SaveEmbeddingContentForDebug,
		StoredContentMaxChars: config.Global.DocumentSplitter.EmbeddingContentMaxLength,
	}

	service, err := infrastructure.NewIngestServiceFromGlobals(ctxOptions)
	if err != nil {
		return 0, knowledgeIngestStats{}, buildKnowledgeIngestError(knowledgeIngestErrorTypeMilvus, "failed to initialize ingest service", err)
	}

	result, err := service.Ingest(ctx, domain.IngestCommand{
		SnapshotVersion: payload.SnapshotVersion, FileName: payload.FileName, ClaimStartedAt: payload.ClaimStartedAt,
		UserID:          payload.UserID,
		OperatorAdminID: payload.OperatorAdminID,
		KBID:            payload.KBID,
		DocumentID:      payload.DocumentID,
		JobID:           payload.JobID,
		FilePath:        payload.FilePath,
		FileType:        payload.FileType,
		Collection:      payload.Collection,
	})
	if err != nil {
		errorCode := application.ClassifyError(err)
		return 0, knowledgeIngestStats{}, buildKnowledgeIngestError(knowledgeIngestErrorType(errorCode), "文档入库失败", err)
	}

	log.Printf("[KB Ingest] job_id=%d snapshot_version=%d reused_chunks=%d added_chunks=%d deleted_chunks=%d", payload.JobID, result.SnapshotVersion, result.ReusedChunks, result.AddedChunks, result.DeletedChunks)
	stats := knowledgeIngestStats{
		AvgChunkChars:               result.Stats.AvgChunkChars,
		P95ChunkChars:               result.Stats.P95ChunkChars,
		AvgEmbeddingChars:           result.Stats.AvgEmbeddingChars,
		SemanticResplitCount:        result.Stats.SemanticResplitCount,
		MarkdownStructureChunkCount: result.Stats.MarkdownStructureChunkCount,
	}

	return result.TotalChunks, stats, nil
}

type knowledgeDocumentSplitter interface {
	Split(ctx context.Context, docs []*schema.Document) ([]*schema.Document, error)
	SplitMarkdownDocument(ctx context.Context, doc *schema.Document) ([]*schema.Document, error)
}

func splitKnowledgeDocument(ctx context.Context, splitter knowledgeDocumentSplitter, doc *schema.Document, sourceFileType string) ([]*schema.Document, error) {
	if splitter == nil {
		return nil, fmt.Errorf("splitter is nil")
	}

	switch chunkmeta.NormalizeSourceFileType(sourceFileType, "") {
	case chunkmeta.SourceFileTypeMarkdown:
		return splitter.SplitMarkdownDocument(ctx, doc)
	default:
		return splitter.Split(ctx, []*schema.Document{doc})
	}
}

func renewKnowledgeLease(ctx context.Context, cancel context.CancelFunc, id uint64, started time.Time, leaseDuration time.Duration) {
	ticker := time.NewTicker(leaseDuration / 3)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := model.KBIngestJobDao.RenewLease(id, started, leaseDuration); err != nil {
				log.Printf("任务续租失败 job_id=%d err=%v", id, err)
				cancel()
				return
			}
		}
	}
}

func handleKnowledgeIngestFailure(job *model.KBIngestJob, payload KnowledgeIngestPayload, started time.Time, ingestErr error, start time.Time) error {
	code := getKnowledgeIngestErrorCode(ingestErr)
	status := model.KBIngestJobStatusFailed
	var retry *time.Time
	if config.Global.RAG.FeatureFlags.EnableIngestRetry && isKnowledgeIngestRetryable(code, ingestErr) {
		if job.RetryCount >= resolveKnowledgeRetryCount() {
			status = model.KBIngestJobStatusDead
		} else {
			status = model.KBIngestJobStatusRetrying
			next := time.Now().Add(calculateKnowledgeRetryBackoff(job.RetryCount + 1))
			retry = &next
		}
	}
	if err := model.KBIngestJobDao.FinishLease(job, started, status, string(code), ingestErr.Error(), retry, 0); err != nil {
		return err
	}
	logKnowledgeIngest(payload, string(status), ingestErr.Error(), 0, knowledgeIngestStats{}, time.Since(start))
	metrics.ObserveIngest(time.Since(start), string(status), string(code))
	return nil
}

func startKnowledgeRetryCompensator(ctx context.Context) {
	interval := resolveKnowledgeRetryScannerInterval()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	log.Printf("[KB Retry Scanner] started, interval=%s batch=%d", interval, knowledgeRetryScannerBatchSize)

	for {
		select {
		case <-ctx.Done():
			log.Printf("[KB Retry Scanner] stopped")
			return
		case <-ticker.C:
			runKnowledgeRetryCompensation(ctx)
		}
	}
}

func runKnowledgeRetryCompensation(ctx context.Context) {
	now := time.Now()
	jobs, err := model.KBIngestJobDao.ListRetryDueJobs(knowledgeRetryScannerBatchSize, now)
	if err != nil {
		log.Printf("[KB Retry Scanner] failed to list due jobs: err=%v", err)
		return
	}
	if len(jobs) == 0 {
		return
	}

	for _, job := range jobs {
		if job == nil {
			continue
		}

		// 发布成功之前保留到期记录，补偿器宕机可再次投递，租约负责消费去重。
		var path, kind string
		if job.SnapshotVersion > 0 {
			v, err := model.JobSourceVersion(job)
			if err != nil {
				log.Printf("读取重试版本失败 job_id=%d err=%v", job.ID, err)
				continue
			}
			path, kind = v.StoragePath, v.FileType
		} else {
			doc, err := model.KBDocumentDao.GetByID(job.DocumentID)
			if err != nil {
				log.Printf("读取重试文档失败 job_id=%d err=%v", job.ID, err)
				continue
			}
			path, kind = doc.StoragePath, doc.FileType
		}
		payload := KnowledgeIngestPayload{
			UserID:          job.UserID,
			KBID:            job.KbID,
			DocumentID:      job.DocumentID,
			JobID:           job.ID,
			SnapshotVersion: job.SnapshotVersion,
			FilePath:        path,
			FileType:        kind,
			Collection:      resolveKnowledgeBaseCollectionNameForRetry(job.KbID),
		}
		if err := PublishKnowledgeIngest(ctx, payload); err != nil {
			log.Printf("重新投递失败 job_id=%d err=%v", job.ID, err)
			continue
		}

		if _, err := model.KBIngestJobDao.MarkPendingForRetry(job.ID, now); err != nil {
			log.Printf("清除已投递重试计划失败 job_id=%d err=%v", job.ID, err)
		}
		log.Printf("[KB Retry Scanner] republished job: job_id=%d document_id=%d retry_count=%d", job.ID, job.DocumentID, job.RetryCount)
	}
}

func summarizeKnowledgeChunks(chunks []*schema.Document) knowledgeIngestStats {
	if len(chunks) == 0 {
		return knowledgeIngestStats{}
	}

	chunkLens := make([]int, 0, len(chunks))
	embeddingLens := make([]int, 0, len(chunks))
	totalChunkChars := 0
	totalEmbeddingChars := 0
	semanticResplitCount := 0
	markdownStructureCount := 0

	for _, chunk := range chunks {
		if chunk == nil {
			continue
		}
		chunkLen := len([]rune(strings.TrimSpace(chunk.Content)))
		chunkLens = append(chunkLens, chunkLen)
		totalChunkChars += chunkLen

		if chunk.MetaData != nil {
			if value, ok := chunk.MetaData[chunkmeta.KeyEmbeddingContent].(string); ok {
				embeddingLen := len([]rune(strings.TrimSpace(value)))
				embeddingLens = append(embeddingLens, embeddingLen)
				totalEmbeddingChars += embeddingLen
			}
			if enabled, ok := chunk.MetaData[chunkmeta.KeySemanticSplitEnabled].(bool); ok && enabled {
				semanticResplitCount++
			}
			if strategy, ok := chunk.MetaData[chunkmeta.KeySplitStrategy].(string); ok && strategy == chunkmeta.SplitStrategyMarkdownV1 {
				markdownStructureCount++
			}
		}
	}

	return knowledgeIngestStats{
		AvgChunkChars:               float64(totalChunkChars) / float64(maxInt(len(chunkLens), 1)),
		P95ChunkChars:               percentileIntValues(chunkLens, 95),
		AvgEmbeddingChars:           float64(totalEmbeddingChars) / float64(maxInt(len(embeddingLens), 1)),
		SemanticResplitCount:        semanticResplitCount,
		MarkdownStructureChunkCount: markdownStructureCount,
	}
}

func percentileIntValues(values []int, percentile int) int {
	if len(values) == 0 {
		return 0
	}
	sort.Ints(values)
	rank := int(math.Ceil((float64(percentile)/100.0)*float64(len(values)))) - 1
	if rank < 0 {
		rank = 0
	}
	if rank >= len(values) {
		rank = len(values) - 1
	}
	return values[rank]
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func logKnowledgeIngest(payload KnowledgeIngestPayload, status, errorMsg string, chunkCount int, stats knowledgeIngestStats, duration time.Duration) {
	log.Printf(
		"[KB Ingest] job_id=%d document_id=%d kb_id=%d user_id=%d status=%s error_msg=%q chunk_count=%d avg_chunk_chars=%.2f p95_chunk_chars=%d avg_embedding_chars=%.2f semantic_resplit_count=%d markdown_structure_chunk_count=%d duration_ms=%d",
		payload.JobID,
		payload.DocumentID,
		payload.KBID,
		payload.UserID,
		status,
		errorMsg,
		chunkCount,
		stats.AvgChunkChars,
		stats.P95ChunkChars,
		stats.AvgEmbeddingChars,
		stats.SemanticResplitCount,
		stats.MarkdownStructureChunkCount,
		duration.Milliseconds(),
	)
}

func buildKnowledgeIngestError(errorCode knowledgeIngestErrorType, detail string, cause error) error {
	if cause == nil {
		return fmt.Errorf("%s: %s", errorCode, detail)
	}
	return fmt.Errorf("%s: %s: %w", errorCode, detail, cause)
}

func getKnowledgeIngestErrorCode(err error) knowledgeIngestErrorType {
	if err == nil {
		return knowledgeIngestErrorTypeUnknown
	}

	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, string(knowledgeIngestErrorTypePayload)):
		return knowledgeIngestErrorTypePayload
	case strings.Contains(msg, string(knowledgeIngestErrorTypeParse)):
		return knowledgeIngestErrorTypeParse
	case strings.Contains(msg, string(knowledgeIngestErrorTypeEmbedding)):
		return knowledgeIngestErrorTypeEmbedding
	case strings.Contains(msg, string(knowledgeIngestErrorTypeMilvus)):
		return knowledgeIngestErrorTypeMilvus
	default:
		return classifyKnowledgeIngestError(err)
	}
}

func classifyKnowledgeIngestError(err error) knowledgeIngestErrorType {
	if err == nil {
		return knowledgeIngestErrorTypeUnknown
	}

	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "embed"),
		strings.Contains(msg, "embedding"),
		strings.Contains(msg, "vector"):
		return knowledgeIngestErrorTypeEmbedding
	case strings.Contains(msg, "milvus"),
		strings.Contains(msg, "indexer"),
		strings.Contains(msg, "store"):
		return knowledgeIngestErrorTypeMilvus
	case strings.Contains(msg, "parse"),
		strings.Contains(msg, "pdf"),
		strings.Contains(msg, "read"),
		strings.Contains(msg, "extract"),
		strings.Contains(msg, "split"):
		return knowledgeIngestErrorTypeParse
	default:
		return knowledgeIngestErrorTypeUnknown
	}
}

func isKnowledgeIngestRetryable(errorCode knowledgeIngestErrorType, err error) bool {
	var providerErr *documentparser.ProviderError
	if errors.As(err, &providerErr) {
		return providerErr.Retryable
	}
	switch errorCode {
	case knowledgeIngestErrorTypePayload, knowledgeIngestErrorTypeParse:
		return false
	case knowledgeIngestErrorTypeEmbedding, knowledgeIngestErrorTypeMilvus:
		return hasTransientFailureSignal(err)
	case knowledgeIngestErrorTypeUnknown:
		return hasTransientFailureSignal(err)
	default:
		return false
	}
}

func hasTransientFailureSignal(err error) bool {
	if err == nil {
		return false
	}

	msg := strings.ToLower(err.Error())
	transientKeywords := []string{
		"timeout",
		"timed out",
		"deadline exceeded",
		"temporarily unavailable",
		"temporary failure",
		"connection reset",
		"connection refused",
		"broken pipe",
		"eof",
		"i/o timeout",
		"network",
	}
	for _, keyword := range transientKeywords {
		if strings.Contains(msg, keyword) {
			return true
		}
	}
	return false
}

func resolveKnowledgeRetryCount() int {
	maxRetry := config.Global.RAG.Thresholds.MaxRetryCount
	if maxRetry <= 0 {
		return 3
	}
	return maxRetry
}

func resolveKnowledgeRetryBackoff() time.Duration {
	backoffMS := config.Global.RAG.Thresholds.RetryBackoffMS
	if backoffMS <= 0 {
		backoffMS = 500
	}
	return time.Duration(backoffMS) * time.Millisecond
}

func resolveKnowledgeRetryScannerInterval() time.Duration {
	base := resolveKnowledgeRetryBackoff()
	if base < 5*time.Second {
		return 5 * time.Second
	}
	if base > 30*time.Second {
		return 30 * time.Second
	}
	return base
}

func calculateKnowledgeRetryBackoff(retryCount int) time.Duration {
	if retryCount <= 0 {
		retryCount = 1
	}

	base := resolveKnowledgeRetryBackoff()
	exponent := math.Pow(2, float64(retryCount-1))
	delay := time.Duration(float64(base) * exponent)
	if delay > maxKnowledgeRetryBackoff {
		delay = maxKnowledgeRetryBackoff
	}

	jitter := 0.8 + rand.Float64()*0.4
	jittered := time.Duration(float64(delay) * jitter)
	if jittered < time.Second {
		return time.Second
	}
	return jittered
}

func extractNormalizedKnowledgeDocument(ctx context.Context, filePath, fileType, fileName string) (*documentparser.NormalizedDocument, string, error) {
	if strings.TrimSpace(filePath) == "" {
		return nil, "", fmt.Errorf("file path is empty")
	}
	content, err := os.ReadFile(filePath)
	if err != nil {
		return nil, "", fmt.Errorf("failed to read source file: %w", err)
	}

	normalizedType := documentparser.NormalizeFileType(fileType)
	if normalizedType == "" {
		return nil, "", fmt.Errorf("file type is empty")
	}

	var doc *documentparser.NormalizedDocument
	if documentparser.IsLocalType(normalizedType) {
		doc, err = documentparser.NormalizeLocal(ctx, documentparser.LocalRequest{
			FileName:   fileName,
			FileType:   normalizedType,
			SourcePath: filePath,
			Content:    content,
		})
	} else if documentparser.IsProviderType(normalizedType) {
		timeout := time.Duration(config.Global.RAG.DocumentParser.TimeoutMS) * time.Millisecond
		provider, providerErr := documentparser.NewProvider(documentparser.ProviderConfig{
			Provider: config.Global.RAG.DocumentParser.Provider,
			Endpoint: config.Global.RAG.DocumentParser.Endpoint,
			Timeout:  timeout,
		})
		if providerErr != nil {
			return nil, "", saveParseFailure(ctx, filePath, providerErr)
		}
		options := map[string]interface{}{
			"engine":      config.Global.RAG.DocumentParser.Engine,
			"strict_mode": config.Global.RAG.DocumentParser.StrictMode,
			"ocr": map[string]interface{}{
				"provider":   config.Global.RAG.DocumentParser.OCR.Provider,
				"endpoint":   config.Global.RAG.DocumentParser.OCR.Endpoint,
				"timeout_ms": config.Global.RAG.DocumentParser.OCR.TimeoutMS,
			},
		}
		if normalizedType == "pdf" {
			options["pdf_backend"] = "pypdfium2"
		}
		doc, err = provider.Parse(ctx, documentparser.ProviderRequest{
			FileName: fileName,
			FileType: normalizedType,
			Content:  content,
			Options:  options,
		})
	} else {
		return nil, "", fmt.Errorf("unsupported file type: %s", normalizedType)
	}
	if err != nil {
		return nil, "", saveParseFailure(ctx, filePath, err)
	}
	doc, err = canonical.Normalize(doc)
	if err != nil {
		return nil, "", saveParseFailure(ctx, filePath, err)
	}

	sidecarPath, err := documentparser.SaveNormalizedSidecar(ctx, filePath, doc)
	if err != nil {
		return nil, "", err
	}
	return doc, sidecarPath, nil
}

func saveParseFailure(ctx context.Context, path string, cause error) error {
	if _, err := documentparser.SaveErrorSidecar(ctx, path, buildParseErrorSidecar(cause)); err != nil {
		return errors.Join(cause, fmt.Errorf("保存解析错误记录: %w", err))
	}
	return cause
}

func buildParseErrorSidecar(err error) documentparser.ErrorSidecar {
	sidecar := documentparser.ErrorSidecar{
		ErrorCode: "parse_error",
		Message:   err.Error(),
	}

	var providerErr *documentparser.ProviderError
	if errors.As(err, &providerErr) {
		sidecar.ErrorCode = providerErr.Code
		sidecar.Message = providerErr.Message
		sidecar.Stage = providerErr.Stage
		sidecar.Page = providerErr.Page
	}
	return sidecar
}

func resolveKnowledgeBaseCollectionForIngest(kbID uint64, preferred string) (string, error) {
	collection := strings.TrimSpace(preferred)
	if collection != "" {
		return collection, nil
	}

	kb, err := model.KBKnowledgeBaseDao.GetByID(kbID)
	if err != nil {
		return "", err
	}

	collection = strings.TrimSpace(kb.VectorCollection)
	if collection != "" {
		return collection, nil
	}

	collection = milvus.DefaultKnowledgeBaseCollectionName(kbID)
	if err := model.KBKnowledgeBaseDao.UpdateByID(kbID, map[string]interface{}{
		"vector_collection": collection,
	}); err != nil {
		return "", err
	}
	return collection, nil
}

func resolveKnowledgeBaseCollectionNameForRetry(kbID uint64) string {
	collection, err := resolveKnowledgeBaseCollectionForIngest(kbID, "")
	if err != nil {
		return ""
	}
	return collection
}
