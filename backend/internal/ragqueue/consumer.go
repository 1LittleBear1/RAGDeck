package ragqueue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
	knowledgeRetryScannerBatchSize       = 50
	knowledgeRetryScannerFallbackBackoff = 5 * time.Second
	maxKnowledgeRetryBackoff             = 5 * time.Minute
)

func init() {
	rand.Seed(time.Now().UnixNano())
}

// HandleKnowledgeIngest 仅在向量写入成功或重投已完成任务时发送缓存失效通知。
func HandleKnowledgeIngest(ctx context.Context, message *Message, invalidate func(context.Context, uint64, uint64) error) error {
	if IsKnowledgeIngestPaused() {
		log.Printf("[KB Ingest] Skipping knowledge ingest because it's paused")
		return nil
	}

	start := time.Now()

	payload, err := parseKnowledgeIngestPayload(message.Payload)
	if err != nil {
		log.Printf("[KB Ingest] payload parse failed: err=%v", err)
		metrics.ObserveIngest(time.Since(start), string(model.KBIngestJobStatusFailed), string(knowledgeIngestErrorTypePayload))
		return nil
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
	case model.KBIngestJobStatusDead, model.KBIngestJobStatusCanceled:
		return nil
	}
	claimed, claimErr := model.KBIngestJobDao.ClaimForProcessing(payload.JobID)
	if claimErr != nil {
		log.Printf("[KB Ingest] failed to claim job for processing: job_id=%d err=%v", payload.JobID, claimErr)
		return nil
	}
	if !claimed {
		log.Printf("[KB Ingest] job claim ignored due to state mismatch: job_id=%d", payload.JobID)
		return nil
	}

	if updateErr := model.KBDocumentDao.UpdateStatus(payload.DocumentID, model.KBDocumentStatusProcessing, ""); updateErr != nil {
		log.Printf("[KB Ingest] failed to update document status to processing: document_id=%d err=%v", payload.DocumentID, updateErr)
	}

	totalChunks, ingestStats, ingestErr := ingestKnowledgeDocumentViaService(ctx, payload)
	if ingestErr != nil {
		handleKnowledgeIngestFailure(payload, ingestErr, start)
		return nil
	}

	if updateErr := model.KBDocumentDao.UpdateChunkCount(payload.DocumentID, totalChunks); updateErr != nil {
		log.Printf("[KB Ingest] failed to update chunk_count: job_id=%d document_id=%d err=%v", payload.JobID, payload.DocumentID, updateErr)
	}

	updated, updateErr := model.KBIngestJobDao.UpdateStatusFrom(
		payload.JobID,
		model.KBIngestJobStatusCompleted,
		"",
		model.KBIngestJobStatusProcessing,
	)
	if updateErr != nil {
		log.Printf("[KB Ingest] failed to update job completed: job_id=%d err=%v", payload.JobID, updateErr)
	} else if updated {
		if docErr := model.KBDocumentDao.UpdateStatus(payload.DocumentID, model.KBDocumentStatusCompleted, ""); docErr != nil {
			log.Printf("[KB Ingest] failed to update document completed: document_id=%d err=%v", payload.DocumentID, docErr)
		}
	} else {
		log.Printf("[KB Ingest] skip complete update due to non-processing state: job_id=%d", payload.JobID)
	}

	logKnowledgeIngest(payload, string(model.KBIngestJobStatusCompleted), "", totalChunks, ingestStats, time.Since(start))
	metrics.ObserveIngest(time.Since(start), string(model.KBIngestJobStatusCompleted), "none")
	return notify()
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
		return 0, knowledgeIngestStats{}, buildKnowledgeIngestError(knowledgeIngestErrorType(errorCode), err.Error(), nil)
	}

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

func handleKnowledgeIngestFailure(payload KnowledgeIngestPayload, ingestErr error, startedAt time.Time) {
	errorCode := getKnowledgeIngestErrorCode(ingestErr)
	errorDetail := ingestErr.Error()
	retryable := isKnowledgeIngestRetryable(errorCode, ingestErr)

	if !config.Global.RAG.FeatureFlags.EnableIngestRetry || !retryable {
		if err := model.KBIngestJobDao.UpdateFailureState(
			payload.JobID,
			model.KBIngestJobStatusFailed,
			errorDetail,
			string(errorCode),
			errorDetail,
			nil,
			false,
		); err != nil {
			log.Printf("[KB Ingest] failed to mark failed: job_id=%d err=%v", payload.JobID, err)
		}
		_ = model.KBDocumentDao.UpdateStatus(payload.DocumentID, model.KBDocumentStatusFailed, errorDetail)
		logKnowledgeIngest(payload, string(model.KBIngestJobStatusFailed), errorDetail, 0, knowledgeIngestStats{}, time.Since(startedAt))
		metrics.ObserveIngest(time.Since(startedAt), string(model.KBIngestJobStatusFailed), string(errorCode))
		return
	}

	job, err := model.KBIngestJobDao.GetByID(payload.JobID)
	if err != nil {
		log.Printf("[KB Ingest Retry] failed to load job, fallback to failed: job_id=%d err=%v", payload.JobID, err)
		_ = model.KBIngestJobDao.UpdateFailureState(
			payload.JobID,
			model.KBIngestJobStatusFailed,
			errorDetail,
			string(errorCode),
			errorDetail,
			nil,
			false,
		)
		_ = model.KBDocumentDao.UpdateStatus(payload.DocumentID, model.KBDocumentStatusFailed, errorDetail)
		logKnowledgeIngest(payload, string(model.KBIngestJobStatusFailed), errorDetail, 0, knowledgeIngestStats{}, time.Since(startedAt))
		metrics.ObserveIngest(time.Since(startedAt), string(model.KBIngestJobStatusFailed), string(errorCode))
		return
	}

	nextRetryCount := job.RetryCount + 1
	maxRetryCount := resolveKnowledgeRetryCount()
	if nextRetryCount > maxRetryCount {
		if err := model.KBIngestJobDao.UpdateFailureState(
			payload.JobID,
			model.KBIngestJobStatusFailed,
			errorDetail,
			string(errorCode),
			errorDetail,
			nil,
			false,
		); err != nil {
			log.Printf("[KB Ingest Retry] failed to mark failed before dead: job_id=%d err=%v", payload.JobID, err)
		}
		if _, err := model.KBIngestJobDao.UpdateStatusFrom(
			payload.JobID,
			model.KBIngestJobStatusDead,
			errorDetail,
			model.KBIngestJobStatusFailed,
		); err != nil {
			log.Printf("[KB Ingest Retry] failed to mark dead: job_id=%d err=%v", payload.JobID, err)
		}
		_ = model.KBDocumentDao.UpdateStatus(payload.DocumentID, model.KBDocumentStatusFailed, errorDetail)
		logKnowledgeIngest(payload, string(model.KBIngestJobStatusDead), errorDetail, 0, knowledgeIngestStats{}, time.Since(startedAt))
		metrics.ObserveIngest(time.Since(startedAt), string(model.KBIngestJobStatusDead), string(errorCode))
		return
	}

	delay := calculateKnowledgeRetryBackoff(nextRetryCount)
	nextRetryAt := time.Now().Add(delay)
	if err := model.KBIngestJobDao.UpdateFailureState(
		payload.JobID,
		model.KBIngestJobStatusRetrying,
		errorDetail,
		string(errorCode),
		errorDetail,
		&nextRetryAt,
		true,
	); err != nil {
		log.Printf("[KB Ingest Retry] failed to mark retrying: job_id=%d err=%v", payload.JobID, err)
	}
	_ = model.KBDocumentDao.UpdateStatus(payload.DocumentID, model.KBDocumentStatusFailed, errorDetail)

	log.Printf(
		"[KB Ingest Retry] job_id=%d retry_count=%d max_retry=%d next_retry_at=%s backoff_ms=%d error_code=%s error=%q",
		payload.JobID,
		nextRetryCount,
		maxRetryCount,
		nextRetryAt.Format(time.RFC3339),
		delay.Milliseconds(),
		errorCode,
		errorDetail,
	)
	logKnowledgeIngest(payload, string(model.KBIngestJobStatusRetrying), errorDetail, 0, knowledgeIngestStats{}, time.Since(startedAt))
	metrics.ObserveIngest(time.Since(startedAt), string(model.KBIngestJobStatusRetrying), string(errorCode))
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

		claimed, err := model.KBIngestJobDao.MarkPendingForRetry(job.ID, now)
		if err != nil {
			log.Printf("[KB Retry Scanner] failed to claim job: job_id=%d err=%v", job.ID, err)
			continue
		}
		if !claimed {
			continue
		}

		doc, err := model.KBDocumentDao.GetByID(job.DocumentID)
		if err != nil {
			detail := fmt.Sprintf("source document not found during retry compensation: %v", err)
			_ = model.KBIngestJobDao.UpdateFailureState(
				job.ID,
				model.KBIngestJobStatusDead,
				detail,
				string(knowledgeIngestErrorTypeUnknown),
				detail,
				nil,
				false,
			)
			log.Printf("[KB Retry Scanner] mark job dead because document missing: job_id=%d document_id=%d", job.ID, job.DocumentID)
			continue
		}

		payload := KnowledgeIngestPayload{
			UserID:     job.UserID,
			KBID:       job.KbID,
			DocumentID: job.DocumentID,
			JobID:      job.ID,
			FilePath:   doc.StoragePath,
			FileType:   doc.FileType,
			Collection: resolveKnowledgeBaseCollectionNameForRetry(job.KbID),
		}

		if err := PublishKnowledgeIngest(ctx, payload); err != nil {
			detail := fmt.Sprintf("failed to republish ingest task: %v", err)
			nextRetryAt := time.Now().Add(knowledgeRetryScannerFallbackBackoff)
			_ = model.KBIngestJobDao.UpdateFailureState(
				job.ID,
				model.KBIngestJobStatusFailed,
				detail,
				string(knowledgeIngestErrorTypeUnknown),
				detail,
				&nextRetryAt,
				false,
			)
			log.Printf("[KB Retry Scanner] failed to republish: job_id=%d err=%v", job.ID, err)
			continue
		}

		_ = model.KBDocumentDao.UpdateStatus(job.DocumentID, model.KBDocumentStatusPending, "")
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
			_, _ = documentparser.SaveErrorSidecar(ctx, filePath, buildParseErrorSidecar(providerErr))
			return nil, "", providerErr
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
		_, _ = documentparser.SaveErrorSidecar(ctx, filePath, buildParseErrorSidecar(err))
		return nil, "", err
	}
	doc, err = canonical.Normalize(doc)
	if err != nil {
		_, _ = documentparser.SaveErrorSidecar(ctx, filePath, buildParseErrorSidecar(err))
		return nil, "", err
	}

	sidecarPath, err := documentparser.SaveNormalizedSidecar(ctx, filePath, doc)
	if err != nil {
		return nil, "", err
	}
	return doc, sidecarPath, nil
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
