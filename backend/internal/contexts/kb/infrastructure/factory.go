package infrastructure

import (
	"interview-agents/internal/contexts/document/infrastructure/summary"
	"strings"
	"sync"

	"interview-agents/internal/config"
	"interview-agents/internal/contexts/kb/application"
	"interview-agents/internal/contexts/kb/domain"
)

// Factory 聚合所有 KB 上下文的 infrastructure 适配器和 application 服务。
// 由 handler 或 main 初始化时调用 NewFactory 创建。
type Factory struct {
	kbRepo           domain.KnowledgeBaseRepository
	docRepo          domain.DocumentRepository
	jobRepo          domain.IngestJobRepository
	collectionBinder *application.CollectionBindingService
	permGrant        domain.TenantPermissionGrant
	auditRecorder    domain.AuditEventRecorder
	opLogger         domain.JobOperationLogger
	milvusPort       domain.MilvusPort
	fileRemover      domain.SourceFileRemover
	txManager        domain.TransactionManager
	publisher        domain.IngestPublisher
	storage          domain.StoragePort

	kbService    *application.KBService
	docService   *application.DocumentCommandService
	urlImport    *application.URLImportService
	documentRead *application.DocumentReadService
	jobService   *application.JobService
}

// SharedFactory 使管理端和外部 API 共享网页抓取并发槽和租户限流器。
var SharedFactory = sync.OnceValues(NewFactory)

// NewFactory 创建 KB 上下文 infrastructure 工厂。
// 从 config.Global 读取配置，初始化所有适配器和 application 服务。
func NewFactory() (*Factory, error) {
	storageAdapter, err := NewStorageAdapterFromWorkingDir()
	if err != nil {
		return nil, err
	}

	kbRepo := NewKBRepositoryAdapter()
	docRepo := NewDocumentRepositoryAdapter()
	jobRepo := NewIngestJobRepositoryAdapter()

	policy := domain.CollectionAssignmentPolicy{
		ConfigKnowledgeCollection: strings.TrimSpace(config.Global.Milvus.GetCollection("knowledge")),
		ConfigDefaultCollection:   strings.TrimSpace(config.Global.Milvus.CollectionName),
	}
	collectionBinder := application.NewCollectionBindingService(kbRepo, policy)

	f := &Factory{
		kbRepo:           kbRepo,
		docRepo:          docRepo,
		jobRepo:          jobRepo,
		collectionBinder: collectionBinder,
		permGrant:        NewTenantPermissionGrantAdapter(),
		auditRecorder:    NewAuditEventRecorderAdapter(),
		opLogger:         NewJobOperationLoggerAdapter(),
		milvusPort:       NewMilvusAdapter(),
		fileRemover:      NewOSFileRemover(),
		txManager:        NewGormTransactionManager(),
		publisher:        NewIngestPublisherAdapter(),
		storage:          storageAdapter,
	}

	f.kbService = application.NewKBService(
		f.kbRepo, f.docRepo, f.jobRepo, f.collectionBinder,
		f.permGrant, f.auditRecorder, f.milvusPort, f.fileRemover, f.txManager,
	)
	f.docService = application.NewDocumentCommandService(
		f.docRepo, f.jobRepo, f.kbRepo, f.collectionBinder,
		f.publisher, f.storage, f.auditRecorder, f.milvusPort, f.txManager, f.fileRemover,
	)
	f.jobService = application.NewJobService(
		f.jobRepo, f.docRepo, f.kbRepo, f.collectionBinder,
		f.publisher, f.opLogger,
	)
	f.urlImport = application.NewURLImportService(kbRepo, NewSafeURLFetcher(), NewURLImportLimiter(), f.docService)
	var starter application.SummaryStarter
	if svc := summary.Service(); svc != nil {
		starter = svc
	}
	f.documentRead = application.NewDocumentReadService(documentReadAdapter{}, kbRepo, starter)

	return f, nil
}

// KBService 返回知识库应用服务。
func (f *Factory) KBService() *application.KBService { return f.kbService }

// DocumentCommandService 返回文档命令应用服务。
func (f *Factory) DocumentCommandService() *application.DocumentCommandService { return f.docService }

// URLImportService 返回网页导入应用服务。
func (f *Factory) URLImportService() *application.URLImportService { return f.urlImport }

// DocumentReadService 返回按版本读取目录与原文的应用服务。
func (f *Factory) DocumentReadService() *application.DocumentReadService { return f.documentRead }

// JobService 返回任务应用服务。
func (f *Factory) JobService() *application.JobService { return f.jobService }

// CollectionBindingService 返回 collection 绑定应用服务。
func (f *Factory) CollectionBindingService() *application.CollectionBindingService {
	return f.collectionBinder
}

// KBRepo 返回知识库仓储（供 handler 兼容层直接使用）。
func (f *Factory) KBRepo() domain.KnowledgeBaseRepository { return f.kbRepo }

// DocRepo 返回文档仓储（供 handler 兼容层直接使用）。
func (f *Factory) DocRepo() domain.DocumentRepository { return f.docRepo }

// JobRepo 返回任务仓储（供 handler 兼容层直接使用）。
func (f *Factory) JobRepo() domain.IngestJobRepository { return f.jobRepo }

// AuditRecorder 返回审计事件记录器（供 handler 兼容层直接使用）。
func (f *Factory) AuditRecorder() domain.AuditEventRecorder { return f.auditRecorder }
