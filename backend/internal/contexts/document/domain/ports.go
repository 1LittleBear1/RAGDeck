package domain

import (
	"context"
	"errors"
	"time"
)

// === 规范化文档领域视图类型 ===
// 以下类型是 documentparser 包对应类型的 domain 镜像，
// infrastructure 适配器负责在此视图与 documentparser.NormalizedDocument 之间互转。
// domain 层不导入 documentparser 包，保持依赖纯净。

// NormalizedDocumentView 规范化文档的领域视图
type NormalizedDocumentView struct {
	ContentMarkdown    string
	ContentMarkdownRaw string
	Source             NormalizedSourceView
	Blocks             []NormalizedBlockView
	Tables             []NormalizedTableView
	OmittedImages      []OmittedImageView
	Quality            ParseQualityView
	Extractor          ExtractorInfoView
	Canonicalization   CanonicalizationInfoView
}

// NormalizedSourceView 文档来源信息
type NormalizedSourceView struct {
	FileName   string
	FileType   string
	SourcePath string
	PageCount  int
}

// NormalizedBlockView 文档结构块
type NormalizedBlockView struct {
	ID            string
	Type          string
	Page          int
	Text          string
	MarkdownStart int
	MarkdownEnd   int
	BBox          []float64
	Confidence    float64
	TableID       string
}

// NormalizedTableView 文档表格
type NormalizedTableView struct {
	ID            string
	Page          int
	MarkdownStart int
	MarkdownEnd   int
	MergedCells   bool
	Nested        bool
	ParentTableID string
	Rows          []TableRowView
	Quality       TableQualityView
}

// TableRowView 表格行
type TableRowView struct {
	Cells []TableCellView
}

// TableCellView 表格单元格
type TableCellView struct {
	Text     string
	Rowspan  int
	Colspan  int
	IsHeader bool
}

// OmittedImageView 被省略的图片信息
type OmittedImageView struct {
	Page   int
	Reason string
	BBox   []float64
}

// ParseQualityView 解析质量评估
type ParseQualityView struct {
	Status   string
	Score    float64
	Warnings []string
}

// TableQualityView 表格质量评估
type TableQualityView struct {
	Status   string
	Warnings []string
}

// ExtractorInfoView 提取器信息
type ExtractorInfoView struct {
	Provider string
	Version  string
}

// CanonicalizationInfoView 规范化信息
type CanonicalizationInfoView struct {
	Version       string
	AppliedRules  []string
	Warnings      []string
	RawSHA1       string
	CanonicalSHA1 string
}

// === 端口接口定义 ===

// DocumentNormalizer 文档规范化端口，负责将原始文件解析为规范化文档视图
type DocumentNormalizer interface {
	// Normalize 将文件解析为规范化文档，返回文档视图和 sidecar 路径
	Normalize(ctx context.Context, filePath, fileType, fileName string) (NormalizedDocumentView, string, error)
}

// ChunkingPolicy 切分策略端口，负责将规范化文档切分为可索引的切片
type ChunkingPolicy interface {
	// Split 将规范化文档视图切分为切片列表
	Split(ctx context.Context, doc NormalizedDocumentView, baseMeta map[string]any, normalizedPath string) ([]DocumentChunk, error)
}

// IndexerPort 索引器端口，负责将切片写入向量存储
type IndexerPort interface {
	DeleteByIDs(ctx context.Context, collection string, ids []string) error
	// Store 将切片写入默认 collection
	Store(ctx context.Context, chunks []DocumentChunk) (int, error)
	// StoreForCollection 将切片写入指定 collection
	StoreForCollection(ctx context.Context, collection string, chunks []DocumentChunk) (int, error)
}

// JobStatePort Job 状态管理端口
type JobStatePort interface {
	// ClaimForProcessing 抢占 Job 为 processing 状态
	ClaimForProcessing(jobID uint64) (bool, error)
	// IsTerminal 检查 Job 是否已处于终态
	IsTerminal(jobID uint64) (bool, error)
	// MarkCompleted 标记 Job 为 completed（仅当当前为 processing 时生效）
	MarkCompleted(jobID uint64) (bool, error)
	// MarkFailed 标记 Job 为 failed
	MarkFailed(jobID uint64, errorDetail, errorCode string) error
	// MarkRetrying 标记 Job 为 retrying，并设置下次重试时间
	MarkRetrying(jobID uint64, errorDetail, errorCode string, nextRetryAt time.Time) error
	// MarkDead 标记 Job 为 dead
	MarkDead(jobID uint64, errorDetail, errorCode string) error
}

// DocumentStatusPort 文档状态管理端口
type DocumentStatusPort interface {
	// UpdateStatus 更新文档状态
	UpdateStatus(documentID uint64, status, errorMsg string) error
	// UpdateChunkCount 更新文档的 chunk 数量
	UpdateChunkCount(documentID uint64, count int) error
}

// CollectionResolverPort collection 解析端口
type CollectionResolverPort interface {
	// Resolve 解析知识库对应的 collection 名称
	Resolve(kbID uint64, preferred string) (string, error)
}

// MetricsPort 指标上报端口
type MetricsPort interface {
	// ObserveIngest 上报入库耗时和状态
	ObserveIngest(duration time.Duration, status, errorType string)
}

// === 应用层命令 ===

// IngestCommand 入库命令，由 queue consumer 构建并传递给 IngestDocumentService
type IngestCommand struct {
	ClaimStartedAt  time.Time
	FileName        string
	SnapshotVersion uint32
	UserID          uint
	OperatorAdminID uint
	KBID            uint64
	DocumentID      uint64
	JobID           uint64
	FilePath        string
	FileType        string
	Collection      string
}

// VersionSnapshotPort 在同一版本上串行写向量，提交时重新校验用于计算差异的基线。
type VersionSnapshotPort interface {
	// 首次切换与存量消息共用文档行锁，避免旧 Worker 在新版本生效后写回无版本向量。
	WriteLegacy(ctx context.Context, cmd IngestCommand, count int, write func(context.Context) error) error
	WithVersion(ctx context.Context, cmd IngestCommand, fn func(context.Context) error) error
	LoadActive(ctx context.Context, docID uint64) (uint32, []ChunkSnapshotRef, error)
	Commit(ctx context.Context, cmd IngestCommand, base uint32, plan ChunkDiffPlan, outline []OutlineNode) (activated bool, err error)
	MarkSuperseded(ctx context.Context, cmd IngestCommand) error
	MarkFailed(ctx context.Context, cmd IngestCommand, detail string) error
}

var ErrSnapshotBaseChanged = errors.New("生效版本已变化，需要重新计算差异")

var ErrIngestPersistence = errors.New("入库状态持久化失败")
