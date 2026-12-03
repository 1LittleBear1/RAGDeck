package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"interview-agents/internal/contexts/kb/domain"
)

type ImportURLCommand struct {
	Scope      domain.ActorScope
	KBID       uint64
	URL, Title string
}

type ImportURLResult struct {
	DocumentID   uint64 `json:"document_id"`
	JobID        uint64 `json:"job_id"`
	Version      uint32 `json:"version"`
	Status       string `json:"status"`
	Reused       bool   `json:"reused"`
	Updated      bool   `json:"updated"`
	Title        string `json:"title"`
	FileName     string `json:"file_name"`
	SourceURL    string `json:"source_url"`
	FinalURL     string `json:"final_url"`
	ContentChars int    `json:"content_chars"`
}

type URLFetchGuard interface {
	Acquire(domain.ActorScope) (release func(), err error)
}
type URLImportService struct {
	kbs     domain.KnowledgeBaseRepository
	fetcher domain.URLFetcherPort
	guard   URLFetchGuard
	docs    *DocumentCommandService
}

func NewURLImportService(kbs domain.KnowledgeBaseRepository, fetcher domain.URLFetcherPort, guard URLFetchGuard, docs *DocumentCommandService) *URLImportService {
	return &URLImportService{kbs: kbs, fetcher: fetcher, guard: guard, docs: docs}
}

func (s *URLImportService) ImportURL(ctx context.Context, cmd ImportURLCommand) (ImportURLResult, error) {
	var result ImportURLResult
	if cmd.Scope.UserID == 0 {
		return result, ErrKBNotFound
	}
	kbs, err := s.kbs.ListByIDs(ctx, []uint64{cmd.KBID})
	if err != nil {
		return result, err
	}
	if len(kbs) != 1 || !domain.IsKnowledgeBaseAccessibleToActor(kbs[0], cmd.Scope) || kbs[0].TenantID != 0 && kbs[0].TenantID != cmd.Scope.TenantID {
		return result, ErrKBNotFound
	}
	canonical, _, err := domain.CanonicalizeImportURL(cmd.URL)
	if err != nil {
		return result, err
	}
	page, err := s.fetch(ctx, cmd.Scope, canonical)
	if err != nil {
		return result, err
	}
	source, hash, err := domain.CanonicalizeImportURL(page.FinalURL)
	if err != nil {
		return result, err
	}
	title := strings.TrimSpace(cmd.Title)
	if title == "" {
		title = page.Title
	}
	title = strings.Join(strings.Fields(title), " ")
	name := domain.BuildURLDocumentFileName(title, source)
	if title == "" {
		title = strings.TrimSuffix(name, ".md")
	}
	body := page.Markdown
	first, _, _ := strings.Cut(body, "\n")
	if strings.TrimSpace(first) != "# "+title {
		body = "# " + title + "\n\n" + body
	}
	content := []byte(body)
	digest := sha256.Sum256(content)
	upload, err := s.docs.Upload(ctx, UploadDocumentCommand{
		KBID:          cmd.KBID,
		Scope:         cmd.Scope,
		FileName:      name,
		FileType:      "md",
		ContentType:   "text/markdown; charset=utf-8",
		Content:       content,
		Hash:          hex.EncodeToString(digest[:]),
		SourceType:    domain.DocumentSourceTypeURL,
		SourceURL:     source,
		SourceURLHash: hash,
	})
	if err != nil {
		return result, err
	}
	return ImportURLResult{
		DocumentID:   upload.DocumentID,
		JobID:        upload.JobID,
		Version:      upload.Version,
		Reused:       upload.Reused,
		Updated:      upload.Updated,
		Status:       upload.Status,
		Title:        title,
		FileName:     name,
		SourceURL:    source,
		FinalURL:     page.FinalURL,
		ContentChars: page.ContentChars,
	}, nil
}

func (s *URLImportService) fetch(ctx context.Context, scope domain.ActorScope, canonical string) (domain.FetchedWebPage, error) {
	release, err := s.guard.Acquire(scope)
	if err != nil {
		return domain.FetchedWebPage{}, err
	}
	defer release()
	return s.fetcher.Fetch(ctx, canonical)
}
