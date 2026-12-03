package application

import (
	"context"
	"errors"
	"fmt"
	docdomain "interview-agents/internal/contexts/document/domain"
	"slices"

	"interview-agents/internal/contexts/kb/domain"
)

type QueryDocumentOutlineCommand struct {
	// API Key 入口按授权集合校验文档归属，空集合拒绝全部文档。
	AllowedKBIDs []uint64
	DocumentID   uint64
	Version      uint32
	Scope        domain.ActorScope
}

type ReadChunkWindowCommand struct {
	QueryDocumentOutlineCommand
	domain.ChunkWindowParams
}

type DocumentVersionInfo struct {
	TenantID      uint64 `json:"-"`
	DocumentID    uint64 `json:"document_id"`
	KBID          uint64 `json:"kb_id"`
	FileName      string `json:"file_name"`
	Version       uint32 `json:"version"`
	ActiveVersion uint32 `json:"active_version"`
	TotalChunks   int    `json:"total_chunks"`
}

type DocumentOutlineResult struct {
	DocumentVersionInfo
	ReadyCount   int                       `json:"ready_count"`
	PendingCount int                       `json:"pending_count"`
	FailedCount  int                       `json:"failed_count"`
	SkippedCount int                       `json:"skipped_count"`
	OutlineMode  string                    `json:"outline_mode"`
	NodeCount    int                       `json:"node_count"`
	Nodes        []*domain.OutlineTreeNode `json:"nodes"`
}
type ChunkWindowResult struct {
	DocumentVersionInfo
	domain.ChunkWindowBounds
	TotalChars       int                  `json:"total_chars"`
	Chunks           []domain.WindowChunk `json:"chunks"`
	CenterChunkIndex *int                 `json:"center_chunk_index,omitempty"`
}

type SummaryStarter interface {
	Start(docdomain.SummaryVersion, docdomain.SummaryBuildOptions)
}
type DocumentReadService struct {
	summary SummaryStarter
	read    domain.DocumentReadRepository
	kbs     domain.KnowledgeBaseRepository
}

func NewDocumentReadService(read domain.DocumentReadRepository, kbs domain.KnowledgeBaseRepository, starter ...SummaryStarter) *DocumentReadService {
	svc := &DocumentReadService{read: read, kbs: kbs}
	if len(starter) > 0 {
		svc.summary = starter[0]
	}
	return svc
}

func (s *DocumentReadService) resolve(ctx context.Context, cmd QueryDocumentOutlineCommand) (DocumentVersionInfo, error) {
	var info DocumentVersionInfo
	if cmd.Scope.UserID == 0 {
		return info, domain.ErrDocumentNotFound
	}
	doc, err := s.read.GetDocumentByID(ctx, cmd.DocumentID, cmd.Scope, cmd.AllowedKBIDs, false)
	if err != nil {
		return info, fmt.Errorf("读取文档失败：%w", err)
	}
	if doc == nil || doc.Deleted != 0 || (doc.TenantID != 0 && doc.TenantID != cmd.Scope.TenantID) {
		return info, domain.ErrDocumentNotFound
	}
	kbs, err := s.kbs.ListByIDs(ctx, []uint64{doc.KbID})
	if err != nil {
		return info, fmt.Errorf("读取文档所属知识库失败：%w", err)
	}
	if len(kbs) != 1 || kbs[0] == nil || kbs[0].ID != doc.KbID || !domain.IsKnowledgeBaseAccessibleToActor(kbs[0], cmd.Scope) || (kbs[0].TenantID != 0 && kbs[0].TenantID != cmd.Scope.TenantID) {
		return info, domain.ErrDocumentNotFound
	}
	if cmd.Scope.APIKey && !slices.Contains(cmd.AllowedKBIDs, doc.KbID) {
		return info, ErrKBAccessDenied
	}
	version := cmd.Version
	if version == 0 {
		version = doc.ActiveVersion
	}
	if version == 0 {
		return info, domain.ErrSnapshotNotReady
	}
	total, err := s.read.CountChunkSnapshots(ctx, doc.TenantID, doc.KbID, doc.ID, version)
	if err != nil {
		return info, fmt.Errorf("读取版本切片数量失败：%w", err)
	}
	if total == 0 {
		return info, domain.ErrSnapshotNotReady
	}
	return DocumentVersionInfo{TenantID: doc.TenantID, DocumentID: doc.ID, KBID: doc.KbID, FileName: doc.FileName, Version: version, ActiveVersion: doc.ActiveVersion, TotalChunks: total}, nil
}

func (s *DocumentReadService) GetOutline(ctx context.Context, cmd QueryDocumentOutlineCommand) (DocumentOutlineResult, error) {
	var result DocumentOutlineResult
	info, err := s.resolve(ctx, cmd)
	if err != nil {
		return result, err
	}
	flat, err := s.read.ListOutlineNodes(ctx, info.TenantID, info.KBID, info.DocumentID, info.Version)
	if err != nil {
		return result, fmt.Errorf("读取版本目录失败：%w", err)
	}
	if len(flat) == 0 {
		return result, fmt.Errorf("该版本尚未生成目录：%w", domain.ErrSnapshotNotReady)
	}
	result = DocumentOutlineResult{DocumentVersionInfo: info, OutlineMode: flat[0].OutlineMode, NodeCount: len(flat), Nodes: domain.BuildOutlineTree(flat)}
	for _, n := range flat {
		switch n.SummaryStatus {
		case "ready":
			result.ReadyCount++
		case "failed":
			result.FailedCount++
		case "skipped":
			result.SkippedCount++
		default:
			result.PendingCount++
		}
	}
	return result, nil
}

func (s *DocumentReadService) ReadChunkWindow(ctx context.Context, cmd ReadChunkWindowCommand) (ChunkWindowResult, error) {
	var result ChunkWindowResult
	info, err := s.resolve(ctx, cmd.QueryDocumentOutlineCommand)
	if err != nil {
		return result, err
	}
	bounds, err := domain.ResolveChunkWindowBounds(info.TotalChunks, cmd.ChunkWindowParams)
	if err != nil {
		return result, err
	}
	rows, err := s.read.ListChunkSnapshotsByRange(ctx, info.TenantID, info.KBID, info.DocumentID, info.Version, bounds.RangeStart, bounds.RangeEnd)
	if err != nil {
		return result, fmt.Errorf("读取切片原文失败：%w", err)
	}
	if len(rows) != bounds.RangeEnd-bounds.RangeStart+1 {
		return result, domain.ErrSnapshotNotReady
	}
	chunks, chars := bounds.ApplyCharBudget(rows, cmd.ChunkIndex, info.TotalChunks)
	return ChunkWindowResult{DocumentVersionInfo: info, ChunkWindowBounds: bounds, TotalChars: chars, Chunks: chunks, CenterChunkIndex: cmd.ChunkIndex}, nil
}

func (s *DocumentReadService) StartSummary(ctx context.Context, cmd QueryDocumentOutlineCommand, opts docdomain.SummaryBuildOptions) (uint32, error) {
	if cmd.Scope.TenantID == 0 || cmd.Scope.UserID == 0 {
		return 0, ErrKBAccessDenied
	}
	doc, err := s.read.GetDocumentByID(ctx, cmd.DocumentID, cmd.Scope, cmd.AllowedKBIDs, true)
	if errors.Is(err, domain.ErrDocumentNotFound) {
		return 0, ErrKBAccessDenied
	}
	if err != nil {
		return 0, err
	}
	if doc == nil || doc.TenantID != cmd.Scope.TenantID {
		return 0, ErrKBAccessDenied
	}
	if doc.ActiveVersion == 0 || cmd.Version != 0 && cmd.Version != doc.ActiveVersion || s.summary == nil {
		return 0, domain.ErrSnapshotNotReady
	}
	s.summary.Start(docdomain.SummaryVersion{TenantID: doc.TenantID, KBID: doc.KbID, DocumentID: doc.ID, Version: doc.ActiveVersion}, opts)
	return doc.ActiveVersion, nil
}
