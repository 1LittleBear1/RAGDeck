package semantic

import (
	"context"
	"encoding/json"
	"github.com/alicebob/miniredis/v2"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func testRedis(t *testing.T) (*redis.Client, *miniredis.Miniredis) {
	t.Helper()
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	})
	return client, server
}

func TestScopeKeyNormalizesScope(t *testing.T) {
	key, err := ScopeKey(Scope{
		TenantID:        12,
		KBIDs:           []uint64{9, 2, 9, 4},
		StrategyVersion: "phase4-semantic-v1",
		QueryType:       "retrieve",
	})
	if err != nil {
		t.Fatalf("ScopeKey failed: %v", err)
	}
	expected, err := ScopeKey(Scope{TenantID: 12, KBIDs: []uint64{2, 4, 9}, StrategyVersion: "phase4-semantic-v1", QueryType: "retrieve"})
	if err != nil {
		t.Fatal(err)
	}
	if key != expected || !strings.HasPrefix(key, KeyPrefix+":scope:t12:k2-4-9:f") {
		t.Fatalf("不稳定的范围键 %q, %q", key, expected)
	}
}

func TestBuildEntryIDStable(t *testing.T) {
	scope := Scope{
		TenantID:        1,
		KBIDs:           []uint64{3, 2},
		StrategyVersion: "phase4-semantic-v1",
		QueryType:       "retrieve",
	}
	id1, err := BuildEntryID(scope, "what is cache", 5)
	if err != nil {
		t.Fatalf("BuildEntryID failed: %v", err)
	}
	id2, err := BuildEntryID(Scope{
		TenantID:        1,
		KBIDs:           []uint64{2, 3},
		StrategyVersion: "phase4-semantic-v1",
		QueryType:       "retrieve",
	}, "what is cache", 5)
	if err != nil {
		t.Fatalf("BuildEntryID failed: %v", err)
	}
	if id1 != id2 {
		t.Fatalf("expected stable entry id, got %q vs %q", id1, id2)
	}
}

func TestEncodeDecodeEntry(t *testing.T) {
	entry := &Entry{
		EntryID:          "entry-1",
		TenantID:         1,
		KBScope:          "2-3",
		KBIDs:            []uint64{2, 3},
		StrategyVersion:  "phase4-semantic-v1",
		RetrieverVersion: "phase1-dense-v1",
		QueryType:        "retrieve",
		Query:            "cache me",
		QueryEmbedding:   []float32{0.1, 0.2, 0.3},
		ResponsePayload:  json.RawMessage(`{"items":[{"content":"doc"}]}`),
		ResultPayload:    ResultPayloadTag,
		TopK:             5,
		CreatedAt:        time.Now().UTC(),
		ExpiresAt:        time.Now().UTC().Add(15 * time.Minute),
	}
	data, err := EncodeEntry(entry)
	if err != nil {
		t.Fatalf("EncodeEntry failed: %v", err)
	}
	decoded, err := DecodeEntry(data)
	if err != nil {
		t.Fatalf("DecodeEntry failed: %v", err)
	}
	if decoded.Query != entry.Query || decoded.TopK != entry.TopK {
		t.Fatalf("decoded entry mismatch: %+v", decoded)
	}
}

func TestStorePutGetCandidatesTouchAndDeleteScope(t *testing.T) {
	fake, _ := testRedis(t)
	store := NewStore(fake)
	now := time.Date(2026, 6, 5, 10, 0, 0, 0, time.UTC)
	store.now = func() time.Time { return now }

	scope := Scope{
		TenantID:        12,
		KBIDs:           []uint64{5, 1},
		StrategyVersion: "phase4-semantic-v1",
		QueryType:       "retrieve",
	}
	entry := &Entry{
		TenantID:         12,
		KBIDs:            []uint64{1, 5},
		StrategyVersion:  "phase4-semantic-v1",
		RetrieverVersion: "phase1-dense-v1",
		QueryType:        "retrieve",
		Query:            "what is semantic cache",
		QueryEmbedding:   []float32{0.1, 0.9},
		ResponsePayload:  json.RawMessage(`{"items":[{"content":"semantic cache intro"}]}`),
		ResultPayload:    ResultPayloadTag,
		TopK:             5,
	}
	if err := store.Put(context.Background(), scope, entry, 15*time.Minute, 5); err != nil {
		t.Fatalf("Put failed: %v", err)
	}

	result, err := store.GetCandidates(context.Background(), scope, 3)
	if err != nil {
		t.Fatalf("GetCandidates failed: %v", err)
	}
	if result.CandidateCount != 1 {
		t.Fatalf("expected 1 candidate, got %d", result.CandidateCount)
	}
	if result.Candidates[0].EntryID == "" {
		t.Fatal("expected entry id to be generated")
	}
	if !strings.Contains(string(result.Candidates[0].ResponsePayload), "semantic cache intro") {
		t.Fatalf("unexpected payload: %s", string(result.Candidates[0].ResponsePayload))
	}

	store.now = func() time.Time { return now.Add(5 * time.Minute) }
	if err := store.Touch(context.Background(), result.Candidates[0], 15*time.Minute); err != nil {
		t.Fatalf("Touch failed: %v", err)
	}
	touched, err := store.GetCandidates(context.Background(), scope, 1)
	if err != nil {
		t.Fatalf("GetCandidates after touch failed: %v", err)
	}
	if touched.Candidates[0].HitCount != 1 {
		t.Fatalf("expected hit_count=1, got %d", touched.Candidates[0].HitCount)
	}

	if err := store.DeleteScope(context.Background(), scope); err != nil {
		t.Fatalf("DeleteScope failed: %v", err)
	}
	deleted, err := store.GetCandidates(context.Background(), scope, 3)
	if err != nil {
		t.Fatalf("GetCandidates after delete failed: %v", err)
	}
	if deleted.CandidateCount != 0 {
		t.Fatalf("expected empty scope after delete, got %d", deleted.CandidateCount)
	}
}

func TestStorePutEvictsOldestEntriesWhenScopeIsFull(t *testing.T) {
	fake, _ := testRedis(t)
	store := NewStore(fake)
	scope := Scope{
		TenantID:        9,
		KBIDs:           []uint64{7},
		StrategyVersion: "phase4-semantic-v1",
		QueryType:       "retrieve",
	}
	baseTime := time.Date(2026, 6, 5, 10, 0, 0, 0, time.UTC)

	for i := 0; i < 3; i++ {
		current := baseTime.Add(time.Duration(i) * time.Minute)
		store.now = func() time.Time { return current }
		entry := &Entry{
			TenantID:         9,
			KBIDs:            []uint64{7},
			StrategyVersion:  "phase4-semantic-v1",
			RetrieverVersion: "phase1-dense-v1",
			QueryType:        "retrieve",
			Query:            "query-" + string(rune('A'+i)),
			QueryEmbedding:   []float32{float32(i + 1)},
			ResponsePayload:  json.RawMessage(`{"items":[{"content":"doc"}]}`),
			ResultPayload:    ResultPayloadTag,
			TopK:             5,
		}
		if err := store.Put(context.Background(), scope, entry, 15*time.Minute, 2); err != nil {
			t.Fatalf("Put #%d failed: %v", i, err)
		}
	}

	result, err := store.GetCandidates(context.Background(), scope, 5)
	if err != nil {
		t.Fatalf("GetCandidates failed: %v", err)
	}
	if result.CandidateCount != 2 {
		t.Fatalf("expected 2 candidates after eviction, got %d", result.CandidateCount)
	}
	if result.Candidates[0].Query != "query-C" || result.Candidates[1].Query != "query-B" {
		t.Fatalf("unexpected candidate order after eviction: %+v", []string{result.Candidates[0].Query, result.Candidates[1].Query})
	}
}

func TestStoreDeleteByKnowledgeBaseInvalidatesAllRelatedScopes(t *testing.T) {
	fake, _ := testRedis(t)
	store := NewStore(fake)
	store.now = func() time.Time {
		return time.Date(2026, 6, 8, 10, 0, 0, 0, time.UTC)
	}

	scopeA := Scope{
		TenantID:        12,
		KBIDs:           []uint64{1, 2},
		StrategyVersion: "phase4-semantic-v1",
		QueryType:       "general",
	}
	scopeB := Scope{
		TenantID:        12,
		KBIDs:           []uint64{2},
		StrategyVersion: "phase4-semantic-v1",
		QueryType:       "general",
	}
	entryA := &Entry{
		TenantID:         12,
		KBIDs:            []uint64{1, 2},
		StrategyVersion:  "phase4-semantic-v1",
		RetrieverVersion: "phase1-dense-v1",
		QueryType:        "general",
		Query:            "cache for kb 1+2",
		QueryEmbedding:   []float32{0.1, 0.2},
		ResponsePayload:  json.RawMessage(`{"items":[{"content":"doc-a"}]}`),
		ResultPayload:    ResultPayloadTag,
		TopK:             5,
	}
	entryB := &Entry{
		TenantID:         12,
		KBIDs:            []uint64{2},
		StrategyVersion:  "phase4-semantic-v1",
		RetrieverVersion: "phase1-dense-v1",
		QueryType:        "general",
		Query:            "cache for kb 2",
		QueryEmbedding:   []float32{0.3, 0.4},
		ResponsePayload:  json.RawMessage(`{"items":[{"content":"doc-b"}]}`),
		ResultPayload:    ResultPayloadTag,
		TopK:             5,
	}
	if err := store.Put(context.Background(), scopeA, entryA, 15*time.Minute, 10); err != nil {
		t.Fatalf("Put scopeA failed: %v", err)
	}
	if err := store.Put(context.Background(), scopeB, entryB, 15*time.Minute, 10); err != nil {
		t.Fatalf("Put scopeB failed: %v", err)
	}

	if err := store.DeleteByKnowledgeBase(context.Background(), 12, 2); err != nil {
		t.Fatalf("DeleteByKnowledgeBase failed: %v", err)
	}

	lookupA, err := store.GetCandidates(context.Background(), scopeA, 5)
	if err != nil {
		t.Fatalf("GetCandidates scopeA failed: %v", err)
	}
	if lookupA.CandidateCount != 0 {
		t.Fatalf("scopeA should be empty after KB invalidation, got %d", lookupA.CandidateCount)
	}
	lookupB, err := store.GetCandidates(context.Background(), scopeB, 5)
	if err != nil {
		t.Fatalf("GetCandidates scopeB failed: %v", err)
	}
	if lookupB.CandidateCount != 0 {
		t.Fatalf("scopeB should be empty after KB invalidation, got %d", lookupB.CandidateCount)
	}
}

func TestFingerprintDimensionsAndVersionFence(t *testing.T) {
	client, _ := testRedis(t)
	store := NewStore(client)
	previous := DefaultStore()
	SetDefaultStore(store)
	t.Cleanup(func() { SetDefaultStore(previous) })
	ctx := context.Background()
	base := Scope{TenantID: 1, KBIDs: []uint64{2}, StrategyVersion: "v1", QueryType: "normal"}
	version := func(kb uint64) string {
		v, err := store.CollectionVersion(ctx, 1, []uint64{kb}, "集合")
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	base.CollectionVersion = version(2)
	key, err := ScopeKey(base)
	if err != nil {
		t.Fatal(err)
	}
	id, err := BuildEntryID(base, "请求", 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*Scope){func(s *Scope) { s.CollectionVersion = "v2" }, func(s *Scope) { s.StrategyProfile = "candidate" }, func(s *Scope) { s.MetadataFilterDigest = "filter" }, func(s *Scope) { s.PermissionDigest = "perm" }} {
		next := base
		mutate(&next)
		other, err := ScopeKey(next)
		if err != nil {
			t.Fatal(err)
		}
		otherID, err := BuildEntryID(next, "请求", 1)
		if err != nil {
			t.Fatal(err)
		}
		if other == key || otherID == id {
			t.Fatal("指纹变更未隔离键")
		}
	}
	unrelated := version(3)
	if err := InvalidateKnowledgeBase(ctx, 1, 2); err != nil {
		t.Fatal(err)
	}
	if version(2) == base.CollectionVersion || version(3) != unrelated {
		t.Fatal("知识库失效范围错误")
	}
	if err := InvalidateIndex(ctx); err != nil {
		t.Fatal(err)
	}
	if version(3) == unrelated {
		t.Fatal("索引切换未更新版本")
	}
}
func TestTouchRenewsIndexesAndCleansMissingCandidates(t *testing.T) {
	client, server := testRedis(t)
	store := NewStore(client)
	ctx := context.Background()
	scope := Scope{TenantID: 1, KBIDs: []uint64{2, 3}, StrategyVersion: "v1", QueryType: "general", PermissionDigest: "scope"}
	entry := &Entry{TenantID: 1, KBIDs: scope.KBIDs, StrategyVersion: "v1", QueryType: "general", Query: "测试", QueryEmbedding: []float32{1}, ResponsePayload: json.RawMessage("{}"), TopK: 1}
	if err := store.Put(ctx, scope, entry, time.Minute, 10); err != nil {
		t.Fatal(err)
	}
	server.FastForward(50 * time.Second)
	if err := store.Touch(ctx, entry, time.Minute); err != nil {
		t.Fatal(err)
	}
	server.FastForward(25 * time.Second)
	scopeKey, err := ScopeKey(scope)
	if err != nil {
		t.Fatal(err)
	}
	for _, kb := range scope.KBIDs {
		idx, err := KnowledgeBaseScopeIndexKey(1, kb)
		if err != nil {
			t.Fatal(err)
		}
		if !server.Exists(idx) {
			t.Fatalf("反向索引已过期 %s", idx)
		}
	}
	result, err := store.GetCandidates(ctx, scope, 2)
	if err != nil || result.CandidateCount != 1 {
		t.Fatalf("续期后候选 %v, %v", result, err)
	}
	entryKey, err := EntryKey(entry.EntryID)
	if err != nil {
		t.Fatal(err)
	}
	server.Del(entryKey)
	result, err = store.GetCandidates(ctx, scope, 2)
	if err != nil || result.CandidateCount != 0 || server.Exists(scopeKey) {
		t.Fatalf("僵尸候选 %v, %v", result, err)
	}
	if err := store.Touch(ctx, entry, time.Minute); err != nil {
		t.Fatal(err)
	}
	if server.Exists(entryKey) {
		t.Fatal("续期复活了失效条目")
	}
}

func TestInvalidateKnowledgeBaseRejectsZeroKBWithoutIncrement(t *testing.T) {
	client, server := testRedis(t)
	SetDefaultStore(NewStore(client))
	t.Cleanup(func() { SetDefaultStore(nil) })

	if err := InvalidateKnowledgeBase(context.Background(), 1, 0); err == nil {
		t.Fatal("kb_id 为 0 时应返回错误")
	}
	if server.Exists(kbVersionKey(1, 0)) {
		t.Fatal("kb_id 为 0 时不应写入版本号键")
	}
}
