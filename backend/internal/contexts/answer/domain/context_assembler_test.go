package domain

import (
	"strings"
	"testing"
)

func TestStableSystemPrefix(t *testing.T) {
	a := ContextAssembler{600}
	in := AssembleInput{StrategyProfile: "strict_policy", KBContextSummaries: []KBPrefixSummary{{9, "退换说明"}, {2, "运费"}}, Query: "request_id=ABC", Citations: []EvidenceSnippet{{"召回内容甲"}}, MaxEvidenceRunes: 3}
	first := a.Assemble(in)
	in.Query = "2026-12-02T12:00:00Z"
	in.Citations = []EvidenceSnippet{{"不同证据"}}
	in.KBContextSummaries[0], in.KBContextSummaries[1] = in.KBContextSummaries[1], in.KBContextSummaries[0]
	next := a.Assemble(in)
	if first.StaticPrefix != next.StaticPrefix || first.StaticPrefixHash != next.StaticPrefixHash || len(first.StaticPrefixHash) != 64 || first.StaticPrefix != first.Messages[0].Content || first.Messages[0].Role != "system" || next.Messages[1].Role != "user" {
		t.Fatal(first, next)
	}
	if strings.Contains(first.StaticPrefix, "request_id") || strings.Contains(next.StaticPrefix, in.Query) || strings.Contains(next.StaticPrefix, "不同证") || !strings.HasSuffix(next.Messages[1].Content, in.Query) || !strings.Contains(first.Messages[1].Content, "[1] 召回内\n") || first.StaticPrefixEstTokens != EstimateTokens(first.StaticPrefix) {
		t.Fatal(first, next)
	}
	in.StrategyProfile = "deep_study"
	if a.Assemble(in).StaticPrefixHash == next.StaticPrefixHash {
		t.Fatal("策略前缀相同")
	}
	if got := SanitizePreview("联系 a@example.org 13812345678 token=private", 100); strings.Contains(got, "private") || strings.Contains(got, "@") || strings.Contains(got, "138") {
		t.Fatal(got)
	}
}
