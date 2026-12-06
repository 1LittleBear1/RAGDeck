package semantic

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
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
	key, err := ScopeKey(Scope{CollectionVersion: "v", StrategyProfile: "balanced", MetadataFilterDigest: "none", PermissionDigest: "a",
		TenantID:        12,
		KBIDs:           []uint64{9, 2, 9, 4},
		StrategyVersion: "phase4-semantic-v1",
		QueryType:       "retrieve",
	})
	if err != nil {
		t.Fatalf("ScopeKey failed: %v", err)
	}
	expected, err := ScopeKey(Scope{CollectionVersion: "v", StrategyProfile: "balanced", MetadataFilterDigest: "none", PermissionDigest: "a", TenantID: 12, KBIDs: []uint64{2, 4, 9}, StrategyVersion: "phase4-semantic-v1", QueryType: "retrieve"})
	if err != nil {
		t.Fatal(err)
	}
	if key != expected || !strings.HasPrefix(key, KeyPrefix+":scope:t12:k2-4-9:f") {
		t.Fatalf("不稳定的范围键 %q, %q", key, expected)
	}
}

func TestBuildEntryIDStable(t *testing.T) {
	scope := Scope{CollectionVersion: "v", StrategyProfile: "balanced", MetadataFilterDigest: "none", PermissionDigest: "a",
		TenantID:        1,
		KBIDs:           []uint64{3, 2},
		StrategyVersion: "phase4-semantic-v1",
		QueryType:       "retrieve",
	}
	id1, err := BuildEntryID(scope, "what is cache", 5)
	if err != nil {
		t.Fatalf("BuildEntryID failed: %v", err)
	}
	id2, err := BuildEntryID(Scope{CollectionVersion: "v", StrategyProfile: "balanced", MetadataFilterDigest: "none", PermissionDigest: "a",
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
	entry := &Entry{CollectionVersion: "v", StrategyProfile: "balanced", MetadataFilterDigest: "none", PermissionDigest: "a",
		EntryID:          "entry-1",
		TenantID:         1,
		KBScope:          "2-3",
		KBIDs:            []uint64{2, 3},
		StrategyVersion:  "phase4-semantic-v1",
		RetrieverVersion: "phase1-dense-v1",
		QueryType:        "retrieve",
		Query:            "cache me",

		ResponsePayload: json.RawMessage(`{"items":[{"content":"doc"}]}`),
		ResultPayload:   ResultPayloadTag,
		TopK:            5,
		CreatedAt:       time.Now().UTC(),
		ExpiresAt:       time.Now().UTC().Add(15 * time.Minute),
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

func TestStorePutGetExactTouchAndDeleteScope(t *testing.T) {
	fake, _ := testRedis(t)
	store := NewStore(fake)
	now := time.Date(2026, 6, 5, 10, 0, 0, 0, time.UTC)
	store.now = func() time.Time { return now }

	scope := Scope{CollectionVersion: "v", StrategyProfile: "balanced", MetadataFilterDigest: "none", PermissionDigest: "a",
		TenantID:        12,
		KBIDs:           []uint64{5, 1},
		StrategyVersion: "phase4-semantic-v1",
		QueryType:       "retrieve",
	}
	entry := &Entry{CollectionVersion: "v", StrategyProfile: "balanced", MetadataFilterDigest: "none", PermissionDigest: "a",
		TenantID:         12,
		KBIDs:            []uint64{1, 5},
		StrategyVersion:  "phase4-semantic-v1",
		RetrieverVersion: "phase1-dense-v1",
		QueryType:        "retrieve",
		Query:            "what is semantic cache",

		ResponsePayload: json.RawMessage(`{"items":[{"content":"semantic cache intro"}]}`),
		ResultPayload:   ResultPayloadTag,
		TopK:            5,
	}
	if err := store.PutExact(context.Background(), scope, entry, 15*time.Minute, 5); err != nil {
		t.Fatalf("Put failed: %v", err)
	}

	result, err := store.GetExact(context.Background(), scope, entry.Query, entry.TopK)
	if err != nil || result == nil || result.EntryID == "" || !strings.Contains(string(result.ResponsePayload), "semantic cache intro") {
		t.Fatalf("精确读取失败 %v %v", result, err)
	}
	store.now = func() time.Time { return now.Add(5 * time.Minute) }
	if err := store.TouchExact(context.Background(), result, 15*time.Minute); err != nil {
		t.Fatalf("Touch failed: %v", err)
	}
	touched, err := store.GetExact(context.Background(), scope, entry.Query, entry.TopK)
	if err != nil {
		t.Fatalf("GetCandidates after touch failed: %v", err)
	}
	if touched.HitCount != 1 {
		t.Fatalf("expected hit_count=1, got %d", touched.HitCount)
	}

	if err := store.DeleteScope(context.Background(), scope); err != nil {
		t.Fatalf("DeleteScope failed: %v", err)
	}
	deleted, err := store.GetExact(context.Background(), scope, entry.Query, entry.TopK)
	if err != nil {
		t.Fatalf("GetCandidates after delete failed: %v", err)
	}
	if deleted != nil {
		t.Fatalf("expected empty scope after delete, got %v", deleted)
	}
}

func TestStorePutEvictsOldestEntriesWhenScopeIsFull(t *testing.T) {
	fake, _ := testRedis(t)
	store := NewStore(fake)
	scope := Scope{CollectionVersion: "v", StrategyProfile: "balanced", MetadataFilterDigest: "none", PermissionDigest: "a",
		TenantID:        9,
		KBIDs:           []uint64{7},
		StrategyVersion: "phase4-semantic-v1",
		QueryType:       "retrieve",
	}
	baseTime := time.Date(2026, 6, 5, 10, 0, 0, 0, time.UTC)

	for i := 0; i < 3; i++ {
		current := baseTime.Add(time.Duration(i) * time.Minute)
		store.now = func() time.Time { return current }
		entry := &Entry{CollectionVersion: "v", StrategyProfile: "balanced", MetadataFilterDigest: "none", PermissionDigest: "a",
			TenantID:         9,
			KBIDs:            []uint64{7},
			StrategyVersion:  "phase4-semantic-v1",
			RetrieverVersion: "phase1-dense-v1",
			QueryType:        "retrieve",
			Query:            "query-" + string(rune('A'+i)),

			ResponsePayload: json.RawMessage(`{"items":[{"content":"doc"}]}`),
			ResultPayload:   ResultPayloadTag,
			TopK:            5,
		}
		if err := store.PutExact(context.Background(), scope, entry, 15*time.Minute, 2); err != nil {
			t.Fatalf("Put #%d failed: %v", i, err)
		}
	}

	for i, q := range []string{"query-A", "query-B", "query-C"} {
		result, err := store.GetExact(context.Background(), scope, q, 5)
		if err != nil || (result == nil) != (i == 0) {
			t.Fatalf("淘汰错误 %s: %v %v", q, result, err)
		}
	}
}

func TestStoreDeleteByKnowledgeBaseInvalidatesAllRelatedScopes(t *testing.T) {
	fake, _ := testRedis(t)
	store := NewStore(fake)
	store.now = func() time.Time {
		return time.Date(2026, 6, 8, 10, 0, 0, 0, time.UTC)
	}

	scopeA := Scope{CollectionVersion: "v", StrategyProfile: "balanced", MetadataFilterDigest: "none", PermissionDigest: "a",
		TenantID:        12,
		KBIDs:           []uint64{1, 2},
		StrategyVersion: "phase4-semantic-v1",
		QueryType:       "general",
	}
	scopeB := Scope{CollectionVersion: "v", StrategyProfile: "balanced", MetadataFilterDigest: "none", PermissionDigest: "a",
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

		ResponsePayload: json.RawMessage(`{"items":[{"content":"doc-a"}]}`),
		ResultPayload:   ResultPayloadTag,
		TopK:            5,
	}
	entryB := &Entry{
		TenantID:         12,
		KBIDs:            []uint64{2},
		StrategyVersion:  "phase4-semantic-v1",
		RetrieverVersion: "phase1-dense-v1",
		QueryType:        "general",
		Query:            "cache for kb 2",

		ResponsePayload: json.RawMessage(`{"items":[{"content":"doc-b"}]}`),
		ResultPayload:   ResultPayloadTag,
		TopK:            5,
	}
	if err := store.PutExact(context.Background(), scopeA, entryA, 15*time.Minute, 10); err != nil {
		t.Fatalf("Put scopeA failed: %v", err)
	}
	if err := store.PutExact(context.Background(), scopeB, entryB, 15*time.Minute, 10); err != nil {
		t.Fatalf("Put scopeB failed: %v", err)
	}

	if err := store.DeleteByKnowledgeBase(context.Background(), 12, 2); err != nil {
		t.Fatalf("DeleteByKnowledgeBase failed: %v", err)
	}

	lookupA, err := store.GetExact(context.Background(), scopeA, entryA.Query, 5)
	if err != nil {
		t.Fatalf("GetCandidates scopeA failed: %v", err)
	}
	if lookupA != nil {
		t.Fatalf("scopeA should be empty after KB invalidation, got %v", lookupA)
	}
	lookupB, err := store.GetExact(context.Background(), scopeB, entryB.Query, 5)
	if err != nil {
		t.Fatalf("GetCandidates scopeB failed: %v", err)
	}
	if lookupB != nil {
		t.Fatalf("scopeB should be empty after KB invalidation, got %v", lookupB)
	}
}

func TestFingerprintDimensionsAndVersionFence(t *testing.T) {
	client, _ := testRedis(t)
	store := NewStore(client)
	previous := DefaultStore()
	SetDefaultStore(store)
	t.Cleanup(func() { SetDefaultStore(previous) })
	ctx := context.Background()
	base := Scope{CollectionVersion: "v", StrategyProfile: "balanced", MetadataFilterDigest: "none", PermissionDigest: "a", TenantID: 1, KBIDs: []uint64{2}, StrategyVersion: "v1", QueryType: "normal"}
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
func TestTouchRenewsIndexesAndDoesNotResurrect(t *testing.T) {
	client, server := testRedis(t)
	store := NewStore(client)
	ctx := context.Background()
	scope := Scope{CollectionVersion: "v", StrategyProfile: "balanced", MetadataFilterDigest: "none", PermissionDigest: "a", TenantID: 1, KBIDs: []uint64{2, 3}, StrategyVersion: "v1", QueryType: "general"}
	entry := &Entry{TenantID: 1, KBIDs: scope.KBIDs, StrategyVersion: "v1", QueryType: "general", Query: "测试", ResponsePayload: json.RawMessage("{}"), TopK: 1}
	if err := store.PutExact(ctx, scope, entry, time.Minute, 10); err != nil {
		t.Fatal(err)
	}
	server.FastForward(50 * time.Second)
	if err := store.TouchExact(ctx, entry, time.Minute); err != nil {
		t.Fatal(err)
	}
	server.FastForward(25 * time.Second)
	_, err := ScopeKey(scope)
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
	result, err := store.GetExact(ctx, scope, entry.Query, entry.TopK)
	if err != nil || result == nil {
		t.Fatalf("续期后候选 %v, %v", result, err)
	}
	entryKey, err := EntryKey(entry.EntryID)
	if err != nil {
		t.Fatal(err)
	}
	server.Del(entryKey)
	result, err = store.GetExact(ctx, scope, entry.Query, entry.TopK)
	if err != nil || result != nil {
		t.Fatalf("僵尸候选 %v, %v", result, err)
	}
	if err := store.TouchExact(ctx, entry, time.Minute); err != nil {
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

func TestExactLateFillAndIndexTTL(t *testing.T) {
	cl, srv := testRedis(t)
	st := NewStore(cl)
	previous := DefaultStore()
	SetDefaultStore(st)
	t.Cleanup(func() { SetDefaultStore(previous) })
	ctx := context.Background()
	s := Scope{TenantID: 9, KBIDs: []uint64{7, 8}, StrategyVersion: "v1", QueryType: "faq", StrategyProfile: "standard", PermissionDigest: "user", MetadataFilterDigest: "none"}
	version := func() string {
		v, err := st.CollectionVersion(ctx, s.TenantID, s.KBIDs, "a")
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	s.CollectionVersion = version()
	put := func(key Scope, q string, ttl time.Duration) *Entry {
		e := &Entry{Query: q, TopK: 5, ResponsePayload: json.RawMessage("{}")}
		if err := st.PutExact(ctx, key, e, ttl, 3); err != nil {
			t.Fatal(err)
		}
		return e
	}
	put(s, "长", time.Hour)
	short := put(s, "短", time.Minute)
	if err := st.TouchExact(ctx, short, 2*time.Minute); err != nil {
		t.Fatal(err)
	}
	scopeKey, err := ScopeKey(s)
	if err != nil {
		t.Fatal(err)
	}
	keys := []string{scopeKey}
	for _, id := range s.KBIDs {
		k, err := KnowledgeBaseScopeIndexKey(9, id)
		if err != nil {
			t.Fatal(err)
		}
		keys = append(keys, k)
	}
	for _, k := range keys {
		if ttl := srv.TTL(k); ttl != time.Hour {
			t.Fatalf("共享索引 %s TTL 被缩短: %v", k, ttl)
		}
	}
	if err := InvalidateKnowledgeBase(ctx, 9, 7); err != nil {
		t.Fatal(err)
	}
	fresh := s
	fresh.CollectionVersion = version()
	put(s, "迟到", time.Hour)
	got, err := st.GetExact(ctx, fresh, "迟到", 5)
	if err != nil || got != nil {
		t.Fatalf("迟到回填跨越版本 %v %v", got, err)
	}
}

func TestExactScopeRejectsMissingDimensions(t *testing.T) {
	s := Scope{TenantID: 1, KBIDs: []uint64{2}, PermissionDigest: "p", CollectionVersion: "v", MetadataFilterDigest: "none", StrategyProfile: "standard", StrategyVersion: "s", QueryType: "general"}
	for _, breakScope := range []func(*Scope){func(x *Scope) { x.PermissionDigest = "" }, func(x *Scope) { x.MetadataFilterDigest = "" }, func(x *Scope) { x.CollectionVersion = "" }, func(x *Scope) { x.StrategyVersion = "" }, func(x *Scope) { x.StrategyProfile = "" }, func(x *Scope) { x.QueryType = "" }, func(x *Scope) { x.KBIDs = []uint64{0} }, func(x *Scope) { x.TenantID = 0 }} {
		bad := s
		breakScope(&bad)
		if bad.Validate() == nil {
			t.Fatal(bad)
		}
	}
	if _, err := BuildEntryID(s, " ?! ", 5); err == nil {
		t.Fatal("没有实质文本也有缓存键")
	}
	if _, err := BuildEntryID(s, "保价", 0); err == nil {
		t.Fatal("无效 TopK 也有缓存键")
	}
}
