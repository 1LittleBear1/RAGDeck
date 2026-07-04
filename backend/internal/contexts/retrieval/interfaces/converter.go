package interfaces

import (
	"interview-agents/internal/contexts/retrieval/domain"
)

// CandidateToItemDTO 将 domain.CandidateDoc 转换为 RetrieveItemDTO。
func CandidateToItemDTO(c domain.CandidateDoc) RetrieveItemDTO {
	return RetrieveItemDTO{
		Content: c.Content,
		Score:   c.Score,
		Citation: CitationDTO{
			KBID:       c.Citation.KBID,
			DocumentID: c.Citation.DocumentID,
			ChunkID:    c.Citation.ChunkID,
			FileName:   c.Citation.FileName,
			ChunkIndex: c.Citation.ChunkIndex,
		},
		Source: SourceDTO{
			Route:            c.Source.Route,
			Collection:       c.Source.Collection,
			RetrieverVersion: c.Source.RetrieverVersion,
		},
	}
}

// CandidatesToItemDTOs 批量转换 CandidateDoc 列表为 RetrieveItemDTO 列表。
func CandidatesToItemDTOs(candidates []domain.CandidateDoc) []RetrieveItemDTO {
	if len(candidates) == 0 {
		return []RetrieveItemDTO{}
	}
	items := make([]RetrieveItemDTO, 0, len(candidates))
	for _, c := range candidates {
		items = append(items, CandidateToItemDTO(c))
	}
	return items
}

// OutcomeToResultDTO 将 domain.RetrieveOutcome 转换为 RetrieveResultDTO。
func OutcomeToResultDTO(outcome domain.RetrieveOutcome, requestID string) RetrieveResultDTO {
	dto := RetrieveResultDTO{
		RequestID:          requestID,
		Items:              CandidatesToItemDTOs(outcome.Candidates),
		EvidenceGateResult: outcome.EvidenceGate.Result,
	}

	if outcome.EvidenceGate.RefusalReason != "" {
		dto.Refusal = &RefusalDTO{
			Reason: outcome.EvidenceGate.RefusalReason,
		}
	}

	return dto
}

// RequestDTOToIntent 将 RetrieveRequestDTO 转换为 domain.RetrieveIntent。
func RequestDTOToIntent(dto RetrieveRequestDTO) domain.RetrieveIntent {
	intent := domain.RetrieveIntent{
		Query:    dto.Query,
		TopK:     dto.TopK,
		KBIDs:    dto.KBIDs,
		RequestID: dto.RequestID,
	}
	return intent
}
