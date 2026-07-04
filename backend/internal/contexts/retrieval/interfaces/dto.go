package interfaces

// RetrieveResultDTO 表示检索上下文对外暴露的检索结果 DTO。
// 该类型不依赖 HTTP 协议细节，由 adapters 层转换为具体的 HTTP 响应。
type RetrieveResultDTO struct {
	RequestID          string            `json:"request_id"`
	Items              []RetrieveItemDTO `json:"items"`
	EvidenceGateResult string            `json:"evidence_gate_result,omitempty"`
	CitationCheck      *CitationCheckDTO `json:"citation_check,omitempty"`
	Refusal            *RefusalDTO       `json:"refusal,omitempty"`
	StrategyVersion    string            `json:"strategy_version,omitempty"`
}

// RetrieveItemDTO 表示单个检索结果项。
type RetrieveItemDTO struct {
	Content  string       `json:"content"`
	Score    float64      `json:"score"`
	Citation CitationDTO  `json:"citation"`
	Source   SourceDTO    `json:"source"`
}

// CitationDTO 包含检索结果的引用信息。
type CitationDTO struct {
	KBID       uint64 `json:"kb_id"`
	DocumentID uint64 `json:"document_id"`
	ChunkID    string `json:"chunk_id"`
	FileName   string `json:"file_name"`
	ChunkIndex int    `json:"chunk_index"`
}

// SourceDTO 包含检索结果的来源信息。
type SourceDTO struct {
	Route            string `json:"route"`
	Collection       string `json:"collection"`
	RetrieverVersion string `json:"retriever_version"`
}

// CitationCheckDTO 包含引用一致性检查结果。
type CitationCheckDTO struct {
	Supported          bool     `json:"supported"`
	SupportScore       float64  `json:"support_score"`
	UnsupportedClaims  []string `json:"unsupported_claims,omitempty"`
	UnsupportedCount   int      `json:"unsupported_claim_count"`
	Version            string   `json:"version,omitempty"`
}

// RefusalDTO 包含拒答信息。
type RefusalDTO struct {
	Reason string `json:"reason"`
}

// RetrieveRequestDTO 表示检索上下文对外暴露的检索请求 DTO。
// 该类型不依赖 HTTP 请求对象，由 adapters 层从 HTTP 请求转换而来。
type RetrieveRequestDTO struct {
	Query           string                 `json:"query"`
	KBIDs           []uint64               `json:"kb_ids"`
	TopK            int                    `json:"top_k"`
	StrategyProfile string                 `json:"strategy_profile,omitempty"`
	MetadataFilter  map[string]interface{} `json:"metadata_filter,omitempty"`
	RequestID       string                 `json:"request_id,omitempty"`
}
