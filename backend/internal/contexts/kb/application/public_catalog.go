package application

import (
	"context"
	"errors"
	"slices"
	"strings"

	"interview-agents/internal/contexts/kb/domain"
)

var ErrKBAccessDenied = errors.New("knowledge base access denied")

type AuthorizedKB struct {
	KBID          uint64 `json:"kb_id"`
	Name          string `json:"name"`
	Description   string `json:"description"`
	DocumentCount int64  `json:"document_count"`
}

// ListAuthorized 只统计授权集合内本租户的活跃库，名称和简介均可匹配。
func (s *KBService) ListAuthorized(ctx context.Context, tenantID uint64, ids []uint64, query string) ([]AuthorizedKB, error) {
	items := []AuthorizedKB{}
	if tenantID == 0 || len(ids) == 0 {
		return items, nil
	}
	rows, err := s.kbRepo.ListByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	query = strings.ToLower(strings.TrimSpace(query))
	for _, kb := range rows {
		if kb == nil || kb.TenantID != tenantID || kb.Status != domain.KnowledgeBaseStatusActive || !slices.Contains(ids, kb.ID) {
			continue
		}
		if !strings.Contains(strings.ToLower(kb.Name), query) && !strings.Contains(strings.ToLower(kb.Description), query) {
			continue
		}
		_, total, err := s.docRepo.ListByKbID(ctx, kb.ID, 1, 1)
		if err != nil {
			return nil, err
		}
		items = append(items, AuthorizedKB{kb.ID, kb.Name, kb.Description, total})
	}
	return items, nil
}
