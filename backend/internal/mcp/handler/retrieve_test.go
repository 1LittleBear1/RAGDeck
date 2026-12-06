package handler

import (
	"context"
	"fmt"
	"strings"
	"testing"

	ragclient "interview-agents/internal/mcp/client"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type fakeRetriever struct {
	req  ragclient.RetrieveRequest
	resp *ragclient.RetrieveResponse
	err  error
}

func (f *fakeRetriever) Retrieve(ctx context.Context, req ragclient.RetrieveRequest) (*ragclient.RetrieveResponse, error) {
	f.req = req
	return f.resp, f.err
}

func TestNormalizeInputTrimsMergesAndDefaults(t *testing.T) {
	req, err := normalizeInput(RetrieveKnowledgeInput{
		Query: "  explain mvcc  ",
		KBIDs: []uint64{1, 2, 1},
		KBID:  3,
	})
	if err != nil {
		t.Fatalf("normalizeInput() error = %v", err)
	}
	if req.Query != "explain mvcc" {
		t.Fatalf("Query = %q", req.Query)
	}
	if got, want := req.KBIDs, []uint64{1, 2, 3}; !equalUint64s(got, want) {
		t.Fatalf("KBIDs = %v, want %v", got, want)
	}
	if req.TopK != 0 {
		t.Fatalf("TopK = %d, want %d", req.TopK, 0)
	}
}

func TestNormalizeInputRejectsInvalidArguments(t *testing.T) {
	tests := []struct {
		name  string
		input RetrieveKnowledgeInput
		want  string
	}{
		{name: "empty query", input: RetrieveKnowledgeInput{Query: " ", KBIDs: []uint64{1}}, want: "query is required"},
		{name: "missing kb", input: RetrieveKnowledgeInput{Query: "q"}, want: "kb_id or kb_ids is required"},
		{name: "zero kb", input: RetrieveKnowledgeInput{Query: "q", KBIDs: []uint64{0}}, want: "positive integers"},
		{name: "bad top k", input: RetrieveKnowledgeInput{Query: "q", KBIDs: []uint64{1}, TopK: 21}, want: "top_k"},
		{name: "oversized metadata", input: RetrieveKnowledgeInput{
			Query:          "q",
			KBIDs:          []uint64{1},
			MetadataFilter: map[string]interface{}{"payload": strings.Repeat("x", maxMetadataFilterBytes)},
		}, want: "metadata_filter exceeds"},
		{name: "deep metadata", input: RetrieveKnowledgeInput{
			Query:          "q",
			KBIDs:          []uint64{1},
			MetadataFilter: nestedFilter(maxMetadataFilterDepth + 1),
		}, want: "metadata_filter nesting"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := normalizeInput(tt.input)
			if err == nil {
				t.Fatal("normalizeInput() error = nil, want error")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %q, want contains %q", err.Error(), tt.want)
			}
		})
	}
}

func TestRetrieveHandlerReturnsReadableTextAndStructuredOutput(t *testing.T) {
	retriever := &fakeRetriever{
		resp: &ragclient.RetrieveResponse{
			RequestID: "req-1",
			Items: []ragclient.RetrieveItem{
				{
					Content: "JVM heap sizing depends on workload.",
					Score:   0.92,
					Citation: ragclient.Citation{
						KBID:       1,
						DocumentID: 10,
						FileName:   "jvm.md",
						ChunkIndex: 3,
					},
					Source: ragclient.Source{Route: "dense"},
				},
			},
		},
	}
	h := NewRetrieveHandler(RetrieverFactoryFunc(func(*mcp.CallToolRequest) (Retriever, error) {
		return retriever, nil
	}))
	result, output, err := h.Handle(context.Background(), nil, RetrieveKnowledgeInput{
		Query: "jvm tuning",
		KBID:  1,
		TopK:  1,
	})
	if err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if retriever.req.Query != "jvm tuning" || retriever.req.TopK != 1 || len(retriever.req.KBIDs) != 1 {
		t.Fatalf("unexpected upstream request: %+v", retriever.req)
	}
	if output.RequestID != "req-1" || len(output.Items) != 1 {
		t.Fatalf("unexpected output: %+v", output)
	}
	if got, want := output.AccessibleKBIDs, []uint64{1}; !equalUint64s(got, want) {
		t.Fatalf("AccessibleKBIDs = %v, want %v", got, want)
	}
	if len(result.Content) != 2 {
		t.Fatalf("Content length = %d, want 2", len(result.Content))
	}
	text, ok := result.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("Content[0] = %T, want *mcp.TextContent", result.Content[0])
	}
	if !strings.Contains(text.Text, "Retrieved 1 item(s).") || !strings.Contains(text.Text, "jvm.md") {
		t.Fatalf("unexpected readable text: %s", text.Text)
	}
}

func equalUint64s(a, b []uint64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func nestedFilter(depth int) map[string]interface{} {
	root := map[string]interface{}{}
	current := root
	for i := 0; i < depth; i++ {
		next := map[string]interface{}{}
		current["child"] = next
		current = next
	}
	return root
}

func TestToolRejectsInvalidPolicyAndPreservesDefaultTopK(t *testing.T) {
	h := NewRetrieveHandler(nil)
	for _, tc := range []struct {
		input RetrieveKnowledgeInput
		want  string
	}{
		{RetrieveKnowledgeInput{Query: "q", KBID: 1, StrategyProfile: "strict_polcy"}, "standard, strict_policy, deep_study"},
		{RetrieveKnowledgeInput{Query: "q", KBID: 1, MetadataFilter: map[string]any{"tenant_id": 3}}, "tenant_id"},
	} {
		result, _, err := h.Handle(context.Background(), nil, tc.input)
		if err != nil || !result.IsError || len(result.Content) != 1 {
			t.Fatal(result, err)
		}
		message := result.Content[0].(*mcp.TextContent).Text
		if !strings.Contains(message, "invalid_request") || !strings.Contains(message, tc.want) {
			t.Fatal(message)
		}
	}
	for _, p := range []string{"strict_policy", "deep_study"} {
		req, err := normalizeInput(RetrieveKnowledgeInput{Query: "q", KBID: 1, StrategyProfile: p})
		if err != nil || req.TopK != 0 || req.StrategyProfile != p {
			t.Fatal(req, err)
		}
	}
}

func TestRetrieveLinksFirstFiveDistinctDocuments(t *testing.T) {
	resp := &ragclient.RetrieveResponse{}
	for _, id := range []uint64{0, 7, 7, 1, 9, 5, 2, 3} {
		resp.Items = append(resp.Items, ragclient.RetrieveItem{Citation: ragclient.Citation{DocumentID: id}})
	}
	h := NewRetrieveHandler(RetrieverFactoryFunc(func(*mcp.CallToolRequest) (Retriever, error) { return &fakeRetriever{resp: resp}, nil }))
	res, _, err := h.Handle(t.Context(), nil, RetrieveKnowledgeInput{Query: "合规", KBID: 1})
	if err != nil || res.IsError || len(res.Content) != 6 {
		t.Fatal(res, err)
	}
	for i, id := range []uint64{7, 1, 9, 5, 2} {
		link, ok := res.Content[i+1].(*mcp.ResourceLink)
		if !ok || link.URI != fmt.Sprintf("rag://docs/%d/outline", id) {
			t.Fatal(res.Content)
		}
	}
}
